package app

import (
	"momodex-api/internal/auth"
	"momodex-api/internal/notify"
	"momodex-api/internal/places"
	"momodex-api/internal/routes"
	"os"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SetupRouter mounts every route. push is nil while notifications are off.
func SetupRouter(db *gorm.DB, push *notify.Service) *gin.Engine {
	r := gin.Default()

	// The site forwards /api to this server, but the browser still names the site as the origin.
	corsConfig := cors.Config{
		AllowOrigins:     allowedOrigins(),
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "X-Requested-With"},
		ExposeHeaders:    []string{"Content-Length", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}
	r.Use(cors.New(corsConfig))

	// Healthcheck
	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok", "app": "Momodex API", "version": "1.0.0"})
	})

	apiV1 := r.Group("/api/v1")
	auth.RegisterAuthRoutes(apiV1, db)
	routes.RegisterSpotRoutes(apiV1, db, push.Wake)
	notify.RegisterRoutes(apiV1.Group("/notifications", auth.AuthMiddleware(db)), push)
	apiV1.GET("/places", auth.AuthMiddleware(db), auth.AdminRequired(), places.NewSearcher().Handler)

	return r
}

// allowedOrigins is ALLOWED_ORIGINS (comma-separated site addresses), or the local site when unset.
func allowedOrigins() []string {
	out := []string{}
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSuffix(strings.TrimSpace(o), "/"); o != "" {
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		return []string{"http://localhost:3000", "http://127.0.0.1:3000"}
	}
	return out
}
