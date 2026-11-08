package main

// 构造性 JSON 重建器（sanitizeAIJSON）。
//
// 背景：DeepSeek json_object 模式在超长输出（16K-50K 字符/批）下仍会产出
// 格式漂移的 JSON（裸换行、孤立反斜杠、中文标点作分隔符、逗号错位、
// 结构位置杂散文本等）。历史方案是在 AI 原文上"打补丁"（枚举修复 +
// 报错偏移迭代修补），但错误形态空间无限，每修一种变体模型就换一种
// 新的畸形方式（2026-08-16 一天内出现 5 种变体），修补路线无法收敛。
//
// 本方案彻底换思路：不再修复原文，而是从原文中"提取语义、重新构造"
// 合法 JSON。字符串感知的有限状态机单趟 O(n) 扫描，输出只包含合法
// token 流 —— 输出合法性由构造过程保证，与输入错误形态无关：
//   - 结构态：只放行 {}[],:" 与空白；裸 true/false/null/数字按值收集
//     （后随 ':' 的裸词自动包引号成 key）；其余任何字符一律丢弃。
//   - 字符串态：裸控制字符转义；非法转义序列修正；未转义内嵌引号按
//     "后继字符启发式"（后继 : , } ] 之一才视为字符串结束）判定。
//   - 结构补全：key 后缺 ':' 自动补；value 后缺 ',' 自动补；空值补
//     null；尾部悬挂 ',' 修剪；未闭合字符串/括号补齐；多余闭合符丢弃。

import (
	"fmt"
	"strings"
)

// sanitizeAIJSON 从 AI 输出文本中提取并重建语法合法的 JSON。
// 输入无 JSON 骨架（找不到 '{' 或 '['）时原样返回，交由上层报错处理。
func sanitizeAIJSON(text string) string {
	s := strings.TrimSpace(stripJSONMarkdownFence(text))

	start := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '{' || s[i] == '[' {
			start = i
			break
		}
	}
	if start < 0 {
		return text
	}

	b := &jsonRebuilder{src: s}
	b.run(start)
	// 根值闭合后的尾部杂散内容（AI 补的总结文字、多余 JSON 片段）直接截断
	return b.result()
}

// jsonRebuilder 扫描器主体：持有输出缓冲与状态。
type jsonRebuilder struct {
	src  string
	out  []byte
	stack []byte // 未闭合的开括号栈

	inString     bool // 当前处于字符串内
	escape       bool // 字符串内：上一字符是待定反斜杠
	stringIsKey  bool // 当前/刚结束的字符串是 key 候选（对象内、前驱是 { 或 ,）
	rootClosed   bool // 根值已完整闭合（后续内容截断）
	lastTok      byte // 最后输出的有效 token：0 '{' '[' '}' ']' ',' ':' '"' 'L'(字面量)
}

func (b *jsonRebuilder) run(start int) {
	s, n := b.src, len(b.src)
	for i := start; i < n; {
		if b.rootClosed {
			break // 根值后的杂散尾巴截断
		}
		c := s[i]

		if b.inString {
			i = b.scanStringChar(i)
			continue
		}

		// 结构态多字节标点归一：、，→ 逗号；：→ 冒号；“ → 字符串开始
		if c >= 0x80 {
			if strings.HasPrefix(s[i:], "、") || strings.HasPrefix(s[i:], "，") {
				b.handleComma()
				i += 3
				continue
			}
			if strings.HasPrefix(s[i:], "：") {
				b.handleColon()
				i += 3
				continue
			}
			if strings.HasPrefix(s[i:], "“") {
				b.beginString()
				i += 3
				continue
			}
		}

		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++ // 结构态空白丢弃

		case c == '"':
			b.beginString()
			i++

		case c == '{' || c == '[':
			b.ensureBeforeValue()
			b.out = append(b.out, c)
			b.stack = append(b.stack, c)
			b.lastTok = c
			i++

		case c == '}' || c == ']':
			i = b.closeBracket(i)

		case c == ',':
			b.handleComma()
			i++

		case c == ':':
			b.handleColon()
			i++

		default:
			i = b.scanBareToken(i)
		}
	}

	// 字符串未闭合：补 '"'（悬挂反斜杠未输出，天然安全）
	if b.inString {
		b.out = append(b.out, '"')
		b.lastTok = '"'
	}
	b.resolvePendingKey()
	b.trimDangling()
	for len(b.stack) > 0 {
		b.out = append(b.out, closeOf(b.stack[len(b.stack)-1]))
		b.stack = b.stack[:len(b.stack)-1]
	}
}

