package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	run := func(content string) (string, error) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		err := checkConfigFile(&out, path)
		return out.String(), err
	}

	// Warnings alone do not fail the check: hlw still accepts the file.
	out, err := run(`{"harnesses": {"a": {"executable": "hlw-test-missing"}}}`)
	if err != nil || !strings.Contains(out, path) || !strings.Contains(out, "warning: ") || !strings.Contains(out, "1 harness, 0 errors, 1 warning") {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
	out, err = run(`{"harnesses": {"a": {}, "b": {}}}`)
	if err == nil || !strings.Contains(out, "error: ") || !strings.Contains(out, "2 harnesses, 2 errors, 0 warnings") {
		t.Errorf("err = %v, output:\n%s", err, out)
	}
	if err := checkConfigFile(&bytes.Buffer{}, path+".missing"); err == nil {
		t.Error("expected an error for a missing file")
	}
}
