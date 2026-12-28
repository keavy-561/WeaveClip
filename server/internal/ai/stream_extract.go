package ai

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// MessageStreamExtractor 从 LLM 流式输出的 JSON 对象中实时增量提取顶层 "message" 字符串字段。
// 即使 LLM 输出的是 JSON（{"message":"...","operations":[...]}），前端也能逐 token 看到自然语言回复，
// 而不会看到 JSON 花括号或 operations 原始代码。正确处理跨 chunk 的转义序列（\n、\"、\uXXXX、UTF-16 代理对）。
type MessageStreamExtractor struct {
	buf     string
	inValue bool
	done    bool
	highSur rune
}

func NewMessageStreamExtractor() *MessageStreamExtractor {
	return &MessageStreamExtractor{}
}

// Push 追加一段 LLM 输出 token，返回当前可安全解码出的回复增量文本（可能为空字符串）。
func (e *MessageStreamExtractor) Push(chunk string) string {
	if e.done || chunk == "" {
		return ""
	}
	e.buf += chunk
	if !e.inValue {
		rest, ok := e.seekMessageValue(e.buf)
		if !ok {
			e.buf = rest
			return ""
		}
		e.buf = rest
		e.inValue = true
	}
	return e.drainString()
}

// seekMessageValue 在缓冲区中寻找 "message" : " 结构。
// 返回 nil 表示仍需等待更多数据；否则返回 key 之后（含起始引号之后）剩余文本。
func (e *MessageStreamExtractor) seekMessageValue(s string) (string, bool) {
	for i := 0; i < len(s); {
		idx := strings.IndexByte(s[i:], '"')
		if idx < 0 {
			if len(s) > 32 {
				return s[len(s)-32:], false
			}
			return s, false
		}
		start := i + idx
		end := findStringEnd(s, start)
		if end < 0 {
			if len(s)-start > 512 {
				return s[len(s)-64:], false
			}
			return s[start:], false
		}
		tok := s[start+1 : end]
		j := end + 1
		for j < len(s) && isSpaceByte(s[j]) {
			j++
		}
		if j >= len(s) {
			return s[start:], false
		}
		if s[j] != ':' {
			// 当前 token 是字符串值：i 跳到该字符串闭合引号之后，保证下次引号一定为起始引号
			i = end + 1
			continue
		}
		// 当前 token 是对象 key，跳过空白定位其值首字符
		j++
		for j < len(s) && isSpaceByte(s[j]) {
			j++
		}
		if j >= len(s) {
			return s[start:], false
		}
		if tok == "message" && s[j] == '"' {
			return s[j+1:], true
		}
		// 非目标 key：若值是字符串则整块跳过其闭合引号；否则从下一个结构位置继续找引号
		if s[j] == '"' {
			vend := findStringEnd(s, j)
			if vend < 0 {
				return s[j:], false
			}
			i = vend + 1
		} else {
			i = j + 1
		}
	}
	return s, false
}

func findStringEnd(s string, startQuote int) int {
	for i := startQuote + 1; i < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] == '"' {
			return i
		}
	}
	return -1
}

func isSpaceByte(b byte) bool { return b == ' ' || b == '\n' || b == '\r' || b == '\t' }

func (e *MessageStreamExtractor) drainString() string {
	var out strings.Builder
	flushRune := func(r rune) {
		if e.highSur != 0 {
			if utf16.IsSurrogate(r) {
				dec := utf16.DecodeRune(e.highSur, r)
				out.WriteRune(dec)
				e.highSur = 0
				return
			}
			out.WriteRune(utf8.RuneError)
			e.highSur = 0
		}
		if utf16.IsSurrogate(r) {
			// 暂存高代理，等待下一段低代理组合；孤立低代理直接替换
			if r >= 0xD800 && r <= 0xDBFF {
				e.highSur = r
				return
			}
			out.WriteRune(utf8.RuneError)
			return
		}
		out.WriteRune(r)
	}

	s := e.buf
	pos := 0
loop:
	for pos < len(s) {
		b := s[pos]
		if b == '"' {
			// 闭合引号：message 字段结束
			e.done = true
			break
		}
		if b != '\\' {
			r, size := utf8.DecodeRuneInString(s[pos:])
			if r == utf8.RuneError && size == 1 {
				// 多字节 UTF-8 字符跨 chunk 尚未完整，保留到下次
				break
			}
			flushRune(r)
			pos += size
			continue
		}
		// 转义序列
		if pos+1 >= len(s) {
			break // 等待下一个字符
		}
		esc := s[pos+1]
		switch esc {
		case '"', '\\', '/':
			flushRune(rune(esc))
			pos += 2
		case 'b':
			flushRune('\b')
			pos += 2
		case 'f':
			flushRune('\f')
			pos += 2
		case 'n':
			flushRune('\n')
			pos += 2
		case 'r':
			flushRune('\r')
			pos += 2
		case 't':
			flushRune('\t')
			pos += 2
		case 'u':
			if pos+6 > len(s) {
				break loop // 等待完整 4 位 hex
			}
			code, err := strconv.ParseUint(s[pos+2:pos+6], 16, 16)
			if err != nil {
				// 非法 hex 跳过该转义块
				pos += 6
				continue
			}
			flushRune(rune(code))
			pos += 6
		default:
			flushRune(rune(esc))
			pos += 2
		}
		continue
	}
	if e.highSur != 0 && (pos >= len(s) || e.done) {
		out.WriteRune(utf8.RuneError)
		e.highSur = 0
	}
	if e.done {
		e.buf = ""
	} else {
		e.buf = s[pos:]
	}
	return out.String()
}
