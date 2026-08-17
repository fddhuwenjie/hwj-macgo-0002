package service

import (
	"testing"
	"time"
)

func TestLatestConsecutiveInspectionFailuresAreReported(t *testing.T) {
	svc, clock, _ := newTestService(t)
	materialIDs, roomID, planID := setupTestData(t, svc)
	batch, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 5)
	if err != nil {
		t.Fatalf("创建处理批次失败: %v", err)
	}

	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "接近成熟", true, "首次通过"); err != nil {
		t.Fatalf("记录通过抽检失败: %v", err)
	}
	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "成熟度回落", false, "第一次未通过"); err != nil {
		t.Fatalf("记录第一次未通过抽检失败: %v", err)
	}
	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "仍未成熟", false, "第二次未通过"); err != nil {
		t.Fatalf("记录第二次未通过抽检失败: %v", err)
	}

	anomalies, err := svc.QueryBatches(true, false)
	if err != nil {
		t.Fatalf("查询异常批次失败: %v", err)
	}
	if len(anomalies) != 1 || anomalies[0].ID != batch.ID {
		t.Fatalf("最新两次抽检连续未通过时应返回批次 %s，实际 %#v", batch.ID, anomalies)
	}

	summary, err := svc.GetSummary()
	if err != nil {
		t.Fatalf("生成调度摘要失败: %v", err)
	}
	if len(summary.Items) != 1 || !summary.Items[0].TrendAnomaly {
		t.Fatalf("最新两次抽检连续未通过时摘要应标记异常，实际 %#v", summary.Items)
	}
}

// TestInspectionHistoryPreservedAndOrderedChronologically 验证修复后：
//  1. 通过 → 未通过 → 未通过 的全部历史抽检记录均被保留；
//  2. 记录按时间升序返回，最新一条位于末尾，连续未达标按最新记录判断。
func TestInspectionHistoryPreservedAndOrderedChronologically(t *testing.T) {
	svc, clock, store := newTestService(t)
	materialIDs, roomID, planID := setupTestData(t, svc)
	batch, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 5)
	if err != nil {
		t.Fatalf("创建处理批次失败: %v", err)
	}

	// 通过 → 未通过 → 未通过
	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "接近成熟", true, "首次通过"); err != nil {
		t.Fatalf("记录通过抽检失败: %v", err)
	}
	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "成熟度回落", false, "第一次未通过"); err != nil {
		t.Fatalf("记录第一次未通过抽检失败: %v", err)
	}
	clock.Advance(time.Hour)
	if _, err := svc.AddInspection(batch.ID, "仍未成熟", false, "第二次未通过"); err != nil {
		t.Fatalf("记录第二次未通过抽检失败: %v", err)
	}

	inspections, err := store.ListInspectionsByBatch(batch.ID)
	if err != nil {
		t.Fatalf("查询抽检记录失败: %v", err)
	}
	// 保留全部历史抽检记录
	if len(inspections) != 3 {
		t.Fatalf("应保留 3 条历史抽检记录，实际 %d", len(inspections))
	}
	// 按时间升序：最旧在前，最新在后
	for i := 1; i < len(inspections); i++ {
		if inspections[i].InspectedAt.Before(inspections[i-1].InspectedAt) {
			t.Fatalf("抽检记录应按时间升序返回，索引 %d 早于索引 %d", i, i-1)
		}
	}
	// 最新一条应为第二次未通过
	last := inspections[len(inspections)-1]
	if last.Passed {
		t.Fatal("最新抽检记录应为未通过")
	}
}
