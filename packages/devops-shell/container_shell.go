package main

// Commands run inside a container or a pod. There is still no process: a
// script given to `docker exec NAME sh -c '...'` (or kubectl exec) is parsed
// like a shell script and each command is answered from what the container
// would have: its environment, its image's files and tools, its mounts and
// the network as the engine models it. The text tools reuse the lab shell's
// own implementations on a throwaway, empty /lab, so a pipeline such as
// `env | grep -c KUBERNETES` behaves like it does at the lab prompt.
import (
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

const containerMaxSteps = 400

// containerBox is what one container offers to commands run inside it. The
// engine fills it in; nil funcs mean the capability is absent.
type containerBox struct {
	image    string            // image reference, for image-specific tools
	hostname string            // what hostname prints
	user     string            // what whoami prints ("" is root)
	workdir  string            // the starting directory ("" is /)
	main     string            // the main process command line, for ps
	clock    string            // the container's idea of now, for date
	env      map[string]string // the container environment; scripts change it
	kv       map[string]string // redis-cli keys, when the engine keeps them
	files    map[string]string // files the engine adds (mounts, hosts, ...)
	write    func(p, data string) error
	extra    func(argv []string, stdin string) (outcome, bool) // curl, nslookup, ...
	noShell  bool                                              // FROM scratch, distroless
	masks    []string                                          // mount points hiding the image's files
}

// containerScript runs a shell script with env as its environment, sending
// every simple command to run. It is the general entry point the engines
// share; run may hand what it does not know to containerBox.exec.
func containerScript(script string, env map[string]string, run func(argv []string, stdin string) outcome) outcome {
	ci := &containerInterp{env: env, run: run}
	f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		return outcome{err: "sh: syntax error: " + strings.TrimPrefix(err.Error(), ":") + "\n", status: 2}
	}
	o := ci.stmts(f.Stmts, "")
	if ci.exited {
		o.status = ci.status
	}
	return o
}

// script runs a `sh -c` script inside the box.
func (b *containerBox) script(src, stdin string) outcome {
	if b.env == nil {
		b.env = map[string]string{}
	}
	ci := &containerInterp{env: b.env, run: b.command, cwd: firstNonEmpty(b.workdir, "/")}
	f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(src), "")
	if err != nil {
		return outcome{err: "sh: syntax error: " + strings.TrimPrefix(err.Error(), ":") + "\n", status: 2}
	}
	o := ci.stmts(f.Stmts, stdin)
	if ci.exited {
		o.status = ci.status
	}
	return o
}

// exec runs argv the way `docker exec` starts a process: a shell with -c
// runs a script, anything else must be an executable in the image.
func (b *containerBox) exec(argv []string, stdin string) outcome {
	if len(argv) == 0 {
		return outcome{err: "OCI runtime exec failed: exec failed: no command given\n", status: 126}
	}
	if b.noShell && !b.binary(argv[0]) {
		kind := "a FROM scratch image"
		if strings.Contains(b.image, "distroless") {
			kind = "a distroless image"
		}
		return outcome{err: fmt.Sprintf("OCI runtime exec failed: exec failed: unable to start container process: exec: %q: executable file not found in $PATH: unknown\n(lab: %s has no shell or tools — only your binary)\n", argv[0], kind), status: 127}
	}
	if containerShellName(argv[0]) {
		if len(argv) >= 3 && strings.HasPrefix(argv[1], "-") && strings.Contains(argv[1], "c") {
			return b.script(argv[2], stdin)
		}
		if len(argv) == 1 || strings.HasPrefix(argv[1], "-") {
			return outcome{err: "(lab: an interactive shell is not available here; pass the commands instead, for example: sh -c 'env | sort')\n"}
		}
		// sh FILE
		if data, ok := b.read(argv[1]); ok {
			return b.script(data, stdin)
		}
		return outcome{err: argv[0] + ": can't open '" + argv[1] + "': No such file or directory\n", status: 2}
	}
	o := b.command(argv, stdin)
	if o.status == 127 && strings.HasSuffix(o.err, ": not found\n") {
		return outcome{err: fmt.Sprintf("OCI runtime exec failed: exec failed: unable to start container process: exec: %q: executable file not found in $PATH: unknown\n", argv[0]), status: 127}
	}
	return o
}

func containerShellName(name string) bool {
	switch path.Base(name) {
	case "sh", "bash", "ash", "dash", "zsh":
		return true
	}
	return false
}

// binary reports whether a FROM scratch image can start argv[0]: only the
// program that was copied into it.
func (b *containerBox) binary(name string) bool {
	return b.main != "" && (name == strings.Fields(b.main)[0] || path.Base(name) == path.Base(strings.Fields(b.main)[0]))
}

// ---- the interpreter

type containerInterp struct {
	env      map[string]string
	run      func(argv []string, stdin string) outcome
	cwd      string
	steps    int
	status   int
	exited   bool
	substErr strings.Builder
}

type containerEnviron struct{ ci *containerInterp }

func (e containerEnviron) Get(name string) expand.Variable {
	switch name {
	case "?":
		return str(strconv.Itoa(e.ci.status))
	case "$":
		return str("1")
	case "0":
		return str("sh")
	case "#":
		return str("0")
	case "PWD":
		return str(firstNonEmpty(e.ci.cwd, "/"))
	case "IFS":
		return expand.Variable{}
	}
	if v, ok := e.ci.env[name]; ok {
		return str(v)
	}
	return expand.Variable{}
}

func (e containerEnviron) Each(fn func(string, expand.Variable) bool) {
	for _, k := range sortedKeys(e.ci.env) {
		if !fn(k, str(e.ci.env[k])) {
			return
		}
	}
}

func (e containerEnviron) Set(name string, vr expand.Variable) error {
	if vr.Kind == expand.KeepValue {
		return nil
	}
	if !vr.IsSet() {
		delete(e.ci.env, name)
		return nil
	}
	if vr.Kind != expand.String {
		return errors.New("arrays are not supported in this container shell")
	}
	e.ci.env[name] = vr.Str
	return nil
}

func (ci *containerInterp) config() *expand.Config {
	return &expand.Config{Env: containerEnviron{ci}, CmdSubst: func(w io.Writer, cs *syntax.CmdSubst) error {
		o := ci.stmts(cs.Stmts, "")
		ci.substErr.WriteString(o.err)
		_, err := io.WriteString(w, o.out)
		return err
	}}
}

func (ci *containerInterp) stmts(list []*syntax.Stmt, stdin string) outcome {
	var total outcome
	for _, st := range list {
		if ci.exited {
			break
		}
		o := ci.stmt(st, stdin)
		total.out += o.out
		total.err += o.err
		total.status = o.status
		if len(total.out)+len(total.err) > maxOutput {
			total.out = clip(total.out)
			break
		}
	}
	return total
}

