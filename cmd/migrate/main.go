package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/database"
)

func main() {
	databaseFlag := flag.String("database-url", "", "PostgreSQL connection URL")
	schemaFlag := flag.String("schema", "", "target migration schema")
	directoryFlag := flag.String("dir", "", "migration directory")
	flag.Parse()

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if strings.TrimSpace(*databaseFlag) != "" {
		databaseURL = strings.TrimSpace(*databaseFlag)
	}
	schema := strings.TrimSpace(os.Getenv("MIGRATION_SCHEMA"))
	if strings.TrimSpace(*schemaFlag) != "" {
		schema = strings.TrimSpace(*schemaFlag)
	}
	if schema == "" {
		schema = "public"
	}
	directory := strings.TrimSpace(os.Getenv("MIGRATION_DIR"))
	if strings.TrimSpace(*directoryFlag) != "" {
		directory = strings.TrimSpace(*directoryFlag)
	}
	if directory == "" {
		directory = "db/migrations"
	}

	if err := database.ValidateFiles(directory); err != nil {
		log.Fatalf("validate migrations: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	runner, err := database.Open(ctx, databaseURL, schema)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer runner.Close(context.Background())

	applied, err := runner.ApplyDirectory(ctx, directory)
	if err != nil {
		log.Fatalf("apply migrations: %v", err)
	}
	if len(applied) == 0 {
		fmt.Printf("schema %s is up to date\n", schema)
		return
	}
	for _, name := range applied {
		fmt.Printf("applied %s\n", name)
	}
}
