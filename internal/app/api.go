package app

import (
	"net/http"
	"time"

	transport "github.com/hiljaker/forseti/internal/transport/http"
)

// NewAPI menyiapkan HTTP server API. Dependency wiring akan ditambahkan
// bertahap saat config, database, auth, dan module lain tersedia.
func NewAPI(addr string) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           transport.NewRouter(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}
