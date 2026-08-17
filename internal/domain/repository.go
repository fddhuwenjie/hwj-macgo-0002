package domain

// Repository 定义领域存储接口，所有实现必须线程安全
type Repository interface {
	SaveMaterial(m MaterialBatch) error
	GetMaterial(id string) (MaterialBatch, error)
	ListMaterials() ([]MaterialBatch, error)
	UpdateMaterial(m MaterialBatch) error

	SaveRoom(r RipeningRoom) error
	GetRoom(id string) (RipeningRoom, error)
	ListRooms() ([]RipeningRoom, error)
	UpdateRoom(r RipeningRoom) error

	SavePlan(p EnvironmentPlan) error
	GetPlan(id string) (EnvironmentPlan, error)
	ListPlans() ([]EnvironmentPlan, error)

	SaveProcessingBatch(pb ProcessingBatch) error
	GetProcessingBatch(id string) (ProcessingBatch, error)
	ListProcessingBatches() ([]ProcessingBatch, error)
	UpdateProcessingBatch(pb ProcessingBatch) error

	SaveInspection(i MaturityInspection) error
	ListInspectionsByBatch(batchID string) ([]MaturityInspection, error)
}
