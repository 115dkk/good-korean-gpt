package gate

import (
	"fmt"
	"strconv"
	"strings"
)

func commandText(input any) string {
	switch v := input.(type) {
	case string:
		return v
	case *object:
		for _, k := range []string{"command", "input", "patch"} {
			switch x := v.values[k].(type) {
			case string:
				return x
			case []any:
				parts := make([]string, len(x))
				for i, p := range x {
					parts[i] = pyString(p)
				}
				return strings.Join(parts, " ")
			}
		}
	}
	return ""
}

func stringsIn(v any, key string, visit func(string, string)) {
	switch x := v.(type) {
	case string:
		visit(key, x)
	case *object:
		if key != "" {
			key += "."
		}
		for _, k := range x.keys {
			stringsIn(x.values[k], key+k, visit)
		}
	case []any:
		for i, elem := range x {
			stringsIn(elem, key+"["+strconv.Itoa(i)+"]", visit)
		}
	}
}

// 패치에서 뺀 줄과 문맥 줄도 거리를 셀 때는 한 줄로 친다.
func nearLines(lines []string) []string {
	const context = 3
	var out []string
	next := 0
	for i, line := range lines {
		if hangul(line) {
			for next = max(next, i-context); next < min(len(lines), i+context+1); next++ {
				if strip(lines[next]) != "" {
					out = append(out, lines[next])
				}
			}
		}
	}
	return out
}

func patchFiles(patch string, visit func(string, []string)) {
	var path string
	var lines []string
	active := false
	for _, line := range splitLines(patch) {
		switch {
		case strings.HasPrefix(line, "*** Move to: "), line == "*** End of File":
			continue
		case strings.HasPrefix(line, "*** "):
			if active {
				visit(path, lines)
			}
			lines, active = nil, false
			for _, prefix := range []string{"*** Add File: ", "*** Update File: "} {
				if p, ok := strings.CutPrefix(line, prefix); ok && p != "" {
					path, active = strip(p), true
					break
				}
			}
		case active:
			if added, ok := strings.CutPrefix(line, "+"); ok {
				lines = append(lines, added)
			} else {
				lines = append(lines, "")
			}
		}
	}
	if active {
		visit(path, lines)
	}
}

func toolText(p *object) (string, string, []finding) {
	name, input := field(p, "tool_name"), p.values["tool_input"]
	var blocks []string
	var findings []finding
	add := func(title string, picked []string) {
		if len(picked) == 0 {
			return
		}
		blocks = append(blocks, title+"\n"+strings.Join(picked, "\n"))
		findings = append(findings, dashFindings(picked)...)
	}
	kind := "tool"
	switch name {
	case "apply_patch", "Edit", "Write":
		kind = "patch"
		cwd := field(p, "cwd")
		patchFiles(commandText(input), func(path string, lines []string) {
			if picked := nearLines(lines); len(picked) > 0 && !skippedPath(path, cwd) {
				add("File: "+path, picked)
			}
		})
	case "Bash":
		kind = "shell"
		add("Shell command", nearLines(splitLines(commandText(input))))
	default:
		stringsIn(input, "", func(key, s string) {
			if key == "" {
				key = "(value)"
			}
			add(fmt.Sprintf("Tool %s, argument %s", name, key), nearLines(splitLines(s)))
		})
	}
	return kind, strings.Join(blocks, "\n\n"), findings
}
