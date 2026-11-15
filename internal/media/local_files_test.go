package media

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalFilesRestrictReadsWritesAndDeletionToRegularUploadFiles(t *testing.T) {
	directory, outside := t.TempDir(), t.TempDir()
	files := LocalFiles{Directory: directory}
	target := filepath.Join(directory, "nested", "original.bin")
	body := []byte("original registered bytes")
	if err := files.Write(target, body); err != nil {
		t.Fatal(err)
	}
	if read, err := files.Read(target, int64(len(body))); err != nil || !bytes.Equal(read, body) {
		t.Fatal("根目录内文件不能完整读取", err)
	}
	if _, err := files.Read(target, int64(len(body)-1)); err == nil {
		t.Fatal("文件读取未遵守上限")
	}
	foreign := filepath.Join(outside, "unrelated.bin")
	if err := os.WriteFile(foreign, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := files.Read(foreign, 1024); err == nil {
		t.Fatal("读取越过上传根目录")
	}
	if err := files.Write(foreign, []byte("overwrite")); err == nil {
		t.Fatal("写入越过上传根目录")
	}
	if err := files.Remove(foreign); err == nil {
		t.Fatal("删除越过上传根目录")
	}
	if err := files.Remove(filepath.Dir(target)); err == nil {
		t.Fatal("清理删除了目录")
	}
	if err := files.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := files.Remove(target); err != nil {
		t.Fatal("不存在的文件不能重放清理", err)
	}
	if read, err := os.ReadFile(foreign); err != nil || !bytes.Equal(read, body) {
		t.Fatal("外部文件发生变化", err)
	}
}

func TestLocalFilesRejectParentSymlinkEscape(t *testing.T) {
	directory, outside := t.TempDir(), t.TempDir()
	body := []byte("preserve external bytes")
	foreign := filepath.Join(outside, "external.bin")
	if err := os.WriteFile(foreign, body, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(directory, "linked-directory")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("当前测试环境不能创建目录符号链接：", err)
	}
	files := LocalFiles{Directory: directory}
	name := filepath.Join(link, "external.bin")
	if _, err := files.Read(name, 1024); err == nil {
		t.Fatal("符号链接暴露了根目录外文件")
	}
	if err := files.Write(name, []byte("changed bytes")); err == nil {
		t.Fatal("符号链接允许写入根目录外文件")
	}
	if err := files.Remove(name); err == nil {
		t.Fatal("符号链接允许删除根目录外文件")
	}
	if read, err := os.ReadFile(foreign); err != nil || !bytes.Equal(read, body) {
		t.Fatal("符号链接操作改变了外部文件", err)
	}
}
