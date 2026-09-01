package main

import (
	"flag"
	"log"

	"momodex-api/internal/pkg/db"

	"github.com/joho/godotenv"
)

func main() {
	cmdFlag := flag.String("cmd", "up", "migration command: up or down")
	flag.Parse()

	_ = godotenv.Load()

	log.Printf("🔄 Running database auto-migration (cmd=%s)...", *cmdFlag)
	database := db.InitDB()
	_ = database

	log.Println("✅ Auto-migration check finished successfully!")
}
