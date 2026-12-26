package main

import (
	"context"
	"log"
	"os"

	"momodex-api/internal/app"
	"momodex-api/internal/notify"
	"momodex-api/internal/pkg/db"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	if os.Getenv("JWT_SECRET") == "" {
		log.Fatal("JWT_SECRET is required (set it in .env or the environment)")
	}

	// Initialize DB (PostgreSQL or SQLite fallback)
	database := db.InitDB()

	// Start App HTTP Server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("🥟 Momodex API starting on port %s...", port)
	router := app.SetupRouter(database, notify.StartFromEnv(context.Background(), database))
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("Server failed to run: %v", err)
	}
}
