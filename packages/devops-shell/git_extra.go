package main

// The smaller git commands: config, tag, rm, mv, clean, check-ignore, grep,
// and the helpers they share with the rest of git (option parsing, ignore
// rules, the reflog, author identity and --stat tables).
import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/pattern"
)

// GitTag is an annotated tag: a tag object with its own author and message.
type GitTag struct {
	Tagger  string  `json:"tagger"`
	Time    float64 `json:"time"`
	Message string  `json:"message"`
}

// GitReflogEntry is one move of HEAD, newest first in GitRepo.Reflog.
type GitReflogEntry struct {
	ID  string `json:"id"`
	Msg string `json:"msg"`
}

// The reflog keeps the last moves only, so the lab state stays bounded.
const gitReflogLimit = 50

// gitValued lists the options most commands read a value for.
var gitValued = []string{"m", "message", "c", "b", "create", "source", "initial-branch", "C", "n", "max-count", "d", "D", "delete"}

// gitFlags parses options the way git's parse-options does for the
// commands that share gitValued.
func gitFlags(args []string) (map[string]string, []string) {
	return gitFlagsWith(args, gitValued...)
}

// gitFlagsWith parses --name, --name=value, -x, combined switches such as
// -fd or -sn, and the listed options that take a value (next word, or
// attached as -mmsg / --message=msg). After -- every word is an operand, and
// flags["--"] records where those operands start.
func gitFlagsWith(args []string, valued ...string) (map[string]string, []string) {
	flags := map[string]string{}
	var pos []string
	set := func(name, value string) {
		if old, ok := flags[name]; ok && value != "true" {
			value = old + "," + value
		} else if ok {
			flags[name+name] = "true" // -vv
		}
		flags[name] = value
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			flags["--"] = strconv.Itoa(len(pos))
			pos = append(pos, args[i+1:]...)
			return flags, pos
		case !strings.HasPrefix(a, "-") || a == "-":
			pos = append(pos, a)
		case strings.HasPrefix(a, "--"):
			name := a[2:]
			if k, v, ok := strings.Cut(name, "="); ok {
				set(k, v)
			} else if contains(valued, name) && i+1 < len(args) {
				set(name, args[i+1])
				i++
			} else {
				set(name, "true")
			}
		default:
			name := a[1:]
			if contains(valued, name[:1]) {
				if len(name) > 1 {
					set(name[:1], name[1:])
				} else if i+1 < len(args) {
					set(name, args[i+1])
					i++
				} else {
					set(name, "true")
				}
				continue
			}
			for _, c := range name {
				set(string(c), "true")
			}
		}
	}
	return flags, pos
}

// gitPathsAfterDash splits operands into revisions and the paths after --.
func gitPathsAfterDash(flags map[string]string, pos []string) (revs, paths []string) {
	if at, ok := flags["--"]; ok {
		n, _ := strconv.Atoi(at)
		return pos[:n], pos[n:]
	}
	return pos, nil
}

// ---- identity and config

// gitAuthor is "Name <email>" from the repository's config, then the global
// config, then the lab's default identity.
func (s *Shell) gitAuthor(r *GitRepo) string {
	g := s.sim.git()
	oldName, oldMail, _ := strings.Cut(r.User, " <")
	name := firstNonEmpty(r.Config["user.name"], g.Global["user.name"], oldName, "Lab User")
	mail := firstNonEmpty(r.Config["user.email"], g.Global["user.email"], strings.TrimSuffix(oldMail, ">"), "lab@example.com")
	return name + " <" + mail + ">"
}

// gitConfigKey lowercases the section and the key, as git stores them; a
// subsection (remote.origin.url) keeps its case.
func gitConfigKey(key string) string {
	parts := strings.Split(key, ".")
	if len(parts) < 2 {
		return strings.ToLower(key)
	}
	parts[0] = strings.ToLower(parts[0])
	parts[len(parts)-1] = strings.ToLower(parts[len(parts)-1])
	return strings.Join(parts, ".")
}