func (ci *containerInterp) stmt(st *syntax.Stmt, stdin string) outcome {
	ci.steps++
	if ci.steps > containerMaxSteps {
		ci.exited, ci.status = true, 2
		return outcome{err: "sh: stopped at the lab's step budget\n", status: 2}
	}
	var toNull [3]bool
	var toFile [3]string
	merge, swap := false, false
	for _, r := range st.Redirs {
		fd := 1
		if r.N != nil {
			fd, _ = strconv.Atoi(r.N.Value)
		}
		switch r.Op {
		case syntax.Hdoc, syntax.DashHdoc:
			if r.Hdoc != nil {
				if v, err := expand.Document(ci.config(), r.Hdoc); err == nil {
					stdin = v
				}
			}
			continue
		case syntax.WordHdoc:
			if v, err := expand.Literal(ci.config(), r.Word); err == nil {
				stdin = v + "\n"
			}
			continue
		}
		target, err := expand.Literal(ci.config(), r.Word)
		if err != nil {
			return outcome{err: "sh: " + err.Error() + "\n", status: 1}
		}
		switch r.Op {
		case syntax.DplOut:
			if fd == 2 && target == "1" {
				merge = true
			} else if fd == 1 && target == "2" {
				swap = true
			}
		case syntax.RdrIn:
			o := ci.run([]string{"cat", ci.abs(target)}, "")
			if o.status != 0 {
				return outcome{err: "sh: can't open " + target + ": no such file\n", status: 1}
			}
			stdin = o.out
		case syntax.RdrOut, syntax.AppOut, syntax.ClbOut, syntax.RdrAll, syntax.AppAll:
			if fd > 2 {
				fd = 1
			}
			if target == "/dev/null" {
				toNull[fd] = true
				if r.Op == syntax.RdrAll || r.Op == syntax.AppAll {
					toNull[1], toNull[2] = true, true
				}
				continue
			}
			if target == "/dev/stderr" {
				swap = fd == 1
				continue
			}
			if r.Op == syntax.AppOut || r.Op == syntax.AppAll {
				toFile[fd] = "+" + ci.abs(target)
			} else {
				toFile[fd] = ci.abs(target)
			}
			if r.Op == syntax.RdrAll || r.Op == syntax.AppAll {
				merge = true
			}
		}
	}
	o := ci.command(st.Cmd, stdin)
	if st.Negated {
		o.status = boolStatus(o.status != 0)
	}
	if ci.substErr.Len() > 0 {
		o.err = ci.substErr.String() + o.err
		ci.substErr.Reset()
	}
	if merge {
		o.out, o.err = o.out+o.err, ""
	}
	if swap {
		o.out, o.err = "", o.err+o.out
	}
	for fd := 1; fd <= 2; fd++ {
		data := &o.out
		if fd == 2 {
			data = &o.err
		}
		switch {
		case toNull[fd]:
			*data = ""
		case toFile[fd] != "":
			p, appendTo := toFile[fd], false
			if strings.HasPrefix(p, "+") {
				p, appendTo = p[1:], true
			}
			args := []string{"tee", p}
			if appendTo {
				args = []string{"tee", "-a", p}
			}
			if w := ci.run(args, *data); w.status != 0 {
				o.err += "sh: can't create " + p + ": Read-only file system\n"
				o.status = 1
			}
			*data = ""
		}
	}
	ci.status = o.status
	return o
}

func (ci *containerInterp) abs(p string) string {
	if strings.HasPrefix(p, "/") {
		return path.Clean(p)
	}
	return path.Join(firstNonEmpty(ci.cwd, "/"), p)
}

func (ci *containerInterp) command(cmd syntax.Command, stdin string) outcome {
	switch x := cmd.(type) {
	case nil:
		return outcome{}
	case *syntax.CallExpr:
		return ci.call(x, stdin)
	case *syntax.BinaryCmd:
		switch x.Op {
		case syntax.Pipe, syntax.PipeAll:
			left := ci.stmt(x.X, stdin)
			input := left.out
			if x.Op == syntax.PipeAll {
				input += left.err
				left.err = ""
			}
			right := ci.stmt(x.Y, input)
			right.err = left.err + right.err
			return right
		case syntax.AndStmt, syntax.OrStmt:
			left := ci.stmt(x.X, stdin)
			if ci.exited || (x.Op == syntax.AndStmt) != (left.status == 0) {
				return left
			}
			right := ci.stmt(x.Y, stdin)
			right.out, right.err = left.out+right.out, left.err+right.err
			return right
		}
	case *syntax.Block:
		return ci.stmts(x.Stmts, stdin)
	case *syntax.Subshell:
		saved, cwd := copyMap(ci.env), ci.cwd
		o := ci.stmts(x.Stmts, stdin)
		for k := range ci.env {
			delete(ci.env, k)
		}
		for k, v := range saved {
			ci.env[k] = v
		}
		ci.cwd = cwd
		if ci.exited {
			ci.exited = false
			o.status = ci.status
		}
		return o
	case *syntax.IfClause:
		var o outcome
		for clause := x; clause != nil; clause = clause.Else {
			if len(clause.Cond) == 0 {
				r := ci.stmts(clause.Then, stdin)
				o.out, o.err, o.status = o.out+r.out, o.err+r.err, r.status
				return o
			}
			cond := ci.stmts(clause.Cond, stdin)
			o.out, o.err = o.out+cond.out, o.err+cond.err
			if cond.status == 0 {
				r := ci.stmts(clause.Then, stdin)
				o.out, o.err, o.status = o.out+r.out, o.err+r.err, r.status
				return o
			}
		}
		return o
	case *syntax.ForClause:
		loop, ok := x.Loop.(*syntax.WordIter)
		if !ok {
			return outcome{err: "sh: only for NAME in WORDS loops are supported here\n", status: 2}
		}
		items, err := expand.Fields(ci.config(), loop.Items...)
		if err != nil {
			return outcome{err: "sh: " + err.Error() + "\n", status: 1}
		}
		var o outcome
		for _, it := range items {
			if ci.exited || ci.steps > containerMaxSteps {
				break
			}
			ci.env[loop.Name.Value] = it
			r := ci.stmts(x.Do, stdin)
			o.out, o.err, o.status = o.out+r.out, o.err+r.err, r.status
		}
		return o
	case *syntax.WhileClause:
		var o outcome
		for !ci.exited && ci.steps <= containerMaxSteps {
			cond := ci.stmts(x.Cond, stdin)
			o.out, o.err = o.out+cond.out, o.err+cond.err
			if (cond.status == 0) == x.Until {
				return o
			}
			r := ci.stmts(x.Do, stdin)
			o.out, o.err, o.status = o.out+r.out, o.err+r.err, r.status
		}
		return o
	case *syntax.CaseClause:
		word, err := expand.Literal(ci.config(), x.Word)
		if err != nil {
			return outcome{err: "sh: " + err.Error() + "\n", status: 1}
		}
		for _, item := range x.Items {
			for _, p := range item.Patterns {
				pat, err := expand.Pattern(ci.config(), p)
				if err == nil && globMatch(pat, word) {
					return ci.stmts(item.Stmts, stdin)
				}
			}
		}
		return outcome{}
	case *syntax.DeclClause:
		// export/local/readonly NAME=VALUE
		for _, a := range x.Args {
			if a.Name == nil {
				continue
			}
			if a.Naked {
				if _, ok := ci.env[a.Name.Value]; !ok {
					ci.env[a.Name.Value] = ""
				}
				continue
			}
			v, err := expand.Literal(ci.config(), a.Value)
			if err != nil {
				return outcome{err: "sh: " + err.Error() + "\n", status: 1}
			}
			ci.env[a.Name.Value] = v
		}
		return outcome{}
	case *syntax.ArithmCmd:
		n, err := expand.Arithm(ci.config(), x.X)
		if err != nil {
			return outcome{err: "sh: " + err.Error() + "\n", status: 2}
		}
		return outcome{status: boolStatus(n != 0)}
	case *syntax.TestClause:
		return outcome{err: "sh: [[ is not available in this container's sh; use [ ]\n", status: 2}
	}
	return outcome{err: "sh: this construct is not available inside the container\n", status: 2}
}

