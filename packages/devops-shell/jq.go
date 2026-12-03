package main

// A jq subset for the JSON the lab prints (kubectl -o json, docker inspect,
// helm -o json). Objects keep their input key order, as jq does, so the
// output looks like the real tool's. Evaluation streams values through
// callbacks and is bounded by its own budget and the lab's output limit.
import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---- values

type jqObject struct {
	keys []string
	vals map[string]any
}

func jqNewObject() *jqObject { return &jqObject{vals: map[string]any{}} }

func (o *jqObject) get(k string) (any, bool) { v, ok := o.vals[k]; return v, ok }

func (o *jqObject) set(k string, v any) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

func (o *jqObject) clone() *jqObject {
	c := &jqObject{keys: append([]string(nil), o.keys...), vals: make(map[string]any, len(o.vals))}
	for k, v := range o.vals {
		c.vals[k] = v
	}
	return c
}

func (o *jqObject) del(k string) {
	if _, ok := o.vals[k]; !ok {
		return
	}
	delete(o.vals, k)
	for i, x := range o.keys {
		if x == k {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			break
		}
	}
}

func (o *jqObject) sortedKeys() []string {
	keys := append([]string(nil), o.keys...)
	sort.Strings(keys)
	return keys
}

type jqError struct{ value any }

func (e *jqError) Error() string {
	if s, ok := e.value.(string); ok {
		return s
	}
	return jqText(e.value) + " (not a string)"
}

func jqErr(format string, args ...any) error { return &jqError{fmt.Sprintf(format, args...)} }

// jqStop ends a stream early (first, limit) without being an error.
var jqStop = errors.New("jq stop")

func jqType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case *jqObject:
		return "object"
	}
	return "null"
}

// jqDesc is how jq names a value in an error: its type and a short preview.
func jqDesc(v any) string {
	text := jqText(v)
	if len(text) > 11 {
		text = text[:10] + "..."
	}
	return jqType(v) + " (" + text + ")"
}

func jqTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	}
	return true
}

func jqOrder(v any) int {
	switch x := v.(type) {
	case nil:
		return 0
	case bool:
		if x {
			return 2
		}
		return 1
	case float64:
		return 3
	case string:
		return 4
	case []any:
		return 5
	}
	return 6
}

// jqCompare orders values the way jq sorts them: null, false, true,
// numbers, strings, arrays, objects.
func jqCompare(a, b any) int {
	oa, ob := jqOrder(a), jqOrder(b)
	if oa != ob {
		return oa - ob
	}
	switch x := a.(type) {
	case float64:
		y := b.(float64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	case string:
		return strings.Compare(x, b.(string))
	case []any:
		y := b.([]any)
		for i := 0; i < len(x) && i < len(y); i++ {
			if c := jqCompare(x[i], y[i]); c != 0 {
				return c
			}
		}
		return len(x) - len(y)
	case *jqObject:
		y := b.(*jqObject)
		ka, kb := x.sortedKeys(), y.sortedKeys()
		if c := jqCompare(jqStrings(ka), jqStrings(kb)); c != 0 {
			return c
		}
		for _, k := range ka {
			if c := jqCompare(x.vals[k], y.vals[k]); c != 0 {
				return c
			}
		}
	}
	return 0
}

func jqStrings(xs []string) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

// ---- JSON in and out

// jqDecodeAll reads every JSON value in data, keeping object key order.
func jqDecodeAll(data string) ([]any, error) {
	dec := json.NewDecoder(strings.NewReader(data))
	dec.UseNumber()
	var out []any
	for {
		v, err := jqDecode(dec)
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out = append(out, v)
	}
}

func jqDecode(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := jqNewObject()
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return nil, err
				}
				k, _ := kt.(string)
				v, err := jqDecode(dec)
				if err != nil {
					return nil, err
				}
				obj.set(k, v)
			}
			_, err := dec.Token()
			return obj, err
		case '[':
			arr := []any{}
			for dec.More() {
				v, err := jqDecode(dec)
				if err != nil {
					return nil, err
				}
				arr = append(arr, v)
			}
			_, err := dec.Token()
			return arr, err
		}
		return nil, fmt.Errorf("unexpected %v", t)
	case json.Number:
		f, err := t.Float64()
		return f, err
	}
	return tok, nil
}

// jqFromGo converts decoded Go values (YAML documents) to jq values; maps
// have no order, so their keys are sorted.
func jqFromGo(v any) any {
	switch x := v.(type) {
	case map[string]any:
		o := jqNewObject()
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			o.set(k, jqFromGo(x[k]))
		}
		return o
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jqFromGo(e)
		}
		return out
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case float64, string, bool, nil:
		return x
	}
	return fmt.Sprint(v)
}

// jqToGo is the reverse, for the YAML printer.
func jqToGo(v any) any {
	switch x := v.(type) {
	case *jqObject:
		m := map[string]any{}
		for _, k := range x.keys {
			m[k] = jqToGo(x.vals[k])
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jqToGo(e)
		}
		return out
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return int(x)
		}
	}
	return v
}

func jqNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return "null"
	case math.IsInf(f, 1):
		return "1.7976931348623157e+308"
	case math.IsInf(f, -1):
		return "-1.7976931348623157e+308"
	case f == math.Trunc(f) && math.Abs(f) < 1e17:
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'g', 17, 64)
}

func jqQuote(s string, ascii bool) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			switch {
			case r < 0x20 || r == 0x7f:
				fmt.Fprintf(&b, `\u%04x`, r)
			case ascii && r > 0x7e:
				if r > 0xffff {
					r1, r2 := utf16Pair(r)
					fmt.Fprintf(&b, `\u%04x\u%04x`, r1, r2)
				} else {
					fmt.Fprintf(&b, `\u%04x`, r)
				}
			default:
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func utf16Pair(r rune) (rune, rune) {
	r -= 0x10000
	return 0xd800 + (r>>10)&0x3ff, 0xdc00 + r&0x3ff
}

type jqStyle struct {
	indent      string
	sortKeys    bool
	ascii, wrap bool
}

// jqText is compact JSON, as tojson and error messages print it.
func jqText(v any) string {
	var b strings.Builder
	jqWrite(&b, v, jqStyle{}, 0)
	return b.String()
}

func jqWrite(b *strings.Builder, v any, st jqStyle, level int) {
	newline := func(l int) {
		if st.indent != "" {
			b.WriteByte('\n')
			b.WriteString(strings.Repeat(st.indent, l))
		}
	}
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case float64:
		b.WriteString(jqNumber(x))
	case string:
		b.WriteString(jqQuote(x, st.ascii))
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			newline(level + 1)
			jqWrite(b, e, st, level+1)
		}
		newline(level)
		b.WriteByte(']')
	case *jqObject:
		if len(x.keys) == 0 {
			b.WriteString("{}")
			return
		}
		keys := x.keys
		if st.sortKeys {
			keys = x.sortedKeys()
		}
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			newline(level + 1)
			b.WriteString(jqQuote(k, st.ascii))
			b.WriteByte(':')
			if st.indent != "" {
				b.WriteByte(' ')
			}
			jqWrite(b, x.vals[k], st, level+1)
		}
		newline(level)
		b.WriteByte('}')
	}
}

// ---- lexer

type jqTok struct {
	kind  string // punct, ident, field, var, num, str, format, keyword, eof
	text  string
	num   float64
	parts []jqStrPart
}

type jqStrPart struct {
	lit  string
	expr *jqNode
}

var jqKeywords = map[string]bool{"if": true, "then": true, "elif": true, "else": true, "end": true, "and": true, "or": true, "reduce": true, "foreach": true, "as": true, "try": true, "catch": true, "def": true, "label": true, "import": true, "include": true, "__loc__": true}

func jqIdentStart(c byte) bool { return c == '_' || unicode.IsLetter(rune(c)) }
func jqIdentChar(c byte) bool  { return jqIdentStart(c) || (c >= '0' && c <= '9') }

func jqLex(src string) ([]jqTok, error) {
	var toks []jqTok
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '"':
			parts, n, err := jqLexString(src[i:])
			if err != nil {
				return nil, err
			}
			toks = append(toks, jqTok{kind: "str", parts: parts})
			i += n
		case c == '.' && i+1 < len(src) && jqIdentStart(src[i+1]):
			j := i + 1
			for j < len(src) && jqIdentChar(src[j]) {
				j++
			}
			toks = append(toks, jqTok{kind: "field", text: src[i+1 : j]})
			i = j
		case c == '$' && i+1 < len(src) && jqIdentStart(src[i+1]):
			j := i + 1
			for j < len(src) && jqIdentChar(src[j]) {
				j++
			}
			toks = append(toks, jqTok{kind: "var", text: src[i+1 : j]})
			i = j
		case c == '@' && i+1 < len(src) && jqIdentStart(src[i+1]):
			j := i + 1
			for j < len(src) && jqIdentChar(src[j]) {
				j++
			}
			toks = append(toks, jqTok{kind: "format", text: src[i+1 : j]})
			i = j
		case c >= '0' && c <= '9' || (c == '.' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9'):
			j := i
			for j < len(src) && (src[j] >= '0' && src[j] <= '9' || src[j] == '.') {
				j++
			}
			if j < len(src) && (src[j] == 'e' || src[j] == 'E') {
				j++
				if j < len(src) && (src[j] == '+' || src[j] == '-') {
					j++
				}
				for j < len(src) && src[j] >= '0' && src[j] <= '9' {
					j++
				}
			}
			f, err := strconv.ParseFloat(src[i:j], 64)
			if err != nil {
				return nil, fmt.Errorf("invalid number %s", src[i:j])
			}
			toks = append(toks, jqTok{kind: "num", num: f, text: src[i:j]})
			i = j
		case jqIdentStart(c):
			j := i
			for j < len(src) && (jqIdentChar(src[j]) || (src[j] == ':' && j+1 < len(src) && src[j+1] == ':')) {
				if src[j] == ':' {
					j++
				}
				j++
			}
			word := src[i:j]
			kind := "ident"
			if jqKeywords[word] {
				kind = "keyword"
			}
			toks = append(toks, jqTok{kind: kind, text: word})
			i = j
		default:
			for _, p := range []string{"?//", "|=", "+=", "-=", "*=", "/=", "%=", "//=", "==", "!=", "<=", ">=", "//", "..", "|", ",", ".", "[", "]", "{", "}", "(", ")", ":", ";", "=", "<", ">", "+", "-", "*", "/", "%", "?"} {
				if strings.HasPrefix(src[i:], p) {
					toks = append(toks, jqTok{kind: "punct", text: p})
					i += len(p)
					goto next
				}
			}
			return nil, fmt.Errorf("syntax error, unexpected INVALID_CHARACTER '%c'", c)
		next:
		}
	}
	return append(toks, jqTok{kind: "eof"}), nil
}

// jqLexString reads a string literal with escapes and \(...) interpolation.
func jqLexString(src string) ([]jqStrPart, int, error) {
	var parts []jqStrPart
	var lit strings.Builder
	i := 1
	for i < len(src) {
		c := src[i]
		switch c {
		case '"':
			if lit.Len() > 0 || len(parts) == 0 {
				parts = append(parts, jqStrPart{lit: lit.String()})
			}
			return parts, i + 1, nil
		case '\\':
			if i+1 >= len(src) {
				return nil, 0, errors.New("unterminated string")
			}
			e := src[i+1]
			switch e {
			case 'n':
				lit.WriteByte('\n')
			case 't':
				lit.WriteByte('\t')
			case 'r':
				lit.WriteByte('\r')
			case 'b':
				lit.WriteByte('\b')
			case 'f':
				lit.WriteByte('\f')
			case '"', '\\', '/':
				lit.WriteByte(e)
			case 'u':
				if i+6 > len(src) {
					return nil, 0, errors.New("invalid \\u escape")
				}
				n, err := strconv.ParseUint(src[i+2:i+6], 16, 32)
				if err != nil {
					return nil, 0, errors.New("invalid \\u escape")
				}
				lit.WriteRune(rune(n))
				i += 4
			case '(':
				depth, j := 1, i+2
				for j < len(src) && depth > 0 {
					switch src[j] {
					case '(':
						depth++
					case ')':
						depth--
					case '"':
						_, n, err := jqLexString(src[j:])
						if err != nil {
							return nil, 0, err
						}
						j += n - 1
					}
					j++
				}
				if depth != 0 {
					return nil, 0, errors.New("unterminated string interpolation")
				}
				expr, err := jqParse(src[i+2 : j-1])
				if err != nil {
					return nil, 0, err
				}
				if lit.Len() > 0 {
					parts = append(parts, jqStrPart{lit: lit.String()})
					lit.Reset()
				}
				parts = append(parts, jqStrPart{expr: expr})
				i = j
				continue
			default:
				return nil, 0, fmt.Errorf("invalid escape \\%c", e)
			}
			i += 2
		default:
			lit.WriteByte(c)
			i++
		}
	}
	return nil, 0, errors.New("syntax error, unterminated string literal")
}