func (s *Shell) gitConfig(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "file", "f", "type", "default")
	global := flags["global"] == "true" || flags["system"] == "true"
	if flags["file"] != "" || flags["f"] != "" {
		return failure("error: config files are not modelled in the lab; use git config [--global] KEY VALUE")
	}
	if !global && r == nil && (len(pos) > 1 || flags["unset"] == "true" || flags["local"] == "true") {
		return outcome{err: "fatal: not in a git directory\n", status: 128}, nil
	}
	if g.Global == nil {
		g.Global = map[string]string{}
	}
	store := g.Global
	if !global && r != nil {
		if r.Config == nil {
			r.Config = map[string]string{}
		}
		store = r.Config
	}
	// git config list / get / set / unset (git 2.46 subcommands) and the
	// classic --list / --get / --unset forms
	if len(pos) > 0 {
		switch pos[0] {
		case "list":
			flags["list"], pos = "true", pos[1:]
		case "get":
			pos = pos[1:]
		case "set":
			pos = pos[1:]
		case "unset":
			flags["unset"], pos = "true", pos[1:]
		}
	}
	switch {
	case flags["list"] == "true" || flags["l"] == "true":
		var b strings.Builder
		show := func(m map[string]string) {
			for _, k := range sortedKeys(m) {
				b.WriteString(k + "=" + m[k] + "\n")
			}
		}
		if flags["local"] != "true" {
			show(g.Global)
		}
		if !global && r != nil {
			b.WriteString("core.repositoryformatversion=0\ncore.filemode=true\ncore.bare=false\ncore.logallrefupdates=true\n")
			for _, name := range sortedKeys(r.Remotes) {
				b.WriteString("remote." + name + ".url=" + r.Remotes[name] + "\nremote." + name + ".fetch=+refs/heads/*:refs/remotes/" + name + "/*\n")
			}
			for _, branch := range sortedKeys(r.Upstream) {
				remote, name, _ := strings.Cut(r.Upstream[branch], "/")
				b.WriteString("branch." + branch + ".remote=" + remote + "\nbranch." + branch + ".merge=refs/heads/" + name + "\n")
			}
			show(r.Config)
		}
		return outcome{out: b.String()}, nil
	case flags["unset"] == "true" || flags["unset-all"] == "true":
		if len(pos) == 0 {
			return failure("error: wrong number of arguments, should be 1")
		}
		key := gitConfigKey(pos[0])
		if _, ok := store[key]; !ok {
			return outcome{status: 5}, nil
		}
		delete(store, key)
		return outcome{}, nil
	case len(pos) == 0:
		return outcome{err: "usage: git config [--global] [--list | KEY [VALUE] | --unset KEY]\n", status: 129}, nil
	case len(pos) == 1 || flags["get"] == "true":
		key := gitConfigKey(pos[0])
		v, ok := store[key]
		if !global && r != nil && !ok {
			v, ok = g.Global[key]
		}
		if !ok && r != nil {
			switch key {
			case "remote.origin.url":
				v, ok = r.Remotes["origin"]
			case "core.bare":
				v, ok = "false", true
			}
		}
		if !ok {
			if d := flags["default"]; d != "" {
				return outcome{out: d + "\n"}, nil
			}
			return outcome{status: 1}, nil
		}
		return outcome{out: v + "\n"}, nil
	}
	key := gitConfigKey(pos[0])
	if !strings.Contains(key, ".") {
		return outcome{err: "error: key does not contain a section: " + pos[0] + "\n", status: 2}, nil
	}
	if len(store) >= 64 {
		return failure("error: the lab keeps at most 64 config settings")
	}
	store[key] = strings.Join(pos[1:], " ")
	return outcome{}, nil
}

// ---- reflog

// gitRecord notes that HEAD now points at id, newest first.
func (r *GitRepo) gitRecord(id, msg string) {
	if id == "" {
		return
	}
	r.Reflog = append([]GitReflogEntry{{ID: id, Msg: msg}}, r.Reflog...)
	if len(r.Reflog) > gitReflogLimit {
		r.Reflog = r.Reflog[:gitReflogLimit]
	}
}

// gitSubject is a commit message's first line.
func gitSubject(msg string) string { return strings.SplitN(msg, "\n", 2)[0] }

// gitPreviousBranch is what "-" and @{-1} mean: the branch HEAD last moved
// away from, read back from the reflog as git does.
func (r *GitRepo) gitPreviousBranch() string {
	for _, e := range r.Reflog {
		if rest, ok := strings.CutPrefix(e.Msg, "checkout: moving from "); ok {
			from, _, _ := strings.Cut(rest, " to ")
			return from
		}
	}
	return ""
}

