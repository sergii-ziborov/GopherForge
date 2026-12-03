package main

// Smaller tools that tutorials and course scripts type: envsubst, watch,
// timeout, paste, tac, column, stat, md5sum, sha1sum, yes, expr, getopts,
// less/more, bc and hash. Each follows its GNU (or procps, bc) output format
// and exit codes, over the lab's files only.
import (
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var envRef = regexp.MustCompile(`\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))`)

// envsubst replaces $NAME and ${NAME} with variables; with a SHELL-FORMAT
// argument only the variables it names are replaced, the rest stay as text.
func (s *Shell) envsubst(cmd string, args []string, in *stream) (outcome, error) {
	var only map[string]bool
	for _, a := range args {
		switch {
		case a == "-v" || a == "--variables":
			continue
		case strings.HasPrefix(a, "-"):
			return outcome{err: "envsubst: invalid option -- '" + strings.TrimLeft(a, "-") + "'\n", status: 1}, nil
		}
		only = map[string]bool{}
		for _, m := range envRef.FindAllStringSubmatch(a, -1) {
			only[firstNonEmpty(m[1], m[2])] = true
		}
	}
	if len(args) > 0 && (args[0] == "-v" || args[0] == "--variables") {
		var names []string
		for _, m := range envRef.FindAllStringSubmatch(strings.Join(args[1:], " "), -1) {
			names = append(names, firstNonEmpty(m[1], m[2]))
		}
		return outcome{out: joinLines(names)}, nil
	}
	env := labEnv{s}
	out := envRef.ReplaceAllStringFunc(in.rest(), func(ref string) string {
		m := envRef.FindStringSubmatch(ref)
		name := firstNonEmpty(m[1], m[2])
		if only != nil && !only[name] {
			return ref
		}
		return env.Get(name).String()
	})
	return outcome{out: out}, nil
}

// watch runs its command once: the lab cannot keep a screen refreshing, so
// it shows the real header and output and says it did not repeat.
func (s *Shell) watch(cmd string, args []string, in *stream) (outcome, error) {
	interval, title := "2.0", true
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		a := args[0]
		args = args[1:]
		switch {
		case a == "-n" || a == "--interval":
			if len(args) == 0 {
				return failure("watch: option requires an argument -- 'n'")
			}
			interval, args = args[0], args[1:]
		case strings.HasPrefix(a, "-n"):
			interval = a[2:]
		case strings.HasPrefix(a, "--interval="):
			interval = strings.TrimPrefix(a, "--interval=")
		case a == "-t" || a == "--no-title":
			title = false
		case a == "--":
			goto done
		case a == "-d" || a == "--differences" || a == "-x" || a == "--exec" || a == "-c" || a == "--color" || a == "-e" || a == "-g" || a == "-b" || a == "-p" || a == "--precise" || strings.HasPrefix(a, "--differences="):
		default:
			return outcome{err: "watch: invalid option -- '" + strings.TrimLeft(a, "-") + "'\n", status: 1}, nil
		}
	}
done:
	if len(args) == 0 {
		return outcome{err: "\nUsage:\n watch [options] command\n", status: 1}, nil
	}
	if f, err := strconv.ParseFloat(interval, 64); err == nil {
		interval = strconv.FormatFloat(max(f, 0.1), 'f', 1, 64)
	} else {
		return failure("watch: failed to parse argument: '" + interval + "'")
	}
	line := strings.Join(args, " ")
	f, err := parse(line)
	if err != nil {
		return failure("watch: " + err.Error())
	}
	o, err := s.isolated(f.Stmts, &stream{})
	if err != nil {
		var stop *flow
		if !errors.As(err, &stop) {
			return o, err
		}
	}
	if title {
		left := "Every " + interval + "s: " + line
		right := "gopherforge: " + time.Now().UTC().Format("Mon Jan  2 15:04:05 2006")
		pad := max(1, 80-len(left)-len(right))
		o.out = left + strings.Repeat(" ", pad) + right + "\n\n" + o.out
	}
	o.err += "(lab: watch ran the command once; it does not repeat here. Run it again to refresh, or use kubectl get -w / kubectl wait / rollout status.)\n"
	return o, nil
}

// parseInterval reads sleep/timeout durations: 5, 1.5s, 2m, 1h, 1d.
func parseInterval(v string) (float64, bool) {
	scale := 1.0
	switch {
	case strings.HasSuffix(v, "s"):
		v = strings.TrimSuffix(v, "s")
	case strings.HasSuffix(v, "m"):
		scale, v = 60, strings.TrimSuffix(v, "m")
	case strings.HasSuffix(v, "h"):
		scale, v = 3600, strings.TrimSuffix(v, "h")
	case strings.HasSuffix(v, "d"):
		scale, v = 86400, strings.TrimSuffix(v, "d")
	}
	n, err := strconv.ParseFloat(v, 64)
	return n * scale, err == nil && n >= 0
}

