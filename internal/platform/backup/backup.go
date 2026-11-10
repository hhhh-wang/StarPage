package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/config"
)

const manifestName = "manifest.json"

type Manifest struct {
	FormatVersion int       `json:"formatVersion"`
	CreatedAt     time.Time `json:"createdAt"`
	DatabaseDump  string    `json:"databaseDump"`
	Uploads       string    `json:"uploads"`
	Config        string    `json:"config"`
	FileCount     int       `json:"fileCount"`
	DatabaseSHA   string    `json:"databaseSha256"`
	ArchiveSHA    string    `json:"archiveSha256,omitempty"`
	RemoteURL     string    `json:"remoteUrl,omitempty"`
}

type CreateOptions struct {
	DatabaseURL string
	UploadDir   string
	OutputPath  string
	Config      config.Config
	PGDumpPath  string
	UploadURL   string
	UploadToken string
}

type RestoreOptions struct {
	ArchivePath    string
	DatabaseURL    string
	UploadDir      string
	PGRestorePath  string
	ReplaceUploads bool
	DownloadURL    string
	DownloadToken  string
}

type Dumper func(ctx context.Context, databaseURL, outputPath, binaryPath string) error
type Restorer func(ctx context.Context, databaseURL, dumpPath, binaryPath string) error

func DefaultDumper(ctx context.Context, databaseURL, outputPath, binaryPath string) error {
	command := strings.TrimSpace(binaryPath)
	if command == "" {
		command = "pg_dump"
	}
	cmd := exec.CommandContext(ctx, command, "--format=custom", "--no-owner", "--no-acl", "--file", outputPath, databaseURL)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pg_dump failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func DefaultRestorer(ctx context.Context, databaseURL, dumpPath, binaryPath string) error {
	command := strings.TrimSpace(binaryPath)
	if command == "" {
		command = "pg_restore"
	}
	cmd := exec.CommandContext(ctx, command, "--clean", "--if-exists", "--no-owner", "--no-acl", "--dbname", databaseURL, dumpPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pg_restore failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func Create(ctx context.Context, options CreateOptions, dumper Dumper) (*Manifest, error) {
	if strings.TrimSpace(options.DatabaseURL) == "" {
		return nil, errors.New("database URL is required")
	}
	if strings.TrimSpace(options.UploadDir) == "" {
		return nil, errors.New("upload directory is required")
	}
	if strings.TrimSpace(options.OutputPath) == "" {
		return nil, errors.New("output path is required")
	}
	if dumper == nil {
		dumper = DefaultDumper
	}
	uploadInfo, err := os.Stat(options.UploadDir)
	if err != nil || !uploadInfo.IsDir() {
		return nil, fmt.Errorf("upload directory is unavailable: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(options.OutputPath), 0o750); err != nil {
		return nil, err
	}
	tempDir, err := os.MkdirTemp("", "starpage-backup-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	dumpPath := filepath.Join(tempDir, "database.dump")
	if err := dumper(ctx, options.DatabaseURL, dumpPath, options.PGDumpPath); err != nil {
		return nil, err
	}
	dumpHash, size, err := fileHash(dumpPath)
	if err != nil || size == 0 {
		return nil, fmt.Errorf("database dump is empty or unreadable: %w", err)
	}
	configBody, err := safeConfigJSON(options.Config)
	if err != nil {
		return nil, err
	}
	manifest := &Manifest{
		FormatVersion: 1, CreatedAt: time.Now().UTC(), DatabaseDump: "database.dump",
		Uploads: "uploads", Config: "config.json", DatabaseSHA: dumpHash,
	}
	manifest.FileCount, err = countFiles(options.UploadDir)
	if err != nil {
		return nil, err
	}
	tempArchive := options.OutputPath + ".tmp"
	if err := writeArchive(tempArchive, manifest, dumpPath, options.UploadDir, configBody); err != nil {
		_ = os.Remove(tempArchive)
		return nil, err
	}
	archiveHash, _, err := fileHash(tempArchive)
	if err != nil {
		_ = os.Remove(tempArchive)
		return nil, err
	}
	manifest.ArchiveSHA = archiveHash
	if err := os.Rename(tempArchive, options.OutputPath); err != nil {
		_ = os.Remove(tempArchive)
		return nil, err
	}
	if err := os.WriteFile(options.OutputPath+".sha256", []byte(archiveHash+"  "+filepath.Base(options.OutputPath)+"\n"), 0o600); err != nil {
		_ = os.Remove(options.OutputPath)
		return nil, err
	}
	if strings.TrimSpace(options.UploadURL) != "" {
		if err := uploadArchive(ctx, options.OutputPath, options.UploadURL, options.UploadToken); err != nil {
			return nil, err
		}
		manifest.RemoteURL = options.UploadURL
	}
	return manifest, nil
}

func Restore(ctx context.Context, options RestoreOptions, restorer Restorer) (*Manifest, error) {
	if (strings.TrimSpace(options.ArchivePath) == "" && strings.TrimSpace(options.DownloadURL) == "") ||
		strings.TrimSpace(options.DatabaseURL) == "" || strings.TrimSpace(options.UploadDir) == "" {
		return nil, errors.New("archive or download URL, database URL and upload directory are required")
	}
	if !options.ReplaceUploads {
		return nil, errors.New("restore requires ReplaceUploads=true")
	}
	if restorer == nil {
		restorer = DefaultRestorer
	}
	tempDir, err := os.MkdirTemp("", "starpage-restore-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tempDir)
	archivePath := strings.TrimSpace(options.ArchivePath)
	if archivePath == "" {
		archivePath = filepath.Join(tempDir, "downloaded.tar.gz")
		if err := downloadArchive(ctx, archivePath, options.DownloadURL, options.DownloadToken); err != nil {
			return nil, err
		}
	}
	manifest, err := extractArchive(archivePath, tempDir)
	if err != nil {
		return nil, err
	}
	dumpPath := filepath.Join(tempDir, manifest.DatabaseDump)
	hash, _, err := fileHash(dumpPath)
	if err != nil || hash != manifest.DatabaseSHA {
		return nil, errors.New("database dump checksum mismatch")
	}
	if err := restorer(ctx, options.DatabaseURL, dumpPath, options.PGRestorePath); err != nil {
		return nil, err
	}
	restoredUploads := filepath.Join(tempDir, manifest.Uploads)
	if err := replaceDirectory(restoredUploads, options.UploadDir); err != nil {
		return nil, err
	}
	return manifest, nil
}

func uploadArchive(ctx context.Context, archivePath, uploadURL, token string) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, uploadURL, file)
	if err != nil {
		return err
	}
	request.ContentLength = info.Size()
	request.Header.Set("Content-Type", "application/gzip")
	if strings.TrimSpace(token) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	response, err := (&http.Client{Timeout: 30 * time.Minute}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("backup upload returned %d", response.StatusCode)
	}
	return nil
}

func downloadArchive(ctx context.Context, outputPath, downloadURL, token string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return err
	}
	if strings.TrimSpace(token) != "" {
		request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	response, err := (&http.Client{Timeout: 30 * time.Minute}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("backup download returned %d", response.StatusCode)
	}
	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	written, err := io.Copy(file, io.LimitReader(response.Body, 8<<30))
	if err != nil {
		return err
	}
	if written == 0 {
		return errors.New("downloaded backup is empty")
	}
	return nil
}

func safeConfigJSON(cfg config.Config) ([]byte, error) {
	return json.MarshalIndent(map[string]any{
		"environment": cfg.Environment, "databaseSchema": cfg.DatabaseSchema,
		"publicBaseUrl": cfg.PublicBaseURL, "uploadDir": cfg.UploadDir,
		"slowRequestMs": cfg.SlowRequest.Milliseconds(), "globalApiLimit": cfg.GlobalAPILimit,
		"globalApiWindowSeconds": int(cfg.GlobalAPIWindow.Seconds()),
		"integrations": map[string]bool{
			"redis": cfg.RedisURL != "", "tts": cfg.TTSProviderURL != "",
			"moderation": cfg.ModerationProviderURL != "", "imageTranscoder": cfg.ImageTranscoderURL != "",
			"assetCdn": cfg.AssetCDNBaseURL != "", "smtp": cfg.SMTPAddr != "",
			"sms": cfg.SMSWebhookURL != "", "wechat": cfg.WeChatWebhookURL != "",
			"express": cfg.ExpressWebhookURL != "", "alert": cfg.AlertWebhookURL != "",
		},
	}, "", "  ")
}

func writeArchive(outputPath string, manifest *Manifest, dumpPath, uploadDir string, configBody []byte) error {
	file, err := os.OpenFile(outputPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	closed := false
	closeAll := func() error {
		if closed {
			return nil
		}
		closed = true
		if err := tarWriter.Close(); err != nil {
			return err
		}
		if err := gzipWriter.Close(); err != nil {
			return err
		}
		return file.Close()
	}
	defer closeAll()
	manifestBody, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := writeTarBytes(tarWriter, manifestName, manifestBody, 0o600); err != nil {
		return err
	}
	if err := writeTarBytes(tarWriter, "config.json", configBody, 0o600); err != nil {
		return err
	}
	if err := writeTarFile(tarWriter, manifest.DatabaseDump, dumpPath); err != nil {
		return err
	}
	count, err := writeTarDirectory(tarWriter, manifest.Uploads, uploadDir)
	if err != nil {
		return err
	}
	if count != manifest.FileCount {
		return fmt.Errorf("upload file count changed during backup: expected %d, wrote %d", manifest.FileCount, count)
	}
	return closeAll()
}

func extractArchive(archivePath, targetDir string) (*Manifest, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	gzipReader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer gzipReader.Close()
	reader := tar.NewReader(gzipReader)
	var manifest *Manifest
	cleanTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return nil, err
	}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		name := filepath.Clean(filepath.FromSlash(header.Name))
		if name == "." || filepath.IsAbs(name) || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return nil, errors.New("archive contains an unsafe path")
		}
		target := filepath.Join(cleanTarget, name)
		resolved, err := filepath.Abs(target)
		if err != nil || (resolved != cleanTarget && !strings.HasPrefix(resolved, cleanTarget+string(filepath.Separator))) {
			return nil, errors.New("archive escapes destination")
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(resolved, 0o750); err != nil {
				return nil, err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(resolved), 0o750); err != nil {
				return nil, err
			}
			body, err := io.ReadAll(io.LimitReader(reader, 512<<20+1))
			if err != nil || len(body) > 512<<20 {
				return nil, errors.New("archive file exceeds size limit")
			}
			if err := os.WriteFile(resolved, body, 0o600); err != nil {
				return nil, err
			}
			if name == manifestName {
				var parsed Manifest
				if err := json.Unmarshal(body, &parsed); err != nil {
					return nil, err
				}
				manifest = &parsed
			}
		default:
			return nil, errors.New("archive contains an unsupported entry type")
		}
	}
	if manifest == nil || manifest.FormatVersion != 1 || manifest.DatabaseDump == "" || manifest.Uploads == "" {
		return nil, errors.New("backup manifest is missing or invalid")
	}
	return manifest, nil
}

func writeTarBytes(writer *tar.Writer, name string, body []byte, mode int64) error {
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(body)), ModTime: time.Now().UTC()}); err != nil {
		return err
	}
	_, err := writer.Write(body)
	return err
}

