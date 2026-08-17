package service

import (
	"testing"
	"time"

	"ripening-scheduler/internal/domain"
)

func TestCompletedBatchReleasesRoomForNextBatch(t *testing.T) {
	svc, clock, _ := newTestService(t)
	materialIDs, roomID, planID := setupTestData(t, svc)
	batch, err := svc.CreateProcessingBatch(materialIDs, planID, roomID, 5)
	if err != nil {
		t.Fatalf("创建首个批次失败: %v", err)
	}

	for _, elapsed := range []time.Duration{13 * time.Hour, 25 * time.Hour, 7 * time.Hour, 2 * time.Hour} {
		clock.Advance(elapsed)
		batch, err = svc.AdvanceBatch(batch.ID)
		if err != nil {
			t.Fatalf("推进首个批次失败: %v", err)
		}
	}
	if batch.Status != domain.BatchCompleted {
		t.Fatalf("首个批次应已完成，实际 %s", batch.Status)
	}

	room, err := svc.repo.GetRoom(roomID)
	if err != nil {
		t.Fatalf("读取库房失败: %v", err)
	}
	if room.CurrentLoad != 0 {
		t.Fatalf("首个批次完成后库房占用应为 0，实际 %v", room.CurrentLoad)
	}

	next, err := svc.RegisterMaterial("香蕉", 180)
	if err != nil {
		t.Fatalf("登记下一批原料失败: %v", err)
	}
	if _, err := svc.CreateProcessingBatch([]string{next.ID}, planID, roomID, 6); err != nil {
		t.Fatalf("已完成批次释放容量后，同一库房应可接收下一批原料: %v", err)
	}
}
