package main

// git over the lab's files. Repositories, commits, the index, branches,
// stashes and remotes live in the simulated world; the working tree is the
// lab's own files, so everything the shell does to them is what git sees.
// Remotes are simulated servers inside the lab: push and fetch move commits
// between them, and nothing leaves the device.
import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type GitCommit struct {
	ID      string            `json:"id"`
	Parents []string          `json:"parents,omitempty"`
	Message string            `json:"message"`
	Author  string            `json:"author"`
	Time    float64           `json:"time"`
	Tree    map[string]string `json:"tree"` // path -> blob hash
}

type GitStash struct {
	Message   string            `json:"message"`
	Base      string            `json:"base"`
	Tree      map[string]string `json:"tree"`
	Index     map[string]string `json:"index"`
	Untracked map[string]string `json:"untracked,omitempty"`
}

type GitRepo struct {
	Root      string                `json:"root"`
	Head      string                `json:"head"` // branch name; detached when it is a commit id
	Branches  map[string]string     `json:"branches"`
	Tags      map[string]string     `json:"tags,omitempty"`
	Commits   map[string]*GitCommit `json:"commits"`
	Index     map[string]string     `json:"index"`
	Stash     []*GitStash           `json:"stash,omitempty"`
	Remotes   map[string]string     `json:"remotes,omitempty"`
	Tracking  map[string]string     `json:"tracking,omitempty"` // "origin/main" -> commit
	Upstream  map[string]string     `json:"upstream,omitempty"` // branch -> "origin/main"
	User      string                `json:"user,omitempty"`
	Merging   string                `json:"merging,omitempty"`
	Conflicts []string              `json:"conflicts,omitempty"`
}

type GitServer struct {
	Branches map[string]string     `json:"branches"`
	Commits  map[string]*GitCommit `json:"commits"`
}

type GitWorld struct {
	Repos   map[string]*GitRepo   `json:"repos"`
	Servers map[string]*GitServer `json:"servers,omitempty"`
	Blobs   map[string]string     `json:"blobs"`
	Serial  int                   `json:"serial"`
}

func (w *World) git() *GitWorld {
	if w.Git == nil {
		w.Git = &GitWorld{}
	}
	g := w.Git
	if g.Repos == nil {
		g.Repos = map[string]*GitRepo{}
	}
	if g.Servers == nil {
		g.Servers = map[string]*GitServer{}
	}
	if g.Blobs == nil {
		g.Blobs = map[string]string{}
	}
	return g
}

func (g *GitWorld) blob(content string) string {
	h := hashOf("blob", content)[:40]
	g.Blobs[h] = content
	return h
}

// repoFor finds the repository containing the working directory.
func (s *Shell) repoFor(g *GitWorld) *GitRepo {
	for dir := s.state.Cwd; ; dir = parentDir(dir) {
		if r := g.Repos[dir]; r != nil && s.state.Dirs[dir+"/.git"] {
			return r
		}
		if dir == "/lab" {
			return nil
		}
	}
}

func parentDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i <= 0 {
		return "/lab"
	}
	return p[:i]
}

// worktree is the repository's files as git sees them (no .git, no nested repos).
func (s *Shell) worktree(r *GitRepo) map[string]string {
	out := map[string]string{}
	for p, v := range s.state.Files {
		if !strings.HasPrefix(p, r.Root+"/") {
			continue
		}
		rel := strings.TrimPrefix(p, r.Root+"/")
		if strings.HasPrefix(rel, ".git/") || strings.Contains(rel, "/.git/") {
			continue
		}
		out[rel] = v
	}
	return out
}

func (s *Shell) ignored(r *GitRepo, rel string) bool {
	patterns, ok := s.state.Files[r.Root+"/.gitignore"]
	if !ok {
		return false
	}
	for _, p := range strings.Split(patterns, "\n") {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "#") {
			continue
		}
		p = strings.TrimPrefix(p, "/")
		dir := strings.TrimSuffix(p, "/")
		if rel == dir || strings.HasPrefix(rel, dir+"/") || globMatch(p, rel) || globMatch(p, rel[strings.LastIndex(rel, "/")+1:]) {
			return true
		}
	}
	return false
}

func (r *GitRepo) headCommit() *GitCommit {
	id := r.Head
	if c, ok := r.Branches[r.Head]; ok {
		id = c
	}
	return r.Commits[id]
}

func (r *GitRepo) headTree() map[string]string {
	if c := r.headCommit(); c != nil {
		return c.Tree
	}
	return map[string]string{}
}

func (r *GitRepo) detached() bool {
	_, ok := r.Branches[r.Head]
	return !ok && r.Commits[r.Head] != nil
}

// resolve turns HEAD, HEAD~2, main, origin/main, a tag or an id prefix into a commit.
func (r *GitRepo) resolve(rev string) *GitCommit {
	steps := 0
	for {
		switch {
		case strings.HasSuffix(rev, "^"):
			rev, steps = strings.TrimSuffix(rev, "^"), steps+1
			continue
		case strings.Contains(rev, "~"):
			i := strings.LastIndex(rev, "~")
			n, err := strconv.Atoi(rev[i+1:])
			if rev[i+1:] == "" {
				n, err = 1, nil
			}
			if err != nil {
				return nil
			}
			rev, steps = rev[:i], steps+n
			continue
		}
		break
	}
	var c *GitCommit
	switch {
	case rev == "HEAD" || rev == "@":
		c = r.headCommit()
	case r.Branches[rev] != "":
		c = r.Commits[r.Branches[rev]]
	case r.Tracking[rev] != "":
		c = r.Commits[r.Tracking[rev]]
	case r.Tags[rev] != "":
		c = r.Commits[r.Tags[rev]]
	default:
		if len(rev) >= 4 {
			for id, x := range r.Commits {
				if strings.HasPrefix(id, rev) {
					c = x
				}
			}
		}
	}
	for ; c != nil && steps > 0; steps-- {
		if len(c.Parents) == 0 {
			return nil
		}
		c = r.Commits[c.Parents[0]]
	}
	return c
}

func (r *GitRepo) ancestors(id string) map[string]bool {
	seen := map[string]bool{}
	stack := []string{id}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x == "" || seen[x] {
			continue
		}
		seen[x] = true
		if c := r.Commits[x]; c != nil {
			stack = append(stack, c.Parents...)
		}
	}
	return seen
}

func (r *GitRepo) mergeBase(a, b string) string {
	left := r.ancestors(a)
	// breadth-first from b to find the nearest common ancestor
	queue := []string{b}
	seen := map[string]bool{}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		if seen[x] {
			continue
		}
		seen[x] = true
		if left[x] {
			return x
		}
		if c := r.Commits[x]; c != nil {
			queue = append(queue, c.Parents...)
		}
	}
	return ""
}

func (r *GitRepo) branchLabel() string {
	if r.detached() {
		return "HEAD detached at " + r.Head[:7]
	}
	return r.Head
}

// ---- the git command