// ---- parser

type jqNode struct {
	op    string
	name  string
	val   any
	a, b  *jqNode
	c     *jqNode
	args  []*jqNode
	parts []jqStrPart
	obj   []jqEntry
}

type jqEntry struct {
	key   *jqNode // nil when keyName is set
	name  string
	value *jqNode
}

type jqParser struct {
	toks []jqTok
	i    int
}

func jqParse(src string) (*jqNode, error) {
	toks, err := jqLex(src)
	if err != nil {
		return nil, err
	}
	p := &jqParser{toks: toks}
	if p.peek().kind == "eof" {
		return &jqNode{op: "identity"}, nil
	}
	n, err := p.pipe()
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != "eof" {
		return nil, fmt.Errorf("syntax error, unexpected %s", jqTokText(t))
	}
	return n, nil
}

func jqTokText(t jqTok) string {
	switch t.kind {
	case "eof":
		return "end of file"
	case "str":
		return "QQSTRING_START"
	case "field":
		return "FIELD ." + t.text
	case "var":
		return "$" + t.text
	}
	return "'" + t.text + "'"
}

func (p *jqParser) peek() jqTok { return p.toks[p.i] }
func (p *jqParser) next() jqTok { t := p.toks[p.i]; p.i++; return t }
func (p *jqParser) is(kind, text string) bool {
	t := p.peek()
	return t.kind == kind && t.text == text
}
func (p *jqParser) accept(kind, text string) bool {
	if p.is(kind, text) {
		p.i++
		return true
	}
	return false
}
func (p *jqParser) expect(kind, text string) error {
	if !p.accept(kind, text) {
		return fmt.Errorf("syntax error, unexpected %s, expecting '%s'", jqTokText(p.peek()), text)
	}
	return nil
}

// pipe: comma ('|' pipe)*, with "E as $x | body" bindings and defs refused.
func (p *jqParser) pipe() (*jqNode, error) {
	if p.is("keyword", "def") {
		return nil, errors.New("function definitions (def) are not available in the lab's jq")
	}
	left, err := p.comma()
	if err != nil {
		return nil, err
	}
	if p.accept("keyword", "as") {
		v := p.next()
		if v.kind != "var" {
			return nil, errors.New("syntax error: only $name bindings are available in the lab's jq")
		}
		if err := p.expect("punct", "|"); err != nil {
			return nil, err
		}
		body, err := p.pipe()
		if err != nil {
			return nil, err
		}
		return &jqNode{op: "as", name: v.text, a: left, b: body}, nil
	}
	if p.accept("punct", "|") {
		right, err := p.pipe()
		if err != nil {
			return nil, err
		}
		return &jqNode{op: "pipe", a: left, b: right}, nil
	}
	return left, nil
}

func (p *jqParser) comma() (*jqNode, error) {
	left, err := p.alternative()
	if err != nil {
		return nil, err
	}
	for p.accept("punct", ",") {
		right, err := p.alternative()
		if err != nil {
			return nil, err
		}
		left = &jqNode{op: "comma", a: left, b: right}
	}
	return left, nil
}

// alternative: assignment-level and '//' (right associative).
func (p *jqParser) alternative() (*jqNode, error) {
	left, err := p.or()
	if err != nil {
		return nil, err
	}
	for _, op := range []string{"=", "|=", "+=", "-=", "*=", "/=", "%=", "//="} {
		if p.accept("punct", op) {
			right, err := p.alternative()
			if err != nil {
				return nil, err
			}
			return &jqNode{op: "assign", name: op, a: left, b: right}, nil
		}
	}
	if p.accept("punct", "//") {
		right, err := p.alternative()
		if err != nil {
			return nil, err
		}
		return &jqNode{op: "alt", a: left, b: right}, nil
	}
	return left, nil
}

func (p *jqParser) or() (*jqNode, error) {
	left, err := p.and()
	if err != nil {
		return nil, err
	}
	for p.accept("keyword", "or") {
		right, err := p.and()
		if err != nil {
			return nil, err
		}
		left = &jqNode{op: "or", a: left, b: right}
	}
	return left, nil
}

func (p *jqParser) and() (*jqNode, error) {
	left, err := p.compare()
	if err != nil {
		return nil, err
	}
	for p.accept("keyword", "and") {
		right, err := p.compare()
		if err != nil {
			return nil, err
		}
		left = &jqNode{op: "and", a: left, b: right}
	}
	return left, nil
}

func (p *jqParser) compare() (*jqNode, error) {
	left, err := p.additive()
	if err != nil {
		return nil, err
	}
	for _, op := range []string{"==", "!=", "<=", ">=", "<", ">"} {
		if p.accept("punct", op) {
			right, err := p.additive()
			if err != nil {
				return nil, err
			}
			return &jqNode{op: "binop", name: op, a: left, b: right}, nil
		}
	}
	return left, nil
}

func (p *jqParser) additive() (*jqNode, error) {
	left, err := p.multiplicative()
	if err != nil {
		return nil, err
	}
	for p.is("punct", "+") || p.is("punct", "-") {
		op := p.next().text
		right, err := p.multiplicative()
		if err != nil {
			return nil, err
		}
		left = &jqNode{op: "binop", name: op, a: left, b: right}
	}
	return left, nil
}

func (p *jqParser) multiplicative() (*jqNode, error) {
	left, err := p.unary()
	if err != nil {
		return nil, err
	}
	for p.is("punct", "*") || p.is("punct", "/") || p.is("punct", "%") {
		op := p.next().text
		right, err := p.unary()
		if err != nil {
			return nil, err
		}
		left = &jqNode{op: "binop", name: op, a: left, b: right}
	}
	return left, nil
}

func (p *jqParser) unary() (*jqNode, error) {
	if p.accept("punct", "-") {
		x, err := p.postfix()
		if err != nil {
			return nil, err
		}
		return &jqNode{op: "neg", a: x}, nil
	}
	return p.postfix()
}

// postfix: a term followed by .field, [..], ? suffixes.
func (p *jqParser) postfix() (*jqNode, error) {
	n, err := p.term()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		switch {
		case t.kind == "field":
			p.i++
			n = &jqNode{op: "index", a: n, b: &jqNode{op: "literal", val: t.text}}
		case t.kind == "punct" && t.text == "." && p.toks[p.i+1].kind == "str":
			p.i++
			key, err := p.term()
			if err != nil {
				return nil, err
			}
			n = &jqNode{op: "index", a: n, b: key}
		case t.kind == "punct" && t.text == "[":
			p.i++
			n, err = p.bracket(n)
			if err != nil {
				return nil, err
			}
		case t.kind == "punct" && t.text == "." && p.toks[p.i+1].kind == "punct" && p.toks[p.i+1].text == "[":
			p.i += 2
			n, err = p.bracket(n)
			if err != nil {
				return nil, err
			}
		case t.kind == "punct" && t.text == "?":
			p.i++
			n = &jqNode{op: "try", a: n}
		default:
			return n, nil
		}
	}
}

// bracket parses what follows '[' after a term: ], index], or a:b].
func (p *jqParser) bracket(target *jqNode) (*jqNode, error) {
	if p.accept("punct", "]") {
		return &jqNode{op: "iterate", a: target}, nil
	}
	var from, to *jqNode
	var err error
	if !p.is("punct", ":") {
		if from, err = p.pipe(); err != nil {
			return nil, err
		}
	}
	if p.accept("punct", ":") {
		if !p.is("punct", "]") {
			if to, err = p.pipe(); err != nil {
				return nil, err
			}
		}
		if err := p.expect("punct", "]"); err != nil {
			return nil, err
		}
		return &jqNode{op: "slice", a: target, b: from, c: to}, nil
	}
	if err := p.expect("punct", "]"); err != nil {
		return nil, err
	}
	return &jqNode{op: "index", a: target, b: from}, nil
}

func (p *jqParser) term() (*jqNode, error) {
	t := p.next()
	switch t.kind {
	case "num":
		return &jqNode{op: "literal", val: t.num}, nil
	case "str":
		return &jqNode{op: "string", parts: t.parts}, nil
	case "field":
		return &jqNode{op: "index", a: &jqNode{op: "identity"}, b: &jqNode{op: "literal", val: t.text}}, nil
	case "var":
		return &jqNode{op: "var", name: t.text}, nil
	case "format":
		n := &jqNode{op: "format", name: t.text}
		if p.peek().kind == "str" {
			n.a = &jqNode{op: "string", parts: p.next().parts, name: t.text}
		}
		return n, nil
	case "keyword":
		switch t.text {
		case "if":
			return p.ifExpr()
		case "try":
			body, err := p.postfixTry()
			if err != nil {
				return nil, err
			}
			n := &jqNode{op: "try", a: body}
			if p.accept("keyword", "catch") {
				if n.b, err = p.postfixTry(); err != nil {
					return nil, err
				}
			}
			return n, nil
		case "reduce", "foreach":
			src, err := p.postfix()
			if err != nil {
				return nil, err
			}
			if err := p.expect("keyword", "as"); err != nil {
				return nil, err
			}
			v := p.next()
			if v.kind != "var" {
				return nil, errors.New("syntax error: " + t.text + " needs a $name")
			}
			if err := p.expect("punct", "("); err != nil {
				return nil, err
			}
			var args []*jqNode
			for {
				arg, err := p.pipe()
				if err != nil {
					return nil, err
				}
				args = append(args, arg)
				if !p.accept("punct", ";") {
					break
				}
			}
			if err := p.expect("punct", ")"); err != nil {
				return nil, err
			}
			if (t.text == "reduce" && len(args) != 2) || (t.text == "foreach" && len(args) != 2 && len(args) != 3) {
				return nil, errors.New("syntax error: wrong number of " + t.text + " arguments")
			}
			return &jqNode{op: t.text, name: v.text, a: src, args: args}, nil
		}
		return nil, fmt.Errorf("syntax error, unexpected %s", t.text)
	case "ident":
		n := &jqNode{op: "call", name: t.text}
		if p.accept("punct", "(") {
			for {
				arg, err := p.pipe()
				if err != nil {
					return nil, err
				}
				n.args = append(n.args, arg)
				if !p.accept("punct", ";") {
					break
				}
			}
			if err := p.expect("punct", ")"); err != nil {
				return nil, err
			}
		}
		switch n.name {
		case "true":
			return &jqNode{op: "literal", val: true}, nil
		case "false":
			return &jqNode{op: "literal", val: false}, nil
		case "null":
			return &jqNode{op: "literal", val: nil}, nil
		}
		return n, nil
	case "punct":
		switch t.text {
		case ".":
			if p.peek().kind == "str" {
				key, err := p.term()
				if err != nil {
					return nil, err
				}
				return &jqNode{op: "index", a: &jqNode{op: "identity"}, b: key}, nil
			}
			if p.accept("punct", "[") {
				return p.bracket(&jqNode{op: "identity"})
			}
			return &jqNode{op: "identity"}, nil
		case "..":
			return &jqNode{op: "call", name: "recurse"}, nil
		case "(":
			n, err := p.pipe()
			if err != nil {
				return nil, err
			}
			return n, p.expect("punct", ")")
		case "[":
			if p.accept("punct", "]") {
				return &jqNode{op: "array"}, nil
			}
			n, err := p.pipe()
			if err != nil {
				return nil, err
			}
			return &jqNode{op: "array", a: n}, p.expect("punct", "]")
		case "{":
			return p.object()
		case "-":
			x, err := p.postfix()
			return &jqNode{op: "neg", a: x}, err
		}
	}
	return nil, fmt.Errorf("syntax error, unexpected %s", jqTokText(t))
}

// postfixTry parses the body of try/catch: a postfix term.
func (p *jqParser) postfixTry() (*jqNode, error) { return p.postfix() }

