package gate

import (
	"reflect"
	"testing"
)

func TestInput(t *testing.T) {
	for _, s := range []string{"", "null", "[{}]", "{", `{"x":}`, "{}{}", "{} 0"} {
		if decode([]byte(s)) != nil {
			t.Errorf("accepted %q", s)
		}
	}
	if got := decodeUTF8([]byte("\xe2\x82!\xff\xff\xf0\x90\x80")); got != "�!���" {
		t.Error(got)
	}
	p := decode([]byte(`{"tool_name":true,"tool_input":{"z":"첫째","a":["둘째"],"z":"셋째"}}`))
	_, s, _ := toolText(p)
	if s != "Tool True, argument z\n셋째\n\nTool True, argument a[0]\n둘째" {
		t.Error(s)
	}
}

func TestLines(t *testing.T) {
	lines := splitLines("1\r\n\v2\f3\x1c4\x1d5\x1e6\u00857\u20288\u20299\n")
	if !reflect.DeepEqual(lines, []string{"1", "", "2", "3", "4", "5", "6", "7", "8", "9"}) {
		t.Error(lines)
	}
	p := decode([]byte(`{"tool_name":"Edit","tool_input":"*** Update File: x\n+far\n-gone\n old\n+near\n+한글\n*** Move to: y\n+more"}`))
	_, s, _ := toolText(p)
	if s != "File: x\nnear\n한글\nmore" {
		t.Error(s)
	}
}

func TestReplyText(t *testing.T) {
	s, f := replyText("~~~go\r\n글\u2014\r~~~\n\u3000> 글\u2015\n글`\u2014`\n끝\u2015")
	if s != "[코드 블록]\n\u3000> 글\u2015\n글`\u2014`\n끝\u2015" || len(f) != 1 || f[0].Quote != "끝\u2015" {
		t.Error(s, f)
	}
}