func (ci *containerInterp) call(x *syntax.CallExpr, stdin string) outcome {
	var argv []string
	if len(x.Args) > 0 {
		var err error
		if argv, err = expand.Fields(ci.config(), x.Args...); err != nil {
			return outcome{err: "sh: " + err.Error() + "\n", status: 1}
		}
	}
	saved := map[string]*string{}
	for _, a := range x.Assigns {
		if a.Name == nil {
			continue
		}
		v, err := expand.Literal(ci.config(), a.Value)
		if err != nil {
			return outcome{err: "sh: " + err.Error() + "\n", status: 1}
		}
		if len(argv) > 0 {
			if old, ok := ci.env[a.Name.Value]; ok {
				saved[a.Name.Value] = &old
			} else {
				saved[a.Name.Value] = nil
			}
		}
		ci.env[a.Name.Value] = v
	}
	if len(argv) == 0 {
		return outcome{}
	}
	defer func() {
		for k, v := range saved {
			if v == nil {
				delete(ci.env, k)
			} else {
				ci.env[k] = *v
			}
		}
	}()
	return ci.builtin(argv, stdin)
}

// builtin answers the shell's own commands and passes the rest on.
func (ci *containerInterp) builtin(argv []string, stdin string) outcome {
	switch argv[0] {
	case "exit":
		ci.exited = true
		ci.status = 0
		if len(argv) > 1 {
			ci.status, _ = strconv.Atoi(argv[1])
		}
		return outcome{status: ci.status}
	case "true", ":":
		return outcome{}
	case "false":
		return outcome{status: 1}
	case "cd":
		dir := "/"
		if len(argv) > 1 {
			dir = ci.abs(argv[1])
		}
		if o := ci.run([]string{"ls", "-d", dir}, ""); o.status != 0 {
			return outcome{err: "sh: cd: can't cd to " + argv[1] + ": No such file or directory\n", status: 2}
		}
		ci.cwd = dir
		return outcome{}
	case "pwd":
		return outcome{out: firstNonEmpty(ci.cwd, "/") + "\n"}
	case "export", "readonly", "local":
		for _, a := range argv[1:] {
			if k, v, ok := strings.Cut(a, "="); ok {
				ci.env[k] = v
			}
		}
		return outcome{}
	case "unset":
		for _, a := range argv[1:] {
			delete(ci.env, a)
		}
		return outcome{}
	case "set", "shopt", "trap", "wait", "ulimit", "umask":
		return outcome{}
	case "sleep":
		return outcome{}
	case "read":
		line, _, _ := strings.Cut(stdin, "\n")
		names := []string{}
		for _, a := range argv[1:] {
			if !strings.HasPrefix(a, "-") {
				names = append(names, a)
			}
		}
		if len(names) == 0 {
			names = []string{"REPLY"}
		}
		fields := strings.Fields(line)
		for i, n := range names {
			switch {
			case i == len(names)-1 && i < len(fields):
				ci.env[n] = strings.Join(fields[i:], " ")
			case i < len(fields):
				ci.env[n] = fields[i]
			default:
				ci.env[n] = ""
			}
		}
		return outcome{status: boolStatus(stdin != "")}
	case "test", "[":
		return ci.test(argv, stdin)
	case "sh", "bash", "ash", "dash", "/bin/sh", "/bin/bash", "/bin/ash", "/usr/bin/bash":
		if len(argv) >= 3 && strings.HasPrefix(argv[1], "-") && strings.Contains(argv[1], "c") {
			child := &containerInterp{env: copyMap(ci.env), run: ci.run, cwd: ci.cwd, steps: ci.steps}
			f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(argv[2]), "")
			if err != nil {
				return outcome{err: "sh: syntax error\n", status: 2}
			}
			o := child.stmts(f.Stmts, stdin)
			ci.steps = child.steps
			if child.exited {
				o.status = child.status
			}
			return o
		}
	case "echo", "printf":
		return containerLabTool(argv, stdin)
	case "type", "command", "which":
		var b strings.Builder
		status := 0
		for _, a := range argv[1:] {
			if strings.HasPrefix(a, "-") {
				continue
			}
			if o := ci.run([]string{"which", a}, ""); o.status == 0 {
				b.WriteString(o.out)
			} else {
				status = 1
			}
		}
		return outcome{out: b.String(), status: status}
	}
	return ci.run(argv, stdin)
}

// test handles [ ] with file checks answered by the container's files.
func (ci *containerInterp) test(argv []string, stdin string) outcome {
	args := argv[1:]
	if argv[0] == "[" {
		if len(args) == 0 || args[len(args)-1] != "]" {
			return outcome{err: "sh: [: missing ]\n", status: 2}
		}
		args = args[:len(args)-1]
	}
	negate := false
	if len(args) > 0 && args[0] == "!" {
		negate, args = true, args[1:]
	}
	if len(args) == 2 && len(args[0]) == 2 && args[0][0] == '-' && strings.ContainsRune("efdsrwx", rune(args[0][1])) {
		p := ci.abs(args[1])
		isFile := ci.run([]string{"cat", p}, "").status == 0
		isDir := !isFile && ci.run([]string{"ls", "-d", p}, "").status == 0
		ok := isFile || isDir
		switch args[0] {
		case "-f":
			ok = isFile
		case "-d":
			ok = isDir
		case "-s":
			ok = isFile && ci.run([]string{"cat", p}, "").out != ""
		}
		return outcome{status: boolStatus(ok != negate)}
	}
	o := containerLabTool(append([]string{"test"}, args...), stdin)
	if negate && o.status <= 1 {
		o.status = boolStatus(o.status != 0)
	}
	return o
}

// ---- tools shared by every container

// containerLabTool runs one of the lab shell's text tools on stdin, on a
// throwaway lab that keeps nothing.
func containerLabTool(argv []string, stdin string) outcome {
	fn := utilities[argv[0]]
	if fn == nil {
		return outcome{err: "sh: " + argv[0] + ": not found\n", status: 127}
	}
	scratch := &Shell{state: initialState(), name: "sh"}
	o, err := fn(scratch, argv[0], argv[1:], text(stdin))
	if err != nil {
		return outcome{err: argv[0] + ": " + err.Error() + "\n", status: 1}
	}
	return o
}

var containerFilters = []string{"grep", "egrep", "fgrep", "sed", "awk", "cut", "tr", "sort", "uniq", "wc", "head", "tail", "nl", "rev", "base64", "sha256sum", "seq", "basename", "dirname"}

// containerFilter runs a text filter (grep, wc, sort, ...) over stdin. It
// reports false for commands that are not filters.
func containerFilter(argv []string, stdin string) (outcome, bool) {
	if len(argv) == 0 || !contains(containerFilters, argv[0]) {
		return outcome{}, false
	}
	return containerLabTool(argv, stdin), true
}

