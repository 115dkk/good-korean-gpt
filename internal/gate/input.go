package gate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 도구 인자는 입력 순서대로 읽는다. 같은 키가 다시 나오면 값만 바꾼다.
type object struct {
	keys   []string
	values map[string]any
}

func decode(data []byte) *object {
	d := json.NewDecoder(strings.NewReader(decodeUTF8(data)))
	d.UseNumber()
	v, err := readValue(d)
	if err != nil {
		return nil
	}
	if _, err = d.Token(); !errors.Is(err, io.EOF) {
		return nil
	}
	o, _ := v.(*object)
	return o
}

func readValue(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := &object{values: make(map[string]any)}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			k := key.(string)
			if _, ok := o.values[k]; !ok {
				o.keys = append(o.keys, k)
			}
			o.values[k], err = readValue(d)
			if err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return o, err
	case json.Delim('['):
		var a []any
		for d.More() {
			v, err := readValue(d)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err = d.Token()
		return a, err
	}
	if number, ok := t.(json.Number); ok {
		s := string(number)
		if strings.ContainsAny(s, ".eE") {
			f, _ := strconv.ParseFloat(s, 64)
			return f, nil
		}
		if s == "-0" {
			return json.Number("0"), nil
		}
	}
	return t, nil
}

// 잘린 UTF-8 글자는 바이트마다가 아니라 글자마다 한 번만 바꾼다.
func decodeUTF8(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	var b strings.Builder
	for len(data) > 0 {
		r, n := utf8.DecodeRune(data)
		if r == utf8.RuneError && n == 1 {
			for n < len(data) && !utf8.FullRune(data[:n+1]) {
				n++
			}
		}
		b.WriteRune(r)
		data = data[n:]
	}
	return b.String()
}

// 표준 입력과 달리 규칙과 판정 파일은 잘못된 바이트를 오류로 알린다.
func decodeError(data []byte) string {
	start := 0
	for start < len(data) {
		r, n := utf8.DecodeRune(data[start:])
		if r == utf8.RuneError && n == 1 {
			break
		}
		start += n
	}
	end := start + 1
	reason := "invalid start byte"
	if data[start] >= 0xc2 && data[start] <= 0xf4 {
		for end < len(data) && !utf8.FullRune(data[start:end+1]) {
			end++
		}
		reason = "invalid continuation byte"
		if end == len(data) {
			reason = "unexpected end of data"
		}
	}
	var raw strings.Builder
	for _, b := range data {
		raw.WriteRune(rune(b))
	}
	return fmt.Sprintf("UnicodeDecodeError('utf-8', b%s, %d, %d, '%s')", quoted(raw.String(), true), start, end, reason)
}

func truth(v any) bool {
	switch x := v.(type) {
	case *object:
		return len(x.keys) != 0
	case []any:
		return len(x) != 0
	case json.Number:
		return x != "0"
	case float64:
		return x != 0
	default:
		return v != nil && v != false && v != ""
	}
}

// str(x or "")와 달리 명령의 목록 원소는 빈 값도 그대로 옮긴다.
func field(o *object, key string) string {
	if v := o.values[key]; truth(v) {
		return pyString(v)
	}
	return ""
}

func pyString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	case json.Number:
		return string(x)
	case float64:
		abs := x
		if abs < 0 {
			abs = -abs
		}
		if abs >= 1e16 || (abs != 0 && abs < 1e-4) {
			s := strconv.FormatFloat(x, 'e', -1, 64)
			return strings.ToLower(strings.TrimPrefix(s, "+"))
		}
		s := strconv.FormatFloat(x, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	case *object:
		parts := make([]string, len(x.keys))
		for i, k := range x.keys {
			parts[i] = repr(k) + ": " + repr(x.values[k])
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case []any:
		parts := make([]string, len(x))
		for i, item := range x {
			parts[i] = repr(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	return "None"
}

func repr(v any) string {
	s, ok := v.(string)
	if !ok {
		return pyString(v)
	}
	return quoted(s, false)
}

func quoted(s string, bytesOnly bool) string {
	quote := '\''
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		quote = '"'
	}
	var b strings.Builder
	b.WriteRune(quote)
	for _, r := range s {
		switch r {
		case quote, '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if unicode.IsPrint(r) && (!bytesOnly || r < 128) {
				b.WriteRune(r)
				continue
			}
			prefix, width := `\x`, 2
			if r > 0xffff {
				prefix, width = `\U`, 8
			} else if r > 0xff {
				prefix, width = `\u`, 4
			}
			digits := strconv.FormatInt(int64(r), 16)
			b.WriteString(prefix + strings.Repeat("0", width-len(digits)) + digits)
		}
	}
	b.WriteRune(quote)
	return b.String()
}
