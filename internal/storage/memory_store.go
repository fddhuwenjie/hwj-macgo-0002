package storage

import (
	"sort"
	"sync"

	"ripening-scheduler/internal/domain"
)

// MemoryStore 线程安全内存存储实现
type MemoryStore struct {
	mu          sync.RWMutex
	materials   map[string]domain.MaterialBatch
	rooms       map[string]domain.RipeningRoom
	plans       map[string]domain.EnvironmentPlan
	batches     map[string]domain.ProcessingBatch
	inspections map[string][]domain.MaturityInspection
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		materials:   make(map[string]domain.MaterialBatch),
		rooms:       make(map[string]domain.RipeningRoom),
		plans:       make(map[string]domain.EnvironmentPlan),
		batches:     make(map[string]domain.ProcessingBatch),
		inspections: make(map[string][]domain.MaturityInspection),
	}
}

func (s *MemoryStore) SaveMaterial(m domain.MaterialBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.materials[m.ID] = m
	return nil
}

func (s *MemoryStore) GetMaterial(id string) (domain.MaterialBatch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.materials[id]
	if !ok {
		return domain.MaterialBatch{}, domain.ErrNotFound
	}
	return m, nil
}

func (s *MemoryStore) ListMaterials() ([]domain.MaterialBatch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.MaterialBatch, 0, len(s.materials))
	for _, m := range s.materials {
		result = append(result, m)
	}
	return result, nil
}

func (s *MemoryStore) UpdateMaterial(m domain.MaterialBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.materials[m.ID]; !ok {
		return domain.ErrNotFound
	}
	s.materials[m.ID] = m
	return nil
}

func (s *MemoryStore) SaveRoom(r domain.RipeningRoom) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rooms[r.ID] = r
	return nil
}

func (s *MemoryStore) GetRoom(id string) (domain.RipeningRoom, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	r, ok := s.rooms[id]
	if !ok {
		return domain.RipeningRoom{}, domain.ErrNotFound
	}
	return r, nil
}

func (s *MemoryStore) ListRooms() ([]domain.RipeningRoom, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.RipeningRoom, 0, len(s.rooms))
	for _, r := range s.rooms {
		result = append(result, r)
	}
	return result, nil
}

func (s *MemoryStore) UpdateRoom(r domain.RipeningRoom) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rooms[r.ID]; !ok {
		return domain.ErrNotFound
	}
	s.rooms[r.ID] = r
	return nil
}

func (s *MemoryStore) SavePlan(p domain.EnvironmentPlan) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.plans[p.ID] = p
	return nil
}

func (s *MemoryStore) GetPlan(id string) (domain.EnvironmentPlan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.plans[id]
	if !ok {
		return domain.EnvironmentPlan{}, domain.ErrNotFound
	}
	return p, nil
}

func (s *MemoryStore) ListPlans() ([]domain.EnvironmentPlan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.EnvironmentPlan, 0, len(s.plans))
	for _, p := range s.plans {
		result = append(result, p)
	}
	return result, nil
}

func (s *MemoryStore) SaveProcessingBatch(pb domain.ProcessingBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batches[pb.ID] = pb
	return nil
}

func (s *MemoryStore) GetProcessingBatch(id string) (domain.ProcessingBatch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	pb, ok := s.batches[id]
	if !ok {
		return domain.ProcessingBatch{}, domain.ErrNotFound
	}
	return pb, nil
}

func (s *MemoryStore) ListProcessingBatches() ([]domain.ProcessingBatch, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]domain.ProcessingBatch, 0, len(s.batches))
	for _, pb := range s.batches {
		result = append(result, pb)
	}
	return result, nil
}

func (s *MemoryStore) UpdateProcessingBatch(pb domain.ProcessingBatch) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.batches[pb.ID]; !ok {
		return domain.ErrNotFound
	}
	s.batches[pb.ID] = pb
	return nil
}

func (s *MemoryStore) SaveInspection(i domain.MaturityInspection) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inspections[i.ProcessingBatchID] = append(
		s.inspections[i.ProcessingBatchID],
		i,
	)
	return nil
}

// ListInspectionsByBatch 返回某处理批次的全部历史抽检记录，按时间升序排列
// （最旧在前、最新在后），调用方据此用最后一条作为最新抽检记录判断连续未达标。
func (s *MemoryStore) ListInspectionsByBatch(batchID string) ([]domain.MaturityInspection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.inspections[batchID]
	// 返回副本，避免外部修改
	result := make([]domain.MaturityInspection, len(list))
	copy(result, list)
	// 按抽检时间升序排序，确保最新抽检记录始终位于切片末尾。
	// 使用稳定排序，时间相同时保留插入顺序（先记录的在前）。
	sort.SliceStable(result, func(i, j int) bool {
		return result[i].InspectedAt.Before(result[j].InspectedAt)
	})
	return result, nil
}