// filter runs a text tool whose file operands are the container's files:
// they are copied onto the throwaway lab under the same path.
func (b *containerBox) filter(argv []string, stdin string) (outcome, bool) {
	if !contains(containerFilters, argv[0]) {
		return outcome{}, false
	}
	scratch := &Shell{state: initialState(), name: "sh"}
	args := append([]string(nil), argv[1:]...)
	mapped := map[string]string{}
	for i, a := range args {
		if strings.HasPrefix(a, "-") || i == 0 && (argv[0] == "grep" || argv[0] == "sed" || argv[0] == "awk" || argv[0] == "egrep" || argv[0] == "fgrep") {
			continue
		}
		p := b.abs(a)
		data, ok := b.read(p)
		if !ok {
			continue
		}
		lab := "/lab" + p
		scratch.state.Files[lab] = data
		for d := path.Dir(lab); d != "/lab" && d != "/"; d = path.Dir(d) {
			scratch.state.Dirs[d] = true
		}
		args[i] = lab
		mapped[lab] = a
	}
	o, err := utilities[argv[0]](scratch, argv[0], args, text(stdin))
	if err != nil {
		return outcome{err: argv[0] + ": " + err.Error() + "\n", status: 1}, true
	}
	for lab, orig := range mapped {
		o.out = strings.ReplaceAll(o.out, lab, orig)
		o.err = strings.ReplaceAll(o.err, lab, orig)
	}
	return o, true
}

func (b *containerBox) abs(p string) string {
	if strings.HasPrefix(p, "/") {
		return path.Clean(p)
	}
	return path.Join(firstNonEmpty(b.workdir, "/"), p)
}

// read finds a file: what the engine added (mounts, copies) wins over the
// image's own files.
func (b *containerBox) read(p string) (string, bool) {
	p = b.abs(p)
	if v, ok := b.files[p]; ok {
		return v, true
	}
	if b.masked(p) {
		return "", false
	}
	v, ok := containerImageFiles(b.image)[p]
	return v, ok
}

// list returns a directory's entries, directories marked with a trailing /.
func (b *containerBox) list(dir string) ([]string, bool) {
	dir = b.abs(dir)
	seen := map[string]bool{}
	found := dir == "/"
	add := func(p string) {
		if p == dir {
			return
		}
		if dir != "/" && !strings.HasPrefix(p, dir+"/") {
			return
		}
		found = true
		rest := strings.TrimPrefix(strings.TrimPrefix(p, dir), "/")
		if rest == "" {
			// the directory itself (a mount point marker)
			return
		}
		// "x/..." and the marker "x/" both make x a directory
		name, _, nested := strings.Cut(rest, "/")
		if nested {
			name += "/"
		}
		seen[name] = true
	}
	for p := range containerImageFiles(b.image) {
		if !b.masked(p) {
			add(p)
		}
	}
	for p := range b.files {
		add(p)
	}
	for _, m := range b.masks {
		add(m + "/")
	}
	if dir == "/" {
		for _, d := range []string{"bin/", "dev/", "etc/", "home/", "lib/", "proc/", "root/", "run/", "sbin/", "sys/", "tmp/", "usr/", "var/"} {
			seen[d] = true
		}
	}
	if !found {
		return nil, false
	}
	names := sortedKeys(seen)
	return names, true
}

// command answers one command inside the box.
func (b *containerBox) command(argv []string, stdin string) outcome {
	if b.extra != nil {
		if o, ok := b.extra(argv, stdin); ok {
			return o
		}
	}
	if o, ok := b.imageCommand(argv); ok {
		return o
	}
	if o, ok := b.filter(argv, stdin); ok {
		return o
	}
	name := path.Base(argv[0])
	args := argv[1:]
	switch name {
	case "echo", "printf", "test", "[":
		return containerLabTool(append([]string{name}, args...), stdin)
	case "env", "printenv":
		env := b.environment()
		if name == "printenv" && len(args) > 0 {
			var out strings.Builder
			status := 0
			for _, k := range args {
				if v, ok := env[k]; ok {
					out.WriteString(v + "\n")
				} else {
					status = 1
				}
			}
			return outcome{out: out.String(), status: status}
		}
		var out strings.Builder
		for _, k := range sortedKeys(env) {
			out.WriteString(k + "=" + env[k] + "\n")
		}
		return outcome{out: out.String()}
	case "hostname":
		return outcome{out: b.hostname + "\n"}
	case "whoami":
		return outcome{out: firstNonEmpty(b.user, "root") + "\n"}
	case "id":
		if u := b.user; u != "" && u != "root" && u != "0" {
			uid := u
			if _, err := strconv.Atoi(strings.Split(u, ":")[0]); err != nil {
				uid = "1000(" + u + ")"
			}
			return outcome{out: "uid=" + uid + " gid=" + strings.SplitN(uid, "(", 2)[0] + "\n"}
		}
		return outcome{out: "uid=0(root) gid=0(root) groups=0(root),1(bin),2(daemon),3(sys),4(adm),6(disk),10(wheel),11(floppy),20(dialout),26(tape),27(video)\n"}
	case "uname":
		host := b.hostname
		if len(args) > 0 && strings.Contains(args[0], "a") {
			return outcome{out: "Linux " + host + " 6.10.14-linuxkit #1 SMP Thu Oct 24 19:28:55 UTC 2024 aarch64 Linux\n"}
		}
		if len(args) > 0 && args[0] == "-m" {
			return outcome{out: "aarch64\n"}
		}
		if len(args) > 0 && args[0] == "-r" {
			return outcome{out: "6.10.14-linuxkit\n"}
		}
		return outcome{out: "Linux\n"}
	case "date":
		return outcome{out: firstNonEmpty(b.clock, "Mon Nov 30 12:00:00 UTC 2026") + "\n"}
	case "nproc":
		return outcome{out: "4\n"}
	case "pwd":
		return outcome{out: firstNonEmpty(b.workdir, "/") + "\n"}
	case "ps":
		main := firstNonEmpty(b.main, "sh")
		return outcome{out: "PID   USER     TIME  COMMAND\n    1 " + fmt.Sprintf("%-8s", firstNonEmpty(b.user, "root")) + " 0:00 " + main + "\n   42 " + fmt.Sprintf("%-8s", firstNonEmpty(b.user, "root")) + " 0:00 ps " + strings.Join(args, " ") + "\n"}
	case "which":
		var out strings.Builder
		status := 0
		for _, a := range args {
			if p := b.which(a); p != "" {
				out.WriteString(p + "\n")
			} else {
				status = 1
			}
		}
		return outcome{out: out.String(), status: status}
	case "cat":
		if len(args) == 0 {
			return outcome{out: stdin}
		}
		var out, errs strings.Builder
		status := 0
		for _, a := range args {
			if strings.HasPrefix(a, "-") {
				continue
			}
			if v, ok := b.read(a); ok {
				out.WriteString(v)
			} else if _, isDir := b.list(a); isDir {
				errs.WriteString("cat: read error: Is a directory\n")
				status = 1
			} else {
				errs.WriteString("cat: can't open '" + a + "': No such file or directory\n")
				status = 1
			}
		}
		return outcome{out: out.String(), err: errs.String(), status: status}
	case "ls":
		return b.ls(args)
	case "tee":
		appendTo := len(args) > 0 && args[0] == "-a"
		var files []string
		for _, a := range args {
			if !strings.HasPrefix(a, "-") {
				files = append(files, a)
			}
		}
		for _, f := range files {
			if b.write == nil {
				return outcome{out: stdin, err: "tee: " + f + ": Read-only file system\n", status: 1}
			}
			data := stdin
			if appendTo {
				old, _ := b.read(f)
				data = old + stdin
			}
			if err := b.write(b.abs(f), data); err != nil {
				return outcome{out: stdin, err: "tee: " + f + ": " + err.Error() + "\n", status: 1}
			}
		}
		return outcome{out: stdin}
	case "touch", "mkdir":
		if b.write == nil {
			return outcome{err: name + ": Read-only file system\n", status: 1}
		}
		for _, a := range args {
			if strings.HasPrefix(a, "-") {
				continue
			}
			if name == "touch" {
				if _, ok := b.read(a); !ok {
					if err := b.write(b.abs(a), ""); err != nil {
						return outcome{err: "touch: " + a + ": " + err.Error() + "\n", status: 1}
					}
				}
			} else if err := b.write(b.abs(a)+"/.keep", ""); err != nil {
				return outcome{err: "mkdir: " + a + ": " + err.Error() + "\n", status: 1}
			}
		}
		return outcome{}
	case "kill", "sleep", "true", ":", "sync":
		return outcome{}
	case "false":
		return outcome{status: 1}
	case "df":
		return outcome{out: "Filesystem     1K-blocks     Used Available Use% Mounted on\noverlay         61202244 12873120  45187868  23% /\ntmpfs              65536        0     65536   0% /dev\n"}
	case "free":
		return outcome{out: "               total        used        free      shared  buff/cache   available\nMem:         8024380      912340     5823104        1296     1288936     7112040\nSwap:        1048572           0     1048572\n"}
	case "top", "htop", "vi", "vim", "nano", "less", "more":
		return outcome{err: name + ": an interactive program needs a terminal; the lab runs commands one at a time\n", status: 1}
	}
	if b.noShell {
		return outcome{err: "sh: " + argv[0] + ": not found\n", status: 127}
	}
	return outcome{err: "sh: " + argv[0] + ": not found\n", status: 127}
}