func (s *Shell) gitCmd(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("git: " + err.Error())
	}
	g := w.git()
	// git -C DIR
	if len(args) >= 2 && args[0] == "-C" {
		old := s.state.Cwd
		dir, err := s.resolve(args[1])
		if err != nil || !s.state.Dirs[dir] {
			return failure("fatal: cannot change to '" + args[1] + "': No such file or directory")
		}
		s.state.Cwd = dir
		defer func() { s.state.Cwd = old }()
		args = args[2:]
	}
	if len(args) == 0 || args[0] == "--help" || args[0] == "help" {
		return outcome{out: gitHelp}, nil
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "version", "--version":
		return outcome{out: "git version 2.47.1 (lab simulation)\n"}, nil
	case "init":
		return s.gitInit(w, rest)
	case "clone":
		return s.gitClone(w, rest)
	case "config":
		r := s.repoFor(g)
		if len(rest) >= 2 && (rest[0] == "user.name" || rest[0] == "user.email" || rest[0] == "--global") {
			key, value := rest[0], rest[len(rest)-1]
			if key == "--global" && len(rest) >= 3 {
				key = rest[1]
			}
			if r != nil && key == "user.name" {
				name, mail, _ := strings.Cut(r.authorOr(), " <")
				_ = name
				r.User = value + " <" + strings.TrimSuffix(firstNonEmpty(mail, "lab@example.com>"), ">") + ">"
			} else if r != nil && key == "user.email" {
				name, _, _ := strings.Cut(r.authorOr(), " <")
				r.User = name + " <" + value + ">"
			}
			return outcome{}, nil
		}
		if len(rest) == 1 && r != nil {
			name, mail, _ := strings.Cut(r.authorOr(), " <")
			switch rest[0] {
			case "user.name":
				return outcome{out: name + "\n"}, nil
			case "user.email":
				return outcome{out: strings.TrimSuffix(mail, ">") + "\n"}, nil
			}
		}
		return outcome{}, nil
	}
	r := s.repoFor(g)
	if r == nil {
		return outcome{err: "fatal: not a git repository (or any of the parent directories): .git\n", status: 128}, nil
	}
	switch sub {
	case "status":
		return s.gitStatus(g, r, rest)
	case "add":
		return s.gitAdd(g, r, rest)
	case "rm":
		_, pos := gitFlags(rest)
		for _, p := range pos {
			rel := s.relPath(r, p)
			delete(r.Index, rel)
			if !contains(rest, "--cached") {
				delete(s.state.Files, r.Root+"/"+rel)
			}
		}
		return outcome{out: "rm '" + strings.Join(pos, "'\nrm '") + "'\n"}, nil
	case "restore":
		return s.gitRestore(g, r, rest)
	case "commit":
		return s.gitCommit(w, g, r, rest)
	case "log":
		return s.gitLog(g, r, rest)
	case "show":
		return s.gitShow(g, r, rest)
	case "diff":
		return s.gitDiff(g, r, rest)
	case "branch":
		return s.gitBranch(g, r, rest)
	case "switch", "checkout":
		return s.gitSwitch(g, r, sub, rest)
	case "merge":
		return s.gitMerge(w, g, r, rest)
	case "stash":
		return s.gitStash(g, r, rest)
	case "remote":
		return s.gitRemote(g, r, rest)
	case "fetch":
		return s.gitFetch(g, r, rest, false)
	case "pull":
		return s.gitPull(w, g, r, rest)
	case "push":
		return s.gitPush(g, r, rest)
	case "reset":
		return s.gitReset(g, r, rest)
	case "tag":
		if len(rest) == 0 {
			names := sortedKeys(r.Tags)
			out := strings.Join(names, "\n")
			if out != "" {
				out += "\n"
			}
			return outcome{out: out}, nil
		}
		flags, pos := gitFlags(rest)
		if len(pos) == 0 {
			return failure("usage: git tag NAME [COMMIT]")
		}
		target := r.headCommit()
		if len(pos) > 1 {
			target = r.resolve(pos[1])
		}
		if target == nil {
			return failure("fatal: Failed to resolve 'HEAD' as a valid ref.")
		}
		if r.Tags == nil {
			r.Tags = map[string]string{}
		}
		if _, exists := r.Tags[pos[0]]; exists && flags["f"] != "true" {
			return outcome{err: "fatal: tag '" + pos[0] + "' already exists\n", status: 128}, nil
		}
		r.Tags[pos[0]] = target.ID
		return outcome{}, nil
	case "rev-parse":
		flags, pos := gitFlags(rest)
		rev := firstNonEmpty(strings.Join(pos, ""), "HEAD")
		if flags["abbrev-ref"] == "true" {
			return outcome{out: r.branchLabel() + "\n"}, nil
		}
		if flags["show-toplevel"] == "true" {
			return outcome{out: r.Root + "\n"}, nil
		}
		c := r.resolve(rev)
		if c == nil {
			return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\n", status: 128}, nil
		}
		if flags["short"] == "true" {
			return outcome{out: c.ID[:7] + "\n"}, nil
		}
		return outcome{out: c.ID + "\n"}, nil
	case "ls-files":
		paths := sortedKeys(r.Index)
		out := strings.Join(paths, "\n")
		if out != "" {
			out += "\n"
		}
		return outcome{out: out}, nil
	case "blame", "rebase", "cherry-pick", "bisect", "worktree", "submodule", "reflog", "revert":
		return failure("git " + sub + ": not simulated in the lab; status, add, commit, log, diff, branch, switch, merge, stash, remote, fetch, pull, push, reset, tag and show are")
	}
	return outcome{err: "git: '" + sub + "' is not a git command. See 'git --help'.\n", status: 1}, nil
}

const gitHelp = `git over the files in /lab (simulated: remotes are servers inside the lab).

  init · clone URL · status [--short] · add PATH|.|-A · restore [--staged] PATH
  commit -m MSG [-a] [--amend] · log [--oneline] [-n N] [A..B] · show [REV] [--stat]
  diff [--staged] [A...B] [-- PATH] · branch [-d] NAME · switch [-c] NAME · checkout [-b] NAME
  merge BRANCH · stash [push -u -m MSG] | list | show --stat | apply | pop | drop
  remote add NAME URL · remote -v · fetch · pull [--ff-only] · push [-u] REMOTE BRANCH
  reset [--soft|--hard] REV · tag NAME · rev-parse [--short|--abbrev-ref] HEAD · config user.name
`

func (r *GitRepo) authorOr() string { return firstNonEmpty(r.User, "Lab User <lab@example.com>") }

func (s *Shell) relPath(r *GitRepo, p string) string {
	abs, err := s.resolve(p)
	if err != nil {
		return p
	}
	return strings.TrimPrefix(strings.TrimPrefix(abs, r.Root), "/")
}

func (s *Shell) gitInit(w *World, args []string) (outcome, error) {
	g := w.git()
	flags, pos := gitFlags(args)
	dir := s.state.Cwd
	if len(pos) > 0 {
		p, err := s.resolve(pos[0])
		if err != nil {
			return failure("fatal: " + err.Error())
		}
		if !s.state.Dirs[p] {
			s.state.Dirs[p] = true
		}
		dir = p
	}
	branch := firstNonEmpty(flags["b"], flags["initial-branch"], "main")
	if g.Repos[dir] != nil && s.state.Dirs[dir+"/.git"] {
		return outcome{out: "Reinitialized existing Git repository in " + dir + "/.git/\n"}, nil
	}
	s.state.Dirs[dir+"/.git"] = true
	if err := s.store(dir+"/.git/HEAD", "ref: refs/heads/"+branch+"\n"); err != nil {
		delete(s.state.Dirs, dir+"/.git")
		return failure("fatal: " + err.Error())
	}
	g.Repos[dir] = &GitRepo{Root: dir, Head: branch, Branches: map[string]string{}, Commits: map[string]*GitCommit{}, Index: map[string]string{}}
	return outcome{out: "Initialized empty Git repository in " + dir + "/.git/\n"}, nil
}

func (s *Shell) writeHead(r *GitRepo) {
	ref := r.Head
	if !r.detached() {
		ref = "ref: refs/heads/" + r.Head
	}
	_ = s.store(r.Root+"/.git/HEAD", ref+"\n")
}

// ---- status

type gitChange struct{ staged, unstaged, untracked map[string]string }

func (s *Shell) changes(r *GitRepo) gitChange {
	head, wt := r.headTree(), s.worktree(r)
	ch := gitChange{staged: map[string]string{}, unstaged: map[string]string{}, untracked: map[string]string{}}
	g := s.sim.git()
	for p, h := range r.Index {
		switch hh, ok := head[p]; {
		case !ok:
			ch.staged[p] = "new file"
		case hh != h:
			ch.staged[p] = "modified"
		}
	}
	for p := range head {
		if _, ok := r.Index[p]; !ok {
			ch.staged[p] = "deleted"
		}
	}
	for p, h := range r.Index {
		content, ok := wt[p]
		switch {
		case !ok:
			ch.unstaged[p] = "deleted"
		case g.Blobs[h] != content:
			ch.unstaged[p] = "modified"
		}
	}
	for p := range wt {
		if _, ok := r.Index[p]; !ok && !s.ignored(r, p) {
			ch.untracked[p] = "untracked"
		}
	}
	return ch
}

