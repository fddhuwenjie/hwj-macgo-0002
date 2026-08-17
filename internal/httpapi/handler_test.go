package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/service"
	"ripening-scheduler/internal/storage"
)

type mockClock struct {
	t time.Time
}

func (m *mockClock) Now() time.Time { return m.t }

func newTestHandler(t *testing.T) (*Handler, *mockClock) {
	store := storage.NewMemoryStore()
	clock := &mockClock{t: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)}
	svc := service.NewBatchService(store, clock)
	handler := NewHandler(svc)
	return handler, clock
}

func TestHTTPCreateBatchAndList(t *testing.T) {
	handler, _ := newTestHandler(t)

	// 注册原料
	matBody := `{"variety":"香蕉","quantity":100}`
	req := httptest.NewRequest(http.MethodPost, "/materials", bytes.NewBufferString(matBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建原料失败，状态码 %d", w.Code)
	}
	var material domain.MaterialBatch
	_ = json.Unmarshal(w.Body.Bytes(), &material)

	// 注册库房
	roomBody := `{"name":"库房A","capacity":200,"min_temp":18,"max_temp":25,"min_humidity":70,"max_humidity":90}`
	req = httptest.NewRequest(http.MethodPost, "/rooms", bytes.NewBufferString(roomBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建库房失败，状态码 %d", w.Code)
	}
	var room domain.RipeningRoom
	_ = json.Unmarshal(w.Body.Bytes(), &room)

	// 注册方案
	planBody := `{"variety":"香蕉","target_grade":"A级","stages":[{"name":"升温","duration":43200000000000,"min_temp":20,"max_temp":24,"min_humidity":75,"max_humidity":85}]}`
	req = httptest.NewRequest(http.MethodPost, "/plans", bytes.NewBufferString(planBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建方案失败，状态码 %d", w.Code)
	}
	var plan domain.EnvironmentPlan
	_ = json.Unmarshal(w.Body.Bytes(), &plan)

	// 创建批次
	batchBody := `{"material_ids":["` + material.ID + `"],"plan_id":"` + plan.ID + `","room_id":"` + room.ID + `","client_priority":5}`
	req = httptest.NewRequest(http.MethodPost, "/processing-batches", bytes.NewBufferString(batchBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("创建批次失败，状态码 %d, body: %s", w.Code, w.Body.String())
	}

	// 列表验证
	req = httptest.NewRequest(http.MethodGet, "/processing-batches", nil)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("列表失败，状态码 %d", w.Code)
	}
	var batches []domain.ProcessingBatch
	_ = json.Unmarshal(w.Body.Bytes(), &batches)
	if len(batches) != 1 {
		t.Fatalf("应有 1 个批次，实际 %d", len(batches))
	}
}
