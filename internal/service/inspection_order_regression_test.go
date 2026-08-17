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