func (s *Shell) gitReflog(r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "n", "max-count")
	if len(pos) > 0 && (pos[0] == "show" || pos[0] == "HEAD") {
		pos = pos[1:]
	}
	if len(pos) > 0 && (pos[0] == "expire" || pos[0] == "delete") {
		return failure("error: the lab keeps the last " + strconv.Itoa(gitReflogLimit) + " reflog entries by itself")
	}
	limit := asInt(firstNonEmpty(flags["n"], flags["max-count"]), -1)
	var b strings.Builder
	for i, e := range r.Reflog {
		if limit >= 0 && i >= limit {
			break
		}
		fmt.Fprintf(&b, "%s%s HEAD@{%d}: %s\n", e.ID[:7], r.decorations(e.ID), i, e.Msg)
	}
	return outcome{out: b.String()}, nil
}

// ---- ignore rules

type gitIgnoreRule struct {
	source, pattern string
	line            int
	negate, dirOnly bool
	base            string // directory of the .gitignore, relative to the root
}

// gitIgnoreRules reads the .gitignore files that apply to rel: the root one
// and one in each directory on the way to it, in that order.
func (s *Shell) gitIgnoreRules(r *GitRepo, rel string) []gitIgnoreRule {
	dirs := []string{""}
	parts := strings.Split(rel, "/")
	for k := 1; k < len(parts); k++ {
		dirs = append(dirs, strings.Join(parts[:k], "/"))
	}
	var rules []gitIgnoreRule
	for _, d := range dirs {
		file := path.Join(r.Root, d, ".gitignore")
		data, ok := s.state.Files[file]
		if !ok {
			continue
		}
		source := strings.TrimPrefix(path.Join(d, ".gitignore"), "/")
		for i, line := range strings.Split(data, "\n") {
			p := strings.TrimRight(line, " \r")
			if p == "" || strings.HasPrefix(p, "#") {
				continue
			}
			rule := gitIgnoreRule{source: source, line: i + 1, pattern: p, base: d}
			if strings.HasPrefix(p, "!") {
				rule.negate, p = true, p[1:]
			}
			if strings.HasSuffix(p, "/") {
				rule.dirOnly, p = true, strings.TrimSuffix(p, "/")
			}
			rule.pattern = p
			rules = append(rules, rule)
		}
	}
	return rules
}

// matches reports whether one rule matches a path (relative to the root).
func (rule gitIgnoreRule) matches(rel string, dir bool) bool {
	if rule.dirOnly && !dir {
		return false
	}
	if rule.base != "" {
		if !strings.HasPrefix(rel, rule.base+"/") {
			return false
		}
		rel = strings.TrimPrefix(rel, rule.base+"/")
	}
	p := rule.pattern
	anchored := strings.Contains(strings.TrimSuffix(p, "/"), "/")
	p = strings.TrimPrefix(p, "/")
	target := rel
	if !anchored {
		target = rel[strings.LastIndex(rel, "/")+1:]
	}
	expr, err := pattern.Regexp(p, pattern.Filenames|pattern.EntireString)
	if err != nil {
		return p == target
	}
	re, err := compileRegexp(expr)
	return err == nil && re.MatchString(target)
}

// gitIgnoreMatch finds the rule deciding whether rel is ignored. A file in
// an ignored directory stays ignored, as in git.
func (s *Shell) gitIgnoreMatch(r *GitRepo, rel string) (gitIgnoreRule, bool) {
	rules := s.gitIgnoreRules(r, rel)
	if len(rules) == 0 {
		return gitIgnoreRule{}, false
	}
	decide := func(p string, dir bool) (gitIgnoreRule, bool, bool) {
		var hit gitIgnoreRule
		found := false
		for _, rule := range rules {
			if rule.matches(p, dir) {
				hit, found = rule, true
			}
		}
		return hit, found, found && !hit.negate
	}
	parts := strings.Split(rel, "/")
	for k := 1; k < len(parts); k++ {
		if hit, _, ignored := decide(strings.Join(parts[:k], "/"), true); ignored {
			return hit, true
		}
	}
	hit, found, ignored := decide(rel, s.state.Dirs[r.Root+"/"+rel])
	if found && !ignored {
		return hit, false
	}
	return hit, ignored
}

func (s *Shell) ignored(r *GitRepo, rel string) bool {
	_, ignored := s.gitIgnoreMatch(r, rel)
	return ignored
}

