package service

import (
	"fmt"
	"sync/atomic"
	"time"

	"ripening-scheduler/internal/domain"
)

// BatchService 处理批次调度服务
type BatchService struct {
	repo  domain.Repository
	clock domain.Clock
	idSeq uint64
}

func NewBatchService(repo domain.Repository, clock domain.Clock) *BatchService {
	if clock == nil {
		clock = domain.RealClock{}
	}
	return &BatchService{
		repo:  repo,
		clock: clock,
	}
}

func (s *BatchService) nextID(prefix string) string {
	n := atomic.AddUint64(&s.idSeq, 1)
	return fmt.Sprintf("%s-%d", prefix, n)
}

// RegisterMaterial 原料入库
func (s *BatchService) RegisterMaterial(variety string, quantity float64) (domain.MaterialBatch, error) {
	m := domain.MaterialBatch{
		ID:        s.nextID("mat"),
		Variety:   variety,
		Quantity:  quantity,
		Status:    domain.MaterialAvailable,
		CreatedAt: s.clock.Now(),
	}
	if err := s.repo.SaveMaterial(m); err != nil {
		return domain.MaterialBatch{}, err
	}
	return m, nil
}

// RegisterRoom 注册催熟库
func (s *BatchService) RegisterRoom(name string, capacity, minTemp, maxTemp, minHum, maxHum float64) (domain.RipeningRoom, error) {
	r := domain.RipeningRoom{
		ID:          s.nextID("room"),
		Name:        name,
		Capacity:    capacity,
		CurrentLoad: 0,
		MinTemp:     minTemp,
		MaxTemp:     maxTemp,
		MinHumidity: minHum,
		MaxHumidity: maxHum,
		Status:      domain.RoomAvailable,
	}
	if err := s.repo.SaveRoom(r); err != nil {
		return domain.RipeningRoom{}, err
	}
	return r, nil
}

// RegisterPlan 注册环境方案
func (s *BatchService) RegisterPlan(variety, targetGrade string, stages []domain.StageSpec) (domain.EnvironmentPlan, error) {
	p := domain.EnvironmentPlan{
		ID:          s.nextID("plan"),
		Variety:     variety,
		TargetGrade: targetGrade,
		Stages:      stages,
	}
	if err := s.repo.SavePlan(p); err != nil {
		return domain.EnvironmentPlan{}, err
	}
	return p, nil
}

func (s *BatchService) ListMaterials() ([]domain.MaterialBatch, error) {
	return s.repo.ListMaterials()
}

func (s *BatchService) ListRooms() ([]domain.RipeningRoom, error) {
	return s.repo.ListRooms()
}

func (s *BatchService) ListPlans() ([]domain.EnvironmentPlan, error) {
	return s.repo.ListPlans()
}

func (s *BatchService) ListProcessingBatches() ([]domain.ProcessingBatch, error) {
	return s.repo.ListProcessingBatches()
}

