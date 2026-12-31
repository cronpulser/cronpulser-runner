package install

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestLaunchdPlistIsValidXMLAndEscapesPaths(t *testing.T) {
	plist := launchdPlist("/opt/a&b/runner", "/etc/<x>.yaml", "/var/log/cronpulser")
	decoder := xml.NewDecoder(strings.NewReader(plist))
	var values []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if data, ok := token.(xml.CharData); ok {
			values = append(values, string(data))
		}
	}
	text := strings.Join(values, "|")
	for _, expected := range []string{"/opt/a&b/runner", "/etc/<x>.yaml", "/var/log/cronpulser/runner.log", launchdLabel, launchdUser} {
		if !strings.Contains(text, expected) {
			t.Errorf("plist does not contain %q", expected)
		}
	}
}

func TestParseLaunchdPID(t *testing.T) {
	running := "system/com.cronpulser.runner = {\n\tstate = running\n\tpid = 4242\n\tlast exit code = 0\n}\n"
	if pid := parseLaunchdPID(running); pid != 4242 {
		t.Fatalf("expected 4242, got %d", pid)
	}
	if pid := parseLaunchdPID("\tstate = spawn scheduled\n\tlast exit code = 1\n"); pid != 0 {
		t.Fatalf("expected no process, got %d", pid)
	}
}

func TestFreeRoleAccountID(t *testing.T) {
	id, err := freeRoleAccountID("root 0\n_a   499\n", "_b 498\nstaff 20\n")
	if err != nil || id != 497 {
		t.Fatalf("expected 497, got %d (%v)", id, err)
	}
	var full strings.Builder
	for used := 450; used <= 499; used++ {
		fmt.Fprintf(&full, "_u%d %d\n", used, used)
	}
	if _, err := freeRoleAccountID(full.String()); err == nil {
		t.Fatal("expected an error when every ID is used")
	}
}