// ── 字符串态处理：返回消费后的新下标 ──

func (b *jsonRebuilder) scanStringChar(i int) int {
	s := b.src
	c := s[i]

	if b.escape {
		// 上一字符是 '\'，本字符决定转义合法性
		switch c {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
			b.out = append(b.out, '\\', c)
		case 'u':
			if i+4 < len(s) && isHex4(s[i+1:i+5]) {
				b.out = append(b.out, '\\', 'u')
				b.out = append(b.out, s[i+1:i+5]...)
				return i + 5
			}
			b.out = append(b.out, 'u') // 非法 \u：丢弃反斜杠，'u' 当内容
		default:
			// 非法转义（含 \+裸换行、\+顿号等）：丢弃 '\'，本字符按内容处理
			b.appendStringContentChar(c)
		}
		b.escape = false
		return i + 1
	}

	if c == '\\' {
		b.escape = true // 暂不输出，待下一字符判定
		return i + 1
	}
	// 弯引号闭合（”）：结束字符串（弯引号成对使用，无需启发式）
	if c == 0xE2 && strings.HasPrefix(b.src[i:], "”") {
		b.out = append(b.out, '"')
		b.inString = false
		b.lastTok = '"'
		return i + 3
	}
	if c == '"' {
		// 字符串结束启发式：下一非空白字符是 : , } ] 之一才结束
		j := i + 1
		for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
			j++
		}
		if j >= len(s) || s[j] == ':' || s[j] == ',' || s[j] == '}' || s[j] == ']' {
			b.out = append(b.out, '"')
			b.inString = false
			b.lastTok = '"'
			return i + 1
		}
		b.out = append(b.out, '\\', '"') // 内容中的未转义引号：转义保留
		return i + 1
	}
	b.appendStringContentChar(c)
	return i + 1
}

// appendStringContentChar 输出字符串内的内容字符（控制字符自动转义）。
func (b *jsonRebuilder) appendStringContentChar(c byte) {
	switch {
	case c == '\n':
		b.out = append(b.out, '\\', 'n')
	case c == '\r':
		b.out = append(b.out, '\\', 'r')
	case c == '\t':
		b.out = append(b.out, '\\', 't')
	case c < 0x20:
		b.out = append(b.out, []byte(fmt.Sprintf(`\u%04x`, c))...)
	default:
		b.out = append(b.out, c)
	}
}

// ── 结构态处理 ──

// beginString 进入字符串：按上下文判断 key 候选并补缺失的结构符。
func (b *jsonRebuilder) beginString() {
	b.ensureBeforeValue()
	// key 候选：对象上下文（栈顶 '{'）且前驱是 { 或 ,（或开头）
	top := byte(0)
	if len(b.stack) > 0 {
		top = b.stack[len(b.stack)-1]
	}
	b.stringIsKey = top == '{' && (b.lastTok == '{' || b.lastTok == ',')
	b.out = append(b.out, '"')
	b.inString = true
}

// atObjectKeyPosition 判断当前裸标题 token 是否处于对象 key 位置：
// 栈顶为 '{' 且前驱为 '{' 或 ','（与 beginString 的 key 候选判定一致）。
func (b *jsonRebuilder) atObjectKeyPosition() bool {
	if len(b.stack) == 0 || b.stack[len(b.stack)-1] != '{' {
		return false
	}
	return b.lastTok == '{' || b.lastTok == ','
}

