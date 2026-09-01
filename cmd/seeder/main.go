package main

import (
	"log"

	"momodex-api/internal/core"
	"momodex-api/internal/pkg/db"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	database := db.InitDB()

	log.Println("🌱 Clearing database (Removing default momo spots)...")

	// Delete all comments and spots
	if err := database.Exec("TRUNCATE TABLE comments, momo_spots RESTART IDENTITY CASCADE;").Error; err != nil {
		// Fallback for SQLite or systems without CASCADE
		database.Unscoped().Where("1 = 1").Delete(&core.Comment{})
		database.Unscoped().Where("1 = 1").Delete(&core.MomoSpot{})
	}

	log.Println("🎉 Database cleared! Ready for real spots.")
}
