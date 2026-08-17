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

// latestTwoConsecutiveFailures 判断批次的最新两次抽检是否均未通过。
// 抽检记录按时间升序返回，最后一条即为最新抽检记录，因此连续未达标按最新记录判断。
func latestTwoConsecutiveFailures(inspections []domain.MaturityInspection) bool {
	n := len(inspections)
	if n < 2 {
		return false
	}
	last := inspections[n-1]
	prev := inspections[n-2]
	return !last.Passed && !prev.Passed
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
		inspections, err := s.repo.ListInspectionsByBatch(b.ID)
		if err != nil {
			return nil, err
		}
		anomaly := latestTwoConsecutiveFailures(inspections)
		if anomalyOnly && !anomaly {
			continue
		}
		if delayOnly && !delayed {
			continue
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
		inspections, err := s.repo.ListInspectionsByBatch(b.ID)
		if err != nil {
			return ScheduleSummary{}, err
		}
		anomaly := latestTwoConsecutiveFailures(inspections)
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
