package main

import (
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
	t.Setenv("GOOD_KOREAN_GPT_ACTIVE", "0")
	if out := dispatch([]string{"tool"}, brokenReader{}); out != nil {
		t.Fatal(out)
	}
}
