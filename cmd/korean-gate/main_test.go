package main

import (
	"runtime"
	"strings"
	"testing"
)

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { panic("test") }

func TestDispatch(t *testing.T) {
	t.Setenv("GOOD_KOREAN_GPT_ACTIVE", "")
	for _, args := range [][]string{nil, {"unknown"}} {
		if out := dispatch(args, brokenReader{}); out != nil {
			t.Fatal(out)
		}
	}
	for _, mode := range []string{"session", "tool", "reply"} {
		out := dispatch([]string{mode}, brokenReader{})
		if !strings.HasSuffix(out["systemMessage"].(string), "사유: test") {
			t.Fatal(out)
		}
	}
	if runtime.GOOS != "windows" {
		t.Setenv("GOOD_KOREAN_GPT_CODEX", t.TempDir()+"/missing")
		patch := `{"tool_name":"Edit","tool_input":"*** Add File: ~user\u0000/file\n+한글"}`
		out := dispatch([]string{"tool"}, strings.NewReader(patch))
		if !strings.HasSuffix(out["systemMessage"].(string), "ValueError('embedded null byte')") {
			t.Fatal(out)
		}
	}
	t.Setenv("GOOD_KOREAN_GPT_ACTIVE", "0")
	if out := dispatch([]string{"tool"}, brokenReader{}); out != nil {
		t.Fatal(out)
	}
}
