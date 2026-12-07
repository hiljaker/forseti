package app

import (
	"context"
	"log"
)

// RunWorker menjalankan loop worker. Untuk scaffold, worker hanya menunggu
// cancellation; consumer queue ditambahkan pada task ingestion/async berikutnya.
func RunWorker(ctx context.Context) error {
	log.Println("worker started")
	<-ctx.Done()
	log.Println("worker stopped")
	return nil
}
