package main

// Builtins that shape the shell itself: traps, child-shell isolation,
// process substitution, shopt, the directory stack, mapfile and read.
import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

// isolated runs statements the way a child shell does: variables, the
// directory and traps do not leak back, and the child's EXIT trap runs as it
// ends.
func (s *Shell) isolated(stmts []*syntax.Stmt, in *stream) (outcome, error) {
	restore := s.scope()
	traps := s.traps
	s.traps = nil
	o, err := s.statements(stmts, in)
	var stop *flow
	if errors.As(err, &stop) && stop.kind == "exit" {
		o.status, err = stop.status, nil
	}
	if err == nil {
		err = s.exitTrap(&o)
	}
	s.traps = traps
	restore()
	return o, err
}

// exitTrap runs the EXIT trap once, as the script or command line ends.
func (s *Shell) exitTrap(o *outcome) error {
	if s.traps["EXIT"] == "" {
		return nil
	}
	t, err := s.runTrap("EXIT", o.status)
	delete(s.traps, "EXIT")
	o.out += t.out
	o.err += t.err
	var stop *flow
	if errors.As(err, &stop) {
		if stop.kind == "exit" {
			o.status = stop.status
		}
		err = nil
	}
	return err
}

// runTrap runs a trap body with $? set to the status that triggered it. A
// trap does not trigger itself, and set -e does not apply inside it.
func (s *Shell) runTrap(sig string, status int) (outcome, error) {
	body := s.traps[sig]
	f, err := parse(body)
	if err != nil {
		return outcome{err: "trap: " + err.Error() + "\n"}, nil
	}
	delete(s.traps, sig)
	saved := s.state.Vars["?"]
	s.state.Vars["?"] = strconv.Itoa(status)
	errexit := s.errexit
	s.errexit = false
	o, err := s.statements(f.Stmts, &stream{})
	s.errexit = errexit
	if sig != "EXIT" {
		if s.traps == nil {
			s.traps = map[string]string{}
		}
		if _, replaced := s.traps[sig]; !replaced {
			s.traps[sig] = body
		}
	}
	s.state.Vars["?"] = saved
	return o, err
}

// signal numbers as bash lists them; EXIT, DEBUG, RETURN and ERR are the
// shell's own pseudo-signals.
var trapSignals = []string{"EXIT", "SIGHUP", "SIGINT", "SIGQUIT", "SIGILL", "SIGTRAP", "SIGABRT", "SIGBUS", "SIGFPE", "SIGKILL", "SIGUSR1", "SIGSEGV", "SIGUSR2", "SIGPIPE", "SIGALRM", "SIGTERM", "SIGSTKFLT", "SIGCHLD", "SIGCONT", "SIGSTOP", "SIGTSTP", "SIGTTIN", "SIGTTOU", "SIGURG", "SIGXCPU", "SIGXFSZ", "SIGVTALRM", "SIGPROF", "SIGWINCH", "SIGIO", "SIGPWR", "SIGSYS"}
var trapPseudo = []string{"DEBUG", "RETURN", "ERR"}

func trapName(spec string) (string, bool) {
	up := strings.ToUpper(spec)
	if n, err := strconv.Atoi(spec); err == nil {
		if n >= 0 && n < len(trapSignals) {
			return trapSignals[n], true
		}
		return "", false
	}
	if up == "EXIT" || contains(trapPseudo, up) {
		return up, true
	}
	up = "SIG" + strings.TrimPrefix(up, "SIG")
	if contains(trapSignals, up) && up != "SIGEXIT" {
		return up, true
	}
	return "", false
}

func singleQuote(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }

// trap sets, resets and lists traps. Only EXIT, ERR and RETURN ever fire:
// no signal reaches a lab command, so the others are accepted and kept for
// trap -p.
func (s *Shell) trap(cmd string, args []string, in *stream) (outcome, error) {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 || args[0] == "-p" {
		var out strings.Builder
		want := args
		if len(want) > 0 {
			want = want[1:]
		}
		for _, sig := range append(append([]string(nil), trapSignals...), trapPseudo...) {
			body, ok := s.traps[sig]
			if !ok {
				continue
			}
			if len(want) > 0 {
				found := false
				for _, w := range want {
					if n, _ := trapName(w); n == sig {
						found = true
					}
				}
				if !found {
					continue
				}
			}
			out.WriteString("trap -- " + singleQuote(body) + " " + sig + "\n")
		}
		return outcome{out: out.String()}, nil
	}
	if args[0] == "-l" {
		var out strings.Builder
		for i, sig := range trapSignals[1:] {
			fmt.Fprintf(&out, "%2d) %-10s", i+1, sig)
			if (i+1)%5 == 0 || i == len(trapSignals)-2 {
				out.WriteString("\n")
			} else {
				out.WriteString("\t")
			}
		}
		return outcome{out: out.String()}, nil
	}
	body, specs := args[0], args[1:]
	reset := body == "-"
	if len(specs) == 0 {
		// trap SIG with a single signal operand resets it, as bash does
		if _, ok := trapName(body); ok {
			specs, reset = []string{body}, true
		} else {
			return outcome{err: "trap: usage: trap [-lp] [[arg] signal_spec ...]\n", status: 2}, nil
		}
	}
	var o outcome
	for _, spec := range specs {
		sig, ok := trapName(spec)
		if !ok {
			o = joinFailure(o, outcome{err: "trap: " + spec + ": invalid signal specification\n", status: 1})
			continue
		}
		if s.traps == nil {
			s.traps = map[string]string{}
		}
		if reset {
			delete(s.traps, sig)
		} else {
			s.traps[sig] = body
		}
	}
	return o, nil
}

// procSubst runs <(command) and names its output as a /dev/fd path the
// lab's readers (cat, diff, while read ... < <(...)) can open.
func (s *Shell) procSubst(ps *syntax.ProcSubst) (string, error) {
	if ps.Op != syntax.CmdIn {
		return "", errors.New("process substitution >(...) is unavailable; write to a file and read it instead")
	}
	o, err := s.isolated(ps.Stmts, &stream{})
	var stop *flow
	if errors.As(err, &stop) {
		err = nil
	}
	if err != nil {
		return "", err
	}
	s.substErr.WriteString(o.err)
	if s.procFiles == nil {
		s.procFiles = map[string]string{}
	}
	// bash hands out /dev/fd/63, 62, ...; old ones are recycled after 32.
	p := "/dev/fd/" + strconv.Itoa(63-s.procNext%32)
	s.procNext++
	s.procFiles[p] = clip(o.out)
	return p, nil
}

var shoptNames = []string{"autocd", "cdspell", "checkwinsize", "cmdhist", "dotglob", "expand_aliases", "extglob", "failglob", "globstar", "histappend", "inherit_errexit", "lastpipe", "nocaseglob", "nocasematch", "nullglob", "pipefail"}

// shopt records options; nullglob, globstar, dotglob and nocaseglob change
// globbing, the rest are accepted so scripts that set them still run.
func (s *Shell) shopt(cmd string, args []string, in *stream) (outcome, error) {
	set, unset, quiet := false, false, false
	var names []string
	for _, a := range args {
		switch a {
		case "-s":
			set = true
		case "-u":
			unset = true
		case "-q":
			quiet = true
		case "-p", "-o":
		default:
			names = append(names, a)
		}
	}
	on := map[string]bool{}
	for _, n := range strings.Split(s.state.Vars[shoptKey], ",") {
		if n != "" {
			on[n] = true
		}
	}
	for _, n := range []string{"checkwinsize", "cmdhist", "expand_aliases", "histappend"} {
		if _, set := s.state.Vars[shoptKey]; !set {
			on[n] = true
		}
	}
	for _, n := range names {
		if !contains(shoptNames, n) {
			return outcome{err: "shopt: " + n + ": invalid shell option name\n", status: 1}, nil
		}
	}
	if set || unset {
		for _, n := range names {
			on[n] = set
		}
		var list []string
		for _, n := range shoptNames {
			if on[n] {
				list = append(list, n)
			}
		}
		return outcome{}, s.setReserved(shoptKey, strings.Join(list, ","))
	}
	if len(names) == 0 {
		names = shoptNames
	}
	var o outcome
	for _, n := range names {
		if !quiet {
			state := "off"
			if on[n] {
				state = "on"
			}
			o.out += fmt.Sprintf("%-15s\t%s\n", n, state)
		}
		if !on[n] {
			o.status = 1
		}
	}
	if len(args) == 0 {
		o.status = 0
	}
	return o, nil
}