func (p *jqParser) ifExpr() (*jqNode, error) {
	cond, err := p.pipe()
	if err != nil {
		return nil, err
	}
	if err := p.expect("keyword", "then"); err != nil {
		return nil, err
	}
	then, err := p.pipe()
	if err != nil {
		return nil, err
	}
	n := &jqNode{op: "if", a: cond, b: then}
	switch {
	case p.accept("keyword", "elif"):
		if n.c, err = p.ifExpr(); err != nil {
			return nil, err
		}
		return n, nil
	case p.accept("keyword", "else"):
		if n.c, err = p.pipe(); err != nil {
			return nil, err
		}
	}
	return n, p.expect("keyword", "end")
}

func (p *jqParser) object() (*jqNode, error) {
	n := &jqNode{op: "object"}
	if p.accept("punct", "}") {
		return n, nil
	}
	for {
		var e jqEntry
		t := p.next()
		switch t.kind {
		case "ident", "keyword":
			e.name = t.text
		case "var":
			e.name = t.text
			e.value = &jqNode{op: "var", name: t.text}
		case "str":
			e.key = &jqNode{op: "string", parts: t.parts}
		case "format":
			e.key = &jqNode{op: "format", name: t.text}
		case "num":
			return nil, errors.New("syntax error: object keys must be strings")
		case "punct":
			if t.text != "(" {
				return nil, fmt.Errorf("syntax error, unexpected %s in object", jqTokText(t))
			}
			k, err := p.pipe()
			if err != nil {
				return nil, err
			}
			if err := p.expect("punct", ")"); err != nil {
				return nil, err
			}
			e.key = k
		default:
			return nil, fmt.Errorf("syntax error, unexpected %s in object", jqTokText(t))
		}
		if p.accept("punct", ":") {
			v, err := p.objectValue()
			if err != nil {
				return nil, err
			}
			e.value = v
		} else if e.value == nil {
			// {name} is {name: .name}; {"a"} is {"a": .a}
			key := e.key
			if key == nil {
				key = &jqNode{op: "literal", val: e.name}
			}
			e.value = &jqNode{op: "index", a: &jqNode{op: "identity"}, b: key}
		}
		n.obj = append(n.obj, e)
		if p.accept("punct", "}") {
			return n, nil
		}
		if err := p.expect("punct", ","); err != nil {
			return nil, err
		}
	}
}

// objectValue is a value inside {...}: pipes of terms, without commas.
func (p *jqParser) objectValue() (*jqNode, error) {
	left, err := p.alternative()
	if err != nil {
		return nil, err
	}
	if p.accept("punct", "|") {
		right, err := p.objectValue()
		if err != nil {
			return nil, err
		}
		return &jqNode{op: "pipe", a: left, b: right}, nil
	}
	return left, nil
}

// ---- evaluation

type jqVars struct {
	name string
	val  any
	next *jqVars
}

func (v *jqVars) lookup(name string) (any, bool) {
	for ; v != nil; v = v.next {
		if v.name == name {
			return v.val, true
		}
	}
	return nil, false
}

type jqMachine struct {
	ticks   int
	stopped func() bool
	env     *jqObject
	inputs  []any
	debug   strings.Builder
}

const jqBudget = 2_000_000

func (m *jqMachine) tick() error {
	m.ticks++
	if m.ticks > jqBudget {
		return errors.New("jq: stopped at the lab's evaluation budget")
	}
	if m.ticks%4096 == 0 && m.stopped != nil && m.stopped() {
		return errors.New("stopped by user")
	}
	return nil
}

type jqEmit func(any) error

// collect gathers a filter's outputs.
func (m *jqMachine) collect(n *jqNode, in any, vars *jqVars) ([]any, error) {
	var out []any
	err := m.eval(n, in, vars, func(v any) error {
		if len(out) >= 100000 {
			return errors.New("jq: too many values")
		}
		out = append(out, v)
		return nil
	})
	return out, err
}

// first returns a filter's first output, or ok=false when it is empty.
func (m *jqMachine) first(n *jqNode, in any, vars *jqVars) (any, bool, error) {
	var got any
	found := false
	err := m.eval(n, in, vars, func(v any) error {
		got, found = v, true
		return jqStop
	})
	if err == jqStop {
		err = nil
	}
	return got, found, err
}

func (m *jqMachine) eval(n *jqNode, in any, vars *jqVars, emit jqEmit) error {
	if err := m.tick(); err != nil {
		return err
	}
	switch n.op {
	case "identity":
		return emit(in)
	case "literal":
		return emit(n.val)
	case "var":
		if n.name == "ENV" {
			return emit(m.env)
		}
		if n.name == "__loc__" {
			o := jqNewObject()
			o.set("file", "<stdin>")
			o.set("line", 1.0)
			return emit(o)
		}
		v, ok := vars.lookup(n.name)
		if !ok {
			return jqErr("$%s is not defined", n.name)
		}
		return emit(v)
	case "pipe":
		return m.eval(n.a, in, vars, func(v any) error { return m.eval(n.b, v, vars, emit) })
	case "comma":
		if err := m.eval(n.a, in, vars, emit); err != nil {
			return err
		}
		return m.eval(n.b, in, vars, emit)
	case "as":
		return m.eval(n.a, in, vars, func(v any) error {
			return m.eval(n.b, in, &jqVars{n.name, v, vars}, emit)
		})
	case "index":
		return m.eval(n.a, in, vars, func(t any) error {
			return m.eval(n.b, in, vars, func(k any) error {
				v, err := jqIndex(t, k)
				if err != nil {
					return err
				}
				return emit(v)
			})
		})
	case "slice":
		return m.eval(n.a, in, vars, func(t any) error {
			froms := []any{nil}
			tos := []any{nil}
			var err error
			if n.b != nil {
				if froms, err = m.collect(n.b, in, vars); err != nil {
					return err
				}
			}
			if n.c != nil {
				if tos, err = m.collect(n.c, in, vars); err != nil {
					return err
				}
			}
			for _, f := range froms {
				for _, to := range tos {
					v, err := jqSlice(t, f, to)
					if err != nil {
						return err
					}
					if err := emit(v); err != nil {
						return err
					}
				}
			}
			return nil
		})
	case "iterate":
		return m.eval(n.a, in, vars, func(t any) error {
			switch x := t.(type) {
			case []any:
				for _, e := range x {
					if err := emit(e); err != nil {
						return err
					}
				}
				return nil
			case *jqObject:
				for _, k := range x.keys {
					if err := emit(x.vals[k]); err != nil {
						return err
					}
				}
				return nil
			}
			return jqErr("Cannot iterate over %s", jqIterDesc(t))
		})
	case "array":
		if n.a == nil {
			return emit([]any{})
		}
		out, err := m.collect(n.a, in, vars)
		if err != nil {
			return err
		}
		if out == nil {
			out = []any{}
		}
		return emit(out)
	case "object":
		return m.object(n.obj, 0, jqNewObject(), in, vars, emit)
	case "string":
		return m.interpolate(n.parts, 0, "", n.name, in, vars, emit)
	case "format":
		if n.a != nil {
			return m.eval(n.a, in, vars, emit)
		}
		v, err := jqFormat(n.name, in)
		if err != nil {
			return err
		}
		return emit(v)
	case "neg":
		return m.eval(n.a, in, vars, func(v any) error {
			f, ok := v.(float64)
			if !ok {
				return jqErr("%s cannot be negated", jqDesc(v))
			}
			return emit(-f)
		})
	case "binop":
		return m.eval(n.b, in, vars, func(r any) error {
			return m.eval(n.a, in, vars, func(l any) error {
				v, err := jqBinop(n.name, l, r)
				if err != nil {
					return err
				}
				return emit(v)
			})
		})
	case "and", "or":
		return m.eval(n.a, in, vars, func(l any) error {
			if n.op == "and" && !jqTruthy(l) {
				return emit(false)
			}
			if n.op == "or" && jqTruthy(l) {
				return emit(true)
			}
			return m.eval(n.b, in, vars, func(r any) error { return emit(jqTruthy(r)) })
		})
	case "alt":
		found := false
		err := m.eval(n.a, in, vars, func(v any) error {
			if jqTruthy(v) {
				found = true
				return emit(v)
			}
			return nil
		})
		var je *jqError
		if errors.As(err, &je) {
			err = nil
		}
		if err != nil || found {
			return err
		}
		return m.eval(n.b, in, vars, emit)
	case "if":
		return m.eval(n.a, in, vars, func(c any) error {
			if jqTruthy(c) {
				return m.eval(n.b, in, vars, emit)
			}
			if n.c != nil {
				return m.eval(n.c, in, vars, emit)
			}
			return emit(in)
		})
	case "try":
		err := m.eval(n.a, in, vars, emit)
		var je *jqError
		if errors.As(err, &je) {
			if n.b == nil {
				return nil
			}
			return m.eval(n.b, je.value, vars, emit)
		}
		return err
	case "reduce":
		acc, err := m.collect(n.args[0], in, vars)
		if err != nil {
			return err
		}
		err = m.eval(n.a, in, vars, func(x any) error {
			bound := &jqVars{n.name, x, vars}
			var next []any
			for _, a := range acc {
				out, err := m.collect(n.args[1], a, bound)
				if err != nil {
					return err
				}
				if len(out) > 0 {
					next = append(next, out[len(out)-1])
				} else {
					next = append(next, nil)
				}
			}
			acc = next
			return nil
		})
		if err != nil {
			return err
		}
		for _, a := range acc {
			if err := emit(a); err != nil {
				return err
			}
		}
		return nil
	case "foreach":
		states, err := m.collect(n.args[0], in, vars)
		if err != nil {
			return err
		}
		return m.eval(n.a, in, vars, func(x any) error {
			bound := &jqVars{n.name, x, vars}
			var next []any
			for _, st := range states {
				err := m.eval(n.args[1], st, bound, func(v any) error {
					next = append(next, v)
					if len(n.args) == 3 {
						return m.eval(n.args[2], v, bound, emit)
					}
					return emit(v)
				})
				if err != nil {
					return err
				}
			}
			states = next
			return nil
		})
	case "assign":
		return m.assign(n, in, vars, emit)
	case "call":
		return m.call(n, in, vars, emit)
	}
	return jqErr("unsupported expression %s", n.op)
}

func jqIterDesc(v any) string {
	if v == nil {
		return "null"
	}
	return jqDesc(v)
}

