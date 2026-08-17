package service

import (
	"testing"
	"time"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/storage"
)

// mockClock 可设置当前时间的时钟
type mockClock struct {
	t time.Time
}

func (m *mockClock) Now() time.Time { return m.t }

func (m *mockClock) Advance(d time.Duration) {
	m.t = m.t.Add(d)
}

func newTestService(t *testing.T) (*BatchService, *mockClock, *storage.MemoryStore) {
	store := storage.NewMemoryStore()
	clock := &mockClock{t: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	svc := NewBatchService(store, clock)
	return svc, clock, store
}

func setupTestData(t *testing.T, svc *BatchService) (materialIDs []string, roomID string, planID string) {
	t.Helper()
	// 两个原料
	m1, _ := svc.RegisterMaterial("香蕉", 100)
	m2, _ := svc.RegisterMaterial("香蕉", 50)
	materialIDs = []string{m1.ID, m2.ID}

	// 库房：容量 200，温湿度覆盖阶段
	room, _ := svc.RegisterRoom("库房A", 200, 18, 25, 70, 90)
	roomID = room.ID

	// 方案：四个阶段
	stages := []domain.StageSpec{
		{Name: "升温", Duration: 12 * time.Hour, MinTemp: 20, MaxTemp: 24, MinHumidity: 75, MaxHumidity: 85},
		{Name: "催熟", Duration: 24 * time.Hour, MinTemp: 19, MaxTemp: 23, MinHumidity: 75, MaxHumidity: 85},
		{Name: "通风", Duration: 6 * time.Hour, MinTemp: 18, MaxTemp: 22, MinHumidity: 70, MaxHumidity: 80},
		{Name: "出库", Duration: 1 * time.Hour, MinTemp: 18, MaxTemp: 25, MinHumidity: 70, MaxHumidity: 90},
	}
	plan, _ := svc.RegisterPlan("香蕉", "A级", stages)
	planID = plan.ID
	return
}

func TestCreateProcessingBatch_Success(t *testing.T) {
	svc, _, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)

	batch, err := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)
	if err != nil {
		t.Fatalf("组批失败: %v", err)
	}
	if batch.Status != domain.BatchActive {
		t.Fatalf("期望 active，得到 %s", batch.Status)
	}
	if batch.CurrentStageIndex != 0 {
		t.Fatalf("期望阶段 0，得到 %d", batch.CurrentStageIndex)
	}

	// 检查原料状态
	for _, mid := range mIDs {
		m, _ := svc.repo.GetMaterial(mid)
		if m.Status != domain.MaterialAllocated {
			t.Fatalf("原料 %s 状态应为 allocated，实际 %s", mid, m.Status)
		}
	}
	// 检查库房负载
	room, _ := svc.repo.GetRoom(roomID)
	if room.CurrentLoad != 150 {
		t.Fatalf("库房负载应为 150，实际 %v", room.CurrentLoad)
	}
}

func TestCreateProcessingBatch_CapacityFail_NoStateChange(t *testing.T) {
	svc, _, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)

	// 修改库房容量为 100，不足
	room, _ := svc.repo.GetRoom(roomID)
	room.Capacity = 100
	_ = svc.repo.UpdateRoom(room)

	_, err := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)
	if err != domain.ErrRoomCapacityInsufficient {
		t.Fatalf("期望容量不足错误，得到 %v", err)
	}
	// 状态不变
	for _, mid := range mIDs {
		m, _ := svc.repo.GetMaterial(mid)
		if m.Status != domain.MaterialAvailable {
			t.Fatalf("原料 %s 状态应保持 available", mid)
		}
	}
	room, _ = svc.repo.GetRoom(roomID)
	if room.CurrentLoad != 0 {
		t.Fatalf("库房负载应保持 0，实际 %v", room.CurrentLoad)
	}
}

