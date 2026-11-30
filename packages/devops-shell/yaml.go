package main

// The YAML a Kubernetes manifest uses, and no more: block mappings and
// sequences (including the "- key: value" item form and sequences written at
// their key's indentation), plain and quoted scalars, | and > block scalars,
// one-line flow collections, comments and --- between documents. Anchors,
// tags and multi-line flow collections are reported, not guessed at.
import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type yamlLine struct {
	indent int
	text   string // without indentation and trailing comment
	raw    string // the whole line, for block scalars
	number int
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

// parseYAMLDocuments splits on --- and parses each non-empty document.
func parseYAMLDocuments(source string) ([]any, error) {
	if len(source) > maxFile {
		return nil, errors.New("manifest exceeds 64 KiB")
	}
	var docs []any
	var current []string
	flush := func(firstLine int) error {
		doc, err := parseYAML(strings.Join(current, "\n"), firstLine)
		current = nil
		if err != nil {
			return err
		}
		if doc != nil {
			docs = append(docs, doc)
		}
		return nil
	}
	first := 1
	for i, line := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimRight(line, " \t")
		if trimmed == "---" || strings.HasPrefix(trimmed, "--- ") || trimmed == "..." {
			if err := flush(first); err != nil {
				return nil, err
			}
			first = i + 2
			continue
		}
		current = append(current, line)
	}
	if err := flush(first); err != nil {
		return nil, err
	}
	return docs, nil
}

func parseYAML(source string, firstLine int) (any, error) {
	p := &yamlParser{}
	for i, raw := range strings.Split(source, "\n") {
		if strings.Contains(raw, "\t") && strings.TrimLeft(raw, "\t") != raw {
			return nil, fmt.Errorf("line %d: found a tab character used for indentation", firstLine+i)
		}
		content := strings.TrimLeft(raw, " ")
		indent := len(raw) - len(content)
		content = stripComment(content)
		p.lines = append(p.lines, yamlLine{indent: indent, text: strings.TrimRight(content, " "), raw: raw, number: firstLine + i})
	}
	p.skipBlank()
	if p.pos >= len(p.lines) {
		return nil, nil
	}
	v, err := p.node(p.lines[p.pos].indent)
	if err != nil {
		return nil, err
	}
	p.skipBlank()
	if p.pos < len(p.lines) {
		return nil, fmt.Errorf("line %d: unexpected indentation", p.lines[p.pos].number)
	}
	return v, nil
}

func stripComment(s string) string {
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\'' && !inDouble:
			inSingle = !inSingle
		case c == '"' && !inSingle:
			if i == 0 || s[i-1] != '\\' {
				inDouble = !inDouble
			}
		case c == '#' && !inSingle && !inDouble && (i == 0 || s[i-1] == ' '):
			return s[:i]
		}
	}
	return s
}

func (p *yamlParser) skipBlank() {
	for p.pos < len(p.lines) && p.lines[p.pos].text == "" {
		p.pos++
	}
}

func isSequenceItem(text string) bool { return text == "-" || strings.HasPrefix(text, "- ") }

func (p *yamlParser) node(indent int) (any, error) {
	p.skipBlank()
	if p.pos >= len(p.lines) {
		return nil, nil
	}
	line := p.lines[p.pos]
	if line.indent < indent {
		return nil, nil
	}
	if isSequenceItem(line.text) {
		return p.sequence(line.indent)
	}
	if _, _, ok := splitKey(line.text); ok {
		return p.mapping(line.indent)
	}
	p.pos++
	return scalarOrFlow(line.text, line.number)
}

