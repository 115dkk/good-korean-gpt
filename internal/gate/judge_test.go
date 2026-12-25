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
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("rules"), 0600); err != nil {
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

func TestPromptLimit(t *testing.T) {
	text := strings.Repeat("한🙂", 10000)
	if !strings.HasSuffix(prompt("tool", "", text), text+"\n") || !strings.HasSuffix(prompt("tool", "", text+"끝"), text+"\n(이하 생략)\n") {
		t.Fatal("prompt limit")
	}
}
