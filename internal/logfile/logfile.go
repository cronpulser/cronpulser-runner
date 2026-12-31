// Package logfile writes the Runner's log to a file of limited size, for
// platforms whose service manager does not keep and rotate logs (launchd).
package logfile

import (
	"os"
	"sync"
)

// maxSize is per file; one previous file is kept.
const maxSize = 10 * 1024 * 1024

type Writer struct {
	mu    sync.Mutex
	path  string
	limit int64
	size  int64
	file  *os.File
}

func Open(path string) (*Writer, error) {
	writer := &Writer{path: path, limit: maxSize}
	if err := writer.open(); err != nil {
		return nil, err
	}
	return writer, nil
}

func (w *Writer) open() error {
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return err
	}
	w.file, w.size = file, info.Size()
	return nil
}

func (w *Writer) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(data)) > w.limit {
		// If the rename or the new file fails, keep writing to the open file:
		// a large log is better than a lost one.
		if err := os.Rename(w.path, w.path+".previous"); err == nil {
			old := w.file
			if err := w.open(); err == nil {
				old.Close()
			}
		}
	}
	written, err := w.file.Write(data)
	w.size += int64(written)
	return written, err
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file.Close()
}