func (p *yamlParser) sequence(indent int) (any, error) {
	var out []any
	for {
		p.skipBlank()
		if p.pos >= len(p.lines) {
			return out, nil
		}
		line := p.lines[p.pos]
		if line.indent != indent || !isSequenceItem(line.text) {
			if line.indent > indent {
				return nil, fmt.Errorf("line %d: unexpected indentation in a list", line.number)
			}
			return out, nil
		}
		rest := strings.TrimLeft(strings.TrimPrefix(line.text, "-"), " ")
		if rest == "" {
			p.pos++
			v, err := p.node(indent + 1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			continue
		}
		// "- key: value" starts a mapping whose keys line up with "key".
		inner := indent + (len(line.text) - len(rest))
		if _, _, ok := splitKey(rest); ok || isSequenceItem(rest) {
			p.lines[p.pos] = yamlLine{indent: inner, text: rest, raw: line.raw, number: line.number}
			v, err := p.node(inner)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			continue
		}
		p.pos++
		v, err := scalarOrFlow(rest, line.number)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

func (p *yamlParser) mapping(indent int) (any, error) {
	out := map[string]any{}
	for {
		p.skipBlank()
		if p.pos >= len(p.lines) {
			return out, nil
		}
		line := p.lines[p.pos]
		if line.indent < indent {
			return out, nil
		}
		if line.indent > indent {
			return nil, fmt.Errorf("line %d: unexpected indentation", line.number)
		}
		if isSequenceItem(line.text) {
			return out, nil
		}
		key, value, ok := splitKey(line.text)
		if !ok {
			return nil, fmt.Errorf("line %d: expected \"key: value\", found %q", line.number, line.text)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("line %d: key %q appears twice", line.number, key)
		}
		p.pos++
		switch {
		case value == "":
			p.skipBlank()
			if p.pos < len(p.lines) {
				next := p.lines[p.pos]
				// A list may sit at its key's own indentation.
				if next.indent > indent || (next.indent == indent && isSequenceItem(next.text)) {
					v, err := p.node(next.indent)
					if err != nil {
						return nil, err
					}
					out[key] = v
					continue
				}
			}
			out[key] = nil
		case strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">"):
			out[key] = p.blockScalar(value, indent)
		case strings.HasPrefix(value, "&") || strings.HasPrefix(value, "*") || strings.HasPrefix(value, "!"):
			return nil, fmt.Errorf("line %d: anchors, aliases and tags are not supported in this lab", line.number)
		default:
			v, err := scalarOrFlow(value, line.number)
			if err != nil {
				return nil, err
			}
			out[key] = v
		}
	}
}

func (p *yamlParser) blockScalar(header string, parent int) string {
	folded := header[0] == '>'
	chomp := ""
	if strings.Contains(header, "-") {
		chomp = "-"
	} else if strings.Contains(header, "+") {
		chomp = "+"
	}
	var lines []string
	indent := -1
	for p.pos < len(p.lines) {
		line := p.lines[p.pos]
		content := strings.TrimLeft(line.raw, " ")
		if content == "" {
			lines = append(lines, "")
			p.pos++
			continue
		}
		lead := len(line.raw) - len(content)
		if lead <= parent {
			break
		}
		if indent < 0 {
			indent = lead
		}
		if lead < indent {
			break
		}
		lines = append(lines, line.raw[indent:])
		p.pos++
	}
	// Trailing blank lines belong to the chomping, not the content.
	trailing := 0
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
		trailing++
	}
	var text string
	if folded {
		var b strings.Builder
		for i, l := range lines {
			if i > 0 {
				if l == "" || lines[i-1] == "" || strings.HasPrefix(l, " ") {
					b.WriteString("\n")
				} else {
					b.WriteString(" ")
				}
			}
			b.WriteString(l)
		}
		text = b.String()
	} else {
		text = strings.Join(lines, "\n")
	}
	switch chomp {
	case "-":
		return text
	case "+":
		return text + strings.Repeat("\n", trailing+1)
	}
	if text == "" {
		return ""
	}
	return text + "\n"
}

// splitKey finds "key: value" or "key:" outside quotes.
func splitKey(text string) (string, string, bool) {
	if text == "" || text[0] == '[' || text[0] == '{' {
		return "", "", false
	}
	if text[0] == '"' || text[0] == '\'' {
		q := text[0]
		for i := 1; i < len(text); i++ {
			if text[i] == q && (q == '\'' || text[i-1] != '\\') {
				if q == '\'' && i+1 < len(text) && text[i+1] == '\'' {
					i++
					continue
				}
				rest := text[i+1:]
				if rest == ":" || strings.HasPrefix(rest, ": ") {
					key, err := unquote(text[:i+1])
					if err != nil {
						return "", "", false
					}
					return key, strings.TrimSpace(strings.TrimPrefix(rest, ":")), true
				}
				return "", "", false
			}
		}
		return "", "", false
	}
	for i := 0; i < len(text); i++ {
		if text[i] == ':' && (i+1 == len(text) || text[i+1] == ' ') {
			return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+1:]), true
		}
	}
	return "", "", false
}