// CreateProcessingBatch 创建处理批次，执行组批与约束检查
func (s *BatchService) CreateProcessingBatch(materialIDs []string, planID, roomID string, clientPriority int) (domain.ProcessingBatch, error) {
	now := s.clock.Now()

	plan, err := s.repo.GetPlan(planID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}
	if len(plan.Stages) == 0 {
		return domain.ProcessingBatch{}, fmt.Errorf("方案没有阶段")
	}

	room, err := s.repo.GetRoom(roomID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}
	if room.Status != domain.RoomAvailable {
		return domain.ProcessingBatch{}, fmt.Errorf("库房不可用")
	}

	var materials []domain.MaterialBatch
	var totalQty float64
	for _, mid := range materialIDs {
		m, err := s.repo.GetMaterial(mid)
		if err != nil {
			return domain.ProcessingBatch{}, err
		}
		if m.Status != domain.MaterialAvailable {
			return domain.ProcessingBatch{}, domain.ErrMaterialNotAvailable
		}
		if m.Variety != plan.Variety {
			return domain.ProcessingBatch{}, fmt.Errorf("原料品种与方案不匹配")
		}
		materials = append(materials, m)
		totalQty += m.Quantity
	}

	// 容量约束
	if room.CurrentLoad+totalQty > room.Capacity {
		return domain.ProcessingBatch{}, domain.ErrRoomCapacityInsufficient
	}

	// 温湿度约束（检查第一阶段）
	firstStage := plan.Stages[0]
	if room.MinTemp > firstStage.MinTemp || room.MaxTemp < firstStage.MaxTemp ||
		room.MinHumidity > firstStage.MinHumidity || room.MaxHumidity < firstStage.MaxHumidity {
		return domain.ProcessingBatch{}, domain.ErrRoomConditionMismatch
	}

	// 更新原料状态：任一失败则回滚已分配原料，避免残留 allocated 状态
	allocated := make([]domain.MaterialBatch, 0, len(materials))
	for _, m := range materials {
		m.Status = domain.MaterialAllocated
		if err := s.repo.UpdateMaterial(m); err != nil {
			for _, a := range allocated {
				a.Status = domain.MaterialAvailable
				_ = s.repo.UpdateMaterial(a)
			}
			return domain.ProcessingBatch{}, err
		}
		allocated = append(allocated, m)
	}

	// 更新库房负载
	room.CurrentLoad += totalQty
	if err := s.repo.UpdateRoom(room); err != nil {
		for _, m := range materials {
			m.Status = domain.MaterialAvailable
			_ = s.repo.UpdateMaterial(m)
		}
		return domain.ProcessingBatch{}, err
	}

	batch := domain.ProcessingBatch{
		ID:                 s.nextID("batch"),
		MaterialIDs:        materialIDs,
		Variety:            plan.Variety,
		TargetGrade:        plan.TargetGrade,
		PlanID:             planID,
		RoomID:             roomID,
		CurrentStageIndex:  0,
		StageStartedAt:     now,
		ExpectedCompletion: now.Add(firstStage.Duration),
		ClientPriority:     clientPriority,
		Status:             domain.BatchActive,
		StageExtendBy:      0,
	}
	if err := s.repo.SaveProcessingBatch(batch); err != nil {
		// 保存失败，按相反顺序回滚库房负载与原料状态，确保创建不留任何可见状态
		room.CurrentLoad -= totalQty
		if room.CurrentLoad < 0 {
			room.CurrentLoad = 0
		}
		_ = s.repo.UpdateRoom(room)
		for _, m := range materials {
			m.Status = domain.MaterialAvailable
			_ = s.repo.UpdateMaterial(m)
		}
		return domain.ProcessingBatch{}, err
	}

	return batch, nil
}

// AdvanceBatch 推进到下一阶段
func (s *BatchService) AdvanceBatch(batchID string) (domain.ProcessingBatch, error) {
	batch, err := s.repo.GetProcessingBatch(batchID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}
	if batch.Status != domain.BatchActive {
		return domain.ProcessingBatch{}, domain.ErrBatchNotActive
	}
	if s.clock.Now().Before(batch.ExpectedCompletion) {
		return domain.ProcessingBatch{}, domain.ErrInvalidStageAdvance
	}

	plan, err := s.repo.GetPlan(batch.PlanID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}

	if batch.CurrentStageIndex >= len(plan.Stages)-1 {
		// 当前已是最后一个阶段，推进后完成
		return s.completeBatch(batch, plan)
	}

	// 顺序约束
	nextStage := batch.CurrentStageIndex + 1
	if nextStage >= len(plan.Stages) {
		return domain.ProcessingBatch{}, domain.ErrInvalidStageAdvance
	}

	now := s.clock.Now()
	batch.CurrentStageIndex = nextStage
	batch.StageStartedAt = now
	batch.StageExtendBy = 0

	batch.ExpectedCompletion = now.Add(plan.Stages[nextStage].Duration)

	if err := s.repo.UpdateProcessingBatch(batch); err != nil {
		return domain.ProcessingBatch{}, err
	}
	return batch, nil
}

