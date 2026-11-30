package fileio

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestReadRegularFileBounded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample")
	if err := os.WriteFile(path, []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{path, link} {
		data, err := ReadRegularFileBounded(source, 4)
		if err != nil || string(data) != "text" {
			t.Fatalf("read %q, error %v", data, err)
		}
		if _, err := ReadRegularFileBounded(source, 3); err == nil {
			t.Fatal("over-limit read succeeded")
		}
	}
	for _, source := range []string{dir, fifo, filepath.Join(dir, "missing")} {
		if _, err := ReadRegularFileBounded(source, 8); err == nil {
			t.Fatalf("read of unsupported source %s succeeded", source)
		}
	}
}
