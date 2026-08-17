package main

import (
	"log"
	"net/http"

	"ripening-scheduler/internal/domain"
	"ripening-scheduler/internal/httpapi"
	"ripening-scheduler/internal/service"
	"ripening-scheduler/internal/storage"
)

func main() {
	store := storage.NewMemoryStore()
	svc := service.NewBatchService(store, domain.RealClock{})
	handler := httpapi.NewHandler(svc)

	log.Println("果蔬催熟批次调度服务启动，监听 :8080")
	if err := http.ListenAndServe(":8080", handler); err != nil {
		log.Fatal(err)
	}
}