func (s *Shell) gitStatus(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, _ := gitFlags(args)
	ch := s.changes(r)
	short := flags["short"] == "true" || flags["s"] == "true" || flags["porcelain"] == "true"
	var b strings.Builder
	if short {
		paths := map[string]bool{}
		for p := range ch.staged {
			paths[p] = true
		}
		for p := range ch.unstaged {
			paths[p] = true
		}
		for _, p := range sortedKeys(paths) {
			x, y := " ", " "
			switch ch.staged[p] {
			case "new file":
				x = "A"
			case "modified":
				x = "M"
			case "deleted":
				x = "D"
			}
			switch ch.unstaged[p] {
			case "modified":
				y = "M"
			case "deleted":
				y = "D"
			}
			if contains(r.Conflicts, p) {
				x, y = "U", "U"
			}
			b.WriteString(x + y + " " + p + "\n")
		}
		for _, p := range untrackedDirs(ch.untracked, r) {
			b.WriteString("?? " + p + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	if r.detached() {
		b.WriteString("HEAD detached at " + r.Head[:7] + "\n")
	} else {
		b.WriteString("On branch " + r.Head + "\n")
	}
	if up := r.Upstream[r.Head]; up != "" && !r.detached() {
		ahead, behind := r.aheadBehind(r.Branches[r.Head], r.Tracking[up])
		switch {
		case ahead == 0 && behind == 0:
			b.WriteString("Your branch is up to date with '" + up + "'.\n")
		case behind == 0:
			fmt.Fprintf(&b, "Your branch is ahead of '%s' by %d commit%s.\n  (use \"git push\" to publish your local commits)\n", up, ahead, plural(ahead))
		case ahead == 0:
			fmt.Fprintf(&b, "Your branch is behind '%s' by %d commit%s, and can be fast-forwarded.\n  (use \"git pull\" to update your local branch)\n", up, behind, plural(behind))
		default:
			fmt.Fprintf(&b, "Your branch and '%s' have diverged,\nand have %d and %d different commits each, respectively.\n", up, ahead, behind)
		}
	}
	if r.headCommit() == nil {
		b.WriteString("\nNo commits yet\n")
	}
	if r.Merging != "" {
		if len(r.Conflicts) > 0 {
			b.WriteString("You have unmerged paths.\n  (fix conflicts and run \"git commit\")\n  (use \"git merge --abort\" to abort the merge)\n\nUnmerged paths:\n  (use \"git add <file>...\" to mark resolution)\n")
			for _, p := range r.Conflicts {
				b.WriteString("\tboth modified:   " + p + "\n")
			}
		} else {
			b.WriteString("All conflicts fixed but you are still merging.\n  (use \"git commit\" to conclude merge)\n")
		}
	}
	if len(ch.staged) > 0 {
		b.WriteString("\nChanges to be committed:\n  (use \"git restore --staged <file>...\" to unstage)\n")
		for _, p := range sortedKeys(ch.staged) {
			if contains(r.Conflicts, p) {
				continue
			}
			fmt.Fprintf(&b, "\t%-12s%s\n", ch.staged[p]+":", p)
		}
	}
	unstaged := map[string]string{}
	for p, v := range ch.unstaged {
		if !contains(r.Conflicts, p) {
			unstaged[p] = v
		}
	}
	if len(unstaged) > 0 {
		b.WriteString("\nChanges not staged for commit:\n  (use \"git add <file>...\" to update what will be committed)\n  (use \"git restore <file>...\" to discard changes in working directory)\n")
		for _, p := range sortedKeys(unstaged) {
			fmt.Fprintf(&b, "\t%-12s%s\n", unstaged[p]+":", p)
		}
	}
	if len(ch.untracked) > 0 {
		b.WriteString("\nUntracked files:\n  (use \"git add <file>...\" to include in what will be committed)\n")
		for _, p := range untrackedDirs(ch.untracked, r) {
			b.WriteString("\t" + p + "\n")
		}
	}
	switch {
	case len(ch.staged) == 0 && len(unstaged) == 0 && len(ch.untracked) == 0 && r.Merging == "":
		if r.headCommit() == nil {
			b.WriteString("\nnothing to commit (create/copy files and use \"git add\" to track)\n")
		} else {
			b.WriteString("nothing to commit, working tree clean\n")
		}
	case len(ch.staged) == 0 && len(unstaged) > 0:
		b.WriteString("\nno changes added to commit (use \"git add\" and/or \"git commit -a\")\n")
	case len(ch.staged) == 0 && len(ch.untracked) > 0:
		b.WriteString("\nnothing added to commit but untracked files present (use \"git add\" to track)\n")
	}
	return outcome{out: b.String()}, nil
}

// untrackedDirs collapses untracked files to their top directory, as git does.
func untrackedDirs(files map[string]string, r *GitRepo) []string {
	set := map[string]bool{}
	for p := range files {
		if i := strings.Index(p, "/"); i > 0 {
			set[p[:i+1]] = true
		} else {
			set[p] = true
		}
	}
	return sortedKeys(set)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func (r *GitRepo) aheadBehind(local, remote string) (int, int) {
	a, b := r.ancestors(local), r.ancestors(remote)
	ahead, behind := 0, 0
	for x := range a {
		if !b[x] {
			ahead++
		}
	}
	for x := range b {
		if !a[x] {
			behind++
		}
	}
	return ahead, behind
}

// ---- add, restore

func (s *Shell) gitAdd(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	all := flags["A"] == "true" || flags["all"] == "true"
	update := flags["u"] == "true"
	wt := s.worktree(r)
	if all || contains(pos, ".") || contains(pos, ":/") {
		pos = []string{""}
	}
	if len(pos) == 0 && !update {
		return outcome{err: "Nothing specified, nothing added.\nhint: Maybe you wanted to say 'git add .'?\n"}, nil
	}
	if update {
		pos = []string{""}
	}
	matched := false
	for _, p := range pos {
		rel := ""
		if p != "" {
			rel = s.relPath(r, p)
		}
		for file, content := range wt {
			if rel == "" || file == rel || strings.HasPrefix(file, rel+"/") || globMatch(rel, file) {
				if update {
					if _, tracked := r.Index[file]; !tracked {
						continue
					}
				}
				if rel == "" && s.ignored(r, file) {
					continue
				}
				if rel != "" && file == rel && s.ignored(r, file) {
					return outcome{err: "The following paths are ignored by one of your .gitignore files:\n" + file + "\nhint: Use -f if you really want to add them.\n", status: 1}, nil
				}
				r.Index[file] = g.blob(content)
				matched = true
				r.Conflicts = remove(r.Conflicts, file)
			}
		}
		for file := range r.Index {
			if _, exists := wt[file]; !exists && (rel == "" || file == rel || strings.HasPrefix(file, rel+"/")) {
				delete(r.Index, file)
				matched = true
			}
		}
		if p != "" && !matched {
			return outcome{err: "fatal: pathspec '" + p + "' did not match any files\n", status: 128}, nil
		}
	}
	return outcome{}, nil
}

func remove(list []string, v string) []string {
	var out []string
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func (s *Shell) gitRestore(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	staged := flags["staged"] == "true" || flags["S"] == "true"
	source := r.headTree()
	if src := flags["source"]; src != "" {
		c := r.resolve(src)
		if c == nil {
			return failure("fatal: could not resolve " + src)
		}
		source = c.Tree
	}
	if len(pos) == 0 {
		return failure("fatal: you must specify path(s) to restore")
	}
	for _, p := range pos {
		rel := s.relPath(r, p)
		if p == "." {
			rel = ""
		}
		found := false
		if staged {
			for file := range unionKeys(r.Index, source) {
				if rel == "" || file == rel || strings.HasPrefix(file, rel+"/") {
					if h, ok := source[file]; ok {
						r.Index[file] = h
					} else {
						delete(r.Index, file)
					}
					found = true
				}
			}
		} else {
			for file, h := range r.Index {
				if rel == "" || file == rel || strings.HasPrefix(file, rel+"/") {
					_ = s.store(r.Root+"/"+file, g.Blobs[h])
					found = true
				}
			}
		}
		if !found {
			return outcome{err: "error: pathspec '" + p + "' did not match any file(s) known to git\n", status: 1}, nil
		}
	}
	return outcome{}, nil
}

func unionKeys(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// ---- commit

func (s *Shell) gitCommit(w *World, g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	var messages []string
	all, amend, allowEmpty := false, false, false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case (a == "-m" || a == "--message") && i+1 < len(args):
			messages = append(messages, args[i+1])
			i++
		case strings.HasPrefix(a, "-m") && len(a) > 2:
			messages = append(messages, a[2:])
		case a == "-a" || a == "--all":
			all = true
		case a == "-am":
			all = true
			if i+1 < len(args) {
				messages = append(messages, args[i+1])
				i++
			}
		case a == "--amend":
			amend = true
		case a == "--allow-empty":
			allowEmpty = true
		case a == "--no-edit":
		}
	}
	if all {
		_, _ = s.gitAdd(g, r, []string{"-u"})
	}
	if len(r.Conflicts) > 0 {
		return outcome{err: "error: Committing is not possible because you have unmerged files.\nhint: Fix them up in the work tree, and then use 'git add/rm <file>'\nfatal: Exiting because of an unresolved conflict.\n", status: 128}, nil
	}
	parent := r.headCommit()
	if amend {
		if parent == nil {
			return outcome{err: "fatal: You have nothing to amend.\n", status: 128}, nil
		}
		if len(messages) == 0 {
			messages = []string{parent.Message}
		}
	}
	if len(messages) == 0 {
		return outcome{err: "Aborting commit due to empty commit message.\n(lab: give the message with -m \"...\"; there is no editor for commit messages here)\n", status: 1}, nil
	}
	ch := s.changes(r)
	if len(ch.staged) == 0 && !amend && !allowEmpty && r.Merging == "" {
		out, _ := s.gitStatus(g, r, nil)
		out.status = 1
		return out, nil
	}
	tree := map[string]string{}
	for k, v := range r.Index {
		tree[k] = v
	}
	var parents []string
	if parent != nil {
		parents = []string{parent.ID}
		if amend {
			parents = parent.Parents
		}
	}
	if r.Merging != "" {
		parents = append(parents, r.Merging)
	}
	g.Serial++
	msg := strings.Join(messages, "\n\n")
	when := w.Clock + float64(g.Serial)
	id := hashOf("commit", msg, strings.Join(parents, ","), fmt.Sprint(tree), strconv.Itoa(g.Serial))[:40]
	c := &GitCommit{ID: id, Parents: parents, Message: msg, Author: r.authorOr(), Time: when, Tree: tree}
	r.Commits[id] = c
	if r.detached() {
		r.Head = id
	} else {
		r.Branches[r.Head] = id
	}
	s.writeHead(r)
	r.Merging = ""
	// summary line
	root := ""
	if len(parents) == 0 {
		root = " (root-commit)"
	}
	files, ins, del := diffStat(g, parentTree(r, parents), tree)
	var b strings.Builder
	fmt.Fprintf(&b, "[%s%s %s] %s\n", r.branchLabel(), root, id[:7], strings.SplitN(msg, "\n", 2)[0])
	fmt.Fprintf(&b, " %d file%s changed", files, plural(files))
	if ins > 0 {
		fmt.Fprintf(&b, ", %d insertion%s(+)", ins, plural(ins))
	}
	if del > 0 {
		fmt.Fprintf(&b, ", %d deletion%s(-)", del, plural(del))
	}
	b.WriteString("\n")
	prev := parentTree(r, parents)
	for _, p := range sortedKeys(tree) {
		if _, ok := prev[p]; !ok {
			b.WriteString(" create mode 100644 " + p + "\n")
		}
	}
	for _, p := range sortedKeys(prev) {
		if _, ok := tree[p]; !ok {
			b.WriteString(" delete mode 100644 " + p + "\n")
		}
	}
	return outcome{out: b.String()}, nil
}

func parentTree(r *GitRepo, parents []string) map[string]string {
	if len(parents) == 0 || r.Commits[parents[0]] == nil {
		return map[string]string{}
	}
	return r.Commits[parents[0]].Tree
}

func diffStat(g *GitWorld, a, b map[string]string) (files, ins, del int) {
	for p := range unionKeys(a, b) {
		if a[p] == b[p] {
			continue
		}
		files++
		i, d := lineChanges(g.Blobs[a[p]], g.Blobs[b[p]])
		ins += i
		del += d
	}
	return
}

func lineChanges(a, b string) (ins, del int) {
	for _, op := range diffOps(splitLines(a), splitLines(b)) {
		switch op.kind {
		case '+':
			ins++
		case '-':
			del++
		}
	}
	return
}

// ---- diff

type diffOp struct {
	kind byte
	i, j int
}

func diffOps(a, b []string) []diffOp {
	if len(a) > 2000 || len(b) > 2000 {
		var ops []diffOp
		for i := range a {
			ops = append(ops, diffOp{'-', i, 0})
		}
		for j := range b {
			ops = append(ops, diffOp{'+', len(a), j})
		}
		return ops
	}
	lcs := make([][]uint16, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]uint16, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var ops []diffOp
	for i, j := 0, 0; i < len(a) || j < len(b); {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, diffOp{'=', i, j})
			i, j = i+1, j+1
		case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]):
			ops = append(ops, diffOp{'-', i, j})
			i++
		default:
			ops = append(ops, diffOp{'+', i, j})
			j++
		}
	}
	return ops
}