// timeout runs a command with a time limit. Lab commands finish at once
// except sleep, so a sleep longer than the limit is cut short with 124.
func (s *Shell) timeout(cmd string, args []string, in *stream) (outcome, error) {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		a := args[0]
		args = args[1:]
		switch {
		case a == "-s" || a == "--signal" || a == "-k" || a == "--kill-after":
			if len(args) == 0 {
				return outcome{err: "timeout: option requires an argument -- '" + strings.TrimLeft(a, "-") + "'\n", status: 125}, nil
			}
			args = args[1:]
		case a == "--preserve-status" || a == "--foreground" || a == "-v" || a == "--verbose" || strings.HasPrefix(a, "--signal=") || strings.HasPrefix(a, "--kill-after=") || strings.HasPrefix(a, "-s") || strings.HasPrefix(a, "-k"):
		default:
			return outcome{err: "timeout: invalid option -- '" + strings.TrimLeft(a, "-") + "'\n", status: 125}, nil
		}
	}
	if len(args) < 2 {
		return outcome{err: "timeout: missing operand\nTry 'timeout --help' for more information.\n", status: 125}, nil
	}
	limit, ok := parseInterval(args[0])
	if !ok {
		return outcome{err: "timeout: invalid time interval '" + args[0] + "'\nTry 'timeout --help' for more information.\n", status: 125}, nil
	}
	rest := args[1:]
	if rest[0] == "sleep" && len(rest) == 2 && limit > 0 {
		if want, ok := parseInterval(rest[1]); ok && want > limit {
			o, err := s.sleep("sleep", []string{strconv.FormatFloat(limit, 'f', -1, 64)}, in)
			if err != nil || o.status != 0 {
				return o, err
			}
			return outcome{status: 124}, nil
		}
	}
	if _, isUtility := utilities[rest[0]]; !isUtility && !strings.Contains(rest[0], "/") {
		return outcome{err: "timeout: failed to run command '" + rest[0] + "': No such file or directory\n", status: 127}, nil
	}
	return s.invoke(rest, in, false)
}

func (s *Shell) paste(cmd string, args []string, in *stream) (outcome, error) {
	args = longOptions(args, map[string]string{"--serial": "-s", "--delimiters": "-d"})
	f, names, err := options(cmd, args, "sd:z")
	if err != nil {
		return optionFailure(err)
	}
	delims := []rune{'\t'}
	if d, ok := f['d']; ok {
		v, _ := escapes(d)
		delims = []rune(v)
		if len(delims) == 0 {
			delims = []rune{0}
		}
	}
	join := func(parts []string) string {
		var b strings.Builder
		for i, p := range parts {
			if i > 0 && delims[(i-1)%len(delims)] != 0 {
				b.WriteRune(delims[(i-1)%len(delims)])
			}
			b.WriteString(p)
		}
		return b.String()
	}
	var o outcome
	var columns [][]string
	stdinUsed := false
	for _, src := range s.inputs(names, in) {
		if src.err != nil {
			o = joinFailure(o, fail(cmd, src.name, src.err))
			continue
		}
		if src.name == "-" && stdinUsed {
			continue
		}
		stdinUsed = stdinUsed || src.name == "-"
		columns = append(columns, splitLines(src.data))
	}
	var out []string
	if f['s'] != "" {
		for _, c := range columns {
			out = append(out, join(c))
		}
	} else {
		rows := 0
		for _, c := range columns {
			rows = max(rows, len(c))
		}
		for r := 0; r < rows; r++ {
			parts := make([]string, len(columns))
			for i, c := range columns {
				if r < len(c) {
					parts[i] = c[r]
				}
			}
			out = append(out, join(parts))
		}
	}
	o.out = joinLines(out)
	return o, nil
}

func (s *Shell) tac(cmd string, args []string, in *stream) (outcome, error) {
	var o outcome
	for _, src := range s.inputs(args, in) {
		if src.err != nil {
			o = joinFailure(o, fail(cmd, src.name, src.err))
			continue
		}
		lines := splitLines(src.data)
		for i := len(lines) - 1; i >= 0; i-- {
			o.out += lines[i] + "\n"
		}
	}
	return o, nil
}