func (m *jqMachine) object(entries []jqEntry, i int, acc *jqObject, in any, vars *jqVars, emit jqEmit) error {
	if i == len(entries) {
		return emit(acc)
	}
	e := entries[i]
	keys := []any{e.name}
	if e.key != nil {
		var err error
		if keys, err = m.collect(e.key, in, vars); err != nil {
			return err
		}
	}
	for _, k := range keys {
		ks, ok := k.(string)
		if !ok {
			return jqErr("Object keys must be strings")
		}
		err := m.eval(e.value, in, vars, func(v any) error {
			next := acc.clone()
			next.set(ks, v)
			return m.object(entries, i+1, next, in, vars, emit)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *jqMachine) interpolate(parts []jqStrPart, i int, acc, format string, in any, vars *jqVars, emit jqEmit) error {
	if i == len(parts) {
		return emit(acc)
	}
	part := parts[i]
	if part.expr == nil {
		return m.interpolate(parts, i+1, acc+part.lit, format, in, vars, emit)
	}
	return m.eval(part.expr, in, vars, func(v any) error {
		var text string
		if format != "" {
			f, err := jqFormat(format, v)
			if err != nil {
				return err
			}
			text = f.(string)
		} else if s, ok := v.(string); ok {
			text = s
		} else {
			text = jqText(v)
		}
		return m.interpolate(parts, i+1, acc+text, format, in, vars, emit)
	})
}

func jqIndex(t, k any) (any, error) {
	switch key := k.(type) {
	case string:
		switch x := t.(type) {
		case nil:
			return nil, nil
		case *jqObject:
			v, _ := x.get(key)
			return v, nil
		}
		return nil, jqErr("Cannot index %s with \"%s\"", jqType(t), key)
	case float64:
		switch x := t.(type) {
		case nil:
			return nil, nil
		case []any:
			i := int(math.Floor(key))
			if i < 0 {
				i += len(x)
			}
			if i < 0 || i >= len(x) {
				return nil, nil
			}
			return x[i], nil
		}
		return nil, jqErr("Cannot index %s with number", jqType(t))
	case nil:
		if _, ok := t.(*jqObject); ok {
			return nil, jqErr("Cannot index object with null")
		}
		return nil, nil
	case *jqObject:
		// .[{"start":1,"end":2}] is a slice
		f, _ := key.get("start")
		to, _ := key.get("end")
		return jqSlice(t, f, to)
	}
	return nil, jqErr("Cannot index %s with %s", jqType(t), jqType(k))
}

func jqSlice(t, from, to any) (any, error) {
	length := 0
	switch x := t.(type) {
	case nil:
		return nil, nil
	case []any:
		length = len(x)
	case string:
		length = utf8.RuneCountInString(x)
	default:
		return nil, jqErr("Cannot index %s with object", jqType(t))
	}
	bound := func(v any, def int) (int, error) {
		if v == nil {
			return def, nil
		}
		f, ok := v.(float64)
		if !ok {
			return 0, jqErr("Start and end indices of an array slice must be numbers")
		}
		i := int(math.Floor(f))
		if i < 0 {
			i += length
		}
		return max(0, min(i, length)), nil
	}
	a, err := bound(from, 0)
	if err != nil {
		return nil, err
	}
	b, err := bound(to, length)
	if err != nil {
		return nil, err
	}
	if b < a {
		b = a
	}
	if s, ok := t.(string); ok {
		r := []rune(s)
		return string(r[a:b]), nil
	}
	return append([]any(nil), t.([]any)[a:b]...), nil
}

func jqBinop(op string, l, r any) (any, error) {
	switch op {
	case "==":
		return jqCompare(l, r) == 0, nil
	case "!=":
		return jqCompare(l, r) != 0, nil
	case "<":
		return jqCompare(l, r) < 0, nil
	case "<=":
		return jqCompare(l, r) <= 0, nil
	case ">":
		return jqCompare(l, r) > 0, nil
	case ">=":
		return jqCompare(l, r) >= 0, nil
	case "+":
		switch {
		case l == nil:
			return r, nil
		case r == nil:
			return l, nil
		}
		switch x := l.(type) {
		case float64:
			if y, ok := r.(float64); ok {
				return x + y, nil
			}
		case string:
			if y, ok := r.(string); ok {
				return x + y, nil
			}
		case []any:
			if y, ok := r.([]any); ok {
				return append(append([]any(nil), x...), y...), nil
			}
		case *jqObject:
			if y, ok := r.(*jqObject); ok {
				out := x.clone()
				for _, k := range y.keys {
					out.set(k, y.vals[k])
				}
				return out, nil
			}
		}
		return nil, jqErr("%s and %s cannot be added", jqDesc(l), jqDesc(r))
	case "-":
		switch x := l.(type) {
		case float64:
			if y, ok := r.(float64); ok {
				return x - y, nil
			}
		case []any:
			if y, ok := r.([]any); ok {
				var out []any
				for _, e := range x {
					keep := true
					for _, d := range y {
						if jqCompare(e, d) == 0 {
							keep = false
						}
					}
					if keep {
						out = append(out, e)
					}
				}
				if out == nil {
					out = []any{}
				}
				return out, nil
			}
		}
		return nil, jqErr("%s and %s cannot be subtracted", jqDesc(l), jqDesc(r))
	case "*":
		switch x := l.(type) {
		case float64:
			switch y := r.(type) {
			case float64:
				return x * y, nil
			case string:
				return jqRepeat(y, x), nil
			}
		case string:
			if y, ok := r.(float64); ok {
				return jqRepeat(x, y), nil
			}
		case *jqObject:
			if y, ok := r.(*jqObject); ok {
				return jqDeepMerge(x, y), nil
			}
		}
		return nil, jqErr("%s and %s cannot be multiplied", jqDesc(l), jqDesc(r))
	case "/":
		switch x := l.(type) {
		case float64:
			if y, ok := r.(float64); ok {
				if y == 0 {
					return nil, jqErr("%s and %s cannot be divided because the divisor is zero", jqDesc(l), jqDesc(r))
				}
				return x / y, nil
			}
		case string:
			if y, ok := r.(string); ok {
				return jqSplit(x, y), nil
			}
		}
		return nil, jqErr("%s and %s cannot be divided", jqDesc(l), jqDesc(r))
	case "%":
		x, ok1 := l.(float64)
		y, ok2 := r.(float64)
		if !ok1 || !ok2 {
			return nil, jqErr("%s and %s cannot be divided", jqDesc(l), jqDesc(r))
		}
		if int64(y) == 0 {
			return nil, jqErr("%s and %s cannot be divided because the divisor is zero", jqDesc(l), jqDesc(r))
		}
		return float64(int64(x) % int64(y)), nil
	}
	return nil, jqErr("unknown operator %s", op)
}

func jqRepeat(s string, n float64) any {
	if n <= 0 {
		return nil
	}
	return strings.Repeat(s, min(int(math.Ceil(n)), 10000))
}

func jqSplit(s, sep string) []any {
	if s == "" {
		return []any{}
	}
	var parts []string
	if sep == "" {
		for _, r := range s {
			parts = append(parts, string(r))
		}
	} else {
		parts = strings.Split(s, sep)
	}
	return jqStrings(parts)
}

func jqDeepMerge(a, b *jqObject) *jqObject {
	out := a.clone()
	for _, k := range b.keys {
		bv := b.vals[k]
		if ao, ok := out.vals[k].(*jqObject); ok {
			if bo, ok := bv.(*jqObject); ok {
				out.set(k, jqDeepMerge(ao, bo))
				continue
			}
		}
		out.set(k, bv)
	}
	return out
}

// ---- paths and assignment

// paths emits the path of every value a path expression selects.
func (m *jqMachine) paths(n *jqNode, in any, prefix []any, vars *jqVars, emit func([]any, any) error) error {
	if err := m.tick(); err != nil {
		return err
	}
	with := func(p []any, k any) []any { return append(append([]any(nil), p...), k) }
	switch n.op {
	case "identity":
		return emit(prefix, in)
	case "pipe":
		return m.paths(n.a, in, prefix, vars, func(p []any, v any) error { return m.paths(n.b, v, p, vars, emit) })
	case "comma":
		if err := m.paths(n.a, in, prefix, vars, emit); err != nil {
			return err
		}
		return m.paths(n.b, in, prefix, vars, emit)
	case "index":
		return m.paths(n.a, in, prefix, vars, func(p []any, t any) error {
			return m.eval(n.b, in, vars, func(k any) error {
				v, err := jqIndex(t, k)
				if err != nil {
					return err
				}
				return emit(with(p, k), v)
			})
		})
	case "slice":
		return m.paths(n.a, in, prefix, vars, func(p []any, t any) error {
			var from, to any
			if n.b != nil {
				from, _, _ = m.first(n.b, in, vars)
			}
			if n.c != nil {
				to, _, _ = m.first(n.c, in, vars)
			}
			key := jqNewObject()
			key.set("start", from)
			key.set("end", to)
			v, err := jqSlice(t, from, to)
			if err != nil {
				return err
			}
			return emit(with(p, key), v)
		})
	case "iterate":
		return m.paths(n.a, in, prefix, vars, func(p []any, t any) error {
			switch x := t.(type) {
			case []any:
				for i, e := range x {
					if err := emit(with(p, float64(i)), e); err != nil {
						return err
					}
				}
				return nil
			case *jqObject:
				for _, k := range x.keys {
					if err := emit(with(p, k), x.vals[k]); err != nil {
						return err
					}
				}
				return nil
			case nil:
				return nil
			}
			return jqErr("Cannot iterate over %s", jqIterDesc(t))
		})
	case "try":
		err := m.paths(n.a, in, prefix, vars, emit)
		var je *jqError
		if errors.As(err, &je) {
			return nil
		}
		return err
	case "if":
		return m.eval(n.a, in, vars, func(c any) error {
			if jqTruthy(c) {
				return m.paths(n.b, in, prefix, vars, emit)
			}
			if n.c != nil {
				return m.paths(n.c, in, prefix, vars, emit)
			}
			return emit(prefix, in)
		})
	case "alt":
		found := false
		err := m.paths(n.a, in, prefix, vars, func(p []any, v any) error {
			if jqTruthy(v) {
				found = true
				return emit(p, v)
			}
			return nil
		})
		if err != nil || found {
			return err
		}
		return m.paths(n.b, in, prefix, vars, emit)
	case "as":
		return m.eval(n.a, in, vars, func(v any) error {
			return m.paths(n.b, in, prefix, &jqVars{n.name, v, vars}, emit)
		})
	case "call":
		switch {
		case n.name == "empty":
			return nil
		case n.name == "select" && len(n.args) == 1:
			return m.eval(n.args[0], in, vars, func(c any) error {
				if jqTruthy(c) {
					return emit(prefix, in)
				}
				return nil
			})
		case n.name == "recurse" && len(n.args) == 0:
			return m.recursePaths(in, prefix, emit)
		case n.name == "first" && len(n.args) == 0:
			return m.paths(&jqNode{op: "index", a: &jqNode{op: "identity"}, b: &jqNode{op: "literal", val: 0.0}}, in, prefix, vars, emit)
		case n.name == "last" && len(n.args) == 0:
			return m.paths(&jqNode{op: "index", a: &jqNode{op: "identity"}, b: &jqNode{op: "literal", val: -1.0}}, in, prefix, vars, emit)
		case n.name == "getpath" && len(n.args) == 1:
			return m.eval(n.args[0], in, vars, func(p any) error {
				ps, ok := p.([]any)
				if !ok {
					return jqErr("Path must be specified as an array")
				}
				v, _ := jqGetPath(in, ps)
				return emit(append(append([]any(nil), prefix...), ps...), v)
			})
		case n.name == "map" && len(n.args) == 1:
			return m.paths(&jqNode{op: "pipe", a: &jqNode{op: "iterate", a: &jqNode{op: "identity"}}, b: n.args[0]}, in, prefix, vars, emit)
		}
	}
	return jqErr("Invalid path expression with result %s", jqTextOf(m, n, in, vars))
}

func jqTextOf(m *jqMachine, n *jqNode, in any, vars *jqVars) string {
	v, ok, _ := m.first(n, in, vars)
	if !ok {
		return "empty"
	}
	t := jqText(v)
	if len(t) > 11 {
		t = t[:10] + "..."
	}
	return t
}

func (m *jqMachine) recursePaths(v any, prefix []any, emit func([]any, any) error) error {
	if err := emit(prefix, v); err != nil {
		return err
	}
	switch x := v.(type) {
	case []any:
		for i, e := range x {
			if err := m.recursePaths(e, append(append([]any(nil), prefix...), float64(i)), emit); err != nil {
				return err
			}
		}
	case *jqObject:
		for _, k := range x.keys {
			if err := m.recursePaths(x.vals[k], append(append([]any(nil), prefix...), k), emit); err != nil {
				return err
			}
		}
	}
	return nil
}

func jqGetPath(v any, path []any) (any, error) {
	for _, k := range path {
		if v == nil {
			return nil, nil
		}
		var err error
		if v, err = jqIndex(v, k); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func jqSetPath(v any, path []any, value any) (any, error) {
	if len(path) == 0 {
		return value, nil
	}
	switch k := path[0].(type) {
	case string:
		var obj *jqObject
		switch x := v.(type) {
		case nil:
			obj = jqNewObject()
		case *jqObject:
			obj = x.clone()
		default:
			return nil, jqErr("Cannot index %s with \"%s\"", jqType(v), k)
		}
		child, _ := obj.get(k)
		nv, err := jqSetPath(child, path[1:], value)
		if err != nil {
			return nil, err
		}
		obj.set(k, nv)
		return obj, nil
	case float64:
		var arr []any
		switch x := v.(type) {
		case nil:
		case []any:
			arr = append([]any(nil), x...)
		default:
			return nil, jqErr("Cannot index %s with number", jqType(v))
		}
		i := int(k)
		if i < 0 {
			i += len(arr)
			if i < 0 {
				return nil, jqErr("Out of bounds negative array index")
			}
		}
		if i > 100000 {
			return nil, jqErr("Array index too large")
		}
		for len(arr) <= i {
			arr = append(arr, nil)
		}
		nv, err := jqSetPath(arr[i], path[1:], value)
		if err != nil {
			return nil, err
		}
		arr[i] = nv
		return arr, nil
	case *jqObject:
		arr, _ := v.([]any)
		from, _ := k.get("start")
		to, _ := k.get("end")
		cur, err := jqSlice(arr, from, to)
		if err != nil {
			return nil, err
		}
		nv, err := jqSetPath(cur, path[1:], value)
		if err != nil {
			return nil, err
		}
		repl, ok := nv.([]any)
		if !ok {
			return nil, jqErr("A slice of an array can only be assigned another array")
		}
		a, _ := from.(float64)
		start := int(a)
		if start < 0 {
			start += len(arr)
		}
		start = max(0, min(start, len(arr)))
		end := start + len(cur.([]any))
		out := append(append(append([]any(nil), arr[:start]...), repl...), arr[end:]...)
		return out, nil
	}
	return nil, jqErr("Invalid path component")
}

func jqDelPaths(v any, paths [][]any) (any, error) {
	// delete longest paths first so earlier deletions do not shift later ones
	sort.SliceStable(paths, func(i, j int) bool { return jqCompare(jqPathKey(paths[i]), jqPathKey(paths[j])) > 0 })
	for _, p := range paths {
		var err error
		if v, err = jqDelPath(v, p); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func jqPathKey(p []any) any { return append([]any(nil), p...) }

func jqDelPath(v any, path []any) (any, error) {
	if v == nil || len(path) == 0 {
		return nil, nil
	}
	if len(path) == 1 {
		switch x := v.(type) {
		case *jqObject:
			k, ok := path[0].(string)
			if !ok {
				return nil, jqErr("Cannot delete field at object index of %s", jqType(path[0]))
			}
			out := x.clone()
			out.del(k)
			return out, nil
		case []any:
			f, ok := path[0].(float64)
			if !ok {
				return nil, jqErr("Cannot delete field at array index of %s", jqType(path[0]))
			}
			i := int(f)
			if i < 0 {
				i += len(x)
			}
			if i < 0 || i >= len(x) {
				return x, nil
			}
			return append(append([]any(nil), x[:i]...), x[i+1:]...), nil
		}
		return nil, jqErr("Cannot delete field from %s", jqType(v))
	}
	child, err := jqIndex(v, path[0])
	if err != nil {
		return nil, err
	}
	nc, err := jqDelPath(child, path[1:])
	if err != nil {
		return nil, err
	}
	return jqSetPath(v, path[:1], nc)
}

func (m *jqMachine) assign(n *jqNode, in any, vars *jqVars, emit jqEmit) error {
	var paths [][]any
	collectPaths := func() error {
		paths = nil
		return m.paths(n.a, in, nil, vars, func(p []any, _ any) error {
			paths = append(paths, p)
			return nil
		})
	}
	if n.name == "|=" {
		if err := collectPaths(); err != nil {
			return err
		}
		out := in
		for _, p := range paths {
			cur, err := jqGetPath(out, p)
			if err != nil {
				return err
			}
			nv, ok, err := m.first(n.b, cur, vars)
			if err != nil {
				return err
			}
			if !ok {
				if out, err = jqDelPaths(out, [][]any{p}); err != nil {
					return err
				}
				continue
			}
			if out, err = jqSetPath(out, p, nv); err != nil {
				return err
			}
		}
		return emit(out)
	}
	return m.eval(n.b, in, vars, func(rhs any) error {
		if err := collectPaths(); err != nil {
			return err
		}
		out := in
		for _, p := range paths {
			nv := rhs
			if n.name != "=" {
				cur, err := jqGetPath(out, p)
				if err != nil {
					return err
				}
				if n.name == "//=" {
					if jqTruthy(cur) {
						nv = cur
					}
				} else if nv, err = jqBinop(strings.TrimSuffix(n.name, "="), cur, rhs); err != nil {
					return err
				}
			}
			var err error
			if out, err = jqSetPath(out, p, nv); err != nil {
				return err
			}
		}
		return emit(out)
	})
}

// ---- formats

func jqFormat(name string, v any) (any, error) {
	text := func(x any) string {
		if s, ok := x.(string); ok {
			return s
		}
		return jqText(x)
	}
	switch name {
	case "text":
		return text(v), nil
	case "json":
		return jqText(v), nil
	case "base64":
		return base64.StdEncoding.EncodeToString([]byte(text(v))), nil
	case "base64d":
		s := text(v)
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			if b, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "=")); err != nil {
				return nil, jqErr("%s is not valid base64 data", jqDesc(v))
			}
		}
		return string(b), nil
	case "uri":
		// @uri keeps the unreserved characters and percent-encodes the rest
		var b strings.Builder
		for _, c := range []byte(text(v)) {
			if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-_.~", c) >= 0 {
				b.WriteByte(c)
			} else {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
		return b.String(), nil
	case "html":
		r := strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;", "'", "&#39;", `"`, "&quot;")
		return r.Replace(text(v)), nil
	case "sh":
		quote := func(x any) (string, error) {
			switch y := x.(type) {
			case []any, *jqObject:
				return "", jqErr("%s can not be escaped for shell", jqDesc(x))
			case string:
				return singleQuote(y), nil
			}
			return jqText(x), nil
		}
		if arr, ok := v.([]any); ok {
			var parts []string
			for _, e := range arr {
				q, err := quote(e)
				if err != nil {
					return nil, err
				}
				parts = append(parts, q)
			}
			return strings.Join(parts, " "), nil
		}
		q, err := quote(v)
		return q, err
	case "csv", "tsv":
		arr, ok := v.([]any)
		if !ok {
			return nil, jqErr("%s cannot be %s-formatted, only an array can be", jqDesc(v), name)
		}
		var parts []string
		for _, e := range arr {
			switch x := e.(type) {
			case string:
				if name == "csv" {
					parts = append(parts, `"`+strings.ReplaceAll(x, `"`, `""`)+`"`)
				} else {
					parts = append(parts, strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", `\r`).Replace(x))
				}
			case float64:
				parts = append(parts, jqNumber(x))
			case bool:
				parts = append(parts, strconv.FormatBool(x))
			case nil:
				parts = append(parts, "")
			default:
				return nil, jqErr("%s is not valid in a csv row", jqDesc(e))
			}
		}
		sep := ","
		if name == "tsv" {
			sep = "\t"
		}
		return strings.Join(parts, sep), nil
	}
	return nil, jqErr("%s is not a valid format", name)
}

// ---- builtins

func (m *jqMachine) call(n *jqNode, in any, vars *jqVars, emit jqEmit) error {
	args := n.args
	// arg evaluates argument i on the input, for single-valued uses
	each := func(i int, fn func(any) error) error { return m.eval(args[i], in, vars, fn) }
	key := n.name + "/" + strconv.Itoa(len(args))
	switch key {
	case "empty/0":
		return nil
	case "not/0":
		return emit(!jqTruthy(in))
	case "error/0":
		return &jqError{in}
	case "error/1":
		return each(0, func(v any) error { return &jqError{v} })
	case "select/1":
		return each(0, func(c any) error {
			if jqTruthy(c) {
				return emit(in)
			}
			return nil
		})
	case "recurse/0":
		return m.recursePaths(in, nil, func(_ []any, v any) error { return emit(v) })
	case "recurse/1", "recurse/2":
		var walk func(v any, depth int) error
		walk = func(v any, depth int) error {
			if depth > 1000 {
				return jqErr("recursion too deep")
			}
			if err := emit(v); err != nil {
				return err
			}
			return m.eval(args[0], v, vars, func(c any) error {
				if len(args) == 2 {
					ok, _, err := m.first(args[1], c, vars)
					if err != nil || !jqTruthy(ok) {
						return err
					}
				}
				return walk(c, depth+1)
			})
		}
		return walk(in, 0)
	case "env/0":
		return emit(m.env)
	case "input/0":
		if len(m.inputs) == 0 {
			return jqErr("No more inputs")
		}
		v := m.inputs[0]
		m.inputs = m.inputs[1:]
		return emit(v)
	case "inputs/0":
		for len(m.inputs) > 0 {
			v := m.inputs[0]
			m.inputs = m.inputs[1:]
			if err := emit(v); err != nil {
				return err
			}
		}
		return nil
	case "debug/0":
		m.debug.WriteString(`["DEBUG:",` + jqText(in) + "]\n")
		return emit(in)
	case "debug/1":
		return each(0, func(msg any) error {
			m.debug.WriteString(`["DEBUG:",` + jqText(msg) + "]\n")
			return emit(in)
		})
	case "path/1":
		return m.paths(args[0], in, nil, vars, func(p []any, _ any) error { return emit(append([]any{}, p...)) })
	case "paths/0", "paths/1", "leaf_paths/0":
		return m.recursePaths(in, nil, func(p []any, v any) error {
			if len(p) == 0 {
				return nil
			}
			if key == "leaf_paths/0" {
				switch v.(type) {
				case []any, *jqObject:
					return nil
				}
			}
			if key == "paths/1" {
				c, _, err := m.first(args[0], v, vars)
				if err != nil || !jqTruthy(c) {
					return err
				}
			}
			return emit(append([]any{}, p...))
		})
	case "getpath/1":
		return each(0, func(p any) error {
			ps, ok := p.([]any)
			if !ok {
				return jqErr("Path must be specified as an array")
			}
			v, err := jqGetPath(in, ps)
			if err != nil {
				return nil
			}
			return emit(v)
		})
	case "setpath/2":
		return each(0, func(p any) error {
			ps, ok := p.([]any)
			if !ok {
				return jqErr("Path must be specified as an array")
			}
			return each(1, func(v any) error {
				out, err := jqSetPath(in, ps, v)
				if err != nil {
					return err
				}
				return emit(out)
			})
		})
	case "delpaths/1":
		return each(0, func(p any) error {
			list, ok := p.([]any)
			if !ok {
				return jqErr("Paths must be specified as an array")
			}
			var paths [][]any
			for _, e := range list {
				ps, ok := e.([]any)
				if !ok {
					return jqErr("Path must be specified as an array")
				}
				paths = append(paths, ps)
			}
			out, err := jqDelPaths(in, paths)
			if err != nil {
				return err
			}
			return emit(out)
		})
	case "del/1":
		var paths [][]any
		err := m.paths(args[0], in, nil, vars, func(p []any, _ any) error {
			paths = append(paths, p)
			return nil
		})
		if err != nil {
			return err
		}
		out, err := jqDelPaths(in, paths)
		if err != nil {
			return err
		}
		return emit(out)
	case "pick/1":
		var out any
		err := m.paths(args[0], in, nil, vars, func(p []any, v any) error {
			var err error
			out, err = jqSetPath(out, p, v)
			return err
		})
		if err != nil {
			return err
		}
		return emit(out)
	case "to_entries/0":
		obj, ok := in.(*jqObject)
		if !ok {
			return jqErr("%s has no keys", jqDesc(in))
		}
		out := []any{}
		for _, k := range obj.keys {
			e := jqNewObject()
			e.set("key", k)
			e.set("value", obj.vals[k])
			out = append(out, e)
		}
		return emit(out)
	case "from_entries/0":
		arr, ok := in.([]any)
		if !ok {
			return jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		out := jqNewObject()
		for _, e := range arr {
			obj, ok := e.(*jqObject)
			if !ok {
				return jqErr("Cannot index %s with \"key\"", jqType(e))
			}
			var k any
			for _, name := range []string{"key", "k", "name", "Name", "Key", "K"} {
				if v, ok := obj.get(name); ok && v != nil {
					k = v
					break
				}
			}
			var val any
			for _, name := range []string{"value", "v", "Value", "V"} {
				if v, ok := obj.get(name); ok {
					val = v
					break
				}
			}
			switch kk := k.(type) {
			case string:
				out.set(kk, val)
			case float64, bool:
				out.set(jqText(kk), val)
			default:
				return jqErr("Cannot use %s as object key", jqDesc(k))
			}
		}
		return emit(out)
	case "with_entries/1":
		return m.eval(&jqNode{op: "pipe", a: &jqNode{op: "call", name: "to_entries"}, b: &jqNode{op: "pipe",
			a: &jqNode{op: "array", a: &jqNode{op: "pipe", a: &jqNode{op: "iterate", a: &jqNode{op: "identity"}}, b: args[0]}},
			b: &jqNode{op: "call", name: "from_entries"}}}, in, vars, emit)
	case "map/1":
		return m.eval(&jqNode{op: "array", a: &jqNode{op: "pipe", a: &jqNode{op: "iterate", a: &jqNode{op: "identity"}}, b: args[0]}}, in, vars, emit)
	case "map_values/1":
		return m.eval(&jqNode{op: "assign", name: "|=", a: &jqNode{op: "iterate", a: &jqNode{op: "identity"}}, b: args[0]}, in, vars, emit)
	case "walk/1":
		var walk func(v any) (any, error)
		walk = func(v any) (any, error) {
			switch x := v.(type) {
			case []any:
				out := make([]any, 0, len(x))
				for _, e := range x {
					w, err := walk(e)
					if err != nil {
						return nil, err
					}
					out = append(out, w)
				}
				v = out
			case *jqObject:
				out := jqNewObject()
				for _, k := range x.keys {
					w, err := walk(x.vals[k])
					if err != nil {
						return nil, err
					}
					out.set(k, w)
				}
				v = out
			}
			r, ok, err := m.first(args[0], v, vars)
			if !ok {
				return nil, err
			}
			return r, err
		}
		out, err := walk(in)
		if err != nil {
			return err
		}
		return emit(out)
	case "first/1", "last/1", "isempty/1":
		var got any
		found := false
		err := m.eval(args[0], in, vars, func(v any) error {
			got, found = v, true
			if key != "last/1" {
				return jqStop
			}
			return nil
		})
		if err != nil && err != jqStop {
			return err
		}
		if key == "isempty/1" {
			return emit(!found)
		}
		if !found {
			return nil
		}
		return emit(got)
	case "limit/2":
		return each(0, func(nv any) error {
			limit := int(jqNum(nv))
			if limit <= 0 {
				return nil
			}
			count := 0
			err := m.eval(args[1], in, vars, func(v any) error {
				count++
				if err := emit(v); err != nil {
					return err
				}
				if count >= limit {
					return jqStop
				}
				return nil
			})
			if err == jqStop {
				return nil
			}
			return err
		})
	case "nth/1":
		return each(0, func(nv any) error {
			v, err := jqIndex(in, nv)
			if err != nil {
				return err
			}
			return emit(v)
		})
	case "nth/2":
		return each(0, func(nv any) error {
			want, count := int(jqNum(nv)), 0
			if want < 0 {
				return jqErr("Out of bounds negative array index")
			}
			err := m.eval(args[1], in, vars, func(v any) error {
				if count == want {
					if err := emit(v); err != nil {
						return err
					}
					return jqStop
				}
				count++
				return nil
			})
			if err == jqStop {
				return nil
			}
			return err
		})
	case "range/1", "range/2", "range/3":
		var bounds [][]any
		for i := range args {
			vals, err := m.collect(args[i], in, vars)
			if err != nil {
				return err
			}
			bounds = append(bounds, vals)
		}
		run := func(from, to, step float64) error {
			if step == 0 {
				return nil
			}
			for x, count := from, 0; (step > 0 && x < to) || (step < 0 && x > to); x += step {
				if count++; count > 100000 {
					return jqErr("range is limited to 100000 values in the lab")
				}
				if err := emit(x); err != nil {
					return err
				}
			}
			return nil
		}
		switch len(args) {
		case 1:
			for _, to := range bounds[0] {
				if err := run(0, jqNum(to), 1); err != nil {
					return err
				}
			}
		case 2:
			for _, f := range bounds[0] {
				for _, to := range bounds[1] {
					if err := run(jqNum(f), jqNum(to), 1); err != nil {
						return err
					}
				}
			}
		default:
			for _, f := range bounds[0] {
				for _, to := range bounds[1] {
					for _, st := range bounds[2] {
						if err := run(jqNum(f), jqNum(to), jqNum(st)); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil
	case "until/2":
		v := in
		for i := 0; ; i++ {
			if i > 100000 {
				return jqErr("until did not finish within the lab budget")
			}
			c, _, err := m.first(args[0], v, vars)
			if err != nil {
				return err
			}
			if jqTruthy(c) {
				return emit(v)
			}
			if v, _, err = m.first(args[1], v, vars); err != nil {
				return err
			}
		}
	case "while/2", "repeat/1":
		v := in
		for i := 0; ; i++ {
			if i > 100000 {
				return jqErr("%s did not finish within the lab budget", n.name)
			}
			if key == "while/2" {
				c, _, err := m.first(args[0], v, vars)
				if err != nil || !jqTruthy(c) {
					return err
				}
			}
			if err := emit(v); err != nil {
				return err
			}
			next, ok, err := m.first(args[len(args)-1], v, vars)
			if err != nil || !ok {
				return err
			}
			v = next
		}
	case "IN/1", "IN/2":
		// IN(s): is . among s's outputs; IN(src; s): is any of src among s
		source := []any{in}
		if len(args) == 2 {
			var err error
			if source, err = m.collect(args[0], in, vars); err != nil {
				return err
			}
		}
		found := false
		for _, x := range source {
			err := m.eval(args[len(args)-1], in, vars, func(v any) error {
				if jqCompare(x, v) == 0 {
					found = true
					return jqStop
				}
				return nil
			})
			if err != nil && err != jqStop {
				return err
			}
		}
		return emit(found)
	case "any/1", "all/1":
		arr, ok := in.([]any)
		if !ok {
			return jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		want := key == "any/1"
		for _, e := range arr {
			c, _, err := m.first(args[0], e, vars)
			if err != nil {
				return err
			}
			if jqTruthy(c) == want {
				return emit(want)
			}
		}
		return emit(!want)
	case "any/2", "all/2":
		want := key == "any/2"
		result := !want
		err := m.eval(args[0], in, vars, func(v any) error {
			c, _, err := m.first(args[1], v, vars)
			if err != nil {
				return err
			}
			if jqTruthy(c) == want {
				result = want
				return jqStop
			}
			return nil
		})
		if err != nil && err != jqStop {
			return err
		}
		return emit(result)
	case "sort_by/1", "group_by/1", "unique_by/1", "min_by/1", "max_by/1":
		arr, ok := in.([]any)
		if !ok {
			return jqErr("Cannot index %s with number", jqType(in))
		}
		type keyed struct {
			key any
			val any
		}
		items := make([]keyed, 0, len(arr))
		for _, e := range arr {
			ks, err := m.collect(args[0], e, vars)
			if err != nil {
				return err
			}
			items = append(items, keyed{ks, e})
		}
		sort.SliceStable(items, func(i, j int) bool { return jqCompare(items[i].key, items[j].key) < 0 })
		switch n.name {
		case "sort_by":
			out := make([]any, len(items))
			for i, it := range items {
				out[i] = it.val
			}
			return emit(out)
		case "min_by", "max_by":
			if len(items) == 0 {
				return emit(nil)
			}
			if n.name == "min_by" {
				return emit(items[0].val)
			}
			best := items[len(items)-1]
			return emit(best.val)
		}
		out := []any{}
		for i, it := range items {
			if i > 0 && jqCompare(items[i-1].key, it.key) == 0 {
				if n.name == "group_by" {
					last := out[len(out)-1].([]any)
					out[len(out)-1] = append(last, it.val)
				}
				continue
			}
			if n.name == "group_by" {
				out = append(out, []any{it.val})
			} else {
				out = append(out, it.val)
			}
		}
		return emit(out)
	case "has/1", "contains/1", "inside/1", "startswith/1", "endswith/1", "ltrimstr/1", "rtrimstr/1", "join/1", "split/1",
		"test/1", "test/2", "capture/1", "capture/2", "match/1", "match/2", "split/2", "splits/1", "splits/2",
		"indices/1", "index/1", "rindex/1", "flatten/1", "in/1", "tojson/1", "ascii/1":
		return m.eval(args[0], in, vars, func(a any) error {
			flags := ""
			if len(args) == 2 {
				f, _, err := m.first(args[1], in, vars)
				if err != nil {
					return err
				}
				if f != nil {
					flags, _ = f.(string)
				}
			}
			if n.name == "splits" {
				parts, err := jqRegexSplit(in, a, flags)
				if err != nil {
					return err
				}
				for _, p := range parts {
					if err := emit(p); err != nil {
						return err
					}
				}
				return nil
			}
			if n.name == "match" {
				ms, err := jqMatch(in, a, flags)
				if err != nil {
					return err
				}
				for _, mv := range ms {
					if err := emit(mv); err != nil {
						return err
					}
				}
				return nil
			}
			v, err := jqBuiltin1(n.name, in, a, flags)
			if err != nil {
				return err
			}
			return emit(v)
		})
	case "sub/2", "gsub/2", "sub/3", "gsub/3":
		return each(0, func(re any) error {
			flags := ""
			if n.name == "gsub" {
				flags = "g"
			}
			if len(args) == 3 {
				f, _, err := m.first(args[2], in, vars)
				if err != nil {
					return err
				}
				fs, _ := f.(string)
				flags += fs
			}
			out, err := m.substitute(in, re, args[1], flags, vars)
			if err != nil {
				return err
			}
			return emit(out)
		})
	}
	if len(args) == 0 {
		v, err := jqBuiltin0(n.name, in, m)
		if err == errJqUnknown {
			return jqErr("%s/0 is not defined", n.name)
		}
		if err != nil {
			return err
		}
		if vs, ok := v.(jqStream); ok {
			for _, x := range vs {
				if err := emit(x); err != nil {
					return err
				}
			}
			return nil
		}
		return emit(v)
	}
	return jqErr("%s/%d is not defined", n.name, len(args))
}

// jqStream is a builtin result that emits several values.
type jqStream []any

var errJqUnknown = errors.New("unknown")

func jqNum(v any) float64 { f, _ := v.(float64); return f }

func jqBuiltin0(name string, in any, m *jqMachine) (any, error) {
	switch name {
	case "length":
		switch x := in.(type) {
		case nil:
			return 0.0, nil
		case bool:
			return nil, jqErr("%s has no length", jqDesc(in))
		case float64:
			return math.Abs(x), nil
		case string:
			return float64(utf8.RuneCountInString(x)), nil
		case []any:
			return float64(len(x)), nil
		case *jqObject:
			return float64(len(x.keys)), nil
		}
	case "utf8bytelength":
		s, ok := in.(string)
		if !ok {
			return nil, jqErr("%s only strings have UTF-8 byte length", jqDesc(in))
		}
		return float64(len(s)), nil
	case "keys", "keys_unsorted":
		switch x := in.(type) {
		case *jqObject:
			if name == "keys" {
				return jqStrings(x.sortedKeys()), nil
			}
			return jqStrings(x.keys), nil
		case []any:
			out := make([]any, len(x))
			for i := range x {
				out[i] = float64(i)
			}
			return out, nil
		}
		return nil, jqErr("%s has no keys", jqDesc(in))
	case "values":
		if in == nil {
			return jqStream{}, nil
		}
		return in, nil
	case "nulls", "booleans", "numbers", "strings", "arrays", "objects", "iterables", "scalars":
		t := jqType(in)
		ok := map[string]bool{"nulls": t == "null", "booleans": t == "boolean", "numbers": t == "number", "strings": t == "string",
			"arrays": t == "array", "objects": t == "object", "iterables": t == "array" || t == "object", "scalars": t != "array" && t != "object"}[name]
		if ok {
			return in, nil
		}
		return jqStream{}, nil
	case "add":
		var acc any
		switch x := in.(type) {
		case []any:
			for _, e := range x {
				var err error
				if acc, err = jqBinop("+", acc, e); err != nil {
					return nil, err
				}
			}
		case *jqObject:
			for _, k := range x.keys {
				var err error
				if acc, err = jqBinop("+", acc, x.vals[k]); err != nil {
					return nil, err
				}
			}
		case nil:
		default:
			return nil, jqErr("Cannot iterate over %s", jqDesc(in))
		}
		return acc, nil
	case "any", "all":
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		for _, e := range arr {
			if jqTruthy(e) == (name == "any") {
				return name == "any", nil
			}
		}
		return name != "any", nil
	case "flatten":
		return jqBuiltin1("flatten", in, 1e9, "")
	case "floor", "ceil", "round", "sqrt", "fabs", "abs", "log", "exp", "log10", "log2", "trunc":
		f, ok := in.(float64)
		if !ok {
			return nil, jqErr("%s number required", jqDesc(in))
		}
		fn := map[string]func(float64) float64{"floor": math.Floor, "ceil": math.Ceil, "round": math.Round, "sqrt": math.Sqrt,
			"fabs": math.Abs, "abs": math.Abs, "log": math.Log, "exp": math.Exp, "log10": math.Log10, "log2": math.Log2, "trunc": math.Trunc}[name]
		return fn(f), nil
	case "infinite":
		return math.Inf(1), nil
	case "nan":
		return math.NaN(), nil
	case "isinfinite":
		return math.IsInf(jqNum(in), 0), nil
	case "isnan":
		return math.IsNaN(jqNum(in)), nil
	case "isnormal":
		f := jqNum(in)
		return f != 0 && !math.IsNaN(f) && !math.IsInf(f, 0), nil
	case "tostring":
		if s, ok := in.(string); ok {
			return s, nil
		}
		return jqText(in), nil
	case "tonumber":
		switch x := in.(type) {
		case float64:
			return x, nil
		case string:
			f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil {
				return nil, jqErr("Cannot parse '%s' as JSON", x)
			}
			return f, nil
		}
		return nil, jqErr("%s cannot be parsed as a number", jqDesc(in))
	case "type":
		return jqType(in), nil
	case "ascii_downcase", "ascii_upcase", "trim", "ltrim", "rtrim", "explode":
		s, ok := in.(string)
		if !ok {
			return nil, jqErr("%s cannot be %s", jqDesc(in), map[string]string{"explode": "exploded", "trim": "trimmed", "ltrim": "trimmed", "rtrim": "trimmed"}[name]+map[bool]string{true: "case-converted"}[strings.HasPrefix(name, "ascii")])
		}
		switch name {
		case "ascii_downcase":
			return strings.Map(func(r rune) rune {
				if r >= 'A' && r <= 'Z' {
					return r + 32
				}
				return r
			}, s), nil
		case "ascii_upcase":
			return strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' {
					return r - 32
				}
				return r
			}, s), nil
		case "trim":
			return strings.TrimSpace(s), nil
		case "ltrim":
			return strings.TrimLeft(s, " \t\n\r\f\v"), nil
		case "rtrim":
			return strings.TrimRight(s, " \t\n\r\f\v"), nil
		}
		var out []any
		for _, r := range s {
			out = append(out, float64(r))
		}
		if out == nil {
			out = []any{}
		}
		return out, nil
	case "implode":
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		var b strings.Builder
		for _, e := range arr {
			b.WriteRune(rune(jqNum(e)))
		}
		return b.String(), nil
	case "sort", "unique":
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("%s cannot be sorted, as it is not an array", jqDesc(in))
		}
		out := append([]any(nil), arr...)
		sort.SliceStable(out, func(i, j int) bool { return jqCompare(out[i], out[j]) < 0 })
		if name == "unique" {
			var u []any
			for i, e := range out {
				if i == 0 || jqCompare(out[i-1], e) != 0 {
					u = append(u, e)
				}
			}
			out = u
		}
		if out == nil {
			out = []any{}
		}
		return out, nil
	case "min", "max":
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("%s cannot be iterated over", jqDesc(in))
		}
		if len(arr) == 0 {
			return nil, nil
		}
		best := arr[0]
		for _, e := range arr[1:] {
			c := jqCompare(e, best)
			if (name == "min" && c < 0) || (name == "max" && c >= 0) {
				best = e
			}
		}
		return best, nil
	case "reverse":
		switch x := in.(type) {
		case nil:
			return []any{}, nil
		case string:
			r := []rune(x)
			for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
				r[i], r[j] = r[j], r[i]
			}
			return string(r), nil
		case []any:
			out := make([]any, len(x))
			for i, e := range x {
				out[len(x)-1-i] = e
			}
			return out, nil
		}
		return nil, jqErr("Cannot reverse %s", jqDesc(in))
	case "first", "last":
		i := 0.0
		if name == "last" {
			i = -1
		}
		return jqIndex(in, i)
	case "tojson":
		return jqText(in), nil
	case "fromjson":
		s, ok := in.(string)
		if !ok {
			return nil, jqErr("%s cannot be parsed as JSON", jqDesc(in))
		}
		vals, err := jqDecodeAll(s)
		if err != nil || len(vals) != 1 {
			return nil, jqErr("%s (while parsing '%s')", "Unfinished JSON term", s)
		}
		return vals[0], nil
	case "to_entries", "from_entries":
		return nil, errJqUnknown
	case "transpose":
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		width := 0
		for _, row := range arr {
			if r, ok := row.([]any); ok {
				width = max(width, len(r))
			}
		}
		out := []any{}
		for c := 0; c < width; c++ {
			col := []any{}
			for _, row := range arr {
				r, _ := row.([]any)
				if c < len(r) {
					col = append(col, r[c])
				} else {
					col = append(col, nil)
				}
			}
			out = append(out, col)
		}
		return out, nil
	case "now", "todate", "fromdate", "fromdateiso8601", "todateiso8601", "mktime", "gmtime", "strftime", "localtime":
		return nil, jqErr("%s is not available in the lab's jq (time functions are not simulated)", name)
	case "halt":
		return jqStream{}, nil
	case "input_line_number":
		return 0.0, nil
	case "builtins":
		return jqStrings([]string{"length/0", "keys/0", "map/1", "select/1", "to_entries/0", "from_entries/0", "with_entries/1"}), nil
	case "ascii":
		return string(rune(jqNum(in))), nil
	case "getpath", "splits", "test", "has", "contains":
		return nil, jqErr("%s/0 is not defined", name)
	}
	return nil, errJqUnknown
}

func jqBuiltin1(name string, in, a any, flags string) (any, error) {
	str := func(v any, what string) (string, error) {
		s, ok := v.(string)
		if !ok {
			return "", jqErr("%s %s", jqDesc(v), what)
		}
		return s, nil
	}
	switch name {
	case "has":
		switch x := in.(type) {
		case *jqObject:
			k, ok := a.(string)
			if !ok {
				return nil, jqErr("Cannot check whether object has a key of type %s", jqType(a))
			}
			_, has := x.get(k)
			return has, nil
		case []any:
			f, ok := a.(float64)
			if !ok {
				return nil, jqErr("Cannot check whether array has a key of type %s", jqType(a))
			}
			return f >= 0 && int(f) < len(x), nil
		}
		return nil, jqErr("Cannot check whether %s has a key", jqType(in))
	case "in":
		return jqBuiltin1("has", a, in, "")
	case "contains":
		return jqContains(in, a)
	case "inside":
		return jqContains(a, in)
	case "startswith", "endswith", "ltrimstr", "rtrimstr":
		s, ok1 := in.(string)
		p, ok2 := a.(string)
		if !ok1 || !ok2 {
			if name == "ltrimstr" || name == "rtrimstr" {
				return in, nil
			}
			return nil, jqErr("%s() requires string inputs", name)
		}
		switch name {
		case "startswith":
			return strings.HasPrefix(s, p), nil
		case "endswith":
			return strings.HasSuffix(s, p), nil
		case "ltrimstr":
			return strings.TrimPrefix(s, p), nil
		}
		return strings.TrimSuffix(s, p), nil
	case "join":
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		sep, err := str(a, "cannot be used as a separator")
		if err != nil {
			return nil, err
		}
		var parts []string
		for _, e := range arr {
			switch x := e.(type) {
			case nil:
				parts = append(parts, "")
			case string:
				parts = append(parts, x)
			case float64, bool:
				parts = append(parts, jqText(x))
			default:
				return nil, jqErr("Cannot join with %s", jqType(e))
			}
		}
		return strings.Join(parts, sep), nil
	case "split":
		s, err := str(in, "cannot be split, as it is not a string")
		if err != nil {
			return nil, err
		}
		sep, err := str(a, "cannot be used to split")
		if err != nil {
			return nil, err
		}
		if flags != "" || name == "split" && flags != "" {
			parts, err := jqRegexSplit(s, sep, flags)
			return parts, err
		}
		return jqSplit(s, sep), nil
	case "test":
		re, err := jqRegexp(a, flags)
		if err != nil {
			return nil, err
		}
		s, err := str(in, "cannot be matched, as it is not a string")
		if err != nil {
			return nil, err
		}
		return re.MatchString(s), nil
	case "capture":
		re, err := jqRegexp(a, flags)
		if err != nil {
			return nil, err
		}
		s, err := str(in, "cannot be matched, as it is not a string")
		if err != nil {
			return nil, err
		}
		m := re.FindStringSubmatch(s)
		if m == nil {
			return jqStream{}, nil
		}
		out := jqNewObject()
		for i, name := range re.SubexpNames() {
			if i > 0 && name != "" {
				out.set(name, m[i])
			}
		}
		return out, nil
	case "indices", "index", "rindex":
		var idx []any
		switch x := in.(type) {
		case nil:
			return nil, nil
		case string:
			sub, ok := a.(string)
			if !ok || sub == "" {
				return nil, nil
			}
			for i := 0; i+len(sub) <= len(x); i++ {
				if x[i:i+len(sub)] == sub {
					idx = append(idx, float64(utf8.RuneCountInString(x[:i])))
				}
			}
		case []any:
			sub, ok := a.([]any)
			if !ok {
				sub = []any{a}
			}
			for i := 0; i+len(sub) <= len(x) && len(sub) > 0; i++ {
				match := true
				for j := range sub {
					if jqCompare(x[i+j], sub[j]) != 0 {
						match = false
						break
					}
				}
				if match {
					idx = append(idx, float64(i))
				}
			}
		default:
			return nil, jqErr("Cannot determine indices in %s", jqDesc(in))
		}
		switch name {
		case "index":
			if len(idx) == 0 {
				return nil, nil
			}
			return idx[0], nil
		case "rindex":
			if len(idx) == 0 {
				return nil, nil
			}
			return idx[len(idx)-1], nil
		}
		if idx == nil {
			idx = []any{}
		}
		return idx, nil
	case "flatten":
		depth := jqNum(a)
		if depth < 0 {
			return nil, jqErr("flatten depth must not be negative")
		}
		arr, ok := in.([]any)
		if !ok {
			return nil, jqErr("Cannot iterate over %s", jqIterDesc(in))
		}
		var flat func(xs []any, d float64) []any
		flat = func(xs []any, d float64) []any {
			out := []any{}
			for _, e := range xs {
				if sub, ok := e.([]any); ok && d > 0 {
					out = append(out, flat(sub, d-1)...)
				} else {
					out = append(out, e)
				}
			}
			return out
		}
		return flat(arr, depth), nil
	case "tojson":
		return jqText(a), nil
	}
	return nil, jqErr("%s/1 is not defined", name)
}

func jqContains(a, b any) (bool, error) {
	if jqType(a) != jqType(b) {
		return false, jqErr("%s and %s cannot have their containment checked", jqDesc(a), jqDesc(b))
	}
	switch x := a.(type) {
	case string:
		return strings.Contains(x, b.(string)), nil
	case []any:
		for _, want := range b.([]any) {
			found := false
			for _, have := range x {
				if jqType(have) != jqType(want) {
					continue
				}
				if ok, _ := jqContains(have, want); ok {
					found = true
					break
				}
			}
			if !found {
				return false, nil
			}
		}
		return true, nil
	case *jqObject:
		y := b.(*jqObject)
		for _, k := range y.keys {
			have, ok := x.get(k)
			if !ok {
				return false, nil
			}
			if c, err := jqContains(have, y.vals[k]); err != nil || !c {
				return false, err
			}
		}
		return true, nil
	}
	return jqCompare(a, b) == 0, nil
}

func jqRegexp(pattern any, flags string) (*regexp.Regexp, error) {
	p, ok := pattern.(string)
	if !ok {
		return nil, jqErr("%s cannot be matched, as it is not a string", jqDesc(pattern))
	}
	prefix := ""
	if strings.Contains(flags, "i") {
		prefix += "i"
	}
	if strings.Contains(flags, "s") {
		prefix += "s"
	}
	if strings.Contains(flags, "x") {
		p = regexp.MustCompile(`\s+|#[^\n]*`).ReplaceAllString(p, "")
	}
	if prefix != "" {
		p = "(?" + prefix + ")" + p
	}
	re, err := regexp.Compile(p)
	if err != nil {
		return nil, jqErr("%s (at offset 0) is not a valid regex", pattern)
	}
	return re, nil
}

func jqRegexSplit(in, pattern any, flags string) ([]any, error) {
	s, ok := in.(string)
	if !ok {
		return nil, jqErr("%s cannot be matched, as it is not a string", jqDesc(in))
	}
	re, err := jqRegexp(pattern, flags)
	if err != nil {
		return nil, err
	}
	return jqStrings(re.Split(s, -1)), nil
}

func jqMatch(in, pattern any, flags string) ([]any, error) {
	s, ok := in.(string)
	if !ok {
		return nil, jqErr("%s cannot be matched, as it is not a string", jqDesc(in))
	}
	re, err := jqRegexp(pattern, flags)
	if err != nil {
		return nil, err
	}
	n := 1
	if strings.Contains(flags, "g") {
		n = -1
	}
	var out []any
	names := re.SubexpNames()
	for _, loc := range re.FindAllStringSubmatchIndex(s, n) {
		mo := jqNewObject()
		mo.set("offset", float64(utf8.RuneCountInString(s[:loc[0]])))
		mo.set("length", float64(utf8.RuneCountInString(s[loc[0]:loc[1]])))
		mo.set("string", s[loc[0]:loc[1]])
		caps := []any{}
		for g := 1; g < len(names); g++ {
			c := jqNewObject()
			if loc[2*g] < 0 {
				c.set("offset", -1.0)
				c.set("length", 0.0)
				c.set("string", nil)
			} else {
				c.set("offset", float64(utf8.RuneCountInString(s[:loc[2*g]])))
				c.set("length", float64(utf8.RuneCountInString(s[loc[2*g]:loc[2*g+1]])))
				c.set("string", s[loc[2*g]:loc[2*g+1]])
			}
			if names[g] != "" {
				c.set("name", names[g])
			} else {
				c.set("name", nil)
			}
			caps = append(caps, c)
		}
		mo.set("captures", caps)
		out = append(out, mo)
	}
	return out, nil
}

// substitute implements sub and gsub: the replacement is a jq string
// evaluated with the match's named captures as its input.
func (m *jqMachine) substitute(in, pattern any, repl *jqNode, flags string, vars *jqVars) (any, error) {
	s, ok := in.(string)
	if !ok {
		return nil, jqErr("%s cannot be matched, as it is not a string", jqDesc(in))
	}
	re, err := jqRegexp(pattern, flags)
	if err != nil {
		return nil, err
	}
	n := 1
	if strings.Contains(flags, "g") {
		n = -1
	}
	var b strings.Builder
	last := 0
	for _, loc := range re.FindAllStringSubmatchIndex(s, n) {
		caps := jqNewObject()
		for g, name := range re.SubexpNames() {
			if g > 0 && name != "" && loc[2*g] >= 0 {
				caps.set(name, s[loc[2*g]:loc[2*g+1]])
			}
		}
		r, _, err := m.first(repl, caps, vars)
		if err != nil {
			return nil, err
		}
		rs, ok := r.(string)
		if !ok {
			return nil, jqErr("%s cannot be added to a string", jqDesc(r))
		}
		b.WriteString(s[last:loc[0]])
		b.WriteString(rs)
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String(), nil
}

// ---- the jq command

const jqUsage = "Usage:\tjq [OPTIONS] FILTER [FILES...]\n\njq is a tool for processing JSON inputs (the lab runs a subset of jq 1.7).\n" +
	"  -r raw strings  -j no newlines  -c compact  -n null input  -s slurp  -e exit status\n" +
	"  -R raw input  -S sort keys  -a ASCII  --tab  --indent N  --arg NAME VALUE  --argjson NAME JSON\n"

func (s *Shell) jq(cmd string, args []string, in *stream) (outcome, error) {
	opts := map[string]bool{}
	indent := "  "
	named := jqNewObject()
	var vars *jqVars
	var filter *string
	var files []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if filter != nil && (!strings.HasPrefix(a, "-") || a == "-") {
			files = append(files, a)
			continue
		}
		switch {
		case a == "--arg" || a == "--argjson":
			if i+2 >= len(args) {
				return outcome{err: "jq: " + a + " takes two parameters (e.g. " + a + " varname value)\n" + jqUsage, status: 2}, nil
			}
			name, value := args[i+1], args[i+2]
			var v any = value
			if a == "--argjson" {
				vals, err := jqDecodeAll(value)
				if err != nil || len(vals) != 1 {
					return outcome{err: "jq: invalid JSON text passed to --argjson\n" + jqUsage, status: 2}, nil
				}
				v = vals[0]
			}
			vars = &jqVars{name, v, vars}
			named.set(name, v)
			i += 2
		case a == "--indent":
			if i+1 >= len(args) {
				return outcome{err: "jq: --indent takes one parameter\n", status: 2}, nil
			}
			n, err := strconv.Atoi(args[i+1])
			if err != nil || n < 0 || n > 7 {
				return outcome{err: "jq: Cannot indent more than 7 characters\n", status: 2}, nil
			}
			indent = strings.Repeat(" ", n)
			if n == 0 {
				opts["c"] = true
			}
			i++
		case a == "--tab":
			indent = "\t"
		case a == "--version" || a == "-V":
			return outcome{out: "jq-1.7.1\n"}, nil
		case a == "-h" || a == "--help":
			return outcome{out: jqUsage}, nil
		case strings.HasPrefix(a, "--"):
			long := map[string]string{"--raw-output": "r", "--join-output": "j", "--compact-output": "c", "--null-input": "n", "--slurp": "s",
				"--exit-status": "e", "--raw-input": "R", "--sort-keys": "S", "--ascii-output": "a", "--monochrome-output": "M", "--color-output": "C", "--seq": "x"}[a]
			if long == "" {
				return outcome{err: "jq: Unknown option: " + a + "\n" + jqUsage, status: 2}, nil
			}
			opts[long] = true
		case strings.HasPrefix(a, "-") && len(a) > 1:
			for _, c := range a[1:] {
				if !strings.ContainsRune("rjcnseRSaMC", c) {
					return outcome{err: "jq: Unknown option: " + a + "\n" + jqUsage, status: 2}, nil
				}
				opts[string(c)] = true
			}
		default:
			f := a
			filter = &f
		}
	}
	program := "."
	if filter != nil {
		program = *filter
	}
	prog, err := jqParse(program)
	if err != nil {
		return outcome{err: "jq: error: " + err.Error() + " at <top-level>, line 1:\n" + program + "\njq: 1 compile error\n", status: 3}, nil
	}
	// inputs
	var values []any
	var o outcome
	where := "<stdin>"
	for _, src := range s.inputs(files, in) {
		if src.err != nil {
			o.err += "jq: error: Could not open " + src.name + ": " + src.err.Error() + "\n"
			o.status = 2
			continue
		}
		if src.name != "-" {
			where = src.name
		}
		if opts["R"] {
			if opts["s"] {
				values = append(values, src.data)
				continue
			}
			for _, line := range splitLines(src.data) {
				values = append(values, line)
			}
			continue
		}
		vals, err := jqDecodeAll(src.data)
		values = append(values, vals...)
		if err != nil {
			o.err += "jq: error (at " + where + ":" + strconv.Itoa(strings.Count(src.data, "\n")) + "): Cannot parse input: " + jqParseMessage(err) + "\n"
			o.status = 2
		}
	}
	if opts["s"] && !opts["R"] {
		if values == nil {
			values = []any{}
		}
		values = []any{values}
	}
	env := jqNewObject()
	for _, name := range (labEnv{s}).names() {
		env.set(name, labEnv{s}.Get(name).Str)
	}
	m := &jqMachine{stopped: s.stopped, env: env}
	vars = &jqVars{"__named", named, vars}
	vars = &jqVars{"__prog_args", []any{}, vars}
	if opts["n"] {
		m.inputs = values
		values = []any{nil}
	}
	style := jqStyle{indent: indent, sortKeys: opts["S"], ascii: opts["a"]}
	if opts["c"] {
		style.indent = ""
	}
	var out strings.Builder
	var last any
	produced := false
	for len(values) > 0 {
		v := values[0]
		values = values[1:]
		if !opts["n"] {
			m.inputs = values
		}
		err := m.eval(prog, v, vars, func(r any) error {
			produced, last = true, r
			if str, ok := r.(string); ok && (opts["r"] || opts["j"]) {
				out.WriteString(str)
			} else {
				jqWrite(&out, r, style, 0)
			}
			if !opts["j"] {
				out.WriteByte('\n')
			}
			if out.Len() > maxOutput {
				return errors.New("jq: output exceeds 64 KiB")
			}
			return nil
		})
		if !opts["n"] {
			values = m.inputs
		}
		var je *jqError
		switch {
		case errors.As(err, &je):
			msg := je.Error()
			if _, isString := je.value.(string); !isString {
				msg = jqText(je.value) + " (not a string)"
			}
			o.err += "jq: error (at " + where + ":" + strconv.Itoa(max(1, strings.Count(in.data, "\n"))) + "): " + msg + "\n"
			o.status = 5
		case err != nil && strings.Contains(err.Error(), "stopped"):
			return outcome{out: out.String()}, err
		case err != nil:
			o.out = out.String()
			o.err += err.Error() + "\n"
			o.status = 5
			return o, nil
		}
	}
	o.out = out.String()
	o.err = m.debug.String() + o.err
	if opts["e"] && o.status == 0 {
		switch {
		case !produced:
			o.status = 4
		case !jqTruthy(last):
			o.status = 1
		}
	}
	return o, nil
}

func jqParseMessage(err error) string {
	msg := err.Error()
	if strings.Contains(msg, "invalid character") {
		return "Invalid literal (" + strings.TrimPrefix(msg, "invalid character ") + ")"
	}
	if msg == "unexpected EOF" {
		return "Unfinished JSON term at EOF"
	}
	return msg
}

// ---- yq: the same evaluator over YAML documents

const yqVersion = "yq (https://github.com/mikefarah/yq/) version v4.44.6"

func (s *Shell) yq(cmd string, args []string, in *stream) (outcome, error) {
	output := "yaml"
	inPlace, nullInput, raw := false, false, true
	var filter *string
	var files []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "e" || a == "eval" || a == "eval-all" || a == "ea") && filter == nil && len(files) == 0:
		case a == "--version" || a == "-V":
			return outcome{out: yqVersion + "\n"}, nil
		case a == "-i" || a == "--inplace":
			inPlace = true
		case a == "-n" || a == "--null-input":
			nullInput = true
		case a == "-r" || a == "--unwrapScalar" || a == "-M" || a == "-C" || a == "-e" || a == "-P" || a == "--prettyPrint":
		case a == "-o" || a == "--output-format" || a == "-p" || a == "--input-format":
			if i+1 >= len(args) {
				return failure("Error: flag needs an argument: " + a)
			}
			if a == "-o" || a == "--output-format" {
				output = args[i+1]
			}
			i++
		case strings.HasPrefix(a, "-o=") || strings.HasPrefix(a, "--output-format="):
			_, output, _ = strings.Cut(a, "=")
		case strings.HasPrefix(a, "-o") && len(a) > 2:
			output = a[2:]
		case strings.HasPrefix(a, "-") && a != "-":
			return failure("Error: unknown shorthand flag: '" + strings.TrimLeft(a, "-") + "' in " + a)
		case filter == nil:
			f := a
			filter = &f
		default:
			files = append(files, a)
		}
	}
	program := "."
	if filter != nil {
		program = *filter
	}
	prog, err := jqParse(program)
	if err != nil {
		return failure("Error: bad expression: " + err.Error())
	}
	var docs []any
	if nullInput {
		docs = []any{nil}
	} else {
		srcs := s.inputs(files, in)
		for _, src := range srcs {
			if src.err != nil {
				return failure("Error: open " + src.name + ": no such file or directory")
			}
			parsed, err := parseYAMLDocuments(src.data)
			if err != nil {
				return failure("Error: bad file '" + src.name + "': " + err.Error())
			}
			for _, d := range parsed {
				docs = append(docs, jqFromGo(d))
			}
		}
	}
	m := &jqMachine{stopped: s.stopped, env: jqNewObject()}
	for _, name := range (labEnv{s}).names() {
		m.env.set(name, labEnv{s}.Get(name).Str)
	}
	var results []any
	for _, d := range docs {
		out, err := m.collect(prog, d, nil)
		var je *jqError
		if errors.As(err, &je) {
			return failure("Error: " + je.Error())
		}
		if err != nil {
			return outcome{}, err
		}
		results = append(results, out...)
	}
	var b strings.Builder
	for i, r := range results {
		switch {
		case output == "json" || output == "j":
			jqWrite(&b, r, jqStyle{indent: "  "}, 0)
			b.WriteByte('\n')
		default:
			if i > 0 && (inPlace || len(docs) > 1) {
				b.WriteString("---\n")
			}
			switch x := r.(type) {
			case string:
				if raw {
					b.WriteString(x + "\n")
				}
			case nil:
				b.WriteString("null\n")
			case float64, bool:
				b.WriteString(jqText(x) + "\n")
			case []any:
				if len(x) == 0 {
					b.WriteString("[]\n")
				} else {
					b.WriteString(marshalYAML(jqToGo(x)))
				}
			case *jqObject:
				if len(x.keys) == 0 {
					b.WriteString("{}\n")
				} else {
					b.WriteString(marshalYAML(jqToGo(x)))
				}
			}
		}
	}
	if inPlace {
		if len(files) != 1 {
			return failure("Error: write in place flag only applicable when giving an expression and at least one file")
		}
		p, err := s.resolve(files[0])
		if err != nil {
			return failure("Error: " + err.Error())
		}
		if err := s.store(p, b.String()); err != nil {
			return failure("Error: " + err.Error())
		}
		return outcome{}, nil
	}
	return outcome{out: clip(b.String())}, nil
}
