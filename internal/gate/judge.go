package gate

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	label    = "good-korean-gpt"
	guard    = "GOOD_KOREAN_GPT_ACTIVE"
	maxChars = 20000
)

type config struct {
	rulesPath, model, effort string
	timeout                  time.Duration
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// Python은 TMPDIR, TEMP, TMP 순서로 임시 폴더를 고른다.
func tempDir() string {
	for _, key := range []string{"TMPDIR", "TEMP", "TMP"} {
		if path := os.Getenv(key); path != "" {
			if info, err := os.Stat(path); err == nil && info.IsDir() {
				if full, err := filepath.Abs(path); err == nil {
					return full
				}
			}
		}
	}
	return os.TempDir()
}

func regular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func rulesPath(exe string) string {
	root := os.Getenv("PLUGIN_ROOT")
	path := func(dir string) string { return filepath.Join(dir, "rules", "korean.md") }
	if root != "" && regular(path(root)) {
		return path(root)
	}
	dir := filepath.Dir(exe)
	for range 3 {
		dir = filepath.Dir(dir)
		if regular(path(dir)) {
			return path(dir)
		}
	}
	if root != "" {
		return path(root)
	}
	dir = filepath.Dir(filepath.Dir(exe))
	if filepath.Base(dir) == "bin" {
		dir = filepath.Dir(dir)
	}
	return path(dir)
}

func settings() config {
	exe, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return config{rulesPath(exe), env("GOOD_KOREAN_GPT_MODEL", "gpt-6.3-astra"), env("GOOD_KOREAN_GPT_EFFORT", "high"), 600 * time.Second}
}

func readText(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if !utf8.Valid(data) {
		panic(decodeError(data))
	}
	return newlines(string(data))
}

func prompt(kind, rules, text string) string {
	if utf8.RuneCountInString(text) > maxChars {
		text = string([]rune(text)[:maxChars]) + "\n(이하 생략)"
	}
	s := strings.ReplaceAll(instructions, "{kind}", kinds[kind])
	s = strings.ReplaceAll(s, "{rules}", rules)
	return strings.ReplaceAll(s, "{text}", text)
}

func findCodex() string {
	configured := os.Getenv("GOOD_KOREAN_GPT_CODEX")
	if configured != "" && regular(configured) {
		path, err := filepath.Abs(configured)
		if err == nil {
			return path
		}
	}
	if configured == "" {
		configured = "codex"
	}
	path, err := exec.LookPath(configured)
	if err != nil {
		return ""
	}
	return path
}

func (c config) judge(kind, text string) (*object, string) {
	rules := strip(readText(c.rulesPath))
	if rules == "" {
		return nil, fmt.Sprintf(rulesFailure, c.rulesPath)
	}
	codex := findCodex()
	if codex == "" {
		return nil, missingCodex
	}
	work, err := os.MkdirTemp(tempDir(), label+"-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(work) }()
	schemaPath := filepath.Join(work, "schema.json")
	outPath := filepath.Join(work, "verdict.json")
	if err = os.WriteFile(schemaPath, []byte(schema), 0o600); err != nil {
		panic(err)
	}
	cmd := exec.Command(codex, "exec", "--model", c.model, "-c", "model_reasoning_effort="+c.effort,
		"--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only", "--ignore-user-config", "--ignore-rules",
		"--disable", "hooks", "--color", "never", "--cd", work, "--output-schema", schemaPath, "--output-last-message", outPath, "-")
	cmd.Dir = work
	cmd.Env = append(os.Environ(), guard+"=1")
	cmd.Stdin = strings.NewReader(prompt(kind, rules, text))
	code, stderr, failure := run(cmd, c.timeout)
	if failure != "" {
		return nil, failure
	}
	verdict := parseVerdict(readText(outPath))
	if verdict == nil {
		return nil, fmt.Sprintf(badVerdict, code, lastError(stderr))
	}
	return verdict, ""
}

func run(cmd *exec.Cmd, timeout time.Duration) (int, string, string) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	processGroup(cmd)
	// 끝난 판정 모델의 자식 프로세스가 표준 오류를 쥐고 있어도 끝없이 기다리지 않는다.
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		return 0, "", fmt.Sprintf(startFailure, startError(err))
	}
	// 표준 입력을 쓰는 동안에도 제한 시간을 센다.
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return exitCode(cmd.ProcessState), decodeUTF8(stderr.Bytes()), ""
	case <-timer.C:
		killTree(cmd.Process)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
		return 0, "", fmt.Sprintf(timeoutFailure, timeout.Seconds())
	}
}

func lastError(stderr string) string {
	lines := splitLines(stderr)
	for _, line := range slices.Backward(lines) {
		if line := strip(line); strings.HasPrefix(line, "ERROR") {
			r := []rune(line)
			return string(r[:min(len(r), 300)])
		}
	}
	r := []rune(strip(stderr))
	return string(r[max(0, len(r)-300):])
}

func parseVerdict(answer string) *object {
	s := strip(answer)
	if len(s) >= 6 && strings.HasPrefix(s, "```") && strings.HasSuffix(s, "```") {
		s = strip(strings.TrimPrefix(s[3:len(s)-3], "json"))
	}
	v := decode([]byte(s))
	if v != nil && (v.values["verdict"] == "allow" || v.values["verdict"] == "deny") {
		return v
	}
	return nil
}
