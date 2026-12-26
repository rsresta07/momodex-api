// Command seeder empties the spots, reviews and ratings. It adds nothing; accounts are kept.
package main

import (
	"log"

	"momodex-api/internal/pkg/db"

	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()
	database := db.InitDB()
	if err := database.Exec("TRUNCATE ratings, reviews, momo_spots").Error; err != nil {
		log.Fatalf("Could not clear the database: %v", err)
	}
	log.Println("Spots, reviews and ratings deleted.")
}
