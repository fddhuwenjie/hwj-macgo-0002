package service

import (
	"errors"
	"testing"
	"time"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/storage"
)

type failSaveBatchRepository struct {
	domain.Repository
	fail bool
	err  error
}

func (r *failSaveBatchRepository) SaveProcessingBatch(batch domain.ProcessingBatch) error {
	if r.fail {
		return r.err
	}
	return r.Repository.SaveProcessingBatch(batch)
}

func TestCreateBatchSaveFailureRollsBackAllResources(t *testing.T) {
	store := storage.NewMemoryStore()
	saveErr := errors.New("批次存储暂时不可用")
	repo := &failSaveBatchRepository{
		Repository: store,
		fail:       true,
		err:        saveErr,
	}
	clock := &mockClock{t: newTestTime()}
	svc := NewBatchService(repo, clock)
	materialIDs, roomID, planID := setupTestData(t, svc)

	if _, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 6); !errors.Is(err, saveErr) {
		t.Fatalf("期望批次保存错误，实际 %v", err)
	}
	for _, materialID := range materialIDs {
		material, err := store.GetMaterial(materialID)
		if err != nil {
			t.Fatalf("读取原料 %s 失败: %v", materialID, err)
		}
		if material.Status != domain.MaterialAvailable {
			t.Fatalf("创建失败后原料 %s 应恢复 available，实际 %s", materialID, material.Status)
		}
	}
	room, err := store.GetRoom(roomID)
	if err != nil {
		t.Fatalf("读取库房失败: %v", err)
	}
	if room.CurrentLoad != 0 {
		t.Fatalf("创建失败后库房负载应恢复为 0，实际 %v", room.CurrentLoad)
	}
	batches, err := store.ListProcessingBatches()
	if err != nil {
		t.Fatalf("查询批次失败: %v", err)
	}
	if len(batches) != 0 {
		t.Fatalf("创建失败后不应存在处理批次，实际 %d 个", len(batches))
	}

	repo.fail = false
	batch, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 6)
	if err != nil {
		t.Fatalf("故障解除后使用相同资源重试应成功: %v", err)
	}
	if batch.Status != domain.BatchActive {
		t.Fatalf("重试批次应为 active，实际 %s", batch.Status)
	}
}

func newTestTime() time.Time {
	return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
}

// failUpdateMaterialRepository 在第 failOn 次（0 基）UpdateMaterial 调用返回 err，
// 用于触发分配原料循环中途失败，验证已分配原料被回滚。
type failUpdateMaterialRepository struct {
	domain.Repository
	failOn int
	calls  int
	err    error
}

func (r *failUpdateMaterialRepository) UpdateMaterial(m domain.MaterialBatch) error {
	cur := r.calls
	r.calls++
	if cur == r.failOn {
		return r.err
	}
	return r.Repository.UpdateMaterial(m)
}

func TestCreateBatchMaterialUpdateFailureRollsBackAllocated(t *testing.T) {
	store := storage.NewMemoryStore()
	updateErr := errors.New("原料更新暂时不可用")
	repo := &failUpdateMaterialRepository{
		Repository: store,
		failOn:     1, // 第二个原料的 UpdateMaterial 失败
		err:        updateErr,
	}
	clock := &mockClock{t: newTestTime()}
	svc := NewBatchService(repo, clock)
	materialIDs, roomID, planID := setupTestData(t, svc) // 两个原料

	if _, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 6); !errors.Is(err, updateErr) {
		t.Fatalf("期望原料更新错误，实际 %v", err)
	}
	// 第一个原料已置为 allocated，失败后应回滚为 available
	for _, materialID := range materialIDs {
		m, err := store.GetMaterial(materialID)
		if err != nil {
			t.Fatalf("读取原料 %s 失败: %v", materialID, err)
		}
		if m.Status != domain.MaterialAvailable {
			t.Fatalf("创建失败后原料 %s 应恢复 available，实际 %s", materialID, m.Status)
		}
	}
	// 库房负载不应增加（原料分配即失败，未触及库房）
	room, err := store.GetRoom(roomID)
	if err != nil {
		t.Fatalf("读取库房失败: %v", err)
	}
	if room.CurrentLoad != 0 {
		t.Fatalf("创建失败后库房负载应为 0，实际 %v", room.CurrentLoad)
	}
	// 不应存在批次
	batches, err := store.ListProcessingBatches()
	if err != nil {
		t.Fatalf("查询批次失败: %v", err)
	}
	if len(batches) != 0 {
		t.Fatalf("创建失败后不应存在处理批次，实际 %d 个", len(batches))
	}

	// 故障解除后使用相同资源重试应成功
	repo.failOn = -1
	repo.calls = 0
	batch, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 6)
	if err != nil {
		t.Fatalf("故障解除后重试应成功: %v", err)
	}
	if batch.Status != domain.BatchActive {
		t.Fatalf("重试批次应为 active，实际 %s", batch.Status)
	}
}