func scalarOrFlow(text string, line int) (any, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "[") || strings.HasPrefix(text, "{") {
		f := &flowParser{s: text}
		v, err := f.value()
		if err == nil {
			f.space()
			if f.i != len(f.s) {
				err = errors.New("unexpected text after a flow collection")
			}
		}
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", line, err)
		}
		return v, nil
	}
	if strings.HasPrefix(text, "\"") || strings.HasPrefix(text, "'") {
		v, err := unquote(text)
		if err != nil {
			return nil, fmt.Errorf("line %d: %v", line, err)
		}
		return v, nil
	}
	return plainScalar(text), nil
}

func unquote(text string) (string, error) {
	if len(text) < 2 || text[len(text)-1] != text[0] {
		return "", errors.New("unterminated quoted string")
	}
	body := text[1 : len(text)-1]
	if text[0] == '\'' {
		return strings.ReplaceAll(body, "''", "'"), nil
	}
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '\\' || i+1 == len(body) {
			b.WriteByte(c)
			continue
		}
		i++
		switch body[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '"', '\\', '/':
			b.WriteByte(body[i])
		case '0':
			b.WriteByte(0)
		default:
			b.WriteByte('\\')
			b.WriteByte(body[i])
		}
	}
	return b.String(), nil
}

func plainScalar(text string) any {
	switch text {
	case "", "~", "null", "Null", "NULL":
		return nil
	case "true", "True", "TRUE":
		return true
	case "false", "False", "FALSE":
		return false
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil && !strings.HasPrefix(text, "+") && !(len(text) > 1 && text[0] == '0') {
		return n
	}
	if strings.ContainsAny(text, ".eE") && !strings.ContainsAny(text, "_:/") {
		if f, err := strconv.ParseFloat(text, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
			return f
		}
	}
	return text
}

type flowParser struct {
	s string
	i int
}

func (f *flowParser) space() {
	for f.i < len(f.s) && f.s[f.i] == ' ' {
		f.i++
	}
}

func (f *flowParser) value() (any, error) {
	f.space()
	if f.i >= len(f.s) {
		return nil, errors.New("unexpected end of a flow collection")
	}
	switch f.s[f.i] {
	case '[':
		f.i++
		out := []any{}
		for {
			f.space()
			if f.i < len(f.s) && f.s[f.i] == ']' {
				f.i++
				return out, nil
			}
			v, err := f.value()
			if err != nil {
				return nil, err
			}
			out = append(out, v)
			f.space()
			if f.i < len(f.s) && f.s[f.i] == ',' {
				f.i++
				continue
			}
			if f.i < len(f.s) && f.s[f.i] == ']' {
				f.i++
				return out, nil
			}
			return nil, errors.New("expected , or ] in a flow list")
		}
	case '{':
		f.i++
		out := map[string]any{}
		for {
			f.space()
			if f.i < len(f.s) && f.s[f.i] == '}' {
				f.i++
				return out, nil
			}
			k, err := f.value()
			if err != nil {
				return nil, err
			}
			f.space()
			if f.i >= len(f.s) || f.s[f.i] != ':' {
				return nil, errors.New("expected : in a flow mapping")
			}
			f.i++
			v, err := f.value()
			if err != nil {
				return nil, err
			}
			out[fmt.Sprint(k)] = v
			f.space()
			if f.i < len(f.s) && f.s[f.i] == ',' {
				f.i++
				continue
			}
			if f.i < len(f.s) && f.s[f.i] == '}' {
				f.i++
				return out, nil
			}
			return nil, errors.New("expected , or } in a flow mapping")
		}
	case '"', '\'':
		q := f.s[f.i]
		start := f.i
		f.i++
		for f.i < len(f.s) {
			if f.s[f.i] == q && (q == '\'' || f.s[f.i-1] != '\\') {
				if q == '\'' && f.i+1 < len(f.s) && f.s[f.i+1] == '\'' {
					f.i += 2
					continue
				}
				f.i++
				return unquote(f.s[start:f.i])
			}
			f.i++
		}
		return nil, errors.New("unterminated quoted string")
	}
	start := f.i
	for f.i < len(f.s) && !strings.ContainsRune(",]}", rune(f.s[f.i])) {
		if f.s[f.i] == ':' && (f.i+1 == len(f.s) || f.s[f.i+1] == ' ') {
			break
		}
		f.i++
	}
	return plainScalar(strings.TrimSpace(f.s[start:f.i])), nil
}

// marshalYAML prints a value the way kubectl -o yaml does: keys sorted,
// two-space indentation, lists of maps as "- key: value".
func marshalYAML(v any) string {
	var b strings.Builder
	writeYAML(&b, v, 0, false)
	return b.String()
}

func writeYAML(b *strings.Builder, v any, indent int, inList bool) {
	pad := strings.Repeat(" ", indent)
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			b.WriteString("{}\n")
			return
		}
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for i, k := range keys {
			if !(inList && i == 0) {
				b.WriteString(pad)
			}
			b.WriteString(yamlKey(k))
			b.WriteString(":")
			writeChild(b, x[k], indent)
		}
	case []any:
		if len(x) == 0 {
			b.WriteString("[]\n")
			return
		}
		for _, item := range x {
			b.WriteString(pad)
			b.WriteString("- ")
			switch it := item.(type) {
			case map[string]any:
				if len(it) == 0 {
					b.WriteString("{}\n")
				} else {
					writeYAML(b, it, indent+2, true)
				}
			case []any:
				b.WriteString("\n")
				writeYAML(b, it, indent+2, false)
			default:
				b.WriteString(yamlScalar(it, indent+2))
				b.WriteString("\n")
			}
		}
	default:
		b.WriteString(pad)
		b.WriteString(yamlScalar(v, indent))
		b.WriteString("\n")
	}
}

