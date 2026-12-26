package db

import (
	"errors"
	"fmt"
	"log"
	"os"

	"momodex-api/db/migrations"

	"github.com/pressly/goose/v3"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// InitDB connects to DATABASE_URL and applies new migrations, or stops the program.
func InitDB() *gorm.DB {
	database, err := Connect(os.Getenv("DATABASE_URL"))
	if err == nil {
		err = MigrateUp(database)
	}
	if err != nil {
		log.Fatalf("❌ Database: %v", err)
	}
	log.Println("✅ Database connected and up to date")
	return database
}

func Connect(dsn string) (*gorm.DB, error) {
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is required (set it in .env or the environment)")
	}
	return gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Warn)})
}

func MigrateUp(database *gorm.DB) error {
	return migrate(database, "up")
}

// MigrateDown undoes the newest migration, including the data in the tables it made.
func MigrateDown(database *gorm.DB) error {
	return migrate(database, "down")
}

func migrate(database *gorm.DB, direction string) error {
	conn, err := database.DB()
	if err != nil {
		return err
	}
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if direction == "down" {
		err = goose.Down(conn, ".")
	} else {
		err = goose.Up(conn, ".")
	}
	if err != nil {
		return fmt.Errorf("migrate %s: %w", direction, err)
	}
	return nil
}
