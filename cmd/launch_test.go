package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/first-it-consulting/hlw/internal/config"
	"github.com/first-it-consulting/hlw/internal/models"
	"github.com/spf13/pflag"
)

// Everything after the harness name belongs to the agent, not to hlw. Without
// SetInterspersed(false) cobra claims those flags itself and
// "hlw launch claude --resume xxxx" fails with "unknown flag: --resume".
func TestLaunchArgsArePassedThroughToTheAgent(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want []string
	}{
		{"long flag with value", []string{"claude", "--resume", "xxxx"}, []string{"claude", "--resume", "xxxx"}},
		{"short flag", []string{"claude", "-p", "hello"}, []string{"claude", "-p", "hello"}},
		{"flag hlw itself defines", []string{"claude", "--help"}, []string{"claude", "--help"}},
		{"bare words", []string{"claude", "hello"}, []string{"claude", "hello"}},
		{"double dash", []string{"claude", "--", "-p", "x"}, []string{"claude", "--", "-p", "x"}},
		{"harness only", []string{"claude"}, []string{"claude"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags := launchCmd.Flags()
			if err := flags.Parse(tc.in); err != nil {
				t.Fatalf("Parse(%v) returned %v; agent flags must not be rejected", tc.in, err)
			}
			if got := flags.Args(); !slices.Equal(got, tc.want) {
				t.Errorf("args = %v, want %v", got, tc.want)
			}
		})
	}
}

// hlw's own flags still work when they come before the harness name. pflag
// signals --help with the ErrHelp sentinel, which cobra turns into usage
// output, so that is the success case here.
func TestLaunchOwnFlagsStillParseBeforeHarnessName(t *testing.T) {
	flags := launchCmd.Flags()
	err := flags.Parse([]string{"--help"})
	if !errors.Is(err, pflag.ErrHelp) {
		t.Fatalf("--help before the harness name should be hlw's own flag, got: %v", err)
	}
	if got := flags.Args(); len(got) != 0 {
		t.Errorf("expected --help to be consumed as a flag, got positional args %v", got)
	}
}

func TestTakeModelArg(t *testing.T) {
	available := []models.Model{
		{ID: "qwen3-coder-30b"},
		{ID: "deepseek-v3.2"},
	}
	cases := []struct {
		name     string
		in       []string
		wantID   string
		wantRest []string
		wantTook bool
	}{
		{"matching model is consumed", []string{"deepseek-v3.2"}, "deepseek-v3.2", []string{}, true},
		{"model then agent flags", []string{"qwen3-coder-30b", "--resume", "x"}, "qwen3-coder-30b", []string{"--resume", "x"}, true},
		// "run" is a real opencode subcommand, not a model.
		{"agent subcommand passes through", []string{"run", "fix the bug"}, "", []string{"run", "fix the bug"}, false},
		{"unknown word passes through", []string{"notamodel"}, "", []string{"notamodel"}, false},
		{"flag is never a model", []string{"--resume", "xxx"}, "", []string{"--resume", "xxx"}, false},
		{"no args", nil, "", nil, false},
		// A model id could start with a dash only by accident; refusing to
		// treat flags as models is the safer rule.
		{"dash-prefixed is left alone", []string{"-m"}, "", []string{"-m"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, rest, took := takeModelArg(available, tc.in)
			if took != tc.wantTook {
				t.Fatalf("took = %v, want %v", took, tc.wantTook)
			}
			if got.ID != tc.wantID {
				t.Errorf("model = %q, want %q", got.ID, tc.wantID)
			}
			if !slices.Equal(rest, tc.wantRest) {
				t.Errorf("rest = %v, want %v", rest, tc.wantRest)
			}
		})
	}
}

func TestPrintPolicyConflicts(t *testing.T) {
	var buf bytes.Buffer
	printPolicyConflicts(&buf, nil)
	if buf.Len() != 0 {
		t.Fatalf("no conflicts should print nothing, got %q", buf.String())
	}
	printPolicyConflicts(&buf, map[string][]string{"/b.json": {"two"}, "/a.json": {"one"}})
	out := buf.String()
	if !strings.Contains(out, "managed policy overrides") || strings.Index(out, "/a.json") > strings.Index(out, "/b.json") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestWriteSettingsFile(t *testing.T) {
	h := &config.HarnessConfig{
		Executable: "claude",
		EnvVars:    map[string]string{"CLAUDE_CODE_USE_BEDROCK": "0", "ANTHROPIC_AUTH_TOKEN": "secret"},
	}
	path, cleanup, err := writeSettingsFile(h)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("settings file holds tokens; perm = %o, want 600", perm)
	}
	data, _ := os.ReadFile(path)
	var got struct {
		Env map[string]string `json:"env"`
	}
	if err := json.Unmarshal(data, &got); err != nil || got.Env["CLAUDE_CODE_USE_BEDROCK"] != "0" {
		t.Errorf("unexpected settings content %s (%v)", data, err)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("cleanup did not remove %s", path)
	}
}

func TestWithClaudeModelsPutsClaudeFirstAndSkipsNonChat(t *testing.T) {
	got := withClaudeModels([]models.Model{
		{ID: "mlxs/chat", Capabilities: []string{"chat"}},
		{ID: "mlxs/tts", Capabilities: []string{"audio"}},
		{ID: "litellm/unknown"},
	})
	var ids []string
	for _, m := range got {
		ids = append(ids, m.ID)
	}
	want := []string{"claude", "opus", "sonnet", "haiku", "fable", "mlxs/chat", "litellm/unknown"}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v", ids, want)
	}
}

func TestHasModelFlag(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"--model", "x"}, true},
		{[]string{"-p", "hi", "--model=x"}, true},
		{[]string{"-p", "which --model?"}, false},
		{[]string{"--model-foo"}, false},
		{nil, false},
	}
	for _, tc := range cases {
		if got := hasModelFlag(tc.args); got != tc.want {
			t.Errorf("hasModelFlag(%v) = %v, want %v", tc.args, got, tc.want)
		}
	}
}