// column -t aligns whitespace- (or -s) separated fields into a table.
func (s *Shell) column(cmd string, args []string, in *stream) (outcome, error) {
	args = longOptions(args, map[string]string{"--table": "-t", "--separator": "-s", "--output-separator": "-o"})
	f, names, err := options(cmd, args, "ts:o:nexc:N:R:")
	if err != nil {
		return optionFailure(err)
	}
	var o outcome
	var data strings.Builder
	for _, src := range s.inputs(names, in) {
		if src.err != nil {
			o = joinFailure(o, fail(cmd, src.name, src.err))
			continue
		}
		data.WriteString(src.data)
	}
	if f['t'] == "" {
		o.out = data.String()
		return o, nil
	}
	sep := "  "
	if v, ok := f['o']; ok {
		sep = v
	}
	var rows [][]string
	var widths []int
	for _, line := range splitLines(data.String()) {
		var cells []string
		if d, ok := f['s']; ok {
			cells = strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(d, r) })
		} else {
			cells = strings.Fields(line)
		}
		if len(cells) == 0 {
			continue
		}
		for i, c := range cells {
			if i >= len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(c))
		}
		rows = append(rows, cells)
	}
	var out strings.Builder
	for _, cells := range rows {
		for i, c := range cells {
			out.WriteString(c)
			if i < len(cells)-1 {
				out.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c)) + sep)
			}
		}
		out.WriteString("\n")
	}
	o.out = out.String()
	return o, nil
}

// stat prints GNU stat's report, or -c FORMAT. The lab keeps no times or
// owners, so those are the lab user's and the current time.
func (s *Shell) stat(cmd string, args []string, in *stream) (outcome, error) {
	var format string
	var names []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-c" || a == "--format" || a == "--printf":
			if i+1 >= len(args) {
				return failure("stat: option requires an argument -- 'c'")
			}
			format = args[i+1]
			if a != "--printf" {
				format += "\n"
			} else {
				format, _ = escapes(format)
			}
			i++
		case strings.HasPrefix(a, "--format=") || strings.HasPrefix(a, "-c") && len(a) > 2:
			format = strings.TrimPrefix(strings.TrimPrefix(a, "--format="), "-c") + "\n"
		case a == "-L" || a == "-f" || a == "-t":
		case strings.HasPrefix(a, "-") && a != "-":
			return outcome{err: "stat: invalid option -- '" + strings.TrimLeft(a, "-") + "'\n", status: 1}, nil
		default:
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		return outcome{err: "stat: missing operand\nTry 'stat --help' for more information.\n", status: 1}, nil
	}
	stamp := time.Now().UTC().Format("2006-01-02 15:04:05.000000000 +0000")
	var o outcome
	for _, name := range names {
		p, err := s.resolve(name)
		_, isFile := s.state.Files[p]
		isDir := s.state.Dirs[p]
		if err != nil || (!isFile && !isDir) {
			o = joinFailure(o, outcome{err: "stat: cannot statx '" + name + "': No such file or directory\n", status: 1})
			continue
		}
		size := len(s.state.Files[p])
		kind := "regular file"
		if isDir {
			size, kind = 4096, "directory"
		} else if size == 0 {
			kind = "regular empty file"
		}
		mode := perm(path.Base(p), isDir)
		octal := map[string]string{"drwxr-xr-x": "755", "-rwxr-xr-x": "755", "-rw-r--r--": "644"}[mode]
		inode := 0
		for _, c := range p {
			inode = (inode*31 + int(c)) % 9000000
		}
		inode += 1000000
		blocks := (size + 4095) / 4096 * 8
		if format == "" {
			o.out += fmt.Sprintf("  File: %s\n  Size: %-10d\tBlocks: %-10d IO Block: 4096   %s\nDevice: 0,42\tInode: %-11d Links: 1\nAccess: (0%s/%s)  Uid: ( 1000/     lab)   Gid: ( 1000/     lab)\nAccess: %s\nModify: %s\nChange: %s\n Birth: %s\n",
				name, size, blocks, kind, inode, octal, mode, stamp, stamp, stamp, stamp)
			continue
		}
		r := strings.NewReplacer("%n", name, "%N", "'"+name+"'", "%s", strconv.Itoa(size), "%F", kind, "%a", octal, "%A", mode,
			"%U", "lab", "%G", "lab", "%u", "1000", "%g", "1000", "%y", stamp, "%x", stamp, "%z", stamp, "%w", stamp,
			"%Y", strconv.FormatInt(time.Now().Unix(), 10), "%i", strconv.Itoa(inode), "%h", "1", "%b", strconv.Itoa(blocks), "%B", "512", "%%", "%")
		o.out += r.Replace(format)
	}
	return o, nil
}