func writeTarFile(writer *tar.Writer, name, sourcePath string) error {
	file, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if err := writer.WriteHeader(&tar.Header{Name: name, Mode: int64(info.Mode().Perm()), Size: info.Size(), ModTime: info.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(writer, file)
	return err
}

func writeTarDirectory(writer *tar.Writer, archiveRoot, sourceRoot string) (int, error) {
	count := 0
	err := filepath.Walk(sourceRoot, func(sourcePath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		if info.Mode()&os.ModeType != 0 {
			return nil
		}
		relative, err := filepath.Rel(sourceRoot, sourcePath)
		if err != nil {
			return err
		}
		count++
		return writeTarFile(writer, filepath.ToSlash(filepath.Join(archiveRoot, relative)), sourcePath)
	})
	return count, err
}

func fileHash(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func countFiles(root string) (int, error) {
	count := 0
	err := filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() && info.Mode().IsRegular() {
			count++
		}
		return nil
	})
	return count, err
}

func replaceDirectory(source, target string) error {
	if _, err := os.Stat(source); err != nil {
		return fmt.Errorf("restored uploads missing: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}
	backupPath := ""
	if _, err := os.Stat(target); err == nil {
		backupPath = target + ".before-restore-" + time.Now().UTC().Format("20060102T150405")
		if err := os.Rename(target, backupPath); err != nil {
			return err
		}
	}
	if err := os.Rename(source, target); err != nil {
		if backupPath != "" {
			_ = os.Rename(backupPath, target)
		}
		return err
	}
	if backupPath != "" {
		_ = os.RemoveAll(backupPath)
	}
	return nil
}
