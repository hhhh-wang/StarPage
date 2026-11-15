package media

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type LocalFiles struct {
	Directory string
}

func (files LocalFiles) open(name string) (*os.Root, string, error) {
	if files.Directory == "" || name == "" {
		return nil, "", errors.New("upload directory or filename is not configured")
	}
	directory, err := filepath.Abs(files.Directory)
	if err != nil {
		return nil, "", err
	}
	target, err := filepath.Abs(name)
	if err != nil {
		return nil, "", err
	}
	relative, err := filepath.Rel(directory, target)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return nil, "", errors.New("file is outside the configured upload directory")
	}
	root, err := os.OpenRoot(directory)
	return root, relative, err
}

func (files LocalFiles) Read(name string, maximum int64) ([]byte, error) {
	if maximum <= 0 {
		return nil, errors.New("file read limit is invalid")
	}
	root, relative, err := files.open(name)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(relative)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maximum {
		return nil, errors.New("upload file is not a bounded regular file")
	}
	body, err := io.ReadAll(io.LimitReader(file, maximum+1))
	if err == nil && int64(len(body)) > maximum {
		err = errors.New("upload file exceeds its read limit")
	}
	return body, err
}

func (files LocalFiles) Write(name string, body []byte) error {
	root, relative, err := files.open(name)
	if err != nil {
		return err
	}
	defer root.Close()
	directory := filepath.Dir(relative)
	if err := root.MkdirAll(directory, 0o750); err != nil {
		return err
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	temporary := filepath.Join(directory, ".starpage-file-"+hex.EncodeToString(random[:]))
	file, err := root.OpenFile(temporary, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o640)
	if err != nil {
		return err
	}
	defer root.Remove(temporary)
	if _, err := file.Write(body); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return root.Rename(temporary, relative)
}

func (files LocalFiles) Remove(name string) error {
	root, relative, err := files.open(name)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(relative)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("cleanup target is not a regular upload file")
	}
	return root.Remove(relative)
}