// digest is md5sum and sha1sum: HASH, two spaces, the name ("-" for stdin).
func (s *Shell) digest(cmd string, args []string, in *stream) (outcome, error) {
	var names []string
	for _, a := range args {
		if a == "-c" || a == "--check" {
			return failure(cmd + ": --check is unavailable here; compare the printed sums with diff or [ ]")
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			names = append(names, a)
		}
	}
	var o outcome
	for _, src := range s.inputs(names, in) {
		if src.err != nil {
			o = joinFailure(o, fail(cmd, src.name, src.err))
			continue
		}
		var sum []byte
		if cmd == "md5sum" {
			h := md5.Sum([]byte(src.data))
			sum = h[:]
		} else {
			h := sha1.Sum([]byte(src.data))
			sum = h[:]
		}
		o.out += hex.EncodeToString(sum) + "  " + src.name + "\n"
	}
	return o, nil
}

// yes repeats its line; the lab stops after 1000 lines, more than any
// `yes | head` or `yes | command` needs.
func (s *Shell) yes(cmd string, args []string, in *stream) (outcome, error) {
	line := "y"
	if len(args) > 0 {
		line = strings.Join(args, " ")
	}
	n := min(1000, maxOutput/(len(line)+1)/2)
	return outcome{out: strings.Repeat(line+"\n", n)}, nil
}

// pager is less and more: there is no screen to page, so the text is
// printed whole.
func (s *Shell) pager(cmd string, args []string, in *stream) (outcome, error) {
	var names []string
	number := false
	for _, a := range args {
		switch {
		case a == "-N" || a == "--LINE-NUMBERS":
			number = true
		case strings.HasPrefix(a, "-") && a != "-", strings.HasPrefix(a, "+"):
		default:
			names = append(names, a)
		}
	}
	var o outcome
	for _, src := range s.inputs(names, in) {
		if src.err != nil {
			o = joinFailure(o, fail(cmd, src.name, src.err))
			continue
		}
		if number {
			for i, l := range splitLines(src.data) {
				o.out += fmt.Sprintf("%7d %s\n", i+1, l)
			}
			continue
		}
		o.out += src.data
	}
	return o, nil
}

func (s *Shell) hashBuiltin(cmd string, args []string, in *stream) (outcome, error) {
	if len(args) == 0 {
		return outcome{out: "hash: hash table empty\n"}, nil
	}
	for _, a := range args {
		if !strings.HasPrefix(a, "-") && s.known(a) == "" {
			return outcome{err: "hash: " + a + ": not found\n", status: 1}, nil
		}
	}
	return outcome{}, nil
}

// ---- expr

type exprParser struct {
	args []string
	i    int
}

func (p *exprParser) peek() string {
	if p.i < len(p.args) {
		return p.args[p.i]
	}
	return ""
}

func (p *exprParser) or() (string, error) {
	left, err := p.and()
	for err == nil && p.peek() == "|" {
		p.i++
		var right string
		right, err = p.and()
		if exprNull(left) {
			left = right
			if exprNull(right) {
				left = "0"
			}
		}
	}
	return left, err
}

func (p *exprParser) and() (string, error) {
	left, err := p.compare()
	for err == nil && p.peek() == "&" {
		p.i++
		var right string
		right, err = p.compare()
		if exprNull(left) || exprNull(right) {
			left = "0"
		}
	}
	return left, err
}

func exprNull(v string) bool { return v == "" || v == "0" }

func (p *exprParser) compare() (string, error) {
	left, err := p.sum()
	for err == nil && contains([]string{"=", "==", "!=", "<", "<=", ">", ">="}, p.peek()) {
		op := p.args[p.i]
		p.i++
		var right string
		if right, err = p.sum(); err != nil {
			break
		}
		a, e1 := strconv.ParseInt(left, 10, 64)
		b, e2 := strconv.ParseInt(right, 10, 64)
		c := strings.Compare(left, right)
		if e1 == nil && e2 == nil {
			c = map[bool]int{true: -1, false: 0}[a < b] + map[bool]int{true: 1, false: 0}[a > b]
		}
		ok := map[string]bool{"=": c == 0, "==": c == 0, "!=": c != 0, "<": c < 0, "<=": c <= 0, ">": c > 0, ">=": c >= 0}[op]
		left = map[bool]string{true: "1", false: "0"}[ok]
	}
	return left, err
}

func (p *exprParser) sum() (string, error) {
	left, err := p.product()
	for err == nil && (p.peek() == "+" || p.peek() == "-") {
		op := p.args[p.i]
		p.i++
		var right string
		if right, err = p.product(); err != nil {
			break
		}
		left, err = exprArith(op, left, right)
	}
	return left, err
}

func (p *exprParser) product() (string, error) {
	left, err := p.match()
	for err == nil && (p.peek() == "*" || p.peek() == "/" || p.peek() == "%") {
		op := p.args[p.i]
		p.i++
		var right string
		if right, err = p.match(); err != nil {
			break
		}
		left, err = exprArith(op, left, right)
	}
	return left, err
}

