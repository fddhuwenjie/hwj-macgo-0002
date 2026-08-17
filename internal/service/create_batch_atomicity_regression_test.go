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