// completeBatch 完成批次，释放资源
func (s *BatchService) completeBatch(batch domain.ProcessingBatch, plan domain.EnvironmentPlan) (domain.ProcessingBatch, error) {
	// 释放原料为 out
	for _, mid := range batch.MaterialIDs {
		m, err := s.repo.GetMaterial(mid)
		if err != nil {
			return domain.ProcessingBatch{}, err
		}
		m.Status = domain.MaterialOut
		if err := s.repo.UpdateMaterial(m); err != nil {
			return domain.ProcessingBatch{}, err
		}
	}

	// 释放房间
	room, err := s.repo.GetRoom(batch.RoomID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}
	var total float64
	for _, mid := range batch.MaterialIDs {
		m, err := s.repo.GetMaterial(mid)
		if err != nil {
			return domain.ProcessingBatch{}, err
		}
		total += m.Quantity
	}
	room.CurrentLoad -= total
	if room.CurrentLoad < 0 {
		room.CurrentLoad = 0
	}
	room.Status = domain.RoomAvailable
	if err := s.repo.UpdateRoom(room); err != nil {
		return domain.ProcessingBatch{}, err
	}

	batch.Status = domain.BatchCompleted
	if err := s.repo.UpdateProcessingBatch(batch); err != nil {
		return domain.ProcessingBatch{}, err
	}
	return batch, nil
}

// AddInspection 添加抽检记录，未达标时延长当前阶段
func (s *BatchService) AddInspection(batchID, maturityLevel string, passed bool, note string) (domain.MaturityInspection, error) {
	batch, err := s.repo.GetProcessingBatch(batchID)
	if err != nil {
		return domain.MaturityInspection{}, err
	}
	if batch.Status != domain.BatchActive {
		return domain.MaturityInspection{}, domain.ErrBatchNotActive
	}

	now := s.clock.Now()
	if now.Before(batch.StageStartedAt) {
		return domain.MaturityInspection{}, domain.ErrInspectionTimeInvalid
	}

	insp := domain.MaturityInspection{
		ID:                s.nextID("insp"),
		ProcessingBatchID: batchID,
		InspectedAt:       now,
		MaturityLevel:     maturityLevel,
		Passed:            passed,
		Note:              note,
	}
	if err := s.repo.SaveInspection(insp); err != nil {
		return domain.MaturityInspection{}, err
	}

	if !passed {
		// 延长 6 小时
		extend := 6 * time.Hour
		batch.StageExtendBy += extend
		batch.ExpectedCompletion = batch.ExpectedCompletion.Add(extend)
		if err := s.repo.UpdateProcessingBatch(batch); err != nil {
			return domain.MaturityInspection{}, err
		}
	}

	return insp, nil
}

// CancelBatch 取消批次，恢复原料可用量和库房负载
func (s *BatchService) CancelBatch(batchID string) (domain.ProcessingBatch, error) {
	batch, err := s.repo.GetProcessingBatch(batchID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}
	if batch.Status != domain.BatchActive {
		return domain.ProcessingBatch{}, domain.ErrBatchNotActive
	}

	// 恢复原料
	for _, mid := range batch.MaterialIDs {
		m, err := s.repo.GetMaterial(mid)
		if err != nil {
			return domain.ProcessingBatch{}, err
		}
		m.Status = domain.MaterialAvailable
		if err := s.repo.UpdateMaterial(m); err != nil {
			return domain.ProcessingBatch{}, err
		}
	}

	// 释放房间
	room, err := s.repo.GetRoom(batch.RoomID)
	if err != nil {
		return domain.ProcessingBatch{}, err
	}
	var total float64
	for _, mid := range batch.MaterialIDs {
		m, err := s.repo.GetMaterial(mid)
		if err != nil {
			return domain.ProcessingBatch{}, err
		}
		total += m.Quantity
	}
	room.CurrentLoad -= total
	if room.CurrentLoad < 0 {
		room.CurrentLoad = 0
	}
	if room.CurrentLoad == 0 {
		room.Status = domain.RoomAvailable
	}
	if err := s.repo.UpdateRoom(room); err != nil {
		return domain.ProcessingBatch{}, err
	}

	batch.Status = domain.BatchCancelled
	if err := s.repo.UpdateProcessingBatch(batch); err != nil {
		return domain.ProcessingBatch{}, err
	}
	return batch, nil
}
