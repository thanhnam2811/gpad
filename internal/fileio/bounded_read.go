package fileio

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

// ReadRegularFileBounded takes a private, bounded copy from one open file.
func ReadRegularFileBounded(path string, maxBytes int) ([]byte, error) {
	// Check before opening to avoid opening special devices. Nonblocking
	// protects against a regular file being replaced by a pipe before open.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("fileio: %s is not a regular file", path)
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err = f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("fileio: %s is not a regular file", path)
	}
	if info.Size() > int64(maxBytes) {
		return nil, fmt.Errorf("fileio: file exceeds %d bytes", maxBytes)
	}

	data, err := readBoundedExact(f, int(info.Size()), maxBytes)
	if err != nil {
		return nil, err
	}
	final, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() != final.Size() || !info.ModTime().Equal(final.ModTime()) {
		return nil, fmt.Errorf("fileio: file changed while reading")
	}
	return data, nil
}

func readBoundedExact(f *os.File, size, limit int) ([]byte, error) {
	data := make([]byte, size)
	if _, err := io.ReadFull(f, data); err != nil {
		return nil, err
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		if size == limit && n != 0 {
			return nil, fmt.Errorf("file exceeds %d bytes", limit)
		}
		if err != nil && err != io.EOF {
			return nil, err
		}
		return nil, fmt.Errorf("file changed while reading")
	}
	return data, nil
}
