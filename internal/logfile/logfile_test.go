package logfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriterAppendsAndRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "runner.log")
	if err := os.WriteFile(path, []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	writer, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	writer.limit = 10
	for _, line := range []string{"one\n", "two\n", "three\n"} {
		if _, err := writer.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	for file, expected := range map[string]string{path + ".previous": "old\none\n", path: "two\nthree\n"} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != expected {
			t.Errorf("%s: expected %q, got %q", filepath.Base(file), expected, data)
		}
	}
}