// environment is what env prints inside the container.
func (b *containerBox) environment() map[string]string {
	env := map[string]string{"HOSTNAME": b.hostname, "HOME": "/root", "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}
	if b.user != "" && b.user != "root" {
		env["HOME"] = "/home/" + strings.Split(b.user, ":")[0]
	}
	for k, v := range b.env {
		env[k] = v
	}
	return env
}

func (b *containerBox) ls(args []string) outcome {
	long, dirOnly, all := false, false, false
	var targets []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			long = long || strings.Contains(a, "l")
			dirOnly = dirOnly || strings.Contains(a, "d")
			all = all || strings.Contains(a, "a")
			continue
		}
		targets = append(targets, a)
	}
	if len(targets) == 0 {
		targets = []string{firstNonEmpty(b.workdir, "/")}
	}
	var out, errs strings.Builder
	status := 0
	for i, t := range targets {
		if v, ok := b.read(t); ok {
			if long {
				fmt.Fprintf(&out, "-rw-r--r--    1 root     root      %6d Nov 30 12:00 %s\n", len(v), t)
			} else {
				out.WriteString(t + "\n")
			}
			continue
		}
		names, ok := b.list(t)
		if !ok {
			errs.WriteString("ls: " + t + ": No such file or directory\n")
			status = 1
			continue
		}
		if dirOnly {
			out.WriteString(t + "\n")
			continue
		}
		if len(targets) > 1 {
			if i > 0 {
				out.WriteString("\n")
			}
			out.WriteString(t + ":\n")
		}
		if all {
			names = append([]string{"./", "../"}, names...)
		}
		for _, n := range names {
			isDir := strings.HasSuffix(n, "/")
			n = strings.TrimSuffix(n, "/")
			if long {
				size := 4096
				mode := "drwxr-xr-x"
				if !isDir {
					data, _ := b.read(path.Join(b.abs(t), n))
					size, mode = len(data), "-rw-r--r--"
				}
				fmt.Fprintf(&out, "%s    1 root     root      %6d Nov 30 12:00 %s\n", mode, size, n)
			} else {
				out.WriteString(n + "\n")
			}
		}
	}
	return outcome{out: out.String(), err: errs.String(), status: status}
}

// which answers where a tool lives, or "" when the image does not have it.
func (b *containerBox) which(name string) string {
	key := imageKey(parseImage(b.image))
	tools := map[string][]string{
		"library/nginx": {"nginx"}, "nginx-slim": {"nginx"}, "library/redis": {"redis-cli", "redis-server"},
		"library/postgres": {"psql", "pg_isready", "postgres"}, "library/mysql": {"mysql", "mysqladmin", "mysqld"},
		"library/mariadb": {"mariadb", "mysql", "mysqladmin"}, "library/python": {"python", "python3", "pip"},
		"library/node": {"node", "npm", "npx"}, "library/golang": {"go", "gofmt"}, "library/perl": {"perl"},
		"library/httpd": {"httpd", "apachectl"}, "library/mongo": {"mongosh", "mongod"},
	}
	common := []string{"sh", "ls", "cat", "echo", "env", "printenv", "grep", "sed", "awk", "sort", "uniq", "wc", "head", "tail", "cut", "tr", "hostname", "id", "whoami", "uname", "date", "ps", "sleep", "tee", "touch", "mkdir", "which", "df", "free"}
	switch {
	case containerFamily(b.image) == "alpine" || containerFamily(b.image) == "busybox":
		common = append(common, "wget", "nslookup", "ping")
		if key == "curlimages/curl" {
			common = append(common, "curl")
		}
	default:
		common = append(common, "bash", "curl")
	}
	if contains(tools[key], name) {
		return "/usr/bin/" + name
	}
	if contains(common, name) {
		return "/bin/" + name
	}
	return ""
}

// containerFamily is the userland an image is built on: alpine, busybox,
// debian, ubuntu, or none for scratch and distroless.
func containerFamily(image string) string {
	ref := parseImage(image)
	key := imageKey(ref)
	switch {
	case strings.Contains(key, "distroless") || key == "" && image == "scratch":
		return "none"
	case key == "library/busybox":
		return "busybox"
	case key == "library/alpine" || key == "curlimages/curl" || strings.Contains(ref.Tag, "alpine"):
		return "alpine"
	case key == "library/ubuntu":
		return "ubuntu"
	}
	return "debian"
}

const nginxIndex = `<!DOCTYPE html>
<html>
<head>
<title>Welcome to nginx!</title>
<style>
html { color-scheme: light dark; }
body { width: 35em; margin: 0 auto;
font-family: Tahoma, Verdana, Arial, sans-serif; }
</style>
</head>
<body>
<h1>Welcome to nginx!</h1>
<p>If you see this page, the nginx web server is successfully installed and
working. Further configuration is required.</p>

<p>For online documentation and support please refer to
<a href="http://nginx.org/">nginx.org</a>.<br/>
Commercial support is available at
<a href="http://nginx.com/">nginx.com</a>.</p>

<p><em>Thank you for using nginx.</em></p>
</body>
</html>
`