// setReserved stores shell bookkeeping in Vars within the lab's limits.
func (s *Shell) setReserved(key, value string) error {
	old, existed := s.state.Vars[key]
	s.state.Vars[key] = value
	if err := validateState(s.state); err != nil {
		if existed {
			s.state.Vars[key] = old
		} else {
			delete(s.state.Vars, key)
		}
		return err
	}
	return nil
}

const dirStackKey = "@dirs"

func (s *Shell) dirStack() []string {
	var stack []string
	_ = json.Unmarshal([]byte(s.state.Vars[dirStackKey]), &stack)
	return stack
}

func (s *Shell) saveDirStack(stack []string) error {
	if len(stack) == 0 {
		delete(s.state.Vars, dirStackKey)
		return nil
	}
	if len(stack) > 16 {
		return errors.New("pushd: the directory stack is limited to 16 entries here")
	}
	data, _ := json.Marshal(stack)
	return s.setReserved(dirStackKey, string(data))
}

func tilde(p string) string {
	if p == "/lab" {
		return "~"
	}
	if strings.HasPrefix(p, "/lab/") {
		return "~" + strings.TrimPrefix(p, "/lab")
	}
	return p
}

// dirs, pushd and popd keep a directory stack between prompts, printing it
// the way bash does: the current directory first, ~ for /lab.
func (s *Shell) dirsCmd(cmd string, args []string, in *stream) (outcome, error) {
	stack := s.dirStack()
	show := func() outcome {
		all := append([]string{s.state.Cwd}, stack...)
		for i := range all {
			all[i] = tilde(all[i])
		}
		return outcome{out: strings.Join(all, " ") + "\n"}
	}
	quiet := len(args) > 0 && args[0] == "-n"
	if quiet {
		args = args[1:]
	}
	switch cmd {
	case "dirs":
		if len(args) > 0 && args[0] == "-c" {
			return outcome{}, s.saveDirStack(nil)
		}
		if len(args) > 0 && (args[0] == "-v" || args[0] == "-p") {
			var out strings.Builder
			for i, d := range append([]string{s.state.Cwd}, stack...) {
				if args[0] == "-v" {
					fmt.Fprintf(&out, "%2d  %s\n", i, tilde(d))
				} else {
					out.WriteString(tilde(d) + "\n")
				}
			}
			return outcome{out: out.String()}, nil
		}
		return show(), nil
	case "pushd":
		from := s.state.Cwd
		target := ""
		if len(args) == 0 {
			if len(stack) == 0 {
				return failure("pushd: no other directory")
			}
			target, stack = stack[0], stack[1:]
		} else {
			target = args[0]
		}
		o, err := s.cd("cd", []string{target}, in)
		if err != nil || o.status != 0 {
			o.err = strings.Replace(o.err, "cd:", "pushd:", 1)
			return o, err
		}
		if err := s.saveDirStack(append([]string{from}, stack...)); err != nil {
			return failure(err.Error())
		}
	case "popd":
		if len(stack) == 0 {
			return failure("popd: directory stack empty")
		}
		o, err := s.cd("cd", []string{stack[0]}, in)
		if err != nil || o.status != 0 {
			o.err = strings.Replace(o.err, "cd:", "popd:", 1)
			return o, err
		}
		if err := s.saveDirStack(stack[1:]); err != nil {
			return failure(err.Error())
		}
	}
	if quiet {
		return outcome{}, nil
	}
	stack = s.dirStack()
	return show(), nil
}

