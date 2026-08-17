package domain

import (
	"errors"
	"time"
)

// 原料状态
const (
	MaterialAvailable = "available"
	MaterialAllocated = "allocated"
	MaterialOut       = "out"
)

// 库房状态
const (
	RoomAvailable = "available"
	RoomInUse     = "in_use"
)

// 处理批次状态
const (
	BatchPending   = "pending"
	BatchActive    = "active"
	BatchCompleted = "completed"
	BatchCancelled = "cancelled"
)

// 阶段名称（按顺序）
var StageNames = []string{"升温", "催熟", "通风", "出库"}

// 领域错误
var (
	ErrNotFound                = errors.New("记录不存在")
	ErrMaterialNotAvailable    = errors.New("原料不可用")
	ErrRoomCapacityInsufficient = errors.New("库房容量不足")
	ErrRoomConditionMismatch   = errors.New("库房温湿度范围不满足方案")
	ErrInvalidStageAdvance     = errors.New("阶段推进顺序错误")
	ErrInspectionTimeInvalid   = errors.New("抽检时间不在当前阶段")
	ErrBatchNotActive          = errors.New("批次不是活动状态")
	ErrMaterialInActiveBatch   = errors.New("原料已存在于其他活动批次")
)

// MaterialBatch 原料批次
type MaterialBatch struct {
	ID        string    `json:"id"`
	Variety   string    `json:"variety"`
	Quantity  float64   `json:"quantity"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// RipeningRoom 催熟库
type RipeningRoom struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Capacity    float64 `json:"capacity"`
	CurrentLoad float64 `json:"current_load"`
	MinTemp     float64 `json:"min_temp"`
	MaxTemp     float64 `json:"max_temp"`
	MinHumidity float64 `json:"min_humidity"`
	MaxHumidity float64 `json:"max_humidity"`
	Status      string  `json:"status"`
}

// StageSpec 环境方案阶段规格
type StageSpec struct {
	Name        string        `json:"name"`
	Duration    time.Duration `json:"duration"`
	MinTemp     float64       `json:"min_temp"`
	MaxTemp     float64       `json:"max_temp"`
	MinHumidity float64       `json:"min_humidity"`
	MaxHumidity float64       `json:"max_humidity"`
}

// EnvironmentPlan 环境方案
type EnvironmentPlan struct {
	ID          string      `json:"id"`
	Variety     string      `json:"variety"`
	TargetGrade string      `json:"target_grade"`
	Stages      []StageSpec `json:"stages"`
}

// ProcessingBatch 处理批次
type ProcessingBatch struct {
	ID                 string        `json:"id"`
	MaterialIDs        []string      `json:"material_ids"`
	Variety            string        `json:"variety"`
	TargetGrade        string        `json:"target_grade"`
	PlanID             string        `json:"plan_id"`
	RoomID             string        `json:"room_id"`
	CurrentStageIndex  int           `json:"current_stage_index"`
	StageStartedAt     time.Time     `json:"stage_started_at"`
	ExpectedCompletion time.Time     `json:"expected_completion"`
	ClientPriority     int           `json:"client_priority"`
	Status             string        `json:"status"`
	StageExtendBy      time.Duration `json:"stage_extend_by"`
}

// MaturityInspection 成熟度抽检
type MaturityInspection struct {
	ID                string    `json:"id"`
	ProcessingBatchID string    `json:"processing_batch_id"`
	InspectedAt       time.Time `json:"inspected_at"`
	MaturityLevel     string    `json:"maturity_level"`
	Passed            bool      `json:"passed"`
	Note              string    `json:"note"`
}