func exprArith(op, l, r string) (string, error) {
	a, e1 := strconv.ParseInt(l, 10, 64)
	b, e2 := strconv.ParseInt(r, 10, 64)
	if e1 != nil || e2 != nil {
		return "", errors.New("non-integer argument")
	}
	switch op {
	case "+":
		return strconv.FormatInt(a+b, 10), nil
	case "-":
		return strconv.FormatInt(a-b, 10), nil
	case "*":
		return strconv.FormatInt(a*b, 10), nil
	}
	if b == 0 {
		return "", errors.New("division by zero")
	}
	if op == "/" {
		return strconv.FormatInt(a/b, 10), nil
	}
	return strconv.FormatInt(a%b, 10), nil
}

func (p *exprParser) match() (string, error) {
	left, err := p.primary()
	for err == nil && p.peek() == ":" {
		p.i++
		var re string
		if re, err = p.primary(); err != nil {
			break
		}
		left, err = exprMatch(left, re)
	}
	return left, err
}

// exprMatch anchors a basic regular expression at the start: a group
// returns what it matched, otherwise the match length.
func exprMatch(s, re string) (string, error) {
	rx, err := compileRegexp("^(?:" + breToRE2(re) + ")")
	if err != nil {
		return "", errors.New("Invalid regular expression")
	}
	m := rx.FindStringSubmatch(s)
	if rx.NumSubexp() > 0 {
		if m == nil {
			return "", nil
		}
		return m[1], nil
	}
	if m == nil {
		return "0", nil
	}
	return strconv.Itoa(utf8.RuneCountInString(m[0])), nil
}

