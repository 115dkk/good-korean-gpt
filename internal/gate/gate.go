package gate

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type (
	Output  map[string]any
	Handler func(*object, config) Output
)

func Run(handler Handler, in io.Reader) Output {
	if os.Getenv(guard) != "" {
		return nil
	}
	raw, err := io.ReadAll(in)
	if err != nil {
		panic(err)
	}
	if p := decode(raw); p != nil {
		return handler(p, settings())
	}
	return nil
}

func Failure(reason any) Output {
	if err, ok := reason.(error); ok {
		reason = exception(err)
	}
	return Output{"systemMessage": fmt.Sprintf(hookFailure, reason)}
}

func Session(_ *object, c config) Output {
	rules := strip(readText(c.rulesPath))
	if rules == "" {
		return nil
	}
	return Output{"hookSpecificOutput": Output{"hookEventName": "SessionStart", "additionalContext": preamble + "\n\n" + rules}}
}

func merge(findings []finding, v *object, text string) []finding {
	seen := make(map[string]bool)
	for _, f := range findings {
		seen[f.Quote] = true
	}
	raw := v.values["findings"]
	items, ok := raw.([]any)
	if !ok && truth(raw) {
		// 문자열과 사전은 순회해도 지적에 해당하는 원소가 없다.
		switch raw.(type) {
		case string, *object:
			return findings
		case bool:
			panic(`TypeError("'bool' object is not iterable")`)
		case float64:
			panic(`TypeError("'float' object is not iterable")`)
		default:
			panic(`TypeError("'int' object is not iterable")`)
		}
	}
	for _, item := range items {
		o, ok := item.(*object)
		if !ok {
			continue
		}
		q := strip(field(o, "quote"))
		if q != "" && !seen[q] && strings.Contains(text, q) {
			seen[q] = true
			findings = append(findings, finding{q, strip(field(o, "rule")), strip(field(o, "fix"))})
		}
	}
	return findings
}

func (c config) check(kind, text string, findings []finding) Output {
	v, failure := c.judge(kind, text)
	head, tail, warning := toolHead, toolTail, toolFailure
	if kind == "reply" {
		head, tail, warning = replyHead, replyTail, replyFailure
	}
	if failure != "" && len(findings) == 0 {
		return Output{"systemMessage": fmt.Sprintf(warning, failure)}
	}
	if v != nil && v.values["verdict"] == "deny" {
		findings = merge(findings, v, text)
	}
	if len(findings) == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf(reportHead, head, c.model, c.effort)}
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf(reportItem, f.Quote, f.Rule, f.Fix))
	}
	reason := strings.Join(append(lines, tail), "\n")
	if kind == "reply" {
		return Output{"decision": "block", "reason": reason}
	}
	return Output{"hookSpecificOutput": Output{
		"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason,
	}}
}

func Tool(p *object, c config) Output {
	kind, text, findings := toolText(p)
	if text == "" {
		return nil
	}
	return c.check(kind, text, findings)
}

func counterPath(id string) string {
	if id == "" {
		id = "default"
	}
	name := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, id)
	data := os.Getenv("PLUGIN_DATA")
	if data == "" {
		data = filepath.Join(tempDir(), label)
	}
	return filepath.Join(data, "reply-count", name+".count")
}

func Reply(p *object, c config) Output {
	path := counterPath(field(p, "session_id"))
	count := 0
	if truth(p.values["stop_hook_active"]) {
		data, _ := os.ReadFile(path)
		if n, err := strconv.Atoi(strip(string(data))); err == nil {
			count = n
		}
	}
	var out Output
	next := 0
	if text, ok := p.values["last_assistant_message"].(string); ok && hangul(text) {
		if count >= 3 {
			out = Output{"systemMessage": maxRetries}
		} else {
			body, findings := replyText(text)
			out = c.check("reply", body, findings)
			if out["decision"] == "block" {
				next = count + 1
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		panic(err)
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(next)), 0o666); err != nil {
		panic(err)
	}
	return out
}
