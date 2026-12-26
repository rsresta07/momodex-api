package main

import (
	"flag"
	"log"
	"os"

	"momodex-api/internal/pkg/db"

	"github.com/joho/godotenv"
)

func main() {
	cmd := flag.String("cmd", "up", "up, or down to undo the newest migration and delete its data")
	flag.Parse()
	_ = godotenv.Load()

	database, err := db.Connect(os.Getenv("DATABASE_URL"))
	if err == nil {
		switch *cmd {
		case "up":
			err = db.MigrateUp(database)
		case "down":
			err = db.MigrateDown(database)
		default:
			log.Fatalf("unknown -cmd %q: use up or down", *cmd)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("✅ Migrate %s finished", *cmd)
}
