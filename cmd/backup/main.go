package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/backup"
	"github.com/hhhh-wang/starpage/internal/platform/config"
)

func main() {
	mode := flag.String("mode", "backup", "backup or restore")
	databaseURL := flag.String("database-url", "", "PostgreSQL connection URL")
	uploadDir := flag.String("upload-dir", "data/uploads", "uploads directory")
	output := flag.String("output", "", "backup archive output path")
	archive := flag.String("archive", "", "backup archive to restore")
	pgDump := flag.String("pg-dump", "pg_dump", "pg_dump executable")
	pgRestore := flag.String("pg-restore", "pg_restore", "pg_restore executable")
	confirm := flag.String("confirm", "", "restore confirmation; use RESTORE")
	uploadURL := flag.String("upload-url", "", "optional object-storage signed PUT URL")
	uploadToken := flag.String("upload-token", "", "optional object-storage bearer token")
	downloadURL := flag.String("download-url", "", "optional object-storage signed GET URL for restore")
	downloadToken := flag.String("download-token", "", "optional object-storage bearer token for restore")
	flag.Parse()

	cfg := config.Load()
	if strings.TrimSpace(*databaseURL) == "" {
		*databaseURL = cfg.DatabaseURL
	}
	if strings.TrimSpace(*uploadDir) == "" {
		*uploadDir = cfg.UploadDir
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	switch strings.ToLower(strings.TrimSpace(*mode)) {
	case "backup":
		if strings.TrimSpace(*output) == "" {
			*output = fmt.Sprintf("starpage-backup-%s.tar.gz", time.Now().UTC().Format("20060102T150405Z"))
		}
		manifest, err := backup.Create(ctx, backup.CreateOptions{
			DatabaseURL: *databaseURL, UploadDir: *uploadDir, OutputPath: *output,
			Config: cfg, PGDumpPath: *pgDump, UploadURL: *uploadURL, UploadToken: *uploadToken,
		}, backup.DefaultDumper)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("backup=%s files=%d database_sha256=%s\n", *output, manifest.FileCount, manifest.DatabaseSHA)
	case "restore":
		if (strings.TrimSpace(*archive) == "" && strings.TrimSpace(*downloadURL) == "") || strings.ToUpper(strings.TrimSpace(*confirm)) != "RESTORE" {
			log.Fatal("restore requires -archive or -download-url and -confirm RESTORE")
		}
		manifest, err := backup.Restore(ctx, backup.RestoreOptions{
			ArchivePath: *archive, DatabaseURL: *databaseURL, UploadDir: *uploadDir,
			PGRestorePath: *pgRestore, ReplaceUploads: true,
			DownloadURL: *downloadURL, DownloadToken: *downloadToken,
		}, backup.DefaultRestorer)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("restored=%s created_at=%s files=%d\n", *archive, manifest.CreatedAt.Format(time.RFC3339), manifest.FileCount)
	default:
		log.Fatal("mode must be backup or restore")
	}
}