const nginx50x = `<!DOCTYPE html>
<html>
<head>
<title>Error</title>
</head>
<body>
<h1>An error occurred.</h1>
<p>Sorry, the page you are looking for is currently unavailable.<br/>
Please try again later.</p>
<p>If you are the system administrator of this resource then you should check
the error log for details.</p>
<p><em>Faithfully yours, nginx.</em></p>
</body>
</html>
`

const nginxDefaultConf = `server {
    listen       80;
    listen  [::]:80;
    server_name  localhost;

    #access_log  /var/log/nginx/host.access.log  main;

    location / {
        root   /usr/share/nginx/html;
        index  index.html index.htm;
    }

    #error_page  404              /404.html;

    # redirect server error pages to the static page /50x.html
    #
    error_page   500 502 503 504  /50x.html;
    location = /50x.html {
        root   /usr/share/nginx/html;
    }
}
`

const nginxMainConf = `
user  nginx;
worker_processes  auto;

error_log  /var/log/nginx/error.log notice;
pid        /run/nginx.pid;


events {
    worker_connections  1024;
}


http {
    include       /etc/nginx/mime.types;
    default_type  application/octet-stream;

    log_format  main  '$remote_addr - $remote_user [$time_local] "$request" '
                      '$status $body_bytes_sent "$http_referer" '
                      '"$http_user_agent" "$http_x_forwarded_for"';

    access_log  /var/log/nginx/access.log  main;

    sendfile        on;
    #tcp_nopush     on;

    keepalive_timeout  65;

    #gzip  on;

    include /etc/nginx/conf.d/*.conf;
}
`

// containerImageFiles are the files an image ships that people look at.
func containerImageFiles(image string) map[string]string {
	files := map[string]string{}
	switch containerFamily(image) {
	case "alpine":
		files["/etc/os-release"] = "NAME=\"Alpine Linux\"\nID=alpine\nVERSION_ID=3.20.3\nPRETTY_NAME=\"Alpine Linux v3.20\"\nHOME_URL=\"https://alpinelinux.org/\"\nBUG_REPORT_URL=\"https://gitlab.alpinelinux.org/alpine/aports/-/issues\"\n"
		files["/etc/alpine-release"] = "3.20.3\n"
	case "debian":
		files["/etc/os-release"] = "PRETTY_NAME=\"Debian GNU/Linux 12 (bookworm)\"\nNAME=\"Debian GNU/Linux\"\nVERSION_ID=\"12\"\nVERSION=\"12 (bookworm)\"\nVERSION_CODENAME=bookworm\nID=debian\nHOME_URL=\"https://www.debian.org/\"\n"
		files["/etc/debian_version"] = "12.8\n"
	case "ubuntu":
		files["/etc/os-release"] = "PRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\nNAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\nVERSION=\"24.04.1 LTS (Noble Numbat)\"\nVERSION_CODENAME=noble\nID=ubuntu\nID_LIKE=debian\n"
	case "none":
		return files
	}
	files["/etc/passwd"] = "root:x:0:0:root:/root:/bin/sh\nnobody:x:65534:65534:nobody:/:/sbin/nologin\n"
	files["/etc/group"] = "root:x:0:root\nnogroup:x:65534:\n"
	switch imageKey(parseImage(image)) {
	case "library/nginx", "nginx-slim":
		files["/usr/share/nginx/html/index.html"] = nginxIndex
		files["/usr/share/nginx/html/50x.html"] = nginx50x
		files["/etc/nginx/conf.d/default.conf"] = nginxDefaultConf
		files["/etc/nginx/nginx.conf"] = nginxMainConf
		files["/etc/nginx/mime.types"] = "types {\n    text/html                                        html htm shtml;\n    text/css                                         css;\n    application/javascript                           js;\n    application/json                                 json;\n    image/png                                        png;\n}\n"
		files["/etc/passwd"] += "nginx:x:101:101:nginx:/nonexistent:/bin/false\n"
		files["/var/log/nginx/access.log"] = ""
		files["/var/log/nginx/error.log"] = ""
	case "library/httpd":
		files["/usr/local/apache2/htdocs/index.html"] = "<html><body><h1>It works!</h1></body></html>\n"
		files["/usr/local/apache2/conf/httpd.conf"] = "ServerRoot \"/usr/local/apache2\"\nListen 80\nDocumentRoot \"/usr/local/apache2/htdocs\"\n"
	case "library/redis":
		files["/data/.keep"] = ""
	case "library/postgres":
		files["/var/lib/postgresql/data/PG_VERSION"] = "17\n"
	}
	return files
}

// imageCommand answers the executables an image is known for: nginx -t,
// redis-cli, database client versions, language runtimes and package
// managers (which cannot reach the internet from the lab).
func imageCommand(image string, argv []string) (outcome, bool) {
	b := &containerBox{image: image, hostname: "container"}
	return b.imageCommand(argv)
}

