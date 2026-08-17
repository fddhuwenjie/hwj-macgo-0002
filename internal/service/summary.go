package service

import (
	"sort"
	"time"

	"ripening-scheduler/internal/domain"
)

// BatchSummaryItem 批次摘要项
type BatchSummaryItem struct {
	BatchID            string        `json:"batch_id"`
	Variety            string        `json:"variety"`
	TargetGrade        string        `json:"target_grade"`
	CurrentStage       string        `json:"current_stage"`
	ClientPriority     int           `json:"client_priority"`
	ExpectedCompletion time.Time     `json:"expected_completion"`
	Delay              time.Duration `json:"delay"`
	TrendAnomaly       bool          `json:"trend_anomaly"`
}

type ScheduleSummary struct {
	Items []BatchSummaryItem `json:"items"`
}

// QueryBatches 查询批次，支持异常和延误过滤
func (s *BatchService) QueryBatches(anomalyOnly, delayOnly bool) ([]domain.ProcessingBatch, error) {
	batches, err := s.repo.ListProcessingBatches()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	var result []domain.ProcessingBatch
	for _, b := range batches {
		if b.Status != domain.BatchActive {
			continue
		}
		scheduledEnd := b.ExpectedCompletion.Add(-b.StageExtendBy)
		delayed := now.After(scheduledEnd)
		anomaly := false
		inspections, err := s.repo.ListInspectionsByBatch(b.ID)
		if err != nil {
			return nil, err
		}
		if len(inspections) >= 2 {
			last := inspections[len(inspections)-1]
			prev := inspections[len(inspections)-2]
			if !last.Passed && !prev.Passed {
				anomaly = true
			}
		}
		if anomalyOnly && delayOnly {
			if !anomaly && !delayed {
				continue
			}
		} else {
			if anomalyOnly && !anomaly {
				continue
			}
			if delayOnly && !delayed {
				continue
			}
		}
		result = append(result, b)
	}
	return result, nil
}

// GetSummary 生成调度摘要，按优先级、延误和趋势排序
func (s *BatchService) GetSummary() (ScheduleSummary, error) {
	batches, err := s.repo.ListProcessingBatches()
	if err != nil {
		return ScheduleSummary{}, err
	}
	now := s.clock.Now()
	var items []BatchSummaryItem
	for _, b := range batches {
		if b.Status != domain.BatchActive {
			continue
		}
		plan, err := s.repo.GetPlan(b.PlanID)
		if err != nil {
			return ScheduleSummary{}, err
		}
		stageName := ""
		if b.CurrentStageIndex >= 0 && b.CurrentStageIndex < len(plan.Stages) {
			stageName = plan.Stages[b.CurrentStageIndex].Name
		}
		var delay time.Duration
		scheduledEnd := b.ExpectedCompletion.Add(-b.StageExtendBy)
		if now.After(scheduledEnd) {
			delay = now.Sub(scheduledEnd)
		}
		anomaly := false
		inspections, err := s.repo.ListInspectionsByBatch(b.ID)
		if err != nil {
			return ScheduleSummary{}, err
		}
		if len(inspections) >= 2 {
			last := inspections[len(inspections)-1]
			prev := inspections[len(inspections)-2]
			if !last.Passed && !prev.Passed {
				anomaly = true
			}
		}
		items = append(items, BatchSummaryItem{
			BatchID:            b.ID,
			Variety:            b.Variety,
			TargetGrade:        b.TargetGrade,
			CurrentStage:       stageName,
			ClientPriority:     b.ClientPriority,
			ExpectedCompletion: b.ExpectedCompletion,
			Delay:              delay,
			TrendAnomaly:       anomaly,
		})
	}
	// 排序：优先级降序，延误升序（越小越优先），异常排后
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ClientPriority != items[j].ClientPriority {
			return items[i].ClientPriority > items[j].ClientPriority
		}
		if items[i].Delay != items[j].Delay {
			return items[i].Delay < items[j].Delay
		}
		return !items[i].TrendAnomaly && items[j].TrendAnomaly
	})
	return ScheduleSummary{Items: items}, nil
}