func writeChild(b *strings.Builder, v any, indent int) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			b.WriteString(" {}\n")
			return
		}
		b.WriteString("\n")
		writeYAML(b, x, indent+2, false)
	case []any:
		if len(x) == 0 {
			b.WriteString(" []\n")
			return
		}
		b.WriteString("\n")
		writeYAML(b, x, indent, false)
	default:
		b.WriteString(" ")
		b.WriteString(yamlScalar(v, indent+2))
		b.WriteString("\n")
	}
}

func yamlKey(k string) string {
	if k == "" || strings.ContainsAny(k, ":#{}[],&*!|>'\"%@`") || k != strings.TrimSpace(k) {
		return strconv.Quote(k)
	}
	return k
}

func yamlScalar(v any, indent int) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'g', -1, 64)
	case string:
		if strings.Contains(x, "\n") {
			lines := strings.Split(strings.TrimSuffix(x, "\n"), "\n")
			pad := strings.Repeat(" ", indent)
			head := "|"
			if !strings.HasSuffix(x, "\n") {
				head = "|-"
			}
			return head + "\n" + pad + strings.Join(lines, "\n"+pad)
		}
		if needsQuotes(x) {
			return strconv.Quote(x)
		}
		return x
	}
	return fmt.Sprint(v)
}

func needsQuotes(s string) bool {
	if s == "" || s != strings.TrimSpace(s) {
		return true
	}
	if _, isString := plainScalar(s).(string); !isString {
		return true
	}
	if strings.ContainsAny(s[:1], "-?:,[]{}#&*!|>'\"%@`") {
		return true
	}
	return strings.Contains(s, ": ") || strings.Contains(s, " #")
}