// ensureBeforeValue 在输出新的 key/value 起始 token 前补缺失的结构符。
// key 候选后直接跟新值（缺 ':'）→ 补 ':'；前值已结束（缺 ','）→ 补 ','。
func (b *jsonRebuilder) ensureBeforeValue() {
	if b.stringIsKey {
		b.stringIsKey = false
		b.out = append(b.out, ':')
		b.lastTok = ':'
		return
	}
	switch b.lastTok {
	case '"', '}', ']', 'L':
		// 前一个值已结束，需要逗号分隔
		b.out = append(b.out, ',')
		b.lastTok = ','
	}
}

// resolvePendingKey 处理悬挂的 key 候选：key 后无 ':' 无值，直接遇 , 或闭合。
// 补 ":null" 保持结构合法（{"a", → "a":null, ；{"a"} → "a":null}）。
func (b *jsonRebuilder) resolvePendingKey() {
	if !b.stringIsKey {
		return
	}
	b.stringIsKey = false
	b.out = append(b.out, ':', 'n', 'u', 'l', 'l')
	b.lastTok = 'L'
}

// handleComma 处理结构态逗号。
func (b *jsonRebuilder) handleComma() {
	b.resolvePendingKey() // {"a", → "a":null,
	switch b.lastTok {
	case '"', '}', ']', 'L':
		b.out = append(b.out, ',')
		b.lastTok = ','
	}
	// lastTok ∈ {0 '{' '[' ',' ':'}：位置非法，丢弃
}

// handleColon 处理结构态冒号。
func (b *jsonRebuilder) handleColon() {
	if b.stringIsKey {
		b.stringIsKey = false
		b.out = append(b.out, ':')
		b.lastTok = ':'
	}
	// 非 key 后的冒号：丢弃
}

// closeBracket 处理闭合括号：返回消费后的新下标。
func (b *jsonRebuilder) closeBracket(i int) int {
	c := b.src[i]
	want := byte('}')
	if c == ']' {
		want = ']'
	}

	if b.inString { // 理论不可达（字符串态在 scanStringChar 消费）
		return i + 1
	}

	// 栈空：多余闭合符，丢弃
	if len(b.stack) == 0 {
		return i + 1
	}

	// 弹出不匹配的栈顶（AI 漏写闭合符），补齐后再处理当前括号。
	// 注意：栈存开括号，须与其配对闭括号 closeOf(top) 比较
	for len(b.stack) > 0 && closeOf(b.stack[len(b.stack)-1]) != want {
		top := b.stack[len(b.stack)-1]
		b.finishValueBeforeClose()
		b.out = append(b.out, closeOf(top))
		b.stack = b.stack[:len(b.stack)-1]
	}
	if len(b.stack) == 0 {
		return i + 1 // 漏闭合导致栈提前弹空：当前闭合符丢弃（栈内容已补齐输出）
	}

	b.finishValueBeforeClose()
	b.out = append(b.out, c)
	b.stack = b.stack[:len(b.stack)-1]
	b.lastTok = c
	b.stringIsKey = false
	if len(b.stack) == 0 {
		b.rootClosed = true // 根值完整闭合
	}
	return i + 1
}

// finishValueBeforeClose 闭合前的值收尾：悬挂 key 补 null、':' 后空值补 null、末尾 ',' 修剪。
func (b *jsonRebuilder) finishValueBeforeClose() {
	if b.stringIsKey {
		b.resolvePendingKey()
		return
	}
	if b.lastTok == ':' { // {"a":} → {"a":null}
		b.out = append(b.out, 'n', 'u', 'l', 'l')
		b.lastTok = 'L'
		return
	}
	b.trimDangling()
}

// trimDangling 修剪输出末尾悬挂的 ','。
func (b *jsonRebuilder) trimDangling() {
	if len(b.out) > 0 && b.out[len(b.out)-1] == ',' {
		b.out = b.out[:len(b.out)-1]
		if b.lastTok == ',' {
			b.lastTok = 0
		}
	}
}