func TestCreateProcessingBatch_RoomConditionMismatch(t *testing.T) {
	svc, _, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)

	// 修改库房温度范围不匹配
	room, _ := svc.repo.GetRoom(roomID)
	room.MinTemp = 20
	room.MaxTemp = 22
	_ = svc.repo.UpdateRoom(room)

	_, err := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)
	if err != domain.ErrRoomConditionMismatch {
		t.Fatalf("期望温湿度不匹配错误，得到 %v", err)
	}
}

func TestAdvanceBatch_SequenceAndCompletion(t *testing.T) {
	svc, clock, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)
	batch, _ := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)

	// 推进到阶段1
	clock.Advance(13 * time.Hour)
	b1, err := svc.AdvanceBatch(batch.ID)
	if err != nil {
		t.Fatalf("推进失败: %v", err)
	}
	if b1.CurrentStageIndex != 1 {
		t.Fatalf("期望阶段 1，得到 %d", b1.CurrentStageIndex)
	}

	// 跳阶段推进应该失败
	_, err = svc.AdvanceBatch(batch.ID)
	if err == nil {
		t.Fatal("跳阶段应失败，但成功")
	}

	// 推进到阶段2
	clock.Advance(25 * time.Hour)
	b2, _ := svc.AdvanceBatch(batch.ID)
	if b2.CurrentStageIndex != 2 {
		t.Fatalf("期望阶段 2，得到 %d", b2.CurrentStageIndex)
	}

	// 推进到阶段3
	clock.Advance(7 * time.Hour)
	b3, _ := svc.AdvanceBatch(batch.ID)
	if b3.CurrentStageIndex != 3 {
		t.Fatalf("期望阶段 3，得到 %d", b3.CurrentStageIndex)
	}

	// 推进最终阶段 -> 完成
	clock.Advance(2 * time.Hour)
	b4, err := svc.AdvanceBatch(batch.ID)
	if err != nil {
		t.Fatalf("完成推进失败: %v", err)
	}
	if b4.Status != domain.BatchCompleted {
		t.Fatalf("期望 completed，得到 %s", b4.Status)
	}
	// 原料应变为 out
	for _, mid := range mIDs {
		m, _ := svc.repo.GetMaterial(mid)
		if m.Status != domain.MaterialOut {
			t.Fatalf("原料 %s 应为 out，实际 %s", mid, m.Status)
		}
	}
	// 库房负载归零
	room, _ := svc.repo.GetRoom(roomID)
	if room.CurrentLoad != 0 {
		t.Fatalf("库房负载应为 0，实际 %v", room.CurrentLoad)
	}
}

func TestAddInspection_NonPassedExtendsStageAndKeepsRecords(t *testing.T) {
	svc, clock, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)
	batch, _ := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)

	// 第一次抽检，未通过
	clock.Advance(2 * time.Hour)
	insp1, err := svc.AddInspection(batch.ID, "未成熟", false, "继续催熟")
	if err != nil {
		t.Fatalf("抽检失败: %v", err)
	}
	if insp1.ID == "" {
		t.Fatal("抽检ID为空")
	}
	b1, _ := svc.repo.GetProcessingBatch(batch.ID)
	originalExpected := b1.ExpectedCompletion
	if b1.StageExtendBy != 6*time.Hour {
		t.Fatalf("延长应为 6h，实际 %v", b1.StageExtendBy)
	}

	// 第二次抽检未通过，再次延长
	clock.Advance(3 * time.Hour)
	_, err = svc.AddInspection(batch.ID, "仍未成熟", false, "继续")
	if err != nil {
		t.Fatalf("第二次抽检失败: %v", err)
	}
	b2, _ := svc.repo.GetProcessingBatch(batch.ID)
	if b2.StageExtendBy != 12*time.Hour {
		t.Fatalf("延长应为 12h，实际 %v", b2.StageExtendBy)
	}
	if !b2.ExpectedCompletion.After(originalExpected) {
		t.Fatal("预计完成时间应延后")
	}

	// 检查抽检记录数
	inspections, _ := svc.repo.ListInspectionsByBatch(batch.ID)
	if len(inspections) != 2 {
		t.Fatalf("应有 2 条抽检记录，实际 %d", len(inspections))
	}
}

