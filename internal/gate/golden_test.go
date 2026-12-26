package gate

import (
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

type call struct {
	Args   []string
	Env    map[string]string
	Stdin  string
	Prompt int
	Schema any
}

type golden struct {
	Name, Mode, Input, Hex string
	Env, Files, Counts     map[string]string
	Rules, Answer          *string
	Stderr                 string
	Code                   int
	Timeout                bool
	Output                 any
	Call                   *call
}

func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func write(path, data string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		panic(err)
	}
}

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "exec" {
		os.Exit(standIn())
	}
	if len(os.Args) > 1 && os.Args[1] == "descendant" {
		write(filepath.Join(os.Getenv("PLUGIN_ROOT"), "started"), "1")
		time.Sleep(8 * time.Second)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// 테스트 실행 파일이 codex 대신 인자와 판정문을 기록한다.
func standIn() int {
	root := os.Getenv("PLUGIN_ROOT")
	work := must(os.Getwd())
	var c golden
	if err := json.Unmarshal(must(os.ReadFile(filepath.Join(root, "case"))), &c); err != nil {
		panic(err)
	}
	got := call{Stdin: string(must(io.ReadAll(os.Stdin))), Env: map[string]string{}}
	for _, arg := range os.Args[1:] {
		got.Args = append(got.Args, strings.ReplaceAll(arg, work, "$WORK"))
	}
	for _, pair := range os.Environ() {
		k, v, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(k, "GOOD_KOREAN_GPT_") || k == "PLUGIN_DATA" {
			got.Env[k] = strings.ReplaceAll(v, root, "$ROOT")
		}
	}
	if err := json.Unmarshal(must(os.ReadFile("schema.json")), &got.Schema); err != nil {
		panic(err)
	}
	write(filepath.Join(root, "call"), string(must(json.Marshal(got))))
	if c.Timeout {
		// 자식이 살아남으면 표준 오류가 닫히지 않아 Wait가 늦어진다.
		child := exec.Command(must(os.Executable()), "descendant")
		child.Stderr = os.Stderr
		if err := child.Run(); err != nil {
			panic(err)
		}
	}
	if c.Answer != nil {
		write("verdict.json", *c.Answer)
	}
	_, _ = os.Stderr.WriteString(c.Stderr)
	return c.Code
}

func TestGolden(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX paths in Python fixtures")
	}
	var data struct {
		Schema  any
		Prompts []string
		Cases   []golden
	}
	if err := json.Unmarshal(must(os.ReadFile("../../testdata/golden.json")), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Cases) < 100 {
		t.Fatal(len(data.Cases))
	}
	for _, c := range data.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if c.Call != nil {
				c.Call.Schema = data.Schema
				c.Call.Stdin = data.Prompts[c.Call.Prompt] + c.Call.Stdin
				c.Call.Prompt = 0
			}
			testCase(t, c)
		})
	}
}

func testCase(t *testing.T, c golden) {
	root := must(filepath.EvalSymlinks(t.TempDir()))
	fake := filepath.Join(root, "codex")
	if err := os.Symlink(must(os.Executable()), fake); err != nil {
		t.Fatal(err)
	}
	for _, pair := range os.Environ() {
		k, v, _ := strings.Cut(pair, "=")
		if strings.HasPrefix(k, "GOOD_KOREAN_GPT_") {
			t.Setenv(k, v)
			_ = os.Unsetenv(k)
		}
	}
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	t.Setenv("HOME", root)
	t.Setenv("PATH", root)
	t.Setenv("TMPDIR", root)
	t.Setenv("PLUGIN_ROOT", root)
	t.Setenv("PLUGIN_DATA", filepath.Join(root, "data"))
	t.Setenv("GOOD_KOREAN_GPT_CODEX", fake)
	for k, v := range c.Env {
		t.Setenv(k, strings.ReplaceAll(v, "$ROOT", root))
	}
	if c.Rules != nil {
		write(filepath.Join(root, "rules/korean.md"), *c.Rules)
	}
	counts := filepath.Join(root, "data/reply-count")
	if err := os.MkdirAll(counts, 0o700); err != nil {
		t.Fatal(err)
	}
	for k, v := range c.Files {
		write(filepath.Join(counts, k), v)
	}
	write(filepath.Join(root, "case"), string(must(json.Marshal(c))))
	input := strings.ReplaceAll(c.Input, "$ROOT", root)
	if c.Hex != "" {
		input = string(must(hex.DecodeString(c.Hex)))
	}
	handler := map[string]Handler{"tool": Tool, "reply": Reply, "session": Session}[c.Mode]
	start := time.Now()
	out := Run(func(p *object, cfg config) Output {
		if c.Timeout {
			cfg.timeout = time.Second
		}
		cfg.rulesPath = rulesPath(filepath.Join(root, "bin/korean-gate"))
		return handler(p, cfg)
	}, strings.NewReader(input))
	if c.Timeout && (!regular(filepath.Join(root, "started")) || time.Since(start) > 5*time.Second) {
		t.Error("descendant did not start or survived timeout")
	}
	var got any
	raw := strings.ReplaceAll(string(must(json.Marshal(out))), root, "$ROOT")
	if err := json.Unmarshal([]byte(raw), &got); err != nil || !reflect.DeepEqual(got, c.Output) {
		t.Errorf("output: got %v, want %v", got, c.Output)
	}
	files := map[string]string{}
	for _, entry := range must(os.ReadDir(counts)) {
		files[entry.Name()] = string(must(os.ReadFile(filepath.Join(counts, entry.Name()))))
	}
	if !reflect.DeepEqual(files, c.Counts) {
		t.Errorf("counter: got %v, want %v", files, c.Counts)
	}
	var called *call
	if path := filepath.Join(root, "call"); regular(path) {
		if err := json.Unmarshal(must(os.ReadFile(path)), &called); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(called, c.Call) {
		t.Errorf("call: got %+v, want %+v", called, c.Call)
	}
	if dirs := must(filepath.Glob(filepath.Join(root, label+"-*"))); len(dirs) != 0 {
		t.Error(dirs)
	}
}
