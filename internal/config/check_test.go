package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// onlyOnPath makes exactly the named executables findable.
func onlyOnPath(t *testing.T, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestCheck(t *testing.T) {
	onlyOnPath(t, "claude", "codex")
	t.Setenv("HLW_TEST_SET", "s3cret")
	t.Setenv("HLW_TEST_EMPTY", "")

	cases := []struct {
		name, in         string
		errors, warnings []string // one substring per expected entry, in order
	}{
		{"valid", `{"harnesses": {"a": {"executable": "claude", "modelAuthToken": "{{env:HLW_TEST_SET}}"}}}`, nil, nil},
		{"schema reference is fine", `{"$schema": "x", "harnesses": {"a": {"executable": "claude"}}}`, nil, nil},
		{"every problem is listed", `{"harnesses": {
			"b": {"executable": "codex", "envViaSettings": true, "modelArgs": ["-m"]},
			"a": {}}}`,
			[]string{`"a": executable is required`, `"b": envViaSettings only works`, `"b": modelArgs needs endpoint`}, nil},
		{"syntax error has a position", "{\n  \"harnesses\": {\n    \"a\": {\"executable\": \"claude\"},\n  }\n}", []string{"line 4, column 3"}, nil},
		{"cut off", `{"harnesses": {`, []string{"line 1"}, nil},
		{"wrong type names the field", "{\"harnesses\": {\n\"a\": {\"executable\": \"claude\", \"args\": \"--x\"}}}", []string{"line 2"}, nil},
		{"empty", `{}`, []string{"no harnesses configured"}, nil},
		{"unknown option", `{"harnesses": {"a": {"executable": "claude", "modelArg": []}}}`, nil, []string{`"a": unknown option "modelArg"`}},
		{"unknown top-level option", `{"harness": {}, "harnesses": {"a": {"executable": "claude"}}}`, nil, []string{`unknown option "harness"`}},
		{"duplicate harness", `{"harnesses": {"a": {"executable": "claude"}, "a": {"executable": "codex"}}}`, nil, []string{`"a" is defined more than once`}},
		{"missing executable", `{"harnesses": {"a": {"executable": "nope"}}}`, nil, []string{`"a": executable "nope" not found`}},
		{"unset variables", `{"harnesses": {"a": {"executable": "claude", "modelAuthToken": "{{env:HLW_TEST_NONE}}",
			"envVars": {"K": "x{{env:HLW_TEST_EMPTY}}", "L": "{{env:HLW_TEST_SET}}"}}}}`,
			nil, []string{`modelAuthToken uses HLW_TEST_NONE`, `envVars "K" uses HLW_TEST_EMPTY`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := Check([]byte(tc.in))
			match := func(kind string, got, want []string) {
				if !slices.EqualFunc(got, want, strings.Contains) {
					t.Errorf("%s = %q, want %q", kind, got, want)
				}
			}
			match("errors", r.Errors, tc.errors)
			match("warnings", r.Warnings, tc.warnings)
			if all := strings.Join(append(r.Errors, r.Warnings...), " "); strings.Contains(all, "s3cret") {
				t.Error("report shows a secret")
			}
		})
	}
}

// The check must agree with what the other commands do with the same file.
func TestCheckAgreesWithLoadConfig(t *testing.T) {
	for in, valid := range map[string]bool{
		`{"harnesses": {"a": {"executable": "x", "modelArg": []}}}`:         true,
		`{"harnesses": {"a": {"executable": "x", "envViaSettings": true}}}`: false,
		`{"harnesses": {}}`: false,
		`{`:                 false,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(in), 0o600); err != nil {
			t.Fatal(err)
		}
		testConfigPath = path
		_, err := LoadConfig()
		testConfigPath = ""
		if (err == nil) != valid || (len(Check([]byte(in)).Errors) == 0) != valid {
			t.Errorf("%s: LoadConfig err = %v, Check errors = %q, want valid = %v", in, err, Check([]byte(in)).Errors, valid)
		}
	}
}