func (s *Shell) gitCheckIgnore(r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	if len(pos) == 0 {
		return outcome{err: "fatal: no path specified\n", status: 128}, nil
	}
	var b strings.Builder
	status := 1
	for _, p := range pos {
		rel := s.relPath(r, p)
		rule, ignored := s.gitIgnoreMatch(r, rel)
		if !ignored && !(flags["v"] == "true" && flags["n"] == "true") {
			continue
		}
		if ignored {
			status = 0
		}
		if flags["v"] == "true" {
			pat := rule.pattern
			if rule.negate {
				pat = "!" + pat
			}
			if rule.dirOnly {
				pat += "/"
			}
			if ignored || rule.line > 0 {
				fmt.Fprintf(&b, "%s:%d:%s\t%s\n", rule.source, rule.line, pat, p)
			} else {
				fmt.Fprintf(&b, "::\t%s\n", p)
			}
			continue
		}
		b.WriteString(p + "\n")
	}
	if flags["q"] == "true" {
		return outcome{status: status}, nil
	}
	return outcome{out: b.String(), status: status}, nil
}

// ---- tag

func (s *Shell) gitTag(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "m", "message", "F", "sort")
	list := flags["l"] == "true" || flags["list"] == "true" || flags["n"] != ""
	if flags["d"] == "true" || flags["delete"] == "true" {
		if len(pos) == 0 {
			return failure("usage: git tag -d TAGNAME...")
		}
		var out, errs strings.Builder
		status := 0
		for _, name := range pos {
			id, ok := r.Tags[name]
			if !ok {
				errs.WriteString("error: tag '" + name + "' not found.\n")
				status = 1
				continue
			}
			if r.TagInfo[name] != nil {
				id = hashOf("tag", name, id)[:40]
			}
			delete(r.Tags, name)
			delete(r.TagInfo, name)
			fmt.Fprintf(&out, "Deleted tag '%s' (was %s)\n", name, id[:7])
		}
		return outcome{out: out.String(), err: errs.String(), status: status}, nil
	}
	if len(pos) == 0 || list {
		names := sortedKeys(r.Tags)
		if strings.HasPrefix(flags["sort"], "-") {
			sort.Sort(sort.Reverse(sort.StringSlice(names)))
		}
		var b strings.Builder
		for _, name := range names {
			if len(pos) > 0 {
				keep := false
				for _, p := range pos {
					keep = keep || globMatch(p, name)
				}
				if !keep {
					continue
				}
			}
			if flags["n"] != "" {
				msg := gitSubject(r.Commits[r.Tags[name]].Message)
				if t := r.TagInfo[name]; t != nil {
					msg = gitSubject(t.Message)
				}
				fmt.Fprintf(&b, "%-15s %s\n", name, msg)
				continue
			}
			b.WriteString(name + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	name := pos[0]
	if !gitValidRef(name) {
		return outcome{err: "fatal: '" + name + "' is not a valid tag name.\n", status: 128}, nil
	}
	target := r.headCommit()
	if len(pos) > 1 {
		target = r.resolve(pos[1])
		if target == nil {
			return outcome{err: "fatal: Failed to resolve '" + pos[1] + "' as a valid ref.\n", status: 128}, nil
		}
	}
	if target == nil {
		return outcome{err: "fatal: Failed to resolve 'HEAD' as a valid ref.\n", status: 128}, nil
	}
	if _, exists := r.Tags[name]; exists && flags["f"] != "true" && flags["force"] != "true" {
		return outcome{err: "fatal: tag '" + name + "' already exists\n", status: 128}, nil
	}
	msg := firstNonEmpty(flags["m"], flags["message"])
	if f := flags["F"]; f != "" {
		p, err := s.resolve(f)
		if err != nil || s.state.Files[p] == "" {
			return outcome{err: "fatal: could not open or read '" + f + "': No such file or directory\n", status: 128}, nil
		}
		msg = strings.TrimSpace(s.state.Files[p])
	}
	annotated := flags["a"] == "true" || flags["annotate"] == "true" || flags["s"] == "true" || msg != ""
	if annotated && msg == "" {
		return outcome{err: "fatal: no tag message given (lab: there is no editor here; add -m \"message\")\n", status: 128}, nil
	}
	if r.Tags == nil {
		r.Tags = map[string]string{}
	}
	r.Tags[name] = target.ID
	delete(r.TagInfo, name)
	if annotated {
		if r.TagInfo == nil {
			r.TagInfo = map[string]*GitTag{}
		}
		g.Serial++
		r.TagInfo[name] = &GitTag{Tagger: s.gitAuthor(r), Time: s.sim.Clock + float64(g.Serial), Message: msg}
	}
	return outcome{}, nil
}

// ---- rm and mv

func (s *Shell) gitRm(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	_, paths := gitPathsAfterDash(flags, pos)
	if len(paths) == 0 {
		paths = pos
	}
	if len(paths) == 0 {
		return outcome{err: "usage: git rm [-f] [-r] [--cached] PATH...\n", status: 129}, nil
	}
	cached := flags["cached"] == "true"
	recursive := flags["r"] == "true"
	force := flags["f"] == "true" || flags["force"] == "true"
	wt := s.worktree(r)
	var victims []string
	for _, p := range paths {
		rel := s.relPath(r, p)
		if p == "." {
			rel = ""
		}
		var hit []string
		for file := range r.Index {
			if file == rel || rel == "" || strings.HasPrefix(file, rel+"/") || globMatch(rel, file) {
				hit = append(hit, file)
			}
		}
		if len(hit) == 0 {
			return outcome{err: "fatal: pathspec '" + p + "' did not match any files\n", status: 128}, nil
		}
		if !recursive && (rel == "" || !contains(hit, rel) && !strings.ContainsAny(rel, "*?[")) {
			return outcome{err: "fatal: not removing '" + p + "' recursively without -r\n", status: 128}, nil
		}
		sort.Strings(hit)
		victims = append(victims, hit...)
	}
	if !force && !cached {
		var dirty, staged []string
		for _, file := range victims {
			if content, ok := wt[file]; ok && g.Blobs[r.Index[file]] != content {
				dirty = append(dirty, file)
			} else if r.headTree()[file] != r.Index[file] {
				staged = append(staged, file)
			}
		}
		for _, problem := range []struct {
			files []string
			what  string
		}{{staged, "changes staged in the index"}, {dirty, "local modifications"}} {
			if len(problem.files) == 0 {
				continue
			}
			subject := "file has"
			if len(problem.files) > 1 {
				subject = "files have"
			}
			return outcome{err: "error: the following " + subject + " " + problem.what + ":\n    " + strings.Join(problem.files, "\n    ") + "\n(use --cached to keep the file, or -f to force removal)\n", status: 1}, nil
		}
	}
	var b strings.Builder
	for _, file := range victims {
		delete(r.Index, file)
		if !cached {
			delete(s.state.Files, r.Root+"/"+file)
		}
		if flags["q"] != "true" {
			b.WriteString("rm '" + file + "'\n")
		}
	}
	return outcome{out: b.String()}, nil
}

func (s *Shell) gitMv(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	if len(pos) < 2 {
		return outcome{err: "usage: git mv [-f] SOURCE... DESTINATION\n", status: 129}, nil
	}
	dest := pos[len(pos)-1]
	destRel := s.relPath(r, dest)
	destIsDir := s.state.Dirs[r.Root+"/"+destRel]
	if len(pos) > 2 && !destIsDir {
		return outcome{err: "fatal: destination '" + dest + "' is not a directory\n", status: 128}, nil
	}
	for _, src := range pos[:len(pos)-1] {
		srcRel := s.relPath(r, src)
		to := destRel
		if destIsDir {
			to = strings.TrimPrefix(destRel+"/"+path.Base(srcRel), "/")
		}
		bad := func(why string) (outcome, error) {
			return outcome{err: "fatal: " + why + ", source=" + srcRel + ", destination=" + to + "\n", status: 128}, nil
		}
		var moving []string
		for file := range r.Index {
			if file == srcRel || strings.HasPrefix(file, srcRel+"/") {
				moving = append(moving, file)
			}
		}
		_, isFile := s.state.Files[r.Root+"/"+srcRel]
		switch {
		case !isFile && !s.state.Dirs[r.Root+"/"+srcRel]:
			return bad("bad source")
		case len(moving) == 0:
			return bad("not under version control")
		case s.hasFile(r.Root+"/"+to) && flags["f"] != "true":
			return bad("destination exists")
		}
		sort.Strings(moving)
		for _, file := range moving {
			target := to + strings.TrimPrefix(file, srcRel)
			content := s.state.Files[r.Root+"/"+file]
			s.ensureDirs(r.Root + "/" + target)
			if err := s.store(r.Root+"/"+target, content); err != nil {
				return failure("fatal: " + err.Error())
			}
			delete(s.state.Files, r.Root+"/"+file)
			r.Index[target] = r.Index[file]
			delete(r.Index, file)
		}
		if s.state.Dirs[r.Root+"/"+srcRel] {
			for d := range s.state.Dirs {
				if d == r.Root+"/"+srcRel || strings.HasPrefix(d, r.Root+"/"+srcRel+"/") {
					delete(s.state.Dirs, d)
				}
			}
			s.leave(r.Root + "/" + srcRel)
		}
	}
	return outcome{}, nil
}

// ---- clean

func (s *Shell) gitClean(r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "e", "exclude")
	dry := flags["n"] == "true" || flags["dry-run"] == "true"
	force := flags["f"] == "true" || flags["force"] == "true"
	if !dry && !force {
		if flags["i"] == "true" {
			return failure("error: git clean -i needs an interactive prompt; use git clean -n to preview, then git clean -f")
		}
		return outcome{err: "fatal: clean.requireForce is true and -f not given: refusing to clean\n", status: 128}, nil
	}
	dirs := flags["d"] == "true"
	withIgnored, onlyIgnored := flags["x"] == "true", flags["X"] == "true"
	var within []string
	for _, p := range pos {
		within = append(within, s.relPath(r, p))
	}
	inScope := func(rel string) bool {
		if len(within) == 0 {
			return true
		}
		for _, w := range within {
			if w == "" || rel == w || strings.HasPrefix(rel, w+"/") {
				return true
			}
		}
		return false
	}
	tracked := map[string]bool{} // directories holding tracked files
	for file := range r.Index {
		parts := strings.Split(file, "/")
		for k := 1; k < len(parts); k++ {
			tracked[strings.Join(parts[:k], "/")] = true
		}
	}
	// the topmost directory of rel that holds no tracked file, if any
	untrackedDir := func(rel string) string {
		parts := strings.Split(rel, "/")
		for k := 1; k < len(parts); k++ {
			if d := strings.Join(parts[:k], "/"); !tracked[d] {
				return d
			}
		}
		return ""
	}
	wanted := func(rel string) bool {
		ignored := s.ignored(r, rel)
		return (onlyIgnored && ignored) || (!onlyIgnored && (withIgnored || !ignored))
	}
	victims := map[string]bool{}
	for file := range s.worktree(r) {
		if _, ok := r.Index[file]; ok || !inScope(file) {
			continue
		}
		if d := untrackedDir(file); d != "" {
			if dirs && (wanted(d) || wanted(file)) {
				victims[d+"/"] = true
			}
			continue
		}
		if wanted(file) {
			victims[file] = true
		}
	}
	if dirs {
		for d := range s.state.Dirs {
			rel := strings.TrimPrefix(d, r.Root+"/")
			if !strings.HasPrefix(d, r.Root+"/") || rel == ".git" || strings.HasPrefix(rel, ".git/") || tracked[rel] || !inScope(rel) {
				continue
			}
			if top := untrackedDir(rel + "/x"); top != "" && wanted(top) {
				victims[top+"/"] = true
			}
		}
	}
	var b strings.Builder
	for _, v := range sortedKeys(victims) {
		if dry {
			b.WriteString("Would remove " + v + "\n")
			continue
		}
		b.WriteString("Removing " + v + "\n")
		full := r.Root + "/" + strings.TrimSuffix(v, "/")
		delete(s.state.Files, full)
		if strings.HasSuffix(v, "/") {
			for f := range s.state.Files {
				if strings.HasPrefix(f, full+"/") {
					delete(s.state.Files, f)
				}
			}
			for d := range s.state.Dirs {
				if d == full || strings.HasPrefix(d, full+"/") {
					delete(s.state.Dirs, d)
				}
			}
			s.leave(full)
		}
	}
	if flags["q"] == "true" && !dry {
		return outcome{}, nil
	}
	return outcome{out: b.String()}, nil
}

// ---- grep

func (s *Shell) gitGrep(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "e")
	expr := flags["e"]
	revs, paths := gitPathsAfterDash(flags, pos)
	if expr == "" {
		if len(revs) == 0 {
			return outcome{err: "fatal: no pattern given\n", status: 128}, nil
		}
		expr, revs = revs[0], revs[1:]
	}
	if flags["F"] == "true" || flags["fixed-strings"] == "true" {
		expr = regexp.QuoteMeta(expr)
	} else if flags["E"] != "true" && flags["extended-regexp"] != "true" && flags["P"] != "true" {
		expr = breToRE2(expr)
	}
	if flags["w"] == "true" {
		expr = `\b(?:` + expr + `)\b`
	}
	if flags["i"] == "true" || flags["ignore-case"] == "true" {
		expr = "(?i)" + expr
	}
	re, err := compileRegexp(expr)
	if err != nil {
		return outcome{err: "fatal: " + err.Error() + "\n", status: 128}, nil
	}
	files := map[string]string{}
	prefix := ""
	if len(revs) > 0 {
		c := r.resolve(revs[0])
		if c == nil {
			// no revision: these words are paths
			paths = append(revs, paths...)
		} else {
			prefix = revs[0] + ":"
			for p, h := range c.Tree {
				files[p] = g.Blobs[h]
			}
		}
	}
	if prefix == "" {
		wt := s.worktree(r)
		for p := range r.Index {
			if v, ok := wt[p]; ok {
				files[p] = v
			}
		}
	}
	var b strings.Builder
	found := false
	for _, p := range sortedKeys(files) {
		if len(paths) > 0 {
			keep := false
			for _, want := range paths {
				rel := s.relPath(r, want)
				keep = keep || want == "." || p == rel || strings.HasPrefix(p, rel+"/") || globMatch(rel, p) || globMatch(want, path.Base(p))
			}
			if !keep {
				continue
			}
		}
		count := 0
		for i, line := range splitLines(files[p]) {
			if re.MatchString(line) == (flags["v"] == "true") {
				continue
			}
			count++
			found = true
			switch {
			case flags["l"] == "true" || flags["c"] == "true" || flags["q"] == "true":
			case flags["n"] == "true":
				fmt.Fprintf(&b, "%s%s:%d:%s\n", prefix, p, i+1, line)
			default:
				fmt.Fprintf(&b, "%s%s:%s\n", prefix, p, line)
			}
		}
		if count > 0 && flags["l"] == "true" {
			b.WriteString(prefix + p + "\n")
		}
		if count > 0 && flags["c"] == "true" {
			fmt.Fprintf(&b, "%s%s:%d\n", prefix, p, count)
		}
	}
	if flags["q"] == "true" {
		b.Reset()
	}
	return outcome{out: b.String(), status: boolStatus(found)}, nil
}

