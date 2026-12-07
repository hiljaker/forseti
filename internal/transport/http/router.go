package httpserver

import "github.com/gin-gonic/gin"

// NewRouter menyiapkan router HTTP. Handler bisnis akan ditambahkan bertahap
// setelah module identity/config/ingestion tersedia.
func NewRouter() *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	router.GET("/healthz", handleHealth)
	router.GET("/readyz", handleReady)

	return router
}
