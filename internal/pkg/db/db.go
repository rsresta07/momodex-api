package db

import (
	"log"
	"os"

	"momodex-api/internal/core"

	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func InitDB() *gorm.DB {
	dsn := os.Getenv("DATABASE_URL")
	var database *gorm.DB
	var err error

	if dsn != "" {
		database, err = gorm.Open(postgres.Open(dsn), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Info),
		})
	} else {
		log.Println("⚠️ DATABASE_URL not set, falling back to local SQLite (momodex.db)")
		database, err = gorm.Open(sqlite.Open("momodex.db"), &gorm.Config{
			Logger: logger.Default.LogMode(logger.Info),
		})
	}

	if err != nil {
		log.Fatalf("❌ Failed to connect to database: %v", err)
	}

	// AutoMigrate domain models
	err = database.AutoMigrate(
		&core.MomoSpot{},
		&core.Comment{},
		&core.User{},
	)
	if err != nil {
		log.Fatalf("❌ AutoMigration failed: %v", err)
	}

	log.Println("✅ Database connection & auto-migration successful")
	return database
}
