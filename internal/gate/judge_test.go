package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRulesPath(t *testing.T) {
	root := t.TempDir()
	makeRules := func(dir string) string {
		t.Helper()
		path := filepath.Join(dir, "rules", "korean.md")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("rules"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	want := makeRules(root)
	t.Setenv("PLUGIN_ROOT", filepath.Join(root, "missing"))
	for _, file := range []string{"bin/korean-gate.exe", "bin/linux/korean-gate", "bin/a/b/korean-gate"} {
		if got := rulesPath(filepath.Join(root, file)); got != want {
			t.Error(got)
		}
	}
	exe := filepath.Join(root, "bin/a/b/c/gate")
	if rulesPath(exe) == want {
		t.Error("searched four levels")
	}
	other := t.TempDir()
	t.Setenv("PLUGIN_ROOT", other)
	if want, got := makeRules(other), rulesPath(filepath.Join(root, "bin/gate")); got != want {
		t.Error(got)
	}
}

func TestFileDecodeError(t *testing.T) {
	for data, want := range map[string]string{
		"\xff":        `UnicodeDecodeError('utf-8', b'\xff', 0, 1, 'invalid start byte')`,
		"abc\xe2\x82": `UnicodeDecodeError('utf-8', b'abc\xe2\x82', 3, 5, 'unexpected end of data')`,
		"a\xf0\x90zz": `UnicodeDecodeError('utf-8', b'a\xf0\x90zz', 1, 3, 'invalid continuation byte')`,
	} {
		if got := decodeError([]byte(data)); got != want {
			t.Error(got)
		}
	}
}

func TestDefaultCounter(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PLUGIN_DATA", "")
	t.Setenv("TMPDIR", "")
	t.Setenv("TEMP", dir)
	t.Setenv("TMP", t.TempDir())
	if got := counterPath(""); got != filepath.Join(dir, label, "reply-count", "default.count") {
		t.Fatal(got)
	}
}

func TestPromptLimit(t *testing.T) {
	text := strings.Repeat("한🙂", 10000)
	if !strings.HasSuffix(prompt("tool", "", text), text+"\n") || !strings.HasSuffix(prompt("tool", "", text+"끝"), text+"\n(이하 생략)\n") {
		t.Fatal("prompt limit")
	}
}