func (b *containerBox) imageCommand(argv []string) (outcome, bool) {
	ref := parseImage(b.image)
	key := imageKey(ref)
	name := path.Base(argv[0])
	args := argv[1:]
	joined := strings.Join(args, " ")
	major := strings.SplitN(ref.Tag, "-", 2)[0]
	numeric := major != "" && major[0] >= '0' && major[0] <= '9'
	switch name {
	case "nginx":
		if key != "library/nginx" && key != "nginx-slim" {
			return outcome{}, false
		}
		version := "1.27.3"
		if numeric && strings.Count(major, ".") == 2 {
			version = major
		} else if numeric && strings.Count(major, ".") == 1 {
			version = major + ".3"
		}
		switch {
		case joined == "-v":
			return outcome{err: "nginx version: nginx/" + version + "\n"}, true
		case joined == "-V":
			return outcome{err: "nginx version: nginx/" + version + "\nbuilt by gcc 12.2.0 (Debian 12.2.0-14)\nbuilt with OpenSSL 3.0.15 3 Sep 2024\nTLS SNI support enabled\nconfigure arguments: --prefix=/etc/nginx --sbin-path=/usr/sbin/nginx --conf-path=/etc/nginx/nginx.conf --with-http_ssl_module --with-http_v2_module\n"}, true
		case strings.HasPrefix(joined, "-t") || strings.HasPrefix(joined, "-T"):
			if problem := b.nginxCheck(); problem != "" {
				return outcome{err: problem + "\nnginx: configuration file /etc/nginx/nginx.conf test failed\n", status: 1}, true
			}
			o := outcome{err: "nginx: the configuration file /etc/nginx/nginx.conf syntax is ok\nnginx: configuration file /etc/nginx/nginx.conf test is successful\n"}
			if strings.HasPrefix(joined, "-T") {
				conf, _ := b.read("/etc/nginx/nginx.conf")
				site, _ := b.read("/etc/nginx/conf.d/default.conf")
				o.out = "# configuration file /etc/nginx/nginx.conf:\n" + conf + "\n# configuration file /etc/nginx/conf.d/default.conf:\n" + site
			}
			return o, true
		case strings.HasPrefix(joined, "-s"):
			if problem := b.nginxCheck(); problem != "" {
				return outcome{err: problem + "\n", status: 1}, true
			}
			return outcome{err: "2026/11/30 12:00:00 [notice] 42#42: signal process started\n"}, true
		}
		return outcome{err: "nginx: [emerg] bind() to 0.0.0.0:80 failed (98: Address in use)\n(lab: nginx already runs as the container's main process; try nginx -t or nginx -s reload)\n", status: 1}, true
	case "redis-cli":
		if key != "library/redis" {
			return outcome{}, false
		}
		if joined == "--version" || joined == "-v" {
			return outcome{out: "redis-cli 7.4.1\n"}, true
		}
		for len(args) > 0 && strings.HasPrefix(args[0], "-") {
			if len(args) > 1 && (args[0] == "-h" || args[0] == "-p" || args[0] == "-a" || args[0] == "-n") {
				args = args[2:]
			} else {
				args = args[1:]
			}
		}
		if len(args) == 0 {
			return outcome{err: "(lab: an interactive redis-cli is not available; pass the command, for example redis-cli PING)\n"}, true
		}
		op := strings.ToUpper(args[0])
		switch op {
		case "PING":
			if len(args) > 1 {
				return outcome{out: args[1] + "\n"}, true
			}
			return outcome{out: "PONG\n"}, true
		case "SET":
			if len(args) < 3 {
				return outcome{out: "(error) ERR wrong number of arguments for 'set' command\n"}, true
			}
			if b.kv != nil && len(b.kv) < 64 {
				b.kv[args[1]] = args[2]
			}
			return outcome{out: "OK\n"}, true
		case "GET":
			if len(args) < 2 {
				return outcome{out: "(error) ERR wrong number of arguments for 'get' command\n"}, true
			}
			if v, ok := b.kv[args[1]]; ok {
				return outcome{out: v + "\n"}, true
			}
			return outcome{out: "\n"}, true
		case "DEL":
			n := 0
			for _, k := range args[1:] {
				if _, ok := b.kv[k]; ok {
					delete(b.kv, k)
					n++
				}
			}
			return outcome{out: strconv.Itoa(n) + "\n"}, true
		case "INCR":
			if len(args) < 2 {
				return outcome{out: "(error) ERR wrong number of arguments for 'incr' command\n"}, true
			}
			n, _ := strconv.Atoi(b.kv[args[1]])
			n++
			if b.kv != nil {
				b.kv[args[1]] = strconv.Itoa(n)
			}
			return outcome{out: strconv.Itoa(n) + "\n"}, true
		case "KEYS":
			keys := sortedKeys(b.kv)
			if len(keys) == 0 {
				return outcome{out: ""}, true
			}
			return outcome{out: strings.Join(keys, "\n") + "\n"}, true
		case "DBSIZE":
			return outcome{out: strconv.Itoa(len(b.kv)) + "\n"}, true
		case "INFO":
			return outcome{out: "# Server\r\nredis_version:7.4.1\r\nredis_mode:standalone\r\nos:Linux 6.10.14-linuxkit aarch64\r\ntcp_port:6379\r\n"}, true
		case "FLUSHALL", "FLUSHDB":
			for k := range b.kv {
				delete(b.kv, k)
			}
			return outcome{out: "OK\n"}, true
		}
		return outcome{out: "(error) ERR unknown command '" + args[0] + "' (lab: PING SET GET DEL INCR KEYS DBSIZE INFO FLUSHALL)\n"}, true
	case "redis-server":
		if key == "library/redis" && joined == "--version" {
			return outcome{out: "Redis server v=7.4.1 sha=00000000:0 malloc=jemalloc-5.3.0 bits=64 build=lab\n"}, true
		}
	case "psql", "pg_isready", "postgres":
		if key != "library/postgres" {
			return outcome{}, false
		}
		version := "17.2"
		if numeric {
			version = strings.SplitN(major, ".", 2)[0] + ".6"
		}
		switch {
		case name == "pg_isready":
			return outcome{out: "/var/run/postgresql:5432 - accepting connections\n"}, true
		case strings.Contains(joined, "--version") || joined == "-V":
			return outcome{out: name + " (PostgreSQL) " + version + "\n"}, true
		case strings.Contains(strings.ToLower(joined), "select 1"):
			return outcome{out: " ?column? \n----------\n        1\n(1 row)\n\n"}, true
		case strings.Contains(strings.ToLower(joined), "version()"):
			return outcome{out: "                          version\n-----------------------------------------------------------\n PostgreSQL " + version + " on aarch64-unknown-linux-gnu\n(1 row)\n\n"}, true
		case strings.Contains(joined, `\l`) || strings.Contains(joined, "-l"):
			return outcome{out: "                                 List of databases\n   Name    |  Owner   | Encoding \n-----------+----------+----------\n postgres  | postgres | UTF8\n template0 | postgres | UTF8\n template1 | postgres | UTF8\n(3 rows)\n\n"}, true
		}
		return outcome{err: "(lab: SQL is not executed here; psql answers --version, -c 'SELECT 1', -c 'SELECT version()' and -l)\n", status: 1}, true
	case "mysql", "mariadb", "mysqladmin":
		if key != "library/mysql" && key != "library/mariadb" {
			return outcome{}, false
		}
		switch {
		case strings.Contains(joined, "--version") || joined == "-V":
			if key == "library/mariadb" {
				return outcome{out: name + " from 11.4.4-MariaDB, client 15.2 for debian-linux-gnu (aarch64)\n"}, true
			}
			return outcome{out: name + "  Ver 8.4.3 for Linux on aarch64 (MySQL Community Server - GPL)\n"}, true
		case name == "mysqladmin" && strings.Contains(joined, "ping"):
			return outcome{out: "mysqld is alive\n"}, true
		case strings.Contains(strings.ToLower(joined), "select 1"):
			return outcome{out: "1\n1\n"}, true
		}
		return outcome{err: "(lab: SQL is not executed here; try --version or -e 'SELECT 1')\n", status: 1}, true
	case "python", "python3":
		if key != "library/python" {
			return outcome{}, false
		}
		version := "3.13.1"
		if numeric {
			version = strings.Join(append(strings.Split(major, ".")[:min(2, len(strings.Split(major, ".")))], "8"), ".")
		}
		if joined == "--version" || joined == "-V" {
			return outcome{out: "Python " + version + "\n"}, true
		}
		if len(args) >= 2 && args[0] == "-c" {
			return containerPrint(args[1], "python"), true
		}
		return outcome{err: "(lab: only python --version and python -c 'print(...)' run here)\n", status: 1}, true
	case "node":
		if key != "library/node" {
			return outcome{}, false
		}
		version := "v22.12.0"
		if numeric {
			version = "v" + strings.SplitN(major, ".", 2)[0] + ".18.1"
		}
		if joined == "--version" || joined == "-v" {
			return outcome{out: version + "\n"}, true
		}
		if len(args) >= 2 && (args[0] == "-e" || args[0] == "-p") {
			return containerPrint(args[1], "node"), true
		}
		return outcome{err: "(lab: only node -v and node -e 'console.log(...)' run here)\n", status: 1}, true
	case "npm":
		if key == "library/node" && (joined == "--version" || joined == "-v") {
			return outcome{out: "10.9.0\n"}, true
		}
	case "go":
		if key != "library/golang" {
			return outcome{}, false
		}
		version := "1.27.3"
		if numeric {
			version = strings.SplitN(major, ".", 3)[0] + "." + strings.SplitN(major+".0", ".", 3)[1] + ".3"
		}
		if len(args) > 0 && args[0] == "version" {
			return outcome{out: "go version go" + version + " linux/arm64\n"}, true
		}
		return outcome{err: "(lab: compile Go in the Build tab; inside this container only go version answers)\n", status: 1}, true
	case "perl":
		if key == "library/perl" && (joined == "-v" || joined == "--version") {
			return outcome{out: "\nThis is perl 5, version 40, subversion 0 (v5.40.0) built for aarch64-linux-gnu-thread-multi\n"}, true
		}
	case "apk":
		if containerFamily(b.image) != "alpine" {
			return outcome{err: "sh: apk: not found\n", status: 127}, true
		}
		if len(args) > 0 && (args[0] == "add" || args[0] == "update") {
			var pkgs []string
			for _, a := range args[1:] {
				if !strings.HasPrefix(a, "-") {
					pkgs = append(pkgs, a)
				}
			}
			msg := "WARNING: fetching https://dl-cdn.alpinelinux.org/alpine/v3.20/main: temporary error (try again later)\nWARNING: fetching https://dl-cdn.alpinelinux.org/alpine/v3.20/community: temporary error (try again later)\n"
			if args[0] == "update" {
				return outcome{err: msg + "4 unavailable, 0 stale; 0 distinct packages available\n(lab: there is no internet; install packages with RUN apk add in a Dockerfile)\n", status: 4}, true
			}
			msg += "ERROR: unable to select packages:\n"
			for _, p := range pkgs {
				msg += "  " + p + " (no such package):\n    required by: world[" + p + "]\n"
			}
			return outcome{err: msg + "(lab: there is no internet; install packages with RUN apk add in a Dockerfile)\n", status: 1}, true
		}
	case "apt-get", "apt":
		if fam := containerFamily(b.image); fam != "debian" && fam != "ubuntu" {
			return outcome{err: "sh: " + name + ": not found\n", status: 127}, true
		}
		host := map[bool]string{true: "ports.ubuntu.com", false: "deb.debian.org"}[containerFamily(b.image) == "ubuntu"]
		if len(args) > 0 && args[0] == "update" {
			return outcome{out: "Err:1 http://" + host + " InRelease\n  Temporary failure resolving '" + host + "'\nReading package lists... Done\n", err: "W: Failed to fetch http://" + host + "/dists/InRelease  Temporary failure resolving '" + host + "'\n(lab: there is no internet; install packages with RUN apt-get in a Dockerfile)\n", status: 0}, true
		}
		if len(args) > 0 && args[0] == "install" {
			var pkgs []string
			for _, a := range args[1:] {
				if !strings.HasPrefix(a, "-") {
					pkgs = append(pkgs, a)
				}
			}
			p := firstNonEmpty(strings.Join(pkgs, " "), "?")
			return outcome{out: "Reading package lists... Done\nBuilding dependency tree... Done\nReading state information... Done\n", err: "E: Unable to locate package " + strings.Fields(p)[0] + "\n(lab: there is no internet; install packages with RUN apt-get in a Dockerfile)\n", status: 100}, true
		}
	case "pip", "pip3":
		if key == "library/python" && len(args) > 0 && args[0] == "install" {
			return outcome{err: "WARNING: Retrying (Retry(total=4, connect=None, read=None, redirect=None, status=None)) after connection broken by 'NewConnectionError': Failed to establish a new connection: [Errno -3] Temporary failure in name resolution\nERROR: Could not find a version that satisfies the requirement " + firstNonEmpty(last(args), "package") + " (from versions: none)\n(lab: there is no internet; install packages in a Dockerfile)\n", status: 1}, true
		}
	}
	return outcome{}, false
}

