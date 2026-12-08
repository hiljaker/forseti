package httpserver

import "github.com/gin-gonic/gin"

// NewRouter menyiapkan router HTTP. Handler bisnis akan ditambahkan bertahap
// setelah module identity/config/ingestion tersedia.
func NewRouter(db DBPinger) *gin.Engine {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(requestIDMiddleware(), gin.Logger(), recoveryMiddleware())

	router.NoRoute(handleNoRoute)
	router.NoMethod(handleNoMethod)

	router.GET("/healthz", handleHealth)
	router.GET("/readyz", handleReady(db))

	return router
}