func TestCancelBatch_RestoresAvailabilityAndCapacity(t *testing.T) {
	svc, _, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)
	batch, _ := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)

	cancelled, err := svc.CancelBatch(batch.ID)
	if err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	if cancelled.Status != domain.BatchCancelled {
		t.Fatalf("期望 cancelled，得到 %s", cancelled.Status)
	}
	// 原料恢复可用
	for _, mid := range mIDs {
		m, _ := svc.repo.GetMaterial(mid)
		if m.Status != domain.MaterialAvailable {
			t.Fatalf("原料 %s 应为 available，实际 %s", mid, m.Status)
		}
	}
	// 库房负载归零
	room, _ := svc.repo.GetRoom(roomID)
	if room.CurrentLoad != 0 {
		t.Fatalf("库房负载应为 0，实际 %v", room.CurrentLoad)
	}
}

func TestGetSummary_SortingAndAnomaly(t *testing.T) {
	svc, clock, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)
	// 创建批次1，优先级5
	batch1, _ := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)

	// 创建更多原料和批次2，优先级8
	m3, _ := svc.RegisterMaterial("香蕉", 30)
	batch2, err := svc.CreateProcessingBatch([]string{m3.ID}, planID, roomID, 8)
	if err != nil {
		t.Fatalf("创建批次2失败: %v", err)
	}

	// 设置批次1延误：推进时钟超过预计完成时间
	clock.Advance(20 * time.Hour) // 阶段0 12h，所以延误 8h
	// 批次2未延误

	// 给批次1添加连续未达标抽检，制造异常
	_, _ = svc.AddInspection(batch1.ID, "未成熟", false, "")
	clock.Advance(2 * time.Hour)
	_, _ = svc.AddInspection(batch1.ID, "未成熟", false, "")

	summary, err := svc.GetSummary()
	if err != nil {
		t.Fatalf("摘要生成失败: %v", err)
	}
	if len(summary.Items) != 2 {
		t.Fatalf("应有 2 个摘要项，实际 %d", len(summary.Items))
	}
	// 排序：优先级高的在前，所以批次2优先
	if summary.Items[0].BatchID != batch2.ID {
		t.Fatalf("第一项应为批次2，实际 %s", summary.Items[0].BatchID)
	}
	// 批次1应有延误和异常标记
	item1 := summary.Items[1]
	if item1.BatchID != batch1.ID {
		t.Fatalf("第二项应为批次1，实际 %s", item1.BatchID)
	}
	if item1.Delay <= 0 {
		t.Fatalf("批次1应有延误，实际 %v", item1.Delay)
	}
	if !item1.TrendAnomaly {
		t.Fatal("批次1应有异常趋势")
	}
}

func TestQueryBatches_AnomalyAndDelay(t *testing.T) {
	svc, clock, _ := newTestService(t)
	mIDs, roomID, planID := setupTestData(t, svc)
	batch, _ := svc.CreateProcessingBatch(mIDs, planID, roomID, 5)

	// 添加两次未通过抽检
	clock.Advance(1 * time.Hour)
	svc.AddInspection(batch.ID, "未成熟", false, "")
	clock.Advance(1 * time.Hour)
	svc.AddInspection(batch.ID, "未成熟", false, "")

	// 查询异常
	batches, err := svc.QueryBatches(true, false)
	if err != nil {
		t.Fatalf("查询异常失败: %v", err)
	}
	if len(batches) != 1 || batches[0].ID != batch.ID {
		t.Fatalf("应查询到异常批次，实际 %d 个", len(batches))
	}

	// 推进时钟制造延误
	clock.Advance(20 * time.Hour)
	batches, err = svc.QueryBatches(false, true)
	if err != nil {
		t.Fatalf("查询延误失败: %v", err)
	}
	if len(batches) != 1 || batches[0].ID != batch.ID {
		t.Fatalf("应查询到延误批次，实际 %d 个", len(batches))
	}
}