// containerPrint answers python -c 'print(...)' and node -e 'console.log(...)'.
func containerPrint(code, lang string) outcome {
	var lines []string
	for _, stmt := range strings.FieldsFunc(code, func(r rune) bool { return r == ';' || r == '\n' }) {
		stmt = strings.TrimSpace(stmt)
		inner := ""
		switch {
		case strings.HasPrefix(stmt, "print(") && strings.HasSuffix(stmt, ")"):
			inner = stmt[6 : len(stmt)-1]
		case strings.HasPrefix(stmt, "console.log(") && strings.HasSuffix(stmt, ")"):
			inner = stmt[12 : len(stmt)-1]
		case lang == "node" && stmt != "":
			inner = stmt
		default:
			continue
		}
		inner = strings.TrimSpace(inner)
		if len(inner) >= 2 && (inner[0] == '"' || inner[0] == '\'' || inner[0] == '`') && inner[len(inner)-1] == inner[0] {
			lines = append(lines, inner[1:len(inner)-1])
			continue
		}
		if n, ok := containerArith(inner); ok {
			lines = append(lines, n)
			continue
		}
		lines = append(lines, inner)
	}
	if len(lines) == 0 {
		return outcome{}
	}
	return outcome{out: strings.Join(lines, "\n") + "\n"}
}

// containerArith evaluates a small integer expression such as 2+3*4.
func containerArith(expr string) (string, bool) {
	if strings.Trim(expr, "0123456789+-*/() ") != "" {
		return "", false
	}
	p := syntax.NewParser()
	w, err := p.Document(strings.NewReader("$((" + expr + "))"))
	if err != nil {
		return "", false
	}
	v, err := expand.Document(&expand.Config{}, w)
	if err != nil {
		return "", false
	}
	return v, true
}

// nginxCheck finds the configuration mistakes nginx -t reports: unbalanced
// braces and a directive missing its semicolon.
func (b *containerBox) nginxCheck() string {
	files := []string{"/etc/nginx/nginx.conf"}
	for p := range b.files {
		if strings.HasPrefix(p, "/etc/nginx/conf.d/") && strings.HasSuffix(p, ".conf") {
			files = append(files, p)
		}
	}
	if _, ok := b.files["/etc/nginx/conf.d/default.conf"]; !ok {
		files = append(files, "/etc/nginx/conf.d/default.conf")
	}
	sort.Strings(files[1:])
	for _, f := range files {
		data, ok := b.read(f)
		if !ok {
			continue
		}
		depth := 0
		lines := strings.Split(data, "\n")
		for i, line := range lines {
			line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
			if line == "" {
				continue
			}
			depth += strings.Count(line, "{") - strings.Count(line, "}")
			if depth < 0 {
				return fmt.Sprintf("nginx: [emerg] unexpected \"}\" in %s:%d", f, i+1)
			}
			if !strings.HasSuffix(line, ";") && !strings.HasSuffix(line, "{") && !strings.HasSuffix(line, "}") && !strings.HasSuffix(line, "'") {
				next := ""
				for _, l := range lines[i+1:] {
					if l = strings.TrimSpace(l); l != "" {
						next = l
						break
					}
				}
				if !strings.HasPrefix(next, "'") {
					return fmt.Sprintf("nginx: [emerg] directive \"%s\" is not terminated by \";\" in %s:%d", strings.Fields(line)[0], f, i+1)
				}
			}
		}
		if depth > 0 {
			return fmt.Sprintf("nginx: [emerg] unexpected end of file, expecting \"}\" in %s:%d", f, len(lines))
		}
	}
	return ""
}
