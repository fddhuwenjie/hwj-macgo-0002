package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/httpapi"
	"ripening-scheduler/internal/service"
	"ripening-scheduler/internal/storage"
)

type queryClock struct {
	now time.Time
}

func (c *queryClock) Now() time.Time {
	return c.now
}

func TestCombinedAnomalyAndDelayQueryRequiresBothConditions(t *testing.T) {
	clock := &queryClock{now: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	svc := service.NewBatchService(storage.NewMemoryStore(), clock)

	room, err := svc.RegisterRoom("库房A", 100, 18, 25, 70, 90)
	if err != nil {
		t.Fatalf("注册库房失败: %v", err)
	}
	longPlan, err := svc.RegisterPlan("香蕉", "A级", []domain.StageSpec{{
		Name: "催熟", Duration: 100 * time.Hour,
		MinTemp: 20, MaxTemp: 24, MinHumidity: 75, MaxHumidity: 85,
	}})
	if err != nil {
		t.Fatalf("注册长方案失败: %v", err)
	}
	shortPlan, err := svc.RegisterPlan("香蕉", "A级", []domain.StageSpec{{
		Name: "催熟", Duration: time.Hour,
		MinTemp: 20, MaxTemp: 24, MinHumidity: 75, MaxHumidity: 85,
	}})
	if err != nil {
		t.Fatalf("注册短方案失败: %v", err)
	}

	createBatch := func(planID string) domain.ProcessingBatch {
		t.Helper()
		material, err := svc.RegisterMaterial("香蕉", 10)
		if err != nil {
			t.Fatalf("注册原料失败: %v", err)
		}
		batch, err := svc.CreateProcessingBatch([]string{material.ID}, planID, room.ID, 5)
		if err != nil {
			t.Fatalf("创建处理批次失败: %v", err)
		}
		return batch
	}

	anomalyOnly := createBatch(longPlan.ID)
	delayOnly := createBatch(shortPlan.ID)
	both := createBatch(shortPlan.ID)
	for _, batchID := range []string{anomalyOnly.ID, both.ID} {
		if _, err := svc.AddInspection(batchID, "未成熟", false, "第一次未通过"); err != nil {
			t.Fatalf("添加第一次抽检失败: %v", err)
		}
		if _, err := svc.AddInspection(batchID, "仍未成熟", false, "第二次未通过"); err != nil {
			t.Fatalf("添加第二次抽检失败: %v", err)
		}
	}
	clock.now = clock.now.Add(2 * time.Hour)

	handler := httpapi.NewHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/processing-batches/query?anomaly=true&delay=true", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("组合查询返回状态码 %d，body: %s", recorder.Code, recorder.Body.String())
	}

	var batches []domain.ProcessingBatch
	if err := json.Unmarshal(recorder.Body.Bytes(), &batches); err != nil {
		t.Fatalf("解析组合查询结果失败: %v", err)
	}
	if len(batches) != 1 || batches[0].ID != both.ID {
		t.Fatalf("同时筛选异常和延误时应只返回批次 %s，实际返回 %#v（仅延误批次为 %s）", both.ID, batches, delayOnly.ID)
	}
}