// unified writes git's unified diff of one file.
func unified(path, oldText, newText, oldHash, newHash string, color bool) string {
	a, b := splitLines(oldText), splitLines(newText)
	ops := diffOps(a, b)
	var out strings.Builder
	header := "diff --git a/" + path + " b/" + path + "\n"
	switch {
	case oldHash == "":
		header += "new file mode 100644\nindex 0000000.." + newHash[:7] + "\n--- /dev/null\n+++ b/" + path + "\n"
	case newHash == "":
		header += "deleted file mode 100644\nindex " + oldHash[:7] + "..0000000\n--- a/" + path + "\n+++ /dev/null\n"
	default:
		header += "index " + oldHash[:7] + ".." + newHash[:7] + " 100644\n--- a/" + path + "\n+++ b/" + path + "\n"
	}
	out.WriteString(header)
	const context = 3
	for k := 0; k < len(ops); {
		if ops[k].kind == '=' {
			k++
			continue
		}
		start, end := max(0, k-context), k
		for {
			for end < len(ops) && ops[end].kind != '=' {
				end++
			}
			run := end
			for run < len(ops) && ops[run].kind == '=' {
				run++
			}
			if run == len(ops) || run-end > 2*context {
				end = min(end+context, run)
				break
			}
			end = run
		}
		aStart, bStart, aCount, bCount := ops[start].i, ops[start].j, 0, 0
		var body strings.Builder
		for _, o := range ops[start:end] {
			switch o.kind {
			case '=':
				body.WriteString(" " + a[o.i] + "\n")
				aCount++
				bCount++
			case '-':
				body.WriteString("-" + a[o.i] + "\n")
				aCount++
			case '+':
				body.WriteString("+" + b[o.j] + "\n")
				bCount++
			}
		}
		span := func(start, count int) string {
			if count == 0 {
				return strconv.Itoa(start) + ",0"
			}
			if count == 1 {
				return strconv.Itoa(start + 1)
			}
			return strconv.Itoa(start+1) + "," + strconv.Itoa(count)
		}
		fmt.Fprintf(&out, "@@ -%s +%s @@\n%s", span(aStart, aCount), span(bStart, bCount), body.String())
		k = end
	}
	return out.String()
}

