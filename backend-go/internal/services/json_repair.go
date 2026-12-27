package services

import (
	"encoding/json"
	"fmt"
	"strings"
)

// parseJSONLoose 解析 LLM 返回的 JSON，容忍 markdown 围栏、前后多余文字、
// HTML 正文中未转义的英文双引号以及裸控制字符。
func parseJSONLoose(raw string, target interface{}) error {
	candidate := stripJSONFence(raw)
	if err := json.Unmarshal([]byte(candidate), target); err == nil {
		return nil
	} else {
		firstErr := err
		repaired := repairJSONString(candidate)
		if repaired != candidate {
			if err2 := json.Unmarshal([]byte(repaired), target); err2 == nil {
				return nil
			} else {
				firstErr = err2
			}
		}
		// 最后再用 Decoder 解析首个完整 JSON 对象，容忍尾部残留文字
		dec := json.NewDecoder(strings.NewReader(repaired))
		if err3 := dec.Decode(target); err3 == nil {
			return nil
		}
		return fmt.Errorf("%v (片段: %s)", firstErr, errorContext(candidate, firstErr))
	}
}

// repairJSONString 修复 JSON 字符串内部未转义的裸双引号与控制字符。
// 判断依据：字符串内的 " 只有后面紧跟 , } ] : 或文本结束时才是合法结束引号，
// 否则视为正文中的裸引号并转义为 \"。
func repairJSONString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 64)
	inString := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !inString {
			if ch == '"' {
				inString = true
			}
			b.WriteByte(ch)
			continue
		}
		if escaped {
			escaped = false
			b.WriteByte(ch)
			continue
		}
		switch ch {
		case '\\':
			escaped = true
			b.WriteByte(ch)
		case '"':
			if isJSONStringEnd(s, i) {
				inString = false
				b.WriteByte(ch)
			} else {
				b.WriteString(`\"`)
			}
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if ch < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, ch)
			} else {
				b.WriteByte(ch)
			}
		}
	}
	return b.String()
}

func isJSONStringEnd(s string, i int) bool {
	for j := i + 1; j < len(s); j++ {
		switch s[j] {
		case ' ', '\t', '\n', '\r':
			continue
		case ',', '}', ']', ':':
			return true
		default:
			return false
		}
	}
	return true
}

func errorContext(s string, err error) string {
	type positioner interface{ Offset() int64 }
	start := 0
	if p, ok := err.(positioner); ok {
		start = int(p.Offset()) - 80
		if start < 0 {
			start = 0
		}
	}
	end := start + 160
	if end > len(s) {
		end = len(s)
	}
	if start >= len(s) {
		start = maxInt(0, len(s)-160)
	}
	snippet := s[start:end]
	if len(snippet) > 240 {
		snippet = snippet[:240]
	}
	return strings.ReplaceAll(snippet, "\n", " ")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
