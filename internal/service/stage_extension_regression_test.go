package service_test

import (
	"testing"
	"time"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/service"
	"ripening-scheduler/internal/storage"
)

type stageClock struct {
	now time.Time
}

func (c *stageClock) Now() time.Time {
	return c.now
}

func (c *stageClock) Advance(d time.Duration) {
	c.now = c.now.Add(d)
}

func TestPriorStageExtensionDoesNotDelayNextStageEarly(t *testing.T) {
	clock := &stageClock{now: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	svc := service.NewBatchService(storage.NewMemoryStore(), clock)

	material, err := svc.RegisterMaterial("香蕉", 100)
	if err != nil {
		t.Fatalf("注册原料失败: %v", err)
	}
	room, err := svc.RegisterRoom("库房A", 200, 18, 25, 70, 90)
	if err != nil {
		t.Fatalf("注册库房失败: %v", err)
	}
	plan, err := svc.RegisterPlan("香蕉", "A级", []domain.StageSpec{
		{Name: "升温", Duration: 12 * time.Hour, MinTemp: 20, MaxTemp: 24, MinHumidity: 75, MaxHumidity: 85},
		{Name: "催熟", Duration: 24 * time.Hour, MinTemp: 19, MaxTemp: 23, MinHumidity: 75, MaxHumidity: 85},
	})
	if err != nil {
		t.Fatalf("注册方案失败: %v", err)
	}
	batch, err := svc.CreateProcessingBatch([]string{material.ID}, plan.ID, room.ID, 5)
	if err != nil {
		t.Fatalf("创建处理批次失败: %v", err)
	}

	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "未成熟", false, "继续催熟"); err != nil {
		t.Fatalf("添加未通过抽检失败: %v", err)
	}
	clock.Advance(17 * time.Hour)
	advanced, err := svc.AdvanceBatch(batch.ID)
	if err != nil {
		t.Fatalf("延长期结束后推进阶段失败: %v", err)
	}
	if advanced.CurrentStageIndex != 1 {
		t.Fatalf("期望进入第二阶段，实际阶段下标为 %d", advanced.CurrentStageIndex)
	}

	// 新阶段规定 24 小时，运行 19 小时时不应被判定延误。
	clock.Advance(19 * time.Hour)
	summary, err := svc.GetSummary()
	if err != nil {
		t.Fatalf("获取调度摘要失败: %v", err)
	}
	if len(summary.Items) != 1 {
		t.Fatalf("期望一个活动批次，实际 %d 个", len(summary.Items))
	}
	if summary.Items[0].Delay != 0 {
		t.Fatalf("新阶段尚未到期，不应延误，实际延误 %v", summary.Items[0].Delay)
	}

	delayed, err := svc.QueryBatches(false, true)
	if err != nil {
		t.Fatalf("查询延误批次失败: %v", err)
	}
	if len(delayed) != 0 {
		t.Fatalf("新阶段尚未到期时不应返回延误批次，实际 %#v", delayed)
	}
}