// mapfile (readarray) reads stdin's lines into an indexed array.
func (s *Shell) mapfile(cmd string, args []string, in *stream) (outcome, error) {
	f, names, err := options(cmd, args, "tn:s:d:O:u:C:c:")
	if err != nil {
		return optionFailure(err)
	}
	name := "MAPFILE"
	if len(names) > 0 {
		name = names[0]
	}
	if !validName(name) {
		return failure(cmd + ": '" + name + "': not a valid identifier")
	}
	delim := "\n"
	if d, ok := f['d']; ok {
		delim = d
		if delim == "" {
			delim = "\x00"
		}
		delim = delim[:1]
	}
	data := in.rest()
	var lines []string
	for data != "" {
		i := strings.Index(data, delim)
		if i < 0 {
			lines, data = append(lines, data), ""
			break
		}
		line := data[:i+1]
		if f['t'] != "" {
			line = data[:i]
		}
		lines, data = append(lines, line), data[i+1:]
	}
	skip, _ := strconv.Atoi(f['s'])
	lines = lines[min(skip, len(lines)):]
	if n, _ := strconv.Atoi(f['n']); n > 0 && n < len(lines) {
		lines = lines[:n]
	}
	arr := shArray{idx: map[int]string{}}
	origin := 0
	if o := f['O']; o != "" {
		origin, _ = strconv.Atoi(o)
		if a, ok := s.array(name); ok && !a.assoc {
			arr = a
		}
	}
	for i, l := range lines {
		arr.idx[origin+i] = l
	}
	if err := s.storeArray(name, arr); err != nil {
		return failure(cmd + ": " + err.Error())
	}
	return outcome{}, nil
}

// read reads one line (or up to a delimiter, or N characters) and splits it
// with IFS into the named variables or, with -a, an array.
func (s *Shell) read(cmd string, args []string, in *stream) (outcome, error) {
	f, names, err := options(cmd, args, "rp:sn:N:t:a:d:ei:u:")
	if err != nil {
		return optionFailure(err)
	}
	raw := f['r'] != ""
	var line string
	ok := true
	rest := in.data[in.off:]
	switch {
	case f['n'] != "" || f['N'] != "":
		n, err := strconv.Atoi(firstNonEmpty(f['N'], f['n']))
		if err != nil || n < 0 {
			return failure(cmd + ": " + firstNonEmpty(f['N'], f['n']) + ": invalid number")
		}
		used := 0
		for i := 0; i < n && used < len(rest); i++ {
			r, size := utf8.DecodeRuneInString(rest[used:])
			if r == '\n' && f['N'] == "" {
				used += size
				break
			}
			line += string(r)
			used += size
		}
		in.off += used
		ok = used > 0
	default:
		delim, custom := f['d']
		if !custom {
			line, ok = in.line()
			break
		}
		if delim == "" {
			delim = "\x00"
		}
		if i := strings.Index(rest, delim[:1]); i >= 0 {
			line = rest[:i]
			in.off += i + 1
		} else {
			// bash assigns what it read but reports the missing delimiter
			line, ok = rest, false
			in.off = len(in.data)
		}
	}
	cfg := s.config()
	if a := f['a']; a != "" {
		if !validName(a) {
			return failure(cmd + ": '" + a + "': not a valid identifier")
		}
		if err := s.storeArray(a, indexedArray(expand.ReadFields(cfg, line, -1, raw))); err != nil {
			return outcome{}, err
		}
		return outcome{status: boolStatus(ok)}, nil
	}
	if len(names) == 0 {
		// REPLY keeps the line as read, without IFS trimming
		if !raw {
			line = strings.ReplaceAll(line, "\\", "")
		}
		if e := s.setVar("REPLY", line); e != nil {
			return outcome{}, e
		}
		return outcome{status: boolStatus(ok)}, nil
	}
	fields := expand.ReadFields(cfg, line, len(names), raw)
	for i, name := range names {
		if !validName(name) {
			return failure(cmd + ": '" + name + "': not a valid identifier")
		}
		v := ""
		if i < len(fields) {
			v = fields[i]
		}
		if e := s.setVar(name, v); e != nil {
			return outcome{}, e
		}
	}
	return outcome{status: boolStatus(ok)}, nil
}
