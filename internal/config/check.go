package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
)

// Report is the result of checking a config file.
type Report struct {
	Harnesses int
	// Errors make hlw reject the whole file, so no harness starts.
	Errors []string
	// Warnings are accepted by hlw but are probably not what was meant.
	Warnings []string
}

// Check examines the content of a config file. Unlike LoadConfig it does not
// stop at the first problem, and it also reports what hlw silently ignores.
// It never includes the value of an environment variable.
func Check(data []byte) Report {
	var r Report
	var cfg RootConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		r.Errors = append(r.Errors, describeJSONError(data, err))
		return r
	}
	r.Harnesses = len(cfg.Harnesses)
	r.Warnings = ignoredEntries(data)
	if len(cfg.Harnesses) == 0 {
		r.Errors = append(r.Errors, errNoHarnesses.Error())
	}
	for _, name := range sortedKeys(cfg.Harnesses) {
		h := cfg.Harnesses[name]
		for _, err := range harnessProblems(name, &h) {
			r.Errors = append(r.Errors, err.Error())
		}
		r.Warnings = append(r.Warnings, environmentWarnings(name, &h)...)
	}
	return r
}

// describeJSONError adds the position, which encoding/json reports only as a
// byte offset.
func describeJSONError(data []byte, err error) string {
	var offset int64
	var syntax *json.SyntaxError
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &syntax):
		offset = syntax.Offset
	case errors.As(err, &wrongType):
		offset = wrongType.Offset
	default:
		return err.Error()
	}
	// The offset counts the bytes read, including the offending one.
	before := data[:min(max(offset-1, 0), int64(len(data)))]
	line := bytes.Count(before, []byte("\n")) + 1
	column := len(before) - (bytes.LastIndexByte(before, '\n') + 1) + 1
	return fmt.Sprintf("line %d, column %d: %v", line, column, err)
}

// ignoredEntries reports what encoding/json drops without a word: options hlw
// does not know, and all but the last of several harnesses with one name.
// The data has already been parsed successfully.
func ignoredEntries(data []byte) []string {
	var out []string
	eachEntry(data, func(key string, value json.RawMessage) {
		if strings.EqualFold(key, "harnesses") {
			seen := map[string]bool{}
			eachEntry(value, func(name string, harness json.RawMessage) {
				if seen[name] {
					out = append(out, fmt.Sprintf("harness %q is defined more than once; only the last one counts", name))
				}
				seen[name] = true
				eachEntry(harness, func(option string, _ json.RawMessage) {
					if !isHarnessOption(option) {
						out = append(out, fmt.Sprintf("harness %q: unknown option %q is ignored", name, option))
					}
				})
			})
		} else if key != "$schema" {
			out = append(out, fmt.Sprintf("unknown option %q is ignored", key))
		}
	})
	return out
}

// eachEntry calls f for every entry of a JSON object in file order, repeated
// keys included. Anything but an object has no entries.
func eachEntry(object []byte, f func(key string, value json.RawMessage)) {
	dec := json.NewDecoder(bytes.NewReader(object))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return
		}
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return
		}
		f(key.(string), value)
	}
}

// isHarnessOption compares like encoding/json does, ignoring case.
func isHarnessOption(option string) bool {
	t := reflect.TypeFor[HarnessConfig]()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && strings.EqualFold(name, option) {
			return true
		}
	}
	return false
}

// environmentWarnings reports what the harness needs from this machine and
// does not find.
func environmentWarnings(name string, h *HarnessConfig) []string {
	var out []string
	if h.Executable != "" {
		if _, err := exec.LookPath(h.Executable); err != nil {
			out = append(out, fmt.Sprintf("harness %q: executable %q not found", name, h.Executable))
		}
	}
	unset := func(where, value string) {
		for _, match := range placeholderPattern.FindAllStringSubmatch(value, -1) {
			if v, ok := strings.CutPrefix(match[1], envPlaceholderPrefix); ok && os.Getenv(v) == "" {
				out = append(out, fmt.Sprintf("harness %q: %s uses %s, which is not set in this shell", name, where, v))
			}
		}
	}
	unset("modelAuthToken", h.ModelAuthToken)
	for _, key := range h.SortedEnvVars() {
		unset(fmt.Sprintf("envVars %q", key), h.EnvVars[key])
	}
	return out
}