// scanBareToken 处理结构态的非结构字符：裸字面量 / 裸 key / 杂散内容。
// 返回消费后的新下标。
func (b *jsonRebuilder) scanBareToken(i int) int {
	s, n := b.src, len(b.src)
	c := s[i]

	// 字母开头：词（true/false/null/裸 key/杂散英文词）
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
		j := i
		for j < n && isWordByte(s[j]) {
			j++
		}
		word := s[i:j]

		// 前瞻：下一个非空白字符
		k := j
		for k < n && (s[k] == ' ' || s[k] == '\t' || s[k] == '\n' || s[k] == '\r') {
			k++
		}

		switch {
		case k < n && s[k] == ':':
			// 裸 key：包引号成字符串 key
			b.ensureBeforeValue()
			b.out = append(b.out, '"')
			b.out = append(b.out, word...)
			b.out = append(b.out, '"')
			b.lastTok = '"'
			b.stringIsKey = true
			return j
		case word == "true" || word == "false" || word == "null":
			b.ensureBeforeValue()
			b.out = append(b.out, word...)
			b.lastTok = 'L'
			return j
		default:
			// 结构位置杂散英文词（如 \n 清洗残留的孤立 n）：丢弃
			return j
		}
	}

	// 数字/-/+ 开头：数字字面量（连续收集后严格校验，1.5/-3/e 记法一体收集）
	if c == '-' || c == '+' || (c >= '0' && c <= '9') {
		j := i
		for j < n && isNumByte(s[j]) {
			j++
		}
		lit := s[i:j]
		if isNumericLiteral(lit) {
			// 对象 key 位置的裸数字（AI 用 {1: "xxx"} 编号 key）→ 包引号成字符串 key，
			// 否则重建结果会变成 {..., 1 "xxx"}，Go 解析报
			// "invalid character '1' looking for beginning of object key string"。
			if b.atObjectKeyPosition() {
				b.out = append(b.out, '"')
				b.out = append(b.out, lit...)
				b.out = append(b.out, '"')
				b.lastTok = '"'
				b.stringIsKey = true
			} else {
				b.ensureBeforeValue()
				b.out = append(b.out, lit...)
				b.lastTok = 'L'
			}
		}
		// 形如 "-abc" "1.2.3" 的杂散：丢弃
		return j
	}

	// 其余（孤立 '\'、多字节中文/标点、杂散符号）：逐字节丢弃
	// 多字节 UTF-8 逐字节丢弃不会产生残缺输出（字节全部跳过）
	return i + 1
}

// ── 结果 ──

func (b *jsonRebuilder) result() string {
	return string(b.out)
}

// ── 辅助 ──

// stripJSONMarkdownFence 剥离 ```json ... ``` / ``` ... ``` 围栏。
func stripJSONMarkdownFence(text string) string {
	s := strings.TrimSpace(text)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if idx := strings.Index(s, "\n"); idx >= 0 {
		s = strings.TrimSpace(s[idx+1:])
	}
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	return strings.TrimSpace(s)
}

func closeOf(open byte) byte {
	if open == '{' {
		return '}'
	}
	return ']'
}

func isWordByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
}

func isNumByte(c byte) bool {
	return (c >= '0' && c <= '9') || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-'
}

// isNumericLiteral 判断裸数字字面量是否为合法 JSON number。
func isNumericLiteral(w string) bool {
	if w == "" {
		return false
	}
	i := 0
	if w[i] == '-' || w[i] == '+' {
		i++
	}
	if i >= len(w) || w[i] < '0' || w[i] > '9' {
		return false // 无整数部分（如 ".5" "-."）非法
	}
	for i < len(w) && w[i] >= '0' && w[i] <= '9' {
		i++
	}
	if i < len(w) && w[i] == '.' {
		i++
		if i >= len(w) || w[i] < '0' || w[i] > '9' {
			return false
		}
		for i < len(w) && w[i] >= '0' && w[i] <= '9' {
			i++
		}
	}
	if i < len(w) && (w[i] == 'e' || w[i] == 'E') {
		i++
		if i < len(w) && (w[i] == '+' || w[i] == '-') {
			i++
		}
		if i >= len(w) || w[i] < '0' || w[i] > '9' {
			return false
		}
		for i < len(w) && w[i] >= '0' && w[i] <= '9' {
			i++
		}
	}
	return i == len(w)
}

func isHex4(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return len(s) == 4
}