func (s *Shell) gitDiff(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	staged := flags["staged"] == "true" || flags["cached"] == "true"
	var paths []string
	for i, p := range pos {
		if p == "--" {
			paths = pos[i+1:]
			pos = pos[:i]
			break
		}
	}
	for i, a := range args {
		if a == "--" {
			paths = args[i+1:]
		}
	}
	var revs []string
	for _, p := range pos {
		if !contains(paths, p) {
			revs = append(revs, p)
		}
	}
	var left, right map[string]string
	rightIsWorktree := false
	switch {
	case len(revs) == 1 && strings.Contains(revs[0], "..."):
		parts := strings.SplitN(revs[0], "...", 2)
		a, b := r.resolve(firstNonEmpty(parts[0], "HEAD")), r.resolve(firstNonEmpty(parts[1], "HEAD"))
		if a == nil || b == nil {
			return outcome{err: "fatal: ambiguous argument '" + revs[0] + "': unknown revision or path not in the working tree.\n", status: 128}, nil
		}
		left, right = r.Commits[r.mergeBase(a.ID, b.ID)].Tree, b.Tree
	case len(revs) == 1 && strings.Contains(revs[0], ".."):
		parts := strings.SplitN(revs[0], "..", 2)
		a, b := r.resolve(firstNonEmpty(parts[0], "HEAD")), r.resolve(firstNonEmpty(parts[1], "HEAD"))
		if a == nil || b == nil {
			return outcome{err: "fatal: bad revision '" + revs[0] + "'\n", status: 128}, nil
		}
		left, right = a.Tree, b.Tree
	case len(revs) == 2:
		a, b := r.resolve(revs[0]), r.resolve(revs[1])
		if a == nil || b == nil {
			return outcome{err: "fatal: bad revision\n", status: 128}, nil
		}
		left, right = a.Tree, b.Tree
	case len(revs) == 1:
		c := r.resolve(revs[0])
		if c == nil {
			// a path without --
			paths = append(paths, revs[0])
			left, right, rightIsWorktree = r.Index, nil, true
		} else {
			left, right, rightIsWorktree = c.Tree, nil, true
		}
	case staged:
		left, right = r.headTree(), r.Index
	default:
		left, right, rightIsWorktree = r.Index, nil, true
	}
	if rightIsWorktree {
		right = map[string]string{}
		wt := s.worktree(r)
		for p := range left {
			if v, ok := wt[p]; ok {
				right[p] = g.blob(v)
			}
		}
		for p := range r.Index {
			if v, ok := wt[p]; ok {
				right[p] = g.blob(v)
			}
		}
	}
	var relPaths []string
	for _, p := range paths {
		relPaths = append(relPaths, s.relPath(r, p))
	}
	var b strings.Builder
	statOnly := flags["stat"] == "true"
	nameOnly := flags["name-only"] == "true"
	files, ins, del := 0, 0, 0
	for _, p := range sortedKeys(unionKeys(left, right)) {
		if left[p] == right[p] {
			continue
		}
		if len(relPaths) > 0 {
			ok := false
			for _, rp := range relPaths {
				if p == rp || strings.HasPrefix(p, rp+"/") {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		if nameOnly {
			b.WriteString(p + "\n")
			continue
		}
		i, d := lineChanges(g.Blobs[left[p]], g.Blobs[right[p]])
		files, ins, del = files+1, ins+i, del+d
		if statOnly {
			fmt.Fprintf(&b, " %s | %d %s%s\n", p, i+d, strings.Repeat("+", min(i, 40)), strings.Repeat("-", min(d, 40)))
			continue
		}
		b.WriteString(unified(p, g.Blobs[left[p]], g.Blobs[right[p]], left[p], right[p], false))
	}
	if statOnly && files > 0 {
		fmt.Fprintf(&b, " %d file%s changed, %d insertion%s(+), %d deletion%s(-)\n", files, plural(files), ins, plural(ins), del, plural(del))
	}
	status := 0
	if flags["exit-code"] == "true" && b.Len() > 0 {
		status = 1
	}
	return outcome{out: b.String(), status: status}, nil
}

// ---- log and show

func (s *Shell) gitLog(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	oneline := false
	limit := -1
	var revs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--oneline":
			oneline = true
		case a == "-n" && i+1 < len(args):
			limit = asInt(args[i+1], -1)
			i++
		case strings.HasPrefix(a, "-n"):
			limit = asInt(a[2:], -1)
		case strings.HasPrefix(a, "--max-count="):
			limit = asInt(strings.TrimPrefix(a, "--max-count="), -1)
		case len(a) > 1 && a[0] == '-' && isNumber(a[1:]):
			limit = asInt(a[1:], -1)
		case strings.HasPrefix(a, "-"):
		default:
			revs = append(revs, a)
		}
	}
	head := r.headCommit()
	if head == nil && len(revs) == 0 {
		return outcome{err: "fatal: your current branch '" + r.Head + "' does not have any commits yet\n", status: 128}, nil
	}
	include := map[string]bool{}
	exclude := map[string]bool{}
	start := head
	if len(revs) > 0 {
		rev := revs[0]
		if a, b, ok := strings.Cut(rev, ".."); ok {
			left, right := r.resolve(firstNonEmpty(a, "HEAD")), r.resolve(firstNonEmpty(strings.TrimPrefix(b, "."), "HEAD"))
			if left == nil || right == nil {
				return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\n", status: 128}, nil
			}
			exclude = r.ancestors(left.ID)
			start = right
		} else {
			start = r.resolve(rev)
			if start == nil {
				return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\n", status: 128}, nil
			}
		}
	}
	for id := range r.ancestors(start.ID) {
		if !exclude[id] {
			include[id] = true
		}
	}
	var commits []*GitCommit
	for id := range include {
		commits = append(commits, r.Commits[id])
	}
	sort.SliceStable(commits, func(i, j int) bool { return commits[i].Time > commits[j].Time })
	if limit >= 0 && len(commits) > limit {
		commits = commits[:limit]
	}
	var b strings.Builder
	for _, c := range commits {
		decor := r.decorations(c.ID)
		if oneline {
			fmt.Fprintf(&b, "%s%s %s\n", c.ID[:7], decor, strings.SplitN(c.Message, "\n", 2)[0])
			continue
		}
		fmt.Fprintf(&b, "commit %s%s\n", c.ID, decor)
		if len(c.Parents) > 1 {
			fmt.Fprintf(&b, "Merge: %s %s\n", c.Parents[0][:7], c.Parents[1][:7])
		}
		fmt.Fprintf(&b, "Author: %s\nDate:   %s\n\n", c.Author, gitDate(c.Time))
		for _, l := range strings.Split(c.Message, "\n") {
			b.WriteString("    " + l + "\n")
		}
		b.WriteString("\n")
	}
	return outcome{out: strings.TrimSuffix(b.String(), "\n\n") + map[bool]string{true: "", false: "\n"}[b.Len() == 0]}, nil
}

func gitDate(t float64) string {
	return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Add(time.Duration(t) * time.Second).Format("Mon Jan 2 15:04:05 2006 -0700")
}

func (r *GitRepo) decorations(id string) string {
	var parts []string
	if r.headCommit() != nil && r.headCommit().ID == id {
		if r.detached() {
			parts = append(parts, "HEAD")
		} else {
			parts = append(parts, "HEAD -> "+r.Head)
		}
	}
	for _, name := range sortedKeys(r.Branches) {
		if r.Branches[name] == id && !(name == r.Head && !r.detached()) {
			parts = append(parts, name)
		}
	}
	for _, name := range sortedKeys(r.Tracking) {
		if r.Tracking[name] == id {
			parts = append(parts, name)
		}
	}
	for _, name := range sortedKeys(r.Tags) {
		if r.Tags[name] == id {
			parts = append(parts, "tag: "+name)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

func (s *Shell) gitShow(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	rev := "HEAD"
	if len(pos) > 0 {
		rev = pos[0]
	}
	c := r.resolve(rev)
	if c == nil {
		return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\n", status: 128}, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "commit %s%s\nAuthor: %s\nDate:   %s\n\n", c.ID, r.decorations(c.ID), c.Author, gitDate(c.Time))
	for _, l := range strings.Split(c.Message, "\n") {
		b.WriteString("    " + l + "\n")
	}
	b.WriteString("\n")
	prev := parentTree(r, c.Parents)
	if flags["stat"] == "true" {
		files, ins, del := 0, 0, 0
		for _, p := range sortedKeys(unionKeys(prev, c.Tree)) {
			if prev[p] == c.Tree[p] {
				continue
			}
			i, d := lineChanges(g.Blobs[prev[p]], g.Blobs[c.Tree[p]])
			files, ins, del = files+1, ins+i, del+d
			fmt.Fprintf(&b, " %s | %d %s%s\n", p, i+d, strings.Repeat("+", min(i, 40)), strings.Repeat("-", min(d, 40)))
		}
		fmt.Fprintf(&b, " %d file%s changed, %d insertion%s(+), %d deletion%s(-)\n", files, plural(files), ins, plural(ins), del, plural(del))
		return outcome{out: b.String()}, nil
	}
	for _, p := range sortedKeys(unionKeys(prev, c.Tree)) {
		if prev[p] != c.Tree[p] {
			b.WriteString(unified(p, g.Blobs[prev[p]], g.Blobs[c.Tree[p]], prev[p], c.Tree[p], false))
		}
	}
	return outcome{out: b.String()}, nil
}

// ---- branches

func (s *Shell) gitBranch(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	if del := firstNonEmpty(flags["d"], flags["D"], flags["delete"]); del != "" {
		name := del
		if del == "true" && len(pos) > 0 {
			name = pos[0]
		}
		if name == r.Head {
			return outcome{err: "error: cannot delete branch '" + name + "' used by worktree at '" + r.Root + "'\n", status: 1}, nil
		}
		id, ok := r.Branches[name]
		if !ok {
			return outcome{err: "error: branch '" + name + "' not found\n", status: 1}, nil
		}
		if flags["D"] == "" && r.headCommit() != nil && !r.ancestors(r.headCommit().ID)[id] {
			return outcome{err: "error: the branch '" + name + "' is not fully merged\nhint: If you are sure you want to delete it, run 'git branch -D " + name + "'\n", status: 1}, nil
		}
		delete(r.Branches, name)
		return outcome{out: "Deleted branch " + name + " (was " + id[:7] + ").\n"}, nil
	}
	if len(pos) == 0 || flags["a"] == "true" || flags["r"] == "true" || flags["v"] == "true" {
		var b strings.Builder
		if flags["r"] != "true" {
			for _, name := range sortedKeys(r.Branches) {
				mark := "  "
				if name == r.Head {
					mark = "* "
				}
				b.WriteString(mark + name)
				if flags["v"] == "true" {
					c := r.Commits[r.Branches[name]]
					fmt.Fprintf(&b, " %s %s", c.ID[:7], strings.SplitN(c.Message, "\n", 2)[0])
				}
				b.WriteString("\n")
			}
			if r.detached() {
				b.WriteString("* (HEAD detached at " + r.Head[:7] + ")\n")
			}
		}
		if flags["a"] == "true" || flags["r"] == "true" {
			for _, name := range sortedKeys(r.Tracking) {
				b.WriteString("  remotes/" + name + "\n")
			}
		}
		return outcome{out: b.String()}, nil
	}
	if r.headCommit() == nil {
		return outcome{err: "fatal: not a valid object name: '" + r.Head + "'\n", status: 128}, nil
	}
	if _, exists := r.Branches[pos[0]]; exists {
		return outcome{err: "fatal: a branch named '" + pos[0] + "' already exists\n", status: 128}, nil
	}
	target := r.headCommit()
	if len(pos) > 1 {
		target = r.resolve(pos[1])
	}
	r.Branches[pos[0]] = target.ID
	return outcome{}, nil
}

func (s *Shell) checkoutTree(g *GitWorld, r *GitRepo, to map[string]string) error {
	from := r.Index
	ch := s.changes(r)
	// local edits that the switch would overwrite
	var blocked []string
	for p := range ch.unstaged {
		if from[p] != to[p] {
			blocked = append(blocked, p)
		}
	}
	for p := range ch.staged {
		if r.headTree()[p] != to[p] && from[p] != to[p] {
			blocked = append(blocked, p)
		}
	}
	if len(blocked) > 0 {
		sort.Strings(blocked)
		return fmt.Errorf("error: Your local changes to the following files would be overwritten by checkout:\n\t%s\nPlease commit your changes or stash them before you switch branches.\nAborting", strings.Join(blocked, "\n\t"))
	}
	head := r.headTree()
	for p := range head {
		if _, keep := to[p]; !keep && from[p] == head[p] {
			delete(s.state.Files, r.Root+"/"+p)
			delete(r.Index, p)
		}
	}
	for p, h := range to {
		if from[p] == head[p] || from[p] == "" {
			s.ensureDirs(r.Root + "/" + p)
			if err := s.store(r.Root+"/"+p, g.Blobs[h]); err != nil {
				return err
			}
			r.Index[p] = h
		}
	}
	return nil
}

func (s *Shell) ensureDirs(file string) {
	for d := parentDir(file); d != "/lab" && !s.state.Dirs[d]; d = parentDir(d) {
		s.state.Dirs[d] = true
	}
}

func (s *Shell) gitSwitch(g *GitWorld, r *GitRepo, sub string, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	create := firstNonEmpty(flags["c"], flags["b"], flags["create"])
	if create == "true" && len(pos) > 0 {
		create, pos = pos[0], pos[1:]
	}
	if create != "" {
		if _, exists := r.Branches[create]; exists {
			return outcome{err: "fatal: a branch named '" + create + "' already exists\n", status: 128}, nil
		}
		if c := r.headCommit(); c != nil {
			r.Branches[create] = c.ID
		}
		if len(pos) > 0 {
			if c := r.resolve(pos[0]); c != nil {
				r.Branches[create] = c.ID
				if err := s.checkoutTree(g, r, c.Tree); err != nil {
					return outcome{err: err.Error() + "\n", status: 1}, nil
				}
			}
		}
		r.Head = create
		s.writeHead(r)
		return outcome{err: "Switched to a new branch '" + create + "'\n"}, nil
	}
	if len(pos) == 0 {
		return failure("fatal: missing branch or commit argument")
	}
	if sub == "checkout" && (pos[0] == "--" || len(pos) > 1 && pos[0] == "--") {
		return s.gitRestore(g, r, pos[1:])
	}
	name := pos[0]
	if name == "-" {
		return failure("lab: name the branch to switch to")
	}
	target := r.Branches[name]
	if target == "" {
		if id := r.Tracking["origin/"+name]; id != "" {
			r.Branches[name] = id
			if r.Upstream == nil {
				r.Upstream = map[string]string{}
			}
			r.Upstream[name] = "origin/" + name
			target = id
		}
	}
	if target == "" {
		if sub == "checkout" {
			if c := r.resolve(name); c != nil {
				if err := s.checkoutTree(g, r, c.Tree); err != nil {
					return outcome{err: err.Error() + "\n", status: 1}, nil
				}
				r.Head = c.ID
				s.writeHead(r)
				return outcome{err: "Note: switching to '" + name + "'.\n\nYou are in 'detached HEAD' state.\nHEAD is now at " + c.ID[:7] + " " + strings.SplitN(c.Message, "\n", 2)[0] + "\n"}, nil
			}
			if _, tracked := r.Index[s.relPath(r, name)]; tracked {
				return s.gitRestore(g, r, pos)
			}
		}
		return outcome{err: "fatal: invalid reference: " + name + "\n", status: 128}, nil
	}
	if name == r.Head {
		return outcome{err: "Already on '" + name + "'\n"}, nil
	}
	if err := s.checkoutTree(g, r, r.Commits[target].Tree); err != nil {
		return outcome{err: err.Error() + "\n", status: 1}, nil
	}
	r.Head = name
	s.writeHead(r)
	msg := "Switched to branch '" + name + "'\n"
	if up := r.Upstream[name]; up != "" {
		msg += "Your branch is up to date with '" + up + "'.\n"
	}
	return outcome{err: msg}, nil
}

// ---- merge

func (s *Shell) gitMerge(w *World, g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	if flags["abort"] == "true" {
		if r.Merging == "" {
			return outcome{err: "fatal: There is no merge to abort (MERGE_HEAD missing).\n", status: 128}, nil
		}
		r.Merging, r.Conflicts = "", nil
		head := r.headTree()
		for p := range s.worktree(r) {
			if _, ok := head[p]; ok {
				_ = s.store(r.Root+"/"+p, g.Blobs[head[p]])
			}
		}
		r.Index = map[string]string{}
		for p, h := range head {
			r.Index[p] = h
		}
		return outcome{}, nil
	}
	if len(pos) == 0 {
		return failure("fatal: No remote for the current branch.")
	}
	other := r.resolve(pos[0])
	if other == nil {
		return outcome{err: "merge: " + pos[0] + " - not something we can merge\n", status: 1}, nil
	}
	head := r.headCommit()
	if head == nil {
		return failure("fatal: no commits on " + r.Head + " yet")
	}
	if r.ancestors(head.ID)[other.ID] {
		return outcome{out: "Already up to date.\n"}, nil
	}
	if ch := s.changes(r); len(ch.staged)+len(ch.unstaged) > 0 {
		return outcome{err: "error: Your local changes would be overwritten by merge.\nPlease commit your changes or stash them before you merge.\nAborting\n", status: 1}, nil
	}
	if r.ancestors(other.ID)[head.ID] && flags["no-ff"] != "true" {
		files, ins, del := diffStat(g, head.Tree, other.Tree)
		_ = s.checkoutTree(g, r, other.Tree)
		r.Branches[r.Head] = other.ID
		return outcome{out: fmt.Sprintf("Updating %s..%s\nFast-forward\n %d file%s changed, %d insertion%s(+), %d deletion%s(-)\n", head.ID[:7], other.ID[:7], files, plural(files), ins, plural(ins), del, plural(del))}, nil
	}
	if flags["ff-only"] == "true" {
		return outcome{err: "fatal: Not possible to fast-forward, aborting.\n", status: 128}, nil
	}
	base := r.Commits[r.mergeBase(head.ID, other.ID)]
	baseTree := map[string]string{}
	if base != nil {
		baseTree = base.Tree
	}
	merged := map[string]string{}
	var conflicts []string
	for p := range unionKeys(unionKeys2(head.Tree, other.Tree), baseTree) {
		o, a, b := baseTree[p], head.Tree[p], other.Tree[p]
		switch {
		case a == b:
			if a != "" {
				merged[p] = a
			}
		case a == o:
			if b != "" {
				merged[p] = b
			}
		case b == o:
			if a != "" {
				merged[p] = a
			}
		default:
			conflicts = append(conflicts, p)
			text := "<<<<<<< HEAD\n" + g.Blobs[a] + "=======\n" + g.Blobs[b] + ">>>>>>> " + pos[0] + "\n"
			merged[p] = g.blob(text)
		}
	}
	sort.Strings(conflicts)
	for p, h := range merged {
		s.ensureDirs(r.Root + "/" + p)
		_ = s.store(r.Root+"/"+p, g.Blobs[h])
		if !contains(conflicts, p) {
			r.Index[p] = h
		}
	}
	for p := range head.Tree {
		if _, ok := merged[p]; !ok {
			delete(s.state.Files, r.Root+"/"+p)
			delete(r.Index, p)
		}
	}
	r.Merging = other.ID
	if len(conflicts) > 0 {
		r.Conflicts = conflicts
		var b strings.Builder
		for _, p := range conflicts {
			fmt.Fprintf(&b, "Auto-merging %s\nCONFLICT (content): Merge conflict in %s\n", p, p)
		}
		b.WriteString("Automatic merge failed; fix conflicts and then commit the result.\n")
		return outcome{out: b.String(), status: 1}, nil
	}
	out, _ := s.gitCommit(w, g, r, []string{"-m", "Merge branch '" + pos[0] + "'"})
	return outcome{out: "Merge made by the 'ort' strategy.\n" + strings.SplitN(out.out, "\n", 2)[1]}, nil
}

func unionKeys2(a, b map[string]string) map[string]string {
	out := map[string]string{}
	for k := range a {
		out[k] = ""
	}
	for k := range b {
		out[k] = ""
	}
	return out
}

// ---- stash

func (s *Shell) gitStash(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	sub := "push"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	flags, pos := gitFlags(args)
	pick := func() (int, error) {
		idx := 0
		if len(pos) > 0 {
			ref := strings.Trim(pos[0], "\"'")
			ref = strings.TrimSuffix(strings.TrimPrefix(ref, "stash@{"), "}")
			idx = asInt(ref, -1)
		}
		if idx < 0 || idx >= len(r.Stash) {
			return 0, fmt.Errorf("error: stash@{%d} is not a valid reference", idx)
		}
		return idx, nil
	}
	switch sub {
	case "push", "save":
		ch := s.changes(r)
		untracked := map[string]string{}
		if flags["u"] == "true" || flags["include-untracked"] == "true" {
			wt := s.worktree(r)
			for p := range ch.untracked {
				untracked[p] = g.blob(wt[p])
			}
			for p := range wt {
				if _, ok := ch.untracked[p]; ok {
					continue
				}
				if strings.HasPrefix(p, strings.TrimSuffix(p, "/")) {
				}
			}
			for p, v := range wt {
				if r.Index[p] == "" && !s.ignored(r, p) {
					untracked[p] = g.blob(v)
				}
			}
		}
		if len(ch.staged)+len(ch.unstaged)+len(untracked) == 0 {
			return outcome{out: "No local changes to save\n"}, nil
		}
		tree := map[string]string{}
		wt := s.worktree(r)
		for p := range r.Index {
			if v, ok := wt[p]; ok {
				tree[p] = g.blob(v)
			}
		}
		index := map[string]string{}
		for k, v := range r.Index {
			index[k] = v
		}
		msg := flags["m"] + flags["message"]
		base := r.headCommit()
		if msg == "" || msg == "true" {
			msg = "WIP on " + r.Head + ": " + base.ID[:7] + " " + strings.SplitN(base.Message, "\n", 2)[0]
		} else {
			msg = "On " + r.Head + ": " + msg
		}
		r.Stash = append([]*GitStash{{Message: msg, Base: base.ID, Tree: tree, Index: index, Untracked: untracked}}, r.Stash...)
		// back to HEAD
		for p := range untracked {
			delete(s.state.Files, r.Root+"/"+p)
		}
		r.Index = map[string]string{}
		for p, h := range base.Tree {
			r.Index[p] = h
			_ = s.store(r.Root+"/"+p, g.Blobs[h])
		}
		for p := range tree {
			if _, ok := base.Tree[p]; !ok {
				delete(s.state.Files, r.Root+"/"+p)
			}
		}
		return outcome{out: "Saved working directory and index state " + msg + "\n"}, nil
	case "list":
		var b strings.Builder
		for i, st := range r.Stash {
			fmt.Fprintf(&b, "stash@{%d}: %s\n", i, st.Message)
		}
		return outcome{out: b.String()}, nil
	case "show":
		i, err := pick()
		if err != nil {
			return outcome{err: err.Error() + "\n", status: 1}, nil
		}
		st := r.Stash[i]
		base := r.Commits[st.Base].Tree
		var b strings.Builder
		files, ins, del := 0, 0, 0
		for _, p := range sortedKeys(unionKeys(base, st.Tree)) {
			if base[p] == st.Tree[p] {
				continue
			}
			a, d := lineChanges(g.Blobs[base[p]], g.Blobs[st.Tree[p]])
			files, ins, del = files+1, ins+a, del+d
			fmt.Fprintf(&b, " %s | %d %s%s\n", p, a+d, strings.Repeat("+", min(a, 40)), strings.Repeat("-", min(d, 40)))
		}
		fmt.Fprintf(&b, " %d file%s changed, %d insertion%s(+), %d deletion%s(-)\n", files, plural(files), ins, plural(ins), del, plural(del))
		return outcome{out: b.String()}, nil
	case "apply", "pop":
		i, err := pick()
		if err != nil {
			return outcome{err: err.Error() + "\n", status: 1}, nil
		}
		st := r.Stash[i]
		for p, h := range st.Tree {
			s.ensureDirs(r.Root + "/" + p)
			_ = s.store(r.Root+"/"+p, g.Blobs[h])
		}
		for p, h := range st.Untracked {
			s.ensureDirs(r.Root + "/" + p)
			_ = s.store(r.Root+"/"+p, g.Blobs[h])
		}
		for p, h := range st.Index {
			if r.headTree()[p] == "" {
				r.Index[p] = h
			}
		}
		out, _ := s.gitStatus(g, r, nil)
		if sub == "pop" {
			r.Stash = append(r.Stash[:i], r.Stash[i+1:]...)
			out.out += fmt.Sprintf("Dropped refs/stash@{%d} (%s)\n", i, hashOf("stash", st.Message)[:40])
		}
		return out, nil
	case "drop":
		i, err := pick()
		if err != nil {
			return outcome{err: err.Error() + "\n", status: 1}, nil
		}
		r.Stash = append(r.Stash[:i], r.Stash[i+1:]...)
		return outcome{out: fmt.Sprintf("Dropped stash@{%d}\n", i)}, nil
	}
	return failure("usage: git stash [push [-u] [-m MSG] | list | show [--stat] | apply | pop | drop]")
}

// ---- remotes (simulated servers)

func (s *Shell) gitRemote(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	if len(args) == 0 || args[0] == "-v" || args[0] == "show" {
		var b strings.Builder
		for _, name := range sortedKeys(r.Remotes) {
			if len(args) > 0 && args[0] == "-v" {
				fmt.Fprintf(&b, "%s\t%s (fetch)\n%s\t%s (push)\n", name, r.Remotes[name], name, r.Remotes[name])
			} else {
				b.WriteString(name + "\n")
			}
		}
		return outcome{out: b.String()}, nil
	}
	switch args[0] {
	case "add":
		if len(args) < 3 {
			return failure("usage: git remote add NAME URL")
		}
		if r.Remotes == nil {
			r.Remotes = map[string]string{}
		}
		if _, exists := r.Remotes[args[1]]; exists {
			return outcome{err: "error: remote " + args[1] + " already exists.\n", status: 3}, nil
		}
		r.Remotes[args[1]] = args[2]
		if g.Servers[args[2]] == nil {
			g.Servers[args[2]] = &GitServer{Branches: map[string]string{}, Commits: map[string]*GitCommit{}}
		}
		return outcome{}, nil
	case "remove", "rm":
		if len(args) < 2 {
			return failure("usage: git remote remove NAME")
		}
		delete(r.Remotes, args[1])
		return outcome{}, nil
	case "get-url":
		if len(args) < 2 || r.Remotes[args[1]] == "" {
			return outcome{err: "error: No such remote\n", status: 2}, nil
		}
		return outcome{out: r.Remotes[args[1]] + "\n"}, nil
	}
	return failure("usage: git remote [-v] | add NAME URL | remove NAME")
}

func (s *Shell) gitFetch(g *GitWorld, r *GitRepo, args []string, quiet bool) (outcome, error) {
	_, pos := gitFlags(args)
	remote := "origin"
	if len(pos) > 0 {
		remote = pos[0]
	}
	url := r.Remotes[remote]
	if url == "" {
		return outcome{err: "fatal: '" + remote + "' does not appear to be a git repository\nfatal: Could not read from remote repository.\n", status: 128}, nil
	}
	srv := g.Servers[url]
	if r.Tracking == nil {
		r.Tracking = map[string]string{}
	}
	var b strings.Builder
	for _, branch := range sortedKeys(srv.Branches) {
		id := srv.Branches[branch]
		for cid, c := range srv.Commits {
			r.Commits[cid] = c
		}
		old := r.Tracking[remote+"/"+branch]
		if old != id {
			if b.Len() == 0 {
				b.WriteString("From " + url + "\n")
			}
			if old == "" {
				fmt.Fprintf(&b, " * [new branch]      %-10s -> %s/%s\n", branch, remote, branch)
			} else {
				fmt.Fprintf(&b, "   %s..%s  %-10s -> %s/%s\n", old[:7], id[:7], branch, remote, branch)
			}
		}
		r.Tracking[remote+"/"+branch] = id
	}
	if quiet {
		return outcome{}, nil
	}
	return outcome{err: b.String()}, nil
}

func (s *Shell) gitPull(w *World, g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	remote, branch := "origin", r.Head
	if up := r.Upstream[r.Head]; up != "" {
		remote, branch, _ = strings.Cut(up, "/")
	}
	if len(pos) > 0 {
		remote = pos[0]
	}
	if len(pos) > 1 {
		branch = pos[1]
	}
	f, _ := s.gitFetch(g, r, []string{remote}, false)
	if f.status != 0 {
		return f, nil
	}
	target := r.Tracking[remote+"/"+branch]
	if target == "" {
		return outcome{err: f.err + "fatal: couldn't find remote ref " + branch + "\n", status: 1}, nil
	}
	mergeArgs := []string{remote + "/" + branch}
	if flags["ff-only"] == "true" {
		mergeArgs = append(mergeArgs, "--ff-only")
	}
	m, _ := s.gitMerge(w, g, r, mergeArgs)
	m.err = f.err + m.err
	return m, nil
}

func (s *Shell) gitPush(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	remote, branch := "origin", r.Head
	if up := r.Upstream[r.Head]; up != "" && len(pos) == 0 {
		remote, branch, _ = strings.Cut(up, "/")
	} else if len(pos) == 0 {
		return outcome{err: "fatal: The current branch " + r.Head + " has no upstream branch.\nTo push the current branch and set the remote as upstream, use\n\n    git push --set-upstream origin " + r.Head + "\n", status: 128}, nil
	}
	if len(pos) > 0 {
		remote = pos[0]
	}
	if len(pos) > 1 {
		branch = strings.TrimPrefix(pos[1], "HEAD:")
	}
	url := r.Remotes[remote]
	if url == "" {
		return outcome{err: "fatal: '" + remote + "' does not appear to be a git repository\nfatal: Could not read from remote repository.\n", status: 128}, nil
	}
	local := r.Branches[branch]
	if branch == "HEAD" || local == "" {
		local = r.headCommit().ID
	}
	srv := g.Servers[url]
	old := srv.Branches[branch]
	if old != "" && !r.ancestors(local)[old] && flags["force"] != "true" && flags["f"] != "true" {
		return outcome{err: fmt.Sprintf("To %s\n ! [rejected]        %s -> %s (fetch first)\nerror: failed to push some refs to '%s'\nhint: Updates were rejected because the remote contains work that you do not\nhint: have locally. Integrate the remote changes (e.g. 'git pull ...') before pushing again.\n", url, branch, branch, url), status: 1}, nil
	}
	for id := range r.ancestors(local) {
		srv.Commits[id] = r.Commits[id]
	}
	srv.Branches[branch] = local
	if r.Tracking == nil {
		r.Tracking = map[string]string{}
	}
	r.Tracking[remote+"/"+branch] = local
	var b strings.Builder
	b.WriteString("To " + url + "\n")
	if old == "" {
		fmt.Fprintf(&b, " * [new branch]      %s -> %s\n", branch, branch)
	} else if old == local {
		return outcome{err: "Everything up-to-date\n"}, nil
	} else {
		fmt.Fprintf(&b, "   %s..%s  %s -> %s\n", old[:7], local[:7], branch, branch)
	}
	if flags["u"] == "true" || flags["set-upstream"] == "true" {
		if r.Upstream == nil {
			r.Upstream = map[string]string{}
		}
		r.Upstream[branch] = remote + "/" + branch
		b.WriteString("branch '" + branch + "' set up to track '" + remote + "/" + branch + "'.\n")
	}
	return outcome{err: b.String()}, nil
}

func (s *Shell) gitClone(w *World, args []string) (outcome, error) {
	g := w.git()
	_, pos := gitFlags(args)
	if len(pos) == 0 {
		return failure("fatal: You must specify a repository to clone.")
	}
	url := pos[0]
	srv := g.Servers[url]
	if srv == nil {
		return outcome{err: "Cloning into '" + strings.TrimSuffix(url[strings.LastIndex(url, "/")+1:], ".git") + "'...\nfatal: unable to access '" + url + "': Could not resolve host\n(lab: there is no internet; clone a remote that a lab repository pushed to: git remote add origin URL, git push -u origin main)\n", status: 128}, nil
	}
	dir := strings.TrimSuffix(url[strings.LastIndex(url, "/")+1:], ".git")
	if len(pos) > 1 {
		dir = pos[1]
	}
	path, err := s.resolve(dir)
	if err != nil {
		return failure("fatal: " + err.Error())
	}
	if s.state.Dirs[path] {
		return outcome{err: "fatal: destination path '" + dir + "' already exists and is not an empty directory.\n", status: 128}, nil
	}
	s.state.Dirs[path] = true
	old := s.state.Cwd
	s.state.Cwd = path
	_, _ = s.gitInit(w, nil)
	r := g.Repos[path]
	r.Remotes = map[string]string{"origin": url}
	_, _ = s.gitFetch(g, r, []string{"origin"}, true)
	main := "main"
	if srv.Branches[main] == "" {
		for b := range srv.Branches {
			main = b
		}
	}
	if id := srv.Branches[main]; id != "" {
		r.Branches[main] = id
		r.Head = main
		r.Upstream = map[string]string{main: "origin/" + main}
		for p, h := range r.Commits[id].Tree {
			s.ensureDirs(path + "/" + p)
			_ = s.store(path+"/"+p, g.Blobs[h])
			r.Index[p] = h
		}
		s.writeHead(r)
	}
	s.state.Cwd = old
	return outcome{err: "Cloning into '" + dir + "'...\ndone.\n"}, nil
}

func (s *Shell) gitReset(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	rev := "HEAD"
	if len(pos) > 0 {
		rev = pos[0]
	}
	target := r.resolve(rev)
	if target == nil {
		// git reset PATH unstages
		return s.gitRestore(g, r, append([]string{"--staged"}, pos...))
	}
	if !r.detached() {
		r.Branches[r.Head] = target.ID
	} else {
		r.Head = target.ID
	}
	switch {
	case flags["soft"] == "true":
	case flags["hard"] == "true":
		wt := s.worktree(r)
		for p := range r.Index {
			if _, keep := target.Tree[p]; !keep {
				delete(s.state.Files, r.Root+"/"+p)
			}
		}
		_ = wt
		r.Index = map[string]string{}
		for p, h := range target.Tree {
			s.ensureDirs(r.Root + "/" + p)
			_ = s.store(r.Root+"/"+p, g.Blobs[h])
			r.Index[p] = h
		}
		r.Merging, r.Conflicts = "", nil
		return outcome{out: "HEAD is now at " + target.ID[:7] + " " + strings.SplitN(target.Message, "\n", 2)[0] + "\n"}, nil
	default:
		r.Index = map[string]string{}
		for p, h := range target.Tree {
			r.Index[p] = h
		}
	}
	return outcome{}, nil
}

// gitFlags: these git options take a value; every other flag is a switch.
func gitFlags(args []string) (map[string]string, []string) {
	return dockerFlags(args, []string{"m", "message", "c", "b", "create", "source", "initial-branch", "d", "D", "delete", "C", "n", "max-count"})
}