func (p *exprParser) primary() (string, error) {
	if p.i >= len(p.args) {
		return "", errors.New("syntax error: missing argument after '" + p.args[max(0, p.i-1)] + "'")
	}
	t := p.args[p.i]
	p.i++
	need := func(n int) ([]string, error) {
		var out []string
		for k := 0; k < n; k++ {
			v, err := p.primary()
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	switch t {
	case "(":
		v, err := p.or()
		if err != nil {
			return "", err
		}
		if p.peek() != ")" {
			return "", errors.New("syntax error: expecting ')'")
		}
		p.i++
		return v, nil
	case "length":
		a, err := need(1)
		if err != nil {
			return "", err
		}
		return strconv.Itoa(utf8.RuneCountInString(a[0])), nil
	case "substr":
		a, err := need(3)
		if err != nil {
			return "", err
		}
		r := []rune(a[0])
		pos, e1 := strconv.Atoi(a[1])
		n, e2 := strconv.Atoi(a[2])
		if e1 != nil || e2 != nil || pos < 1 || n < 1 || pos > len(r) {
			return "", nil
		}
		return string(r[pos-1 : min(len(r), pos-1+n)]), nil
	case "index":
		a, err := need(2)
		if err != nil {
			return "", err
		}
		for i, c := range []rune(a[0]) {
			if strings.ContainsRune(a[1], c) {
				return strconv.Itoa(i + 1), nil
			}
		}
		return "0", nil
	case "match":
		a, err := need(2)
		if err != nil {
			return "", err
		}
		return exprMatch(a[0], a[1])
	case "+":
		return p.primary()
	}
	return t, nil
}

func (s *Shell) expr(cmd string, args []string, in *stream) (outcome, error) {
	if len(args) == 0 {
		return outcome{err: "expr: missing operand\nTry 'expr --help' for more information.\n", status: 2}, nil
	}
	p := &exprParser{args: args}
	v, err := p.or()
	if err == nil && p.i < len(args) {
		err = errors.New("syntax error: unexpected argument '" + args[p.i] + "'")
	}
	if err != nil {
		return outcome{err: "expr: " + err.Error() + "\n", status: 2}, nil
	}
	return outcome{out: v + "\n", status: boolStatus(!exprNull(v))}, nil
}

// ---- getopts

// getopts parses the next option like bash: OPTIND names the next
// argument, a hidden position remembers where it is inside -abc groups.
func (s *Shell) getopts(cmd string, args []string, in *stream) (outcome, error) {
	if len(args) < 2 {
		return outcome{err: "getopts: usage: getopts optstring name [arg ...]\n", status: 2}, nil
	}
	spec, name := args[0], args[1]
	if !validName(name) {
		return failure("getopts: '" + name + "': not a valid identifier")
	}
	params := s.args
	if len(args) > 2 {
		params = args[2:]
	}
	silent := strings.HasPrefix(spec, ":")
	spec = strings.TrimPrefix(spec, ":")
	optind, err := strconv.Atoi(firstNonEmpty(s.state.Vars["OPTIND"], "1"))
	if err != nil || optind < 1 {
		optind = 1
	}
	pos, _ := strconv.Atoi(s.state.Vars["@optpos"])
	finish := func(status int) (outcome, error) {
		if e := s.setVar("OPTIND", strconv.Itoa(optind)); e != nil {
			return outcome{}, e
		}
		if pos > 0 {
			if e := s.setReserved("@optpos", strconv.Itoa(pos)); e != nil {
				return outcome{}, e
			}
		} else {
			delete(s.state.Vars, "@optpos")
		}
		return outcome{status: status}, nil
	}
	if optind > len(params) {
		pos = 0
		_ = s.setVar(name, "?")
		return finish(1)
	}
	word := params[optind-1]
	if pos == 0 {
		if word == "--" {
			optind++
			_ = s.setVar(name, "?")
			return finish(1)
		}
		if len(word) < 2 || word[0] != '-' {
			_ = s.setVar(name, "?")
			return finish(1)
		}
		pos = 1
	}
	c := word[pos]
	pos++
	if pos >= len(word) {
		pos = 0
		optind++
	}
	delete(s.state.Vars, "OPTARG")
	k := strings.IndexByte(spec, c)
	var o outcome
	switch {
	case k < 0 || c == ':':
		if silent {
			_ = s.setVar("OPTARG", string(c))
		} else {
			o.err = s.name + ": illegal option -- " + string(c) + "\n"
		}
		_ = s.setVar(name, "?")
	case k+1 < len(spec) && spec[k+1] == ':':
		switch {
		case pos > 0:
			_ = s.setVar("OPTARG", word[pos:])
			pos = 0
			optind++
			_ = s.setVar(name, string(c))
		case optind <= len(params):
			_ = s.setVar("OPTARG", params[optind-1])
			optind++
			_ = s.setVar(name, string(c))
		case silent:
			_ = s.setVar("OPTARG", string(c))
			_ = s.setVar(name, ":")
		default:
			o.err = s.name + ": option requires an argument -- " + string(c) + "\n"
			_ = s.setVar(name, "?")
		}
	default:
		_ = s.setVar(name, string(c))
	}
	r, err := finish(0)
	r.err = o.err
	return r, err
}

// ---- bc

// bc evaluates arithmetic with arbitrary precision, truncating to scale
// digits like bc: assignments (scale=2, x=5), + - * / % ^, parentheses,
// sqrt(), length() and scale(); -l starts with scale=20.
func (s *Shell) bc(cmd string, args []string, in *stream) (outcome, error) {
	var names []string
	scale := 0
	for _, a := range args {
		switch {
		case a == "-l" || a == "--mathlib":
			scale = 20
		case a == "-q" || a == "--quiet" || a == "-s" || a == "-w":
		case strings.HasPrefix(a, "-"):
			return outcome{err: "bc: illegal option -- " + strings.TrimLeft(a, "-") + "\n", status: 1}, nil
		default:
			names = append(names, a)
		}
	}
	var src strings.Builder
	var o outcome
	for _, x := range s.inputs(names, in) {
		if x.err != nil {
			o = joinFailure(o, outcome{err: "File " + x.name + " is unavailable.\n", status: 1})
			continue
		}
		src.WriteString(x.data + "\n")
	}
	vars := map[string]*big.Rat{}
	steps := 0
	for _, stmt := range strings.FieldsFunc(src.String(), func(r rune) bool { return r == '\n' || r == ';' }) {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" || strings.HasPrefix(stmt, "#") || stmt == "quit" {
			if stmt == "quit" {
				break
			}
			continue
		}
		if steps++; steps > 1000 {
			return outcome{}, errors.New("bc: stopped at the lab budget")
		}
		b := &bcParser{src: stmt, vars: vars, scale: &scale}
		name, assign := "", false
		if m := regexp.MustCompile(`^([a-z_][a-z0-9_]*)\s*=([^=].*)$`).FindStringSubmatch(stmt); m != nil {
			name, assign, b.src = m[1], true, m[2]
		}
		v, err := b.parse()
		if err != nil {
			o.err += "(standard_in) 1: " + err.Error() + "\n"
			continue
		}
		if !assign {
			o.out += bcFormat(v, scale) + "\n"
			continue
		}
		if name == "scale" {
			n := new(big.Int).Quo(v.Num(), v.Denom())
			scale = int(max(0, min(n.Int64(), 100)))
			continue
		}
		vars[name] = v
	}
	return o, nil
}

type bcParser struct {
	src   string
	i     int
	vars  map[string]*big.Rat
	scale *int
}

func (b *bcParser) space() {
	for b.i < len(b.src) && b.src[b.i] == ' ' || b.i < len(b.src) && b.src[b.i] == '\t' {
		b.i++
	}
}

func (b *bcParser) parse() (*big.Rat, error) {
	v, err := b.sum()
	if err != nil {
		return nil, err
	}
	b.space()
	if b.i < len(b.src) {
		return nil, errors.New("syntax error")
	}
	return v, nil
}

func (b *bcParser) sum() (*big.Rat, error) {
	left, err := b.product()
	for err == nil {
		b.space()
		if b.i >= len(b.src) || (b.src[b.i] != '+' && b.src[b.i] != '-') {
			break
		}
		op := b.src[b.i]
		b.i++
		var right *big.Rat
		if right, err = b.product(); err != nil {
			break
		}
		if op == '+' {
			left = new(big.Rat).Add(left, right)
		} else {
			left = new(big.Rat).Sub(left, right)
		}
	}
	return left, err
}

func (b *bcParser) product() (*big.Rat, error) {
	left, err := b.power()
	for err == nil {
		b.space()
		if b.i >= len(b.src) || !strings.ContainsRune("*/%", rune(b.src[b.i])) {
			break
		}
		op := b.src[b.i]
		b.i++
		var right *big.Rat
		if right, err = b.power(); err != nil {
			break
		}
		if op != '*' && right.Sign() == 0 {
			return nil, errors.New("Runtime error (func=(main), adr=0): Divide by zero")
		}
		switch op {
		case '*':
			left = bcTruncate(new(big.Rat).Mul(left, right), max(*b.scale, bcScale(left)+bcScale(right)))
		case '/':
			left = bcTruncate(new(big.Rat).Quo(left, right), *b.scale)
		case '%':
			q := bcTruncate(new(big.Rat).Quo(left, right), *b.scale)
			left = new(big.Rat).Sub(left, new(big.Rat).Mul(q, right))
		}
	}
	return left, err
}

func (b *bcParser) power() (*big.Rat, error) {
	base, err := b.unary()
	if err != nil {
		return nil, err
	}
	b.space()
	if b.i < len(b.src) && b.src[b.i] == '^' {
		b.i++
		exp, err := b.power()
		if err != nil {
			return nil, err
		}
		if !exp.IsInt() || exp.Num().Int64() > 1000 || exp.Num().Int64() < -1000 {
			return nil, errors.New("exponent too large or not an integer")
		}
		n := exp.Num().Int64()
		out := big.NewRat(1, 1)
		for k := int64(0); k < abs64(n); k++ {
			out.Mul(out, base)
		}
		if n < 0 {
			if out.Sign() == 0 {
				return nil, errors.New("Runtime error (func=(main), adr=0): Divide by zero")
			}
			out = bcTruncate(new(big.Rat).Inv(out), *b.scale)
		}
		return out, nil
	}
	return base, nil
}

func abs64(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func (b *bcParser) unary() (*big.Rat, error) {
	b.space()
	if b.i < len(b.src) && b.src[b.i] == '-' {
		b.i++
		v, err := b.unary()
		if err != nil {
			return nil, err
		}
		return new(big.Rat).Neg(v), nil
	}
	return b.atom()
}

func (b *bcParser) atom() (*big.Rat, error) {
	b.space()
	if b.i >= len(b.src) {
		return nil, errors.New("syntax error")
	}
	c := b.src[b.i]
	switch {
	case c == '(':
		b.i++
		v, err := b.sum()
		if err != nil {
			return nil, err
		}
		b.space()
		if b.i >= len(b.src) || b.src[b.i] != ')' {
			return nil, errors.New("syntax error")
		}
		b.i++
		return v, nil
	case c >= '0' && c <= '9' || c == '.':
		j := b.i
		for j < len(b.src) && (b.src[j] >= '0' && b.src[j] <= '9' || b.src[j] == '.') {
			j++
		}
		v, ok := new(big.Rat).SetString(b.src[b.i:j])
		if !ok {
			return nil, errors.New("syntax error")
		}
		b.i = j
		return v, nil
	case c >= 'a' && c <= 'z' || c == '_':
		j := b.i
		for j < len(b.src) && (b.src[j] >= 'a' && b.src[j] <= 'z' || b.src[j] >= '0' && b.src[j] <= '9' || b.src[j] == '_') {
			j++
		}
		name := b.src[b.i:j]
		b.i = j
		b.space()
		if b.i < len(b.src) && b.src[b.i] == '(' {
			b.i++
			arg, err := b.sum()
			if err != nil {
				return nil, err
			}
			b.space()
			if b.i >= len(b.src) || b.src[b.i] != ')' {
				return nil, errors.New("syntax error")
			}
			b.i++
			switch name {
			case "sqrt":
				if arg.Sign() < 0 {
					return nil, errors.New("Runtime error (func=(main), adr=0): Square root of a negative number")
				}
				r := new(big.Float).SetPrec(256).SetRat(arg)
				r.Sqrt(r)
				out, _ := r.Rat(nil)
				return bcTruncate(out, max(*b.scale, bcScale(arg))), nil
			case "length":
				digits := strings.TrimLeft(strings.ReplaceAll(strings.TrimPrefix(bcFormat(arg, bcScale(arg)), "-"), ".", ""), "0")
				return big.NewRat(int64(max(1, len(digits))), 1), nil
			case "scale":
				return big.NewRat(int64(bcScale(arg)), 1), nil
			}
			return nil, errors.New("Function " + name + " not defined.")
		}
		if name == "scale" {
			return big.NewRat(int64(*b.scale), 1), nil
		}
		if v, ok := b.vars[name]; ok {
			return v, nil
		}
		return new(big.Rat), nil
	}
	return nil, errors.New("syntax error")
}

// bcScale is the number of fraction digits a value carries (capped).
func bcScale(v *big.Rat) int {
	if v.IsInt() {
		return 0
	}
	text := v.FloatString(100)
	text = strings.TrimRight(text, "0")
	if i := strings.IndexByte(text, '.'); i >= 0 {
		return min(len(text)-i-1, 100)
	}
	return 0
}

func bcTruncate(v *big.Rat, scale int) *big.Rat {
	unit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	n := new(big.Int).Mul(v.Num(), unit)
	n.Quo(n, v.Denom())
	return new(big.Rat).SetFrac(n, unit)
}

// bcFormat prints like bc: no leading zero before the point, and as many
// fraction digits as the value's scale.
func bcFormat(v *big.Rat, scale int) string {
	digits := bcScale(v)
	text := bcTruncate(v, digits).FloatString(digits)
	neg := strings.HasPrefix(text, "-")
	text = strings.TrimPrefix(text, "-")
	if strings.HasPrefix(text, "0.") {
		text = text[1:]
	}
	if neg && text != "0" {
		text = "-" + text
	}
	return text
}

// comm compares two sorted inputs: lines only in the first, only in the
// second, and in both, in three tab-indented columns.
func (s *Shell) comm(cmd string, args []string, in *stream) (outcome, error) {
	f, names, err := options(cmd, args, "123")
	if err != nil {
		return optionFailure(err)
	}
	if len(names) != 2 {
		return outcome{err: "comm: missing operand\nTry 'comm --help' for more information.\n", status: 1}, nil
	}
	srcs := s.inputs(names, in)
	for _, src := range srcs {
		if src.err != nil {
			return fail(cmd, src.name, src.err), nil
		}
	}
	a, b := splitLines(srcs[0].data), splitLines(srcs[1].data)
	var out strings.Builder
	column := func(n int, line string) {
		if f[byte('0'+n)] != "" {
			return
		}
		for k := 1; k < n; k++ {
			if f[byte('0'+k)] == "" {
				out.WriteByte('\t')
			}
		}
		out.WriteString(line + "\n")
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case j >= len(b) || (i < len(a) && a[i] < b[j]):
			column(1, a[i])
			i++
		case i >= len(a) || b[j] < a[i]:
			column(2, b[j])
			j++
		default:
			column(3, a[i])
			i, j = i+1, j+1
		}
	}
	return outcome{out: out.String()}, nil
}

// file names a file's kind from its name and first bytes.
func (s *Shell) fileCmd(cmd string, args []string, in *stream) (outcome, error) {
	var o outcome
	for _, name := range args {
		if strings.HasPrefix(name, "-") {
			continue
		}
		p, err := s.resolve(name)
		data, isFile := s.state.Files[p]
		switch {
		case err == nil && s.state.Dirs[p]:
			o.out += name + ": directory\n"
		case err != nil || !isFile:
			// like file(1), a missing file is reported and the status stays 0
			o.out += name + ": cannot open `" + name + "' (No such file or directory)\n"
		case data == "":
			o.out += name + ": empty\n"
		default:
			o.out += name + ": " + fileKind(name, data) + "\n"
		}
	}
	return o, nil
}

func fileKind(name, data string) string {
	text := "ASCII text"
	for _, r := range data {
		if r > 0x7e {
			text = "Unicode text, UTF-8 text"
			break
		}
	}
	first, _, _ := strings.Cut(data, "\n")
	trimmed := strings.TrimSpace(data)
	switch {
	case strings.HasPrefix(first, "#!") && strings.Contains(first, "bash"):
		return "Bourne-Again shell script, " + text + " executable"
	case strings.HasPrefix(first, "#!"):
		return "POSIX shell script, " + text + " executable"
	case strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "["):
		if _, err := jqDecodeAll(data); err == nil {
			return "JSON text data"
		}
	case strings.HasPrefix(data, "package "):
		return "C source, " + text
	case strings.HasPrefix(data, "-----BEGIN CERTIFICATE"):
		return "PEM certificate"
	}
	return text
}