// ---- --stat tables

type gitStatRow struct {
	path     string
	ins, del int
}

// gitStatTable renders git's diffstat: names padded to one column, counts
// right-aligned, and a summary that leaves out a zero side.
func gitStatTable(rows []gitStatRow) string {
	if len(rows) == 0 {
		return ""
	}
	width, digits := 0, 1
	for _, row := range rows {
		width = max(width, len(row.path))
		digits = max(digits, len(strconv.Itoa(row.ins+row.del)))
	}
	var b strings.Builder
	ins, del := 0, 0
	for _, row := range rows {
		ins, del = ins+row.ins, del+row.del
		bar := strings.Repeat("+", min(row.ins, 50)) + strings.Repeat("-", min(row.del, 50))
		line := fmt.Sprintf(" %-*s | %*d %s", width, row.path, digits, row.ins+row.del, bar)
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	b.WriteString(gitStatSummary(len(rows), ins, del) + "\n")
	return b.String()
}

func gitStatSummary(files, ins, del int) string {
	text := fmt.Sprintf(" %d file%s changed", files, plural(files))
	if ins > 0 || del == 0 {
		text += fmt.Sprintf(", %d insertion%s(+)", ins, plural(ins))
	}
	if del > 0 || ins == 0 {
		text += fmt.Sprintf(", %d deletion%s(-)", del, plural(del))
	}
	return text
}

// gitTreeStat lists what changed between two trees, in path order.
func gitTreeStat(g *GitWorld, a, b map[string]string) []gitStatRow {
	var rows []gitStatRow
	for _, p := range sortedKeys(unionKeys(a, b)) {
		if a[p] == b[p] {
			continue
		}
		i, d := lineChanges(g.Blobs[a[p]], g.Blobs[b[p]])
		rows = append(rows, gitStatRow{p, i, d})
	}
	return rows
}

// gitNameStatus is git's A/M/D letter for a path changed between two trees.
func gitNameStatus(a, b map[string]string, p string) string {
	switch {
	case a[p] == "":
		return "A"
	case b[p] == "":
		return "D"
	}
	return "M"
}
