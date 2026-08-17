package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/service"
)

// Handler HTTP 处理器
type Handler struct {
	svc *service.BatchService
}

func NewHandler(svc *service.BatchService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/materials":
		h.createMaterial(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/materials":
		h.listMaterials(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/rooms":
		h.createRoom(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/rooms":
		h.listRooms(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/plans":
		h.createPlan(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/plans":
		h.listPlans(w, r)
	case r.Method == http.MethodPost && r.URL.Path == "/processing-batches":
		h.createBatch(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/processing-batches":
		h.listBatches(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/advance") && strings.HasPrefix(r.URL.Path, "/processing-batches/"):
		h.advanceBatch(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/inspections") && strings.HasPrefix(r.URL.Path, "/processing-batches/"):
		h.addInspection(w, r)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cancel") && strings.HasPrefix(r.URL.Path, "/processing-batches/"):
		h.cancelBatch(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/processing-batches/summary":
		h.getSummary(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/processing-batches/query":
		h.queryBatches(w, r)
	default:
		http.NotFound(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// 编码错误时无法恢复
	}
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (h *Handler) createMaterial(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Variety  string  `json:"variety"`
		Quantity float64 `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	m, err := h.svc.RegisterMaterial(req.Variety, req.Quantity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (h *Handler) listMaterials(w http.ResponseWriter, r *http.Request) {
	materials, err := h.svc.ListMaterials()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, materials)
}

func (h *Handler) createRoom(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string  `json:"name"`
		Capacity    float64 `json:"capacity"`
		MinTemp     float64 `json:"min_temp"`
		MaxTemp     float64 `json:"max_temp"`
		MinHumidity float64 `json:"min_humidity"`
		MaxHumidity float64 `json:"max_humidity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	room, err := h.svc.RegisterRoom(req.Name, req.Capacity, req.MinTemp, req.MaxTemp, req.MinHumidity, req.MaxHumidity)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, room)
}

func (h *Handler) listRooms(w http.ResponseWriter, r *http.Request) {
	rooms, err := h.svc.ListRooms()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, rooms)
}

func (h *Handler) createPlan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Variety     string             `json:"variety"`
		TargetGrade string             `json:"target_grade"`
		Stages      []domain.StageSpec `json:"stages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	plan, err := h.svc.RegisterPlan(req.Variety, req.TargetGrade, req.Stages)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusCreated, plan)
}

func (h *Handler) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.svc.ListPlans()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, plans)
}

func (h *Handler) createBatch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MaterialIDs   []string `json:"material_ids"`
		PlanID        string   `json:"plan_id"`
		RoomID        string   `json:"room_id"`
		ClientPriority int     `json:"client_priority"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	batch, err := h.svc.CreateProcessingBatch(req.MaterialIDs, req.PlanID, req.RoomID, req.ClientPriority)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (h *Handler) listBatches(w http.ResponseWriter, r *http.Request) {
	batches, err := h.svc.ListProcessingBatches()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, batches)
}

func extractID(path, prefix, suffix string) string {
	trimmed := strings.TrimPrefix(path, prefix)
	trimmed = strings.TrimSuffix(trimmed, suffix)
	return strings.Trim(trimmed, "/")
}

func (h *Handler) advanceBatch(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/processing-batches/", "/advance")
	batch, err := h.svc.AdvanceBatch(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (h *Handler) addInspection(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/processing-batches/", "/inspections")
	var req struct {
		MaturityLevel string `json:"maturity_level"`
		Passed        bool   `json:"passed"`
		Note          string `json:"note"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	insp, err := h.svc.AddInspection(id, req.MaturityLevel, req.Passed, req.Note)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusCreated, insp)
}

func (h *Handler) cancelBatch(w http.ResponseWriter, r *http.Request) {
	id := extractID(r.URL.Path, "/processing-batches/", "/cancel")
	batch, err := h.svc.CancelBatch(id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (h *Handler) getSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.svc.GetSummary()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) queryBatches(w http.ResponseWriter, r *http.Request) {
	anomaly := r.URL.Query().Get("anomaly") == "true"
	delay := r.URL.Query().Get("delay") == "true"
	batches, err := h.svc.QueryBatches(anomaly, delay)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, batches)
}
