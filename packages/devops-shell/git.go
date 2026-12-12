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
	MergeMsg  string                `json:"mergeMsg,omitempty"`
	Conflicts []string              `json:"conflicts,omitempty"`
	// ConflictKinds names conflicts other than "both modified".
	ConflictKinds map[string]string  `json:"conflictKinds,omitempty"`
	Config        map[string]string  `json:"config,omitempty"`
	Reflog        []GitReflogEntry   `json:"reflog,omitempty"`
	TagInfo       map[string]*GitTag `json:"tagInfo,omitempty"`
	Seq           *GitSequence       `json:"seq,omitempty"`
}

type GitServer struct {
	Branches map[string]string     `json:"branches"`
	Commits  map[string]*GitCommit `json:"commits"`
	Tags     map[string]string     `json:"tags,omitempty"`
	TagInfo  map[string]*GitTag    `json:"tagInfo,omitempty"`
}

type GitWorld struct {
	Repos   map[string]*GitRepo   `json:"repos"`
	Servers map[string]*GitServer `json:"servers,omitempty"`
	Blobs   map[string]string     `json:"blobs"`
	Serial  int                   `json:"serial"`
	Global  map[string]string     `json:"global,omitempty"`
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
	case rev == "@{-1}":
		if prev := r.gitPreviousBranch(); prev != "" && prev != rev {
			return r.resolve(prev)
		}
	case rev == "@{u}" || rev == "@{upstream}" || rev == "HEAD@{u}":
		c = r.Commits[r.Tracking[r.Upstream[r.Head]]]
	case rev == "ORIG_HEAD" && r.Seq != nil:
		c = r.Commits[r.Seq.Orig]
	case rev == "MERGE_HEAD" && r.Merging != "":
		c = r.Commits[r.Merging]
	case strings.HasPrefix(rev, "HEAD@{") || strings.HasPrefix(rev, "@{"):
		// HEAD@{n}: where HEAD was n moves ago
		n, err := strconv.Atoi(strings.TrimSuffix(rev[strings.Index(rev, "{")+1:], "}"))
		if err != nil || n < 0 || n >= len(r.Reflog) {
			return nil
		}
		c = r.Commits[r.Reflog[n].ID]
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
	if len(rest) == 1 && rest[0] == "--help" {
		return outcome{out: gitHelp}, nil
	}
	switch sub {
	case "version", "--version":
		return outcome{out: "git version 2.47.1 (lab simulation)\n"}, nil
	case "init":
		return s.gitInit(w, rest)
	case "clone":
		return s.gitClone(w, rest)
	case "config":
		return s.gitConfig(g, s.repoFor(g), rest)
	}
	r := s.repoFor(g)
	if r == nil {
		return outcome{err: "fatal: not a git repository (or any of the parent directories): .git\n", status: 128}, nil
	}
	// git config alias.st status makes "git st" work
	if alias := firstNonEmpty(r.Config["alias."+sub], g.Global["alias."+sub]); alias != "" && !strings.HasPrefix(alias, "!") {
		return s.gitCmd(cmd, append(strings.Fields(alias), rest...), in)
	}
	switch sub {
	case "status":
		return s.gitStatus(g, r, rest)
	case "add":
		return s.gitAdd(g, r, rest)
	case "rm":
		return s.gitRm(g, r, rest)
	case "mv":
		return s.gitMv(g, r, rest)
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
	case "rebase":
		return s.gitRebase(g, r, rest)
	case "cherry-pick", "revert":
		return s.gitPickStart(g, r, sub, rest)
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
		return s.gitTag(g, r, rest)
	case "reflog":
		return s.gitReflog(r, rest)
	case "blame", "annotate":
		return s.gitBlame(g, r, rest)
	case "shortlog":
		return s.gitShortlog(g, r, rest)
	case "describe":
		return s.gitDescribe(r, rest)
	case "clean":
		return s.gitClean(r, rest)
	case "check-ignore":
		return s.gitCheckIgnore(r, rest)
	case "grep":
		return s.gitGrep(g, r, rest)
	case "rev-parse":
		return s.gitRevParse(r, rest)
	case "rev-list":
		return s.gitRevList(g, r, rest)
	case "ls-files":
		return s.gitLsFiles(g, r, rest)
	case "bisect", "worktree", "submodule", "filter-branch", "gc", "fsck", "am", "format-patch", "send-email", "notes", "lfs", "sparse-checkout":
		return failure("git " + sub + ": not simulated in the lab (git --help lists what is)")
	}
	return outcome{err: "git: '" + sub + "' is not a git command. See 'git --help'.\n", status: 1}, nil
}

func (s *Shell) gitRevParse(r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	switch {
	case flags["show-toplevel"] == "true":
		return outcome{out: r.Root + "\n"}, nil
	case flags["git-dir"] == "true":
		return outcome{out: ".git\n"}, nil
	case flags["is-inside-work-tree"] == "true":
		return outcome{out: "true\n"}, nil
	case flags["show-prefix"] == "true":
		prefix := strings.TrimPrefix(strings.TrimPrefix(s.state.Cwd, r.Root), "/")
		if prefix != "" {
			prefix += "/"
		}
		return outcome{out: prefix + "\n"}, nil
	}
	if len(pos) == 0 {
		pos = []string{"HEAD"}
	}
	var b strings.Builder
	for _, rev := range pos {
		if flags["abbrev-ref"] == "true" {
			switch rev {
			case "HEAD", "@":
				if r.detached() {
					b.WriteString("HEAD\n")
				} else {
					b.WriteString(r.Head + "\n")
				}
				continue
			case "@{u}", "@{upstream}", "HEAD@{u}":
				if up := r.Upstream[r.Head]; up != "" {
					b.WriteString(up + "\n")
					continue
				}
				return outcome{err: "fatal: no upstream configured for branch '" + r.Head + "'\n", status: 128}, nil
			}
			if _, ok := r.Branches[rev]; ok {
				b.WriteString(rev + "\n")
				continue
			}
		}
		c := r.resolve(rev)
		if c == nil {
			if flags["verify"] == "true" {
				return outcome{err: "fatal: Needed a single revision\n", status: 128}, nil
			}
			return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\nUse '--' to separate paths from revisions, like this:\n'git <command> [<revision>...] -- [<file>...]'\n", status: 128}, nil
		}
		if flags["short"] != "" {
			n := 7
			if v := asInt(flags["short"], 0); v >= 4 {
				n = min(v, 40)
			}
			b.WriteString(c.ID[:n] + "\n")
			continue
		}
		b.WriteString(c.ID + "\n")
	}
	return outcome{out: b.String()}, nil
}

func (s *Shell) gitLsFiles(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	var paths []string
	wt := s.worktree(r)
	switch {
	case flags["o"] == "true" || flags["others"] == "true":
		for p := range wt {
			if _, tracked := r.Index[p]; !tracked && (flags["exclude-standard"] != "true" || !s.ignored(r, p)) {
				paths = append(paths, p)
			}
		}
	case flags["m"] == "true" || flags["modified"] == "true":
		for p, h := range r.Index {
			if v, ok := wt[p]; !ok || g.Blobs[h] != v {
				paths = append(paths, p)
			}
		}
	case flags["d"] == "true" || flags["deleted"] == "true":
		for p := range r.Index {
			if _, ok := wt[p]; !ok {
				paths = append(paths, p)
			}
		}
	case flags["u"] == "true" || flags["unmerged"] == "true":
		paths = append(paths, r.Conflicts...)
	default:
		for p := range r.Index {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		if len(pos) > 0 {
			keep := false
			for _, want := range pos {
				rel := s.relPath(r, want)
				keep = keep || want == "." || p == rel || strings.HasPrefix(p, rel+"/") || globMatch(rel, p)
			}
			if !keep {
				continue
			}
		}
		if flags["s"] == "true" || flags["stage"] == "true" {
			fmt.Fprintf(&b, "100644 %s 0\t%s\n", r.Index[p], p)
			continue
		}
		b.WriteString(p + "\n")
	}
	return outcome{out: b.String()}, nil
}

const gitHelp = `git over the files in /lab (simulated: remotes are servers inside the lab).

  init · clone URL · config [--global] KEY VALUE | --list · status [-s]
  add PATH|.|-A · rm [--cached] · mv · restore [--staged] [--source REV] · clean -n|-f [-d] [-x]
  commit -m MSG [-a] [--amend] [--no-edit] · log [--oneline] [--graph] [--all] [-p] [--stat]
      [--pretty=format:'%h %an %s'] [-n N] [--author=] [--grep=] [A..B] [-- PATH]
  show [REV | REV:PATH | TAG] · diff [--staged] [--stat] [--name-only] [A..B] [-- PATH]
  branch [-a] [-vv] [-d|-D] [-m OLD NEW] · switch [-c] NAME | - · checkout [-b] NAME
  merge [--no-ff] [--abort] BRANCH · rebase UPSTREAM [--continue|--skip|--abort]
  cherry-pick [-x] COMMIT... · revert [--no-edit] COMMIT · reset [--soft|--hard] REV
  stash [push -u -m MSG] | list | show | apply | pop | drop · reflog · blame FILE
  tag [-l PATTERN] [-a NAME -m MSG] [-d NAME] · describe [--tags] · shortlog -sn
  remote add NAME URL · fetch · pull [--rebase] · push [-u] [--tags] REMOTE BRANCH
  grep [-n] PATTERN · check-ignore -v PATH · ls-files · rev-parse [--short] REV
  rev-list [--count] [-n N] REV|A..B|--all
`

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
	branch := firstNonEmpty(flags["b"], flags["initial-branch"], g.Global["init.defaultbranch"], "main")
	if g.Repos[dir] != nil && s.state.Dirs[dir+"/.git"] {
		if flags["q"] != "" || flags["quiet"] != "" {
			return outcome{}, nil
		}
		return outcome{out: "Reinitialized existing Git repository in " + dir + "/.git/\n"}, nil
	}
	s.state.Dirs[dir+"/.git"] = true
	if err := s.store(dir+"/.git/HEAD", "ref: refs/heads/"+branch+"\n"); err != nil {
		delete(s.state.Dirs, dir+"/.git")
		return failure("fatal: " + err.Error())
	}
	g.Repos[dir] = &GitRepo{Root: dir, Head: branch, Branches: map[string]string{}, Commits: map[string]*GitCommit{}, Index: map[string]string{}}
	if flags["q"] != "" || flags["quiet"] != "" {
		return outcome{}, nil
	}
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
		if _, ok := r.Index[p]; !ok && !s.ignored(r, p) && !contains(r.Conflicts, p) {
			ch.untracked[p] = "untracked"
		}
	}
	return ch
}

func (s *Shell) gitStatus(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, _ := gitFlags(args)
	ch := s.changes(r)
	// a staged deletion and a staged addition of the same content is a rename
	renamed := map[string]string{} // new -> old
	head := r.headTree()
	for np, kind := range ch.staged {
		if kind != "new file" {
			continue
		}
		for op, okind := range ch.staged {
			if okind == "deleted" && head[op] == r.Index[np] && !contains(mapValues(renamed), op) {
				renamed[np] = op
				break
			}
		}
	}
	for np, op := range renamed {
		delete(ch.staged, op)
		ch.staged[np] = "renamed"
	}
	short := flags["short"] == "true" || flags["s"] == "true" || flags["porcelain"] == "true"
	var b strings.Builder
	if short {
		if flags["b"] == "true" || flags["branch"] == "true" {
			line := "## " + r.Head
			if r.detached() {
				line = "## HEAD (no branch)"
			} else if up := r.Upstream[r.Head]; up != "" {
				line += "..." + up
				if ahead, behind := r.aheadBehind(r.Branches[r.Head], r.Tracking[up]); ahead+behind > 0 {
					var parts []string
					if ahead > 0 {
						parts = append(parts, fmt.Sprintf("ahead %d", ahead))
					}
					if behind > 0 {
						parts = append(parts, fmt.Sprintf("behind %d", behind))
					}
					line += " [" + strings.Join(parts, ", ") + "]"
				}
			}
			b.WriteString(line + "\n")
		}
		paths := map[string]bool{}
		for p := range ch.staged {
			paths[p] = true
		}
		for p := range ch.unstaged {
			paths[p] = true
		}
		for _, p := range r.Conflicts {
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
			case "renamed":
				x = "R"
			}
			switch ch.unstaged[p] {
			case "modified":
				y = "M"
			case "deleted":
				y = "D"
			}
			if contains(r.Conflicts, p) {
				x, y = "U", "U"
				switch r.ConflictKinds[p] {
				case "both added":
					x, y = "A", "A"
				case "deleted by us":
					x, y = "D", "U"
				case "deleted by them":
					x, y = "U", "D"
				}
			}
			name := p
			if old := renamed[p]; old != "" {
				name = old + " -> " + p
			}
			b.WriteString(x + y + " " + name + "\n")
		}
		for _, p := range untrackedDirs(ch.untracked, r) {
			b.WriteString("?? " + p + "\n")
		}
		return outcome{out: b.String()}, nil
	}
	switch {
	case r.Seq != nil && r.Seq.Op == "rebase":
	case r.detached():
		b.WriteString("HEAD detached at " + r.Head[:7] + "\n")
	default:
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
			fmt.Fprintf(&b, "Your branch and '%s' have diverged,\nand have %d and %d different commits each, respectively.\n  (use \"git pull\" if you want to integrate the remote branch with yours)\n", up, ahead, behind)
		}
	}
	if r.headCommit() == nil {
		b.WriteString("\nNo commits yet\n")
	}
	b.WriteString(r.gitSequenceStatus())
	if r.Merging != "" {
		if len(r.Conflicts) > 0 {
			b.WriteString("You have unmerged paths.\n  (fix conflicts and run \"git commit\")\n  (use \"git merge --abort\" to abort the merge)\n")
		} else {
			b.WriteString("All conflicts fixed but you are still merging.\n  (use \"git commit\" to conclude merge)\n")
		}
	}
	if len(r.Conflicts) > 0 {
		b.WriteString("\nUnmerged paths:\n  (use \"git add <file>...\" to mark resolution)\n")
		for _, p := range r.Conflicts {
			fmt.Fprintf(&b, "\t%-17s%s\n", firstNonEmpty(r.ConflictKinds[p], "both modified")+":", p)
		}
	}
	staged := 0
	for p := range ch.staged {
		if !contains(r.Conflicts, p) {
			staged++
		}
	}
	if staged > 0 {
		b.WriteString("\nChanges to be committed:\n  (use \"git restore --staged <file>...\" to unstage)\n")
		for _, p := range sortedKeys(ch.staged) {
			if contains(r.Conflicts, p) {
				continue
			}
			name := p
			if old := renamed[p]; old != "" {
				name = old + " -> " + p
			}
			fmt.Fprintf(&b, "\t%-12s%s\n", ch.staged[p]+":", name)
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
	case staged == 0 && len(unstaged) == 0 && len(ch.untracked) == 0 && len(r.Conflicts) == 0 && r.Merging == "":
		if r.headCommit() == nil {
			b.WriteString("\nnothing to commit (create/copy files and use \"git add\" to track)\n")
		} else {
			if r.Seq != nil {
				b.WriteString("\n")
			}
			b.WriteString("nothing to commit, working tree clean\n")
		}
	case staged == 0 && (len(unstaged) > 0 || len(r.Conflicts) > 0):
		b.WriteString("\nno changes added to commit (use \"git add\" and/or \"git commit -a\")\n")
	case staged == 0 && len(ch.untracked) > 0 && len(r.Conflicts) == 0:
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
	flags, pos := gitFlagsWith(args, "source", "s")
	staged := flags["staged"] == "true" || flags["S"] == "true"
	worktree := flags["worktree"] == "true" || flags["W"] == "true" || !staged
	// the work tree restores from the index unless a source is named; the
	// index restores from HEAD
	source := r.Index
	if staged {
		source = r.headTree()
	}
	if src := firstNonEmpty(flags["source"], flags["s"]); src != "" && src != "true" {
		c := r.resolve(src)
		if c == nil {
			return outcome{err: "fatal: could not resolve " + src + "\n", status: 128}, nil
		}
		source = c.Tree
	}
	if len(pos) == 0 {
		return outcome{err: "fatal: you must specify path(s) to restore\n", status: 128}, nil
	}
	for _, p := range pos {
		rel := s.relPath(r, p)
		if p == "." || rel == "" {
			rel = ""
		}
		match := func(file string) bool {
			return rel == "" || file == rel || strings.HasPrefix(file, rel+"/") || globMatch(rel, file)
		}
		found := false
		for file := range unionKeys(r.Index, source) {
			if !match(file) {
				continue
			}
			found = true
			h, inSource := source[file]
			if worktree {
				if inSource {
					s.ensureDirs(r.Root + "/" + file)
					if err := s.store(r.Root+"/"+file, g.Blobs[h]); err != nil {
						return failure("error: " + err.Error())
					}
				} else if staged || flags["source"] != "" || flags["s"] != "" {
					delete(s.state.Files, r.Root+"/"+file)
				}
			}
			if staged {
				if inSource {
					r.Index[file] = h
				} else {
					delete(r.Index, file)
				}
				r.Conflicts = remove(r.Conflicts, file)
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

type gitCommitOpts struct {
	messages, files, paths                 []string
	all, amend, allowEmpty, signoff, quiet bool
	author, reuse                          string
}

// gitSplitShort expands -am MSG and -mMSG into -a -m MSG, and --message=MSG
// into --message MSG, so the option loop sees one option per word.
func gitSplitShort(args []string, valued string) []string {
	var out []string
	for i, a := range args {
		switch {
		case a == "--":
			return append(out, args[i:]...)
		case strings.HasPrefix(a, "--") && strings.Contains(a, "="):
			name, value, _ := strings.Cut(a, "=")
			out = append(out, name, value)
		case len(a) > 2 && a[0] == '-' && a[1] != '-':
			for k := 1; k < len(a); k++ {
				out = append(out, "-"+a[k:k+1])
				if strings.IndexByte(valued, a[k]) >= 0 && k+1 < len(a) {
					out = append(out, a[k+1:])
					break
				}
			}
		default:
			out = append(out, a)
		}
	}
	return out
}

func gitCommitArgs(args []string) (gitCommitOpts, error) {
	var o gitCommitOpts
	args = gitSplitShort(args, "mFC")
	for i := 0; i < len(args); i++ {
		a := args[i]
		value := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch a {
		case "--":
			o.paths = append(o.paths, args[i+1:]...)
			i = len(args)
		case "-m", "--message":
			o.messages = append(o.messages, value())
		case "-F", "--file":
			o.files = append(o.files, value())
		case "-C", "--reuse-message":
			o.reuse = value()
		case "--author":
			o.author = value()
		case "--date":
			value()
		case "-a", "--all":
			o.all = true
		case "--amend":
			o.amend = true
		case "--allow-empty", "--allow-empty-message":
			o.allowEmpty = true
		case "-s", "--signoff":
			o.signoff = true
		case "-q", "--quiet":
			o.quiet = true
		case "--no-edit", "-v", "--verbose", "-n", "--no-verify", "-e", "--edit", "--reset-author", "--no-gpg-sign", "-S":
		default:
			if strings.HasPrefix(a, "-") {
				return o, fmt.Errorf("error: unknown option `%s'", strings.TrimLeft(a, "-"))
			}
			o.paths = append(o.paths, a)
		}
	}
	return o, nil
}

func (s *Shell) gitCommit(w *World, g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	o, err := gitCommitArgs(args)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 129}, nil
	}
	messages, paths, author, reuse := o.messages, o.paths, o.author, o.reuse
	all, amend, allowEmpty, signoff, quiet := o.all, o.amend, o.allowEmpty, o.signoff, o.quiet
	for _, f := range o.files {
		p, err := s.resolve(f)
		text, found := s.state.Files[p]
		if err != nil || !found {
			return outcome{err: "fatal: could not read log file '" + f + "': No such file or directory\n", status: 128}, nil
		}
		messages = append(messages, strings.TrimRight(text, "\n"))
	}
	if all {
		_, _ = s.gitAdd(g, r, []string{"-u"})
	}
	if len(r.Conflicts) > 0 {
		return outcome{err: "error: Committing is not possible because you have unmerged files.\nhint: Fix them up in the work tree, and then use 'git add/rm <file>'\nhint: as appropriate to mark resolution and make a commit.\nfatal: Exiting because of an unresolved conflict.\n", status: 128}, nil
	}
	parent := r.headCommit()
	if reuse != "" {
		c := r.resolve(reuse)
		if c == nil {
			return outcome{err: "fatal: could not lookup commit '" + reuse + "'\n", status: 128}, nil
		}
		messages, author = []string{c.Message}, c.Author
	}
	seq := r.Seq
	if amend && parent == nil {
		return outcome{err: "fatal: You have nothing to amend.\n", status: 128}, nil
	}
	// no editor: a merge, a stopped cherry-pick or revert, and --amend
	// already have the message git would open the editor with
	if len(messages) == 0 {
		switch {
		case r.Merging != "":
			messages = []string{firstNonEmpty(r.MergeMsg, "Merge commit '"+r.Merging+"'")}
		case seq != nil && seq.Current != "":
			messages, author = []string{seq.Message}, firstNonEmpty(author, seq.Author)
		case amend:
			messages = []string{parent.Message}
		}
	}
	if len(messages) == 0 {
		return outcome{err: "Aborting commit due to empty commit message.\n(lab: give the message with -m \"...\"; there is no editor for commit messages here)\n", status: 1}, nil
	}
	tree := map[string]string{}
	for k, v := range r.Index {
		tree[k] = v
	}
	if len(paths) > 0 {
		// git commit PATH: commit those paths as they are in the work tree,
		// leaving anything else that is staged for later
		tree = map[string]string{}
		for k, v := range r.headTree() {
			tree[k] = v
		}
		wt := s.worktree(r)
		for _, p := range paths {
			rel := s.relPath(r, p)
			hit := false
			for file := range unionKeys(r.Index, wt) {
				if file != rel && !strings.HasPrefix(file, rel+"/") {
					continue
				}
				if _, tracked := r.Index[file]; !tracked {
					continue
				}
				hit = true
				if v, ok := wt[file]; ok {
					tree[file] = g.blob(v)
					r.Index[file] = tree[file]
				} else {
					delete(tree, file)
					delete(r.Index, file)
				}
			}
			if !hit {
				return outcome{err: "error: pathspec '" + p + "' did not match any file(s) known to git\n", status: 1}, nil
			}
		}
	}
	if equalTrees(tree, r.headTree()) && !amend && !allowEmpty && r.Merging == "" {
		out, _ := s.gitStatus(g, r, nil)
		out.status = 1
		return out, nil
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
	msg := strings.Join(messages, "\n\n")
	who := firstNonEmpty(author, s.gitAuthor(r))
	if amend && author == "" {
		who = parent.Author
	}
	if signoff {
		msg = strings.TrimRight(msg, "\n") + "\n\nSigned-off-by: " + s.gitAuthor(r)
	}
	reflog := "commit: "
	switch {
	case parent == nil:
		reflog = "commit (initial): "
	case amend:
		reflog = "commit (amend): "
	case r.Merging != "":
		reflog = "commit (merge): "
	}
	c := s.gitNewCommit(g, r, msg, who, parents, tree)
	s.gitMoveHead(r, c.ID, reflog+gitSubject(msg))
	r.Merging, r.MergeMsg = "", ""
	if seq != nil && seq.Current != "" {
		seq.Done = append(seq.Done, seq.Current)
		seq.Current = ""
		if seq.Op != "rebase" && len(seq.Todo) == 0 {
			r.Seq = nil
		}
	}
	if quiet {
		return outcome{}, nil
	}
	return outcome{out: s.gitSummary(g, r, c, amend)}, nil
}

func parentTree(r *GitRepo, parents []string) map[string]string {
	if len(parents) == 0 || r.Commits[parents[0]] == nil {
		return map[string]string{}
	}
	return r.Commits[parents[0]].Tree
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
		for i, c := range []*GitCommit{a, b} {
			if c == nil {
				return outcome{err: "fatal: ambiguous argument '" + revs[i] + "': unknown revision or path not in the working tree.\nUse '--' to separate paths from revisions, like this:\n'git <command> [<revision>...] -- [<file>...]'\n", status: 128}, nil
			}
		}
		left, right = a.Tree, b.Tree
	case len(revs) == 1 && staged && r.resolve(revs[0]) != nil:
		left, right = r.resolve(revs[0]).Tree, r.Index
	case len(revs) == 1:
		c := r.resolve(revs[0])
		if c == nil && !s.gitIsPath(r, revs[0]) {
			return outcome{err: "fatal: ambiguous argument '" + revs[0] + "': unknown revision or path not in the working tree.\nUse '--' to separate paths from revisions, like this:\n'git <command> [<revision>...] -- [<file>...]'\n", status: 128}, nil
		}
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
	statOnly := flags["stat"] == "true" || flags["shortstat"] == "true" || flags["numstat"] == "true"
	var rows []gitStatRow
	for _, p := range sortedKeys(unionKeys(left, right)) {
		if left[p] == right[p] {
			continue
		}
		if len(relPaths) > 0 {
			ok := false
			for _, rp := range relPaths {
				if rp == "" || p == rp || strings.HasPrefix(p, rp+"/") || globMatch(rp, p) {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		i, d := lineChanges(g.Blobs[left[p]], g.Blobs[right[p]])
		rows = append(rows, gitStatRow{p, i, d})
		switch {
		case flags["name-only"] == "true":
			b.WriteString(p + "\n")
		case flags["name-status"] == "true":
			b.WriteString(gitNameStatus(left, right, p) + "\t" + p + "\n")
		case flags["numstat"] == "true":
			fmt.Fprintf(&b, "%d\t%d\t%s\n", i, d, p)
		case statOnly:
		default:
			b.WriteString(unified(p, g.Blobs[left[p]], g.Blobs[right[p]], left[p], right[p], false))
		}
	}
	switch {
	case flags["shortstat"] == "true" && len(rows) > 0:
		ins, del := 0, 0
		for _, row := range rows {
			ins, del = ins+row.ins, del+row.del
		}
		b.WriteString(gitStatSummary(len(rows), ins, del) + "\n")
	case flags["stat"] == "true":
		b.WriteString(gitStatTable(rows))
	}
	status := 0
	if (flags["exit-code"] == "true" || flags["quiet"] == "true") && len(rows) > 0 {
		status = 1
	}
	if flags["quiet"] == "true" {
		b.Reset()
	}
	return outcome{out: b.String(), status: status}, nil
}

// ---- log and show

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

// ---- branches

func (s *Shell) gitBranch(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	// --merged and --no-merged take the next word as their commit unless
	// they come last (then HEAD), as git's parse-options does
	flags, pos := gitFlagsWith(args, "u", "set-upstream-to", "contains", "merged", "no-merged", "sort", "format")
	switch {
	case flags["d"] == "true" || flags["D"] == "true" || flags["delete"] == "true":
		if len(pos) == 0 {
			return outcome{err: "fatal: branch name required\n", status: 128}, nil
		}
		force := flags["D"] == "true" || flags["f"] == "true" || flags["force"] == "true"
		var out, errs strings.Builder
		status := 0
		for _, name := range pos {
			if flags["r"] == "true" {
				if id, ok := r.Tracking[name]; ok {
					delete(r.Tracking, name)
					fmt.Fprintf(&out, "Deleted remote-tracking branch %s (was %s).\n", name, id[:7])
					continue
				}
				errs.WriteString("error: remote-tracking branch '" + name + "' not found\n")
				status = 1
				continue
			}
			if name == r.Head && !r.detached() {
				errs.WriteString("error: cannot delete branch '" + name + "' used by worktree at '" + r.Root + "'\n")
				status = 1
				continue
			}
			id, ok := r.Branches[name]
			if !ok {
				errs.WriteString("error: branch '" + name + "' not found\n")
				status = 1
				continue
			}
			merged := r.headCommit() != nil && r.ancestors(r.headCommit().ID)[id]
			if up := r.Upstream[name]; up != "" && r.Tracking[up] != "" {
				merged = merged || r.ancestors(r.Tracking[up])[id]
			}
			if !force && !merged {
				errs.WriteString("error: the branch '" + name + "' is not fully merged\nhint: If you are sure you want to delete it, run 'git branch -D " + name + "'\nhint: Disable this message with \"git config set advice.forceDeleteBranch false\"\n")
				status = 1
				continue
			}
			delete(r.Branches, name)
			delete(r.Upstream, name)
			fmt.Fprintf(&out, "Deleted branch %s (was %s).\n", name, id[:7])
		}
		return outcome{out: out.String(), err: errs.String(), status: status}, nil
	case flags["m"] == "true" || flags["M"] == "true" || flags["move"] == "true" || flags["c"] == "true" || flags["C"] == "true" || flags["copy"] == "true":
		copying := flags["c"] == "true" || flags["C"] == "true" || flags["copy"] == "true"
		force := flags["M"] == "true" || flags["C"] == "true" || flags["f"] == "true"
		old, name := r.Head, ""
		switch len(pos) {
		case 1:
			name = pos[0]
		case 2:
			old, name = pos[0], pos[1]
		default:
			return outcome{err: "fatal: branch name required\n", status: 128}, nil
		}
		id, ok := r.Branches[old]
		if !ok && !(old == r.Head && r.headCommit() == nil) {
			return outcome{err: "error: refname refs/heads/" + old + " not found\nfatal: Branch rename failed\n", status: 128}, nil
		}
		if _, exists := r.Branches[name]; exists && !force && name != old {
			return outcome{err: "fatal: a branch named '" + name + "' already exists\n", status: 128}, nil
		}
		if !gitValidRef(name) {
			return outcome{err: "fatal: '" + name + "' is not a valid branch name\n", status: 128}, nil
		}
		if ok {
			r.Branches[name] = id
		}
		if up := r.Upstream[old]; up != "" {
			if r.Upstream == nil {
				r.Upstream = map[string]string{}
			}
			r.Upstream[name] = up
		}
		if copying {
			return outcome{}, nil
		}
		if name != old {
			delete(r.Branches, old)
			delete(r.Upstream, old)
		}
		if r.Head == old {
			r.Head = name
			s.writeHead(r)
		}
		return outcome{}, nil
	case flags["u"] != "" || flags["set-upstream-to"] != "":
		up := firstNonEmpty(flags["u"], flags["set-upstream-to"])
		branch := r.Head
		if len(pos) > 0 {
			branch = pos[0]
		}
		if _, ok := r.Tracking[up]; !ok {
			return outcome{err: "fatal: the requested upstream branch '" + up + "' does not exist\n", status: 128}, nil
		}
		if r.Upstream == nil {
			r.Upstream = map[string]string{}
		}
		r.Upstream[branch] = up
		return outcome{out: "branch '" + branch + "' set up to track '" + up + "'.\n"}, nil
	case flags["unset-upstream"] == "true":
		delete(r.Upstream, r.Head)
		return outcome{}, nil
	case flags["show-current"] == "true":
		if r.detached() {
			return outcome{}, nil
		}
		return outcome{out: r.Head + "\n"}, nil
	}
	list := flags["l"] == "true" || flags["list"] == "true" || flags["a"] == "true" || flags["all"] == "true" || flags["r"] == "true" || flags["remotes"] == "true" || flags["v"] == "true" || flags["merged"] != "" || flags["no-merged"] != "" || flags["contains"] != ""
	if len(pos) == 0 || list {
		return s.gitBranchList(r, flags, pos)
	}
	if r.headCommit() == nil {
		return outcome{err: "fatal: not a valid object name: '" + r.Head + "'\n", status: 128}, nil
	}
	if _, exists := r.Branches[pos[0]]; exists && flags["f"] != "true" {
		return outcome{err: "fatal: a branch named '" + pos[0] + "' already exists\n", status: 128}, nil
	}
	if !gitValidRef(pos[0]) {
		return outcome{err: "fatal: '" + pos[0] + "' is not a valid branch name\n", status: 128}, nil
	}
	target := r.headCommit()
	if len(pos) > 1 {
		if target = r.resolve(pos[1]); target == nil {
			return outcome{err: "fatal: not a valid object name: '" + pos[1] + "'\n", status: 128}, nil
		}
		if _, remote := r.Tracking[pos[1]]; remote {
			if r.Upstream == nil {
				r.Upstream = map[string]string{}
			}
			r.Upstream[pos[0]] = pos[1]
			r.Branches[pos[0]] = target.ID
			return outcome{out: "branch '" + pos[0] + "' set up to track '" + pos[1] + "'.\n"}, nil
		}
	}
	r.Branches[pos[0]] = target.ID
	return outcome{}, nil
}

// gitValidRef rejects names git refuses for branches and tags.
func gitValidRef(name string) bool {
	return name != "" && name != "HEAD" && !strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "/") && !strings.HasSuffix(name, "/") &&
		!strings.HasSuffix(name, ".lock") && !strings.HasSuffix(name, ".") && !strings.Contains(name, "..") && !strings.Contains(name, "@{") &&
		!strings.ContainsAny(name, " ~^:?*[\\\t")
}

func (s *Shell) gitBranchList(r *GitRepo, flags map[string]string, patterns []string) (outcome, error) {
	type row struct{ mark, name, id string }
	var rows []row
	keep := func(name, id string) bool {
		if len(patterns) > 0 {
			ok := false
			for _, p := range patterns {
				ok = ok || globMatch(p, name)
			}
			if !ok {
				return false
			}
		}
		for _, f := range []string{"merged", "no-merged"} {
			rev := flags[f]
			if rev == "" {
				continue
			}
			if rev == "true" {
				rev = "HEAD"
			}
			c := r.resolve(rev)
			if c == nil || r.ancestors(c.ID)[id] != (f == "merged") {
				return false
			}
		}
		if rev := flags["contains"]; rev != "" {
			c := r.resolve(rev)
			if c == nil || !r.ancestors(id)[c.ID] {
				return false
			}
		}
		return true
	}
	if r.detached() && flags["r"] != "true" && flags["remotes"] != "true" {
		rows = append(rows, row{"* ", "(HEAD detached at " + r.Head[:7] + ")", r.Head})
	}
	remotesOnly := flags["r"] == "true" || flags["remotes"] == "true"
	if !remotesOnly {
		for _, name := range sortedKeys(r.Branches) {
			if !keep(name, r.Branches[name]) {
				continue
			}
			mark := "  "
			if name == r.Head && !r.detached() {
				mark = "* "
			}
			rows = append(rows, row{mark, name, r.Branches[name]})
		}
	}
	if remotesOnly || flags["a"] == "true" || flags["all"] == "true" {
		for _, name := range sortedKeys(r.Tracking) {
			if !keep(name, r.Tracking[name]) {
				continue
			}
			label := name
			if !remotesOnly {
				label = "remotes/" + name
			}
			rows = append(rows, row{"  ", label, r.Tracking[name]})
		}
	}
	width := 0
	for _, x := range rows {
		width = max(width, len(x.name))
	}
	var b strings.Builder
	for _, x := range rows {
		if flags["v"] != "true" {
			b.WriteString(x.mark + x.name + "\n")
			continue
		}
		c := r.Commits[x.id]
		if c == nil {
			b.WriteString(x.mark + x.name + "\n")
			continue
		}
		track := ""
		if up := r.Upstream[x.name]; up != "" {
			ahead, behind := r.aheadBehind(x.id, r.Tracking[up])
			var parts []string
			if ahead > 0 {
				parts = append(parts, fmt.Sprintf("ahead %d", ahead))
			}
			if behind > 0 {
				parts = append(parts, fmt.Sprintf("behind %d", behind))
			}
			switch {
			case flags["vv"] == "true" && len(parts) > 0:
				track = "[" + up + ": " + strings.Join(parts, ", ") + "] "
			case flags["vv"] == "true":
				track = "[" + up + "] "
			case len(parts) > 0:
				track = "[" + strings.Join(parts, ", ") + "] "
			}
		}
		fmt.Fprintf(&b, "%s%-*s %s %s%s\n", x.mark, width, x.name, c.ID[:7], track, gitSubject(c.Message))
	}
	return outcome{out: b.String()}, nil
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
	o, err := s.gitSwitchTo(g, r, sub, args)
	if o.status == 0 && (contains(args, "-q") || contains(args, "--quiet")) {
		o.err = ""
	}
	return o, err
}

func (s *Shell) gitSwitchTo(g *GitWorld, r *GitRepo, sub string, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "c", "C", "b", "B", "create", "force-create", "orphan")
	revs, paths := gitPathsAfterDash(flags, pos)
	if sub == "checkout" && (len(paths) > 0 || flags["--"] != "") {
		// git checkout [REV] -- PATH: files from REV (or the index)
		restore := []string{"--worktree"}
		if len(revs) > 0 {
			restore = append(restore, "--staged", "--source="+revs[0])
		}
		return s.gitRestore(g, r, append(restore, paths...))
	}
	pos = revs
	create := firstNonEmpty(flags["c"], flags["b"], flags["create"], flags["C"], flags["B"], flags["force-create"])
	force := flags["C"] != "" || flags["B"] != "" || flags["force-create"] != ""
	if create == "true" && len(pos) > 0 {
		create, pos = pos[0], pos[1:]
	}
	from := r.Head
	if create != "" {
		if _, exists := r.Branches[create]; exists && !force {
			return outcome{err: "fatal: a branch named '" + create + "' already exists\n", status: 128}, nil
		}
		if !gitValidRef(create) {
			return outcome{err: "fatal: '" + create + "' is not a valid branch name\n", status: 128}, nil
		}
		target := r.headCommit()
		var note string
		if len(pos) > 0 {
			if target = r.resolve(pos[0]); target == nil {
				return outcome{err: "fatal: invalid reference: " + pos[0] + "\n", status: 128}, nil
			}
			if err := s.checkoutTree(g, r, target.Tree); err != nil {
				return outcome{err: err.Error() + "\n", status: 1}, nil
			}
			if _, remote := r.Tracking[pos[0]]; remote {
				if r.Upstream == nil {
					r.Upstream = map[string]string{}
				}
				r.Upstream[create] = pos[0]
				note = "branch '" + create + "' set up to track '" + pos[0] + "'.\n"
			}
		}
		if target != nil {
			r.Branches[create] = target.ID
		}
		r.Head = create
		s.writeHead(r)
		if target != nil {
			r.gitRecord(target.ID, "checkout: moving from "+from+" to "+create)
		}
		verb := "Switched to a new branch '"
		if force && r.Branches[create] != "" && note == "" {
			verb = "Switched to and reset branch '"
		}
		return outcome{err: note + verb + create + "'\n"}, nil
	}
	if flags["orphan"] != "" {
		return failure("error: orphan branches are not simulated in the lab")
	}
	if len(pos) == 0 {
		if sub == "checkout" {
			return outcome{}, nil
		}
		return outcome{err: "fatal: missing branch or commit argument\n", status: 128}, nil
	}
	name := pos[0]
	if name == "-" || name == "@{-1}" {
		name = r.gitPreviousBranch()
		if name == "" {
			return outcome{err: "fatal: invalid reference: @{-1}\n", status: 128}, nil
		}
	}
	target := r.Branches[name]
	note := ""
	if target == "" && flags["detach"] != "true" {
		if id := r.Tracking["origin/"+name]; id != "" {
			r.Branches[name] = id
			if r.Upstream == nil {
				r.Upstream = map[string]string{}
			}
			r.Upstream[name] = "origin/" + name
			target = id
			note = "branch '" + name + "' set up to track 'origin/" + name + "'.\n"
		}
	}
	leaving := ""
	if r.detached() {
		if c := r.headCommit(); c != nil {
			leaving = "Previous HEAD position was " + c.ID[:7] + " " + gitSubject(c.Message) + "\n"
		}
	}
	if target == "" {
		c := r.resolve(name)
		if c == nil {
			if sub == "checkout" {
				if _, tracked := r.Index[s.relPath(r, name)]; tracked {
					return s.gitRestore(g, r, pos)
				}
				return outcome{err: "error: pathspec '" + name + "' did not match any file(s) known to git\n", status: 1}, nil
			}
			return outcome{err: "fatal: invalid reference: " + name + "\n", status: 128}, nil
		}
		if sub == "switch" && flags["detach"] != "true" && flags["d"] != "true" {
			kind := "commit '" + name + "'"
			if _, ok := r.Tags[name]; ok {
				kind = "tag '" + name + "'"
			} else if _, ok := r.Tracking[name]; ok {
				kind = "remote branch '" + name + "'"
			}
			return outcome{err: "fatal: a branch is expected, got " + kind + "\nhint: If you want to detach HEAD at the commit, try again with the --detach option.\n", status: 128}, nil
		}
		if err := s.checkoutTree(g, r, c.Tree); err != nil {
			return outcome{err: err.Error() + "\n", status: 1}, nil
		}
		r.Head = c.ID
		s.writeHead(r)
		r.gitRecord(c.ID, "checkout: moving from "+from+" to "+name)
		return outcome{err: leaving + "Note: switching to '" + name + "'.\n\nYou are in 'detached HEAD' state. You can look around, make experimental\nchanges and commit them, and you can discard any commits you make in this\nstate without impacting any branches by switching back to a branch.\n\nIf you want to create a new branch to retain commits you create, you may\ndo so (now or later) by using -c with the switch command. Example:\n\n  git switch -c <new-branch-name>\n\nOr undo this operation with:\n\n  git switch -\n\nTurn off this advice by setting config variable advice.detachedHead to false\n\nHEAD is now at " + c.ID[:7] + " " + gitSubject(c.Message) + "\n"}, nil
	}
	if name == r.Head {
		return outcome{err: "Already on '" + name + "'\n"}, nil
	}
	if err := s.checkoutTree(g, r, r.Commits[target].Tree); err != nil {
		return outcome{err: err.Error() + "\n", status: 1}, nil
	}
	r.Head = name
	s.writeHead(r)
	r.gitRecord(target, "checkout: moving from "+from+" to "+name)
	msg := leaving + note + "Switched to branch '" + name + "'\n"
	if up := r.Upstream[name]; up != "" {
		ahead, behind := r.aheadBehind(target, r.Tracking[up])
		switch {
		case ahead == 0 && behind == 0:
			msg += "Your branch is up to date with '" + up + "'.\n"
		case behind == 0:
			msg += fmt.Sprintf("Your branch is ahead of '%s' by %d commit%s.\n  (use \"git push\" to publish your local commits)\n", up, ahead, plural(ahead))
		case ahead == 0:
			msg += fmt.Sprintf("Your branch is behind '%s' by %d commit%s, and can be fast-forwarded.\n  (use \"git pull\" to update your local branch)\n", up, behind, plural(behind))
		}
	}
	return outcome{err: msg}, nil
}

// ---- merge

func (s *Shell) gitMerge(w *World, g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	o, err := s.gitMergeAs(w, g, r, args, "merge")
	if o.status == 0 && (contains(args, "-q") || contains(args, "--quiet")) {
		o.out = ""
	}
	return o, err
}

// gitMergeAs merges; verb is what the reflog calls it ("merge X" or "pull").
func (s *Shell) gitMergeAs(w *World, g *GitWorld, r *GitRepo, args []string, verb string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "m", "message", "s", "strategy", "X", "strategy-option", "F", "file")
	switch {
	case flags["abort"] == "true":
		if r.Merging == "" {
			return outcome{err: "fatal: There is no merge to abort (MERGE_HEAD missing).\n", status: 128}, nil
		}
		s.gitHardReset(g, r, r.headTree())
		return outcome{}, nil
	case flags["continue"] == "true":
		if r.Merging == "" {
			return outcome{err: "fatal: There is no merge in progress (MERGE_HEAD missing).\n", status: 128}, nil
		}
		return s.gitCommit(w, g, r, []string{"--no-edit"})
	case flags["quit"] == "true":
		r.Merging, r.MergeMsg, r.Conflicts = "", "", nil
		return outcome{}, nil
	}
	if r.Merging != "" {
		if len(r.Conflicts) > 0 {
			return outcome{err: "error: Merging is not possible because you have unmerged files.\nhint: Fix them up in the work tree, and then use 'git add/rm <file>'\nhint: as appropriate to mark resolution and make a commit.\nfatal: Exiting because of an unresolved conflict.\n", status: 128}, nil
		}
		return outcome{err: "fatal: You have not concluded your merge (MERGE_HEAD exists).\nPlease, commit your changes before you merge.\n", status: 128}, nil
	}
	if len(pos) == 0 {
		if up := r.Upstream[r.Head]; up != "" {
			pos = []string{up}
		} else {
			return outcome{err: "fatal: No remote for the current branch.\n", status: 128}, nil
		}
	}
	name := pos[0]
	if name == "-" {
		name = r.gitPreviousBranch()
	}
	other := r.resolve(name)
	if other == nil {
		return outcome{err: "merge: " + name + " - not something we can merge\n", status: 1}, nil
	}
	head := r.headCommit()
	if head == nil {
		return outcome{err: "fatal: no commits on " + r.Head + " yet\n", status: 128}, nil
	}
	if r.ancestors(head.ID)[other.ID] {
		return outcome{out: "Already up to date.\n"}, nil
	}
	if verb == "merge" {
		verb = "merge " + name
	}
	msg := firstNonEmpty(flags["m"], flags["message"])
	if msg == "" {
		switch {
		case r.Branches[name] != "":
			msg = "Merge branch '" + name + "'"
		case r.Tracking[name] != "":
			msg = "Merge remote-tracking branch '" + name + "'"
		case r.Tags[name] != "":
			msg = "Merge tag '" + name + "'"
		default:
			msg = "Merge commit '" + name + "'"
		}
		if r.Head != "main" && r.Head != "master" && !r.detached() {
			msg += " into " + r.Head
		}
	}
	ff := r.ancestors(other.ID)[head.ID]
	if ff && flags["no-ff"] != "true" && flags["squash"] != "true" {
		if hit := s.gitOverwritten(r, head.Tree, other.Tree); len(hit) > 0 {
			return outcome{err: "error: Your local changes to the following files would be overwritten by merge:\n\t" + strings.Join(hit, "\n\t") + "\nPlease commit your changes or stash them before you merge.\nAborting\n", status: 1}, nil
		}
		rows := gitTreeStat(g, head.Tree, other.Tree)
		if err := s.checkoutTree(g, r, other.Tree); err != nil {
			return outcome{err: err.Error() + "\n", status: 1}, nil
		}
		s.gitMoveHead(r, other.ID, verb+": Fast-forward")
		return outcome{out: fmt.Sprintf("Updating %s..%s\nFast-forward\n", head.ID[:7], other.ID[:7]) + gitStatTable(rows)}, nil
	}
	if flags["ff-only"] == "true" {
		return outcome{err: "fatal: Not possible to fast-forward, aborting.\n", status: 128}, nil
	}
	base := map[string]string{}
	if c := r.Commits[r.mergeBase(head.ID, other.ID)]; c != nil {
		base = c.Tree
	}
	res := g.gitMergeTrees(base, head.Tree, other.Tree, "HEAD", name)
	if hit := s.gitOverwritten(r, head.Tree, res.tree); len(hit) > 0 {
		return outcome{err: "error: Your local changes to the following files would be overwritten by merge:\n\t" + strings.Join(hit, "\n\t") + "\nPlease commit your changes or stash them before you merge.\nAborting\n", status: 1}, nil
	}
	s.gitApplyMerge(g, r, head.Tree, res)
	if flags["squash"] == "true" {
		r.Conflicts = res.conflicts
		out := res.notes + "Squash commit -- not updating HEAD\n"
		if len(res.conflicts) > 0 {
			return outcome{out: out + "Automatic merge failed; fix conflicts and then commit the result.\n", status: 1}, nil
		}
		return outcome{out: out + "Automatic merge went well; stopped before committing as requested\n"}, nil
	}
	r.Merging, r.MergeMsg = other.ID, msg
	if len(res.conflicts) > 0 {
		return outcome{out: res.notes + "Automatic merge failed; fix conflicts and then commit the result.\n", status: 1}, nil
	}
	if flags["no-commit"] == "true" {
		return outcome{out: res.notes + "Automatic merge went well; stopped before committing as requested\n"}, nil
	}
	c := s.gitNewCommit(g, r, msg, s.gitAuthor(r), []string{head.ID, other.ID}, r.Index)
	s.gitMoveHead(r, c.ID, verb+": Merge made by the 'ort' strategy.")
	r.Merging, r.MergeMsg = "", ""
	return outcome{out: res.notes + "Merge made by the 'ort' strategy.\n" + gitStatTable(gitTreeStat(g, head.Tree, c.Tree))}, nil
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
		if flags["p"] == "true" || flags["patch"] == "true" {
			var b strings.Builder
			for _, row := range gitTreeStat(g, base, st.Tree) {
				b.WriteString(unified(row.path, g.Blobs[base[row.path]], g.Blobs[st.Tree[row.path]], base[row.path], st.Tree[row.path], false))
			}
			return outcome{out: b.String()}, nil
		}
		return outcome{out: gitStatTable(gitTreeStat(g, base, st.Tree))}, nil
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
	flags, pos := gitFlags(args)
	remote := "origin"
	if len(pos) > 0 {
		remote = pos[0]
	}
	remotes := []string{remote}
	if flags["all"] == "true" {
		remotes = sortedKeys(r.Remotes)
	}
	if r.Tracking == nil {
		r.Tracking = map[string]string{}
	}
	var b strings.Builder
	for _, remote := range remotes {
		url := r.Remotes[remote]
		if url == "" {
			return outcome{err: "fatal: '" + remote + "' does not appear to be a git repository\nfatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.\n", status: 128}, nil
		}
		srv := g.Servers[url]
		header := func() {
			if b.Len() == 0 {
				b.WriteString("From " + url + "\n")
			}
		}
		for cid, c := range srv.Commits {
			r.Commits[cid] = c
		}
		for _, branch := range sortedKeys(srv.Branches) {
			id := srv.Branches[branch]
			old := r.Tracking[remote+"/"+branch]
			if old != id {
				header()
				switch {
				case old == "":
					fmt.Fprintf(&b, " * [new branch]      %-10s -> %s/%s\n", branch, remote, branch)
				case r.ancestors(id)[old]:
					fmt.Fprintf(&b, "   %s..%s  %-10s -> %s/%s\n", old[:7], id[:7], branch, remote, branch)
				default:
					fmt.Fprintf(&b, " + %s...%s %-10s -> %s/%s  (forced update)\n", old[:7], id[:7], branch, remote, branch)
				}
			}
			r.Tracking[remote+"/"+branch] = id
		}
		if flags["prune"] == "true" || flags["p"] == "true" {
			for _, name := range sortedKeys(r.Tracking) {
				if rest, ok := strings.CutPrefix(name, remote+"/"); ok && srv.Branches[rest] == "" {
					header()
					fmt.Fprintf(&b, " - [deleted]         (none)     -> %s\n", name)
					delete(r.Tracking, name)
				}
			}
		}
		for _, tag := range sortedKeys(srv.Tags) {
			if _, have := r.Tags[tag]; have {
				continue
			}
			header()
			fmt.Fprintf(&b, " * [new tag]         %-10s -> %s\n", tag, tag)
			if r.Tags == nil {
				r.Tags = map[string]string{}
			}
			r.Tags[tag] = srv.Tags[tag]
			if t := srv.TagInfo[tag]; t != nil {
				if r.TagInfo == nil {
					r.TagInfo = map[string]*GitTag{}
				}
				r.TagInfo[tag] = t
			}
		}
	}
	if quiet || flags["q"] == "true" || flags["quiet"] == "true" {
		return outcome{}, nil
	}
	return outcome{err: b.String()}, nil
}

func (s *Shell) gitPull(w *World, g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	remote, branch := "origin", r.Head
	if up := r.Upstream[r.Head]; up != "" {
		remote, branch, _ = strings.Cut(up, "/")
	} else if len(pos) < 2 && r.Remotes["origin"] != "" && len(pos) == 0 {
		return outcome{err: "There is no tracking information for the current branch.\nPlease specify which branch you want to merge with.\nSee git-pull(1) for details.\n\n    git pull <remote> <branch>\n\nIf you wish to set tracking information for this branch you can do so with:\n\n    git branch --set-upstream-to=origin/<branch> " + r.Head + "\n\n", status: 1}, nil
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
	if flags["rebase"] == "true" || flags["r"] == "true" || firstNonEmpty(r.Config["pull.rebase"], g.Global["pull.rebase"]) == "true" {
		m, _ := s.gitRebase(g, r, []string{remote + "/" + branch})
		m.err = f.err + m.err
		return m, nil
	}
	mergeArgs := []string{remote + "/" + branch, "-m", "Merge branch '" + branch + "' of " + r.Remotes[remote]}
	if flags["ff-only"] == "true" || firstNonEmpty(r.Config["pull.ff"], g.Global["pull.ff"]) == "only" {
		mergeArgs = append(mergeArgs, "--ff-only")
	}
	if flags["no-ff"] == "true" {
		mergeArgs = append(mergeArgs, "--no-ff")
	}
	m, _ := s.gitMergeAs(w, g, r, mergeArgs, "pull")
	if m.status == 128 && strings.Contains(m.err, "Not possible to fast-forward") {
		m.err = "hint: Diverging branches can't be fast-forwarded, you need to either:\nhint:\nhint: \tgit merge --no-ff\nhint:\nhint: or:\nhint:\nhint: \tgit rebase\nhint:\n" + m.err
	}
	m.err = f.err + m.err
	return m, nil
}

func (s *Shell) gitPush(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	remote, branch := "origin", r.Head
	tagsOnly := flags["tags"] == "true"
	if up := r.Upstream[r.Head]; up != "" && len(pos) == 0 {
		remote, branch, _ = strings.Cut(up, "/")
	} else if len(pos) == 0 && !tagsOnly {
		return outcome{err: "fatal: The current branch " + r.Head + " has no upstream branch.\nTo push the current branch and set the remote as upstream, use\n\n    git push --set-upstream origin " + r.Head + "\n\nTo have this happen automatically for branches without a tracking\nupstream, see 'push.autoSetupRemote' in 'git help config'.\n\n", status: 128}, nil
	}
	if len(pos) > 0 {
		remote = pos[0]
	}
	url := r.Remotes[remote]
	if url == "" {
		return outcome{err: "fatal: '" + remote + "' does not appear to be a git repository\nfatal: Could not read from remote repository.\n\nPlease make sure you have the correct access rights\nand the repository exists.\n", status: 128}, nil
	}
	srv := g.Servers[url]
	var b strings.Builder
	b.WriteString("To " + url + "\n")
	pushTag := func(tag string) {
		if srv.Tags == nil {
			srv.Tags = map[string]string{}
		}
		if srv.Tags[tag] == r.Tags[tag] {
			return
		}
		for id := range r.ancestors(r.Tags[tag]) {
			srv.Commits[id] = r.Commits[id]
		}
		srv.Tags[tag] = r.Tags[tag]
		if t := r.TagInfo[tag]; t != nil {
			if srv.TagInfo == nil {
				srv.TagInfo = map[string]*GitTag{}
			}
			srv.TagInfo[tag] = t
		}
		fmt.Fprintf(&b, " * [new tag]         %s -> %s\n", tag, tag)
	}
	if tagsOnly {
		before := b.Len()
		for _, tag := range sortedKeys(r.Tags) {
			pushTag(tag)
		}
		if b.Len() == before {
			return outcome{err: "Everything up-to-date\n"}, nil
		}
		return outcome{err: b.String()}, nil
	}
	refs := []string{branch}
	if len(pos) > 1 {
		refs = pos[1:]
	}
	status := 0
	pushed := false
	for _, ref := range refs {
		src, dst, colon := strings.Cut(ref, ":")
		if !colon {
			dst = src
		}
		if src == "HEAD" && !colon {
			dst = r.Head
		}
		if _, isTag := r.Tags[src]; isTag && r.Branches[src] == "" {
			pushTag(src)
			pushed = true
			continue
		}
		if src == "" {
			// git push origin :branch deletes it
			if _, ok := srv.Branches[dst]; !ok {
				return outcome{err: "error: unable to delete '" + dst + "': remote ref does not exist\nerror: failed to push some refs to '" + url + "'\n", status: 1}, nil
			}
			delete(srv.Branches, dst)
			delete(r.Tracking, remote+"/"+dst)
			fmt.Fprintf(&b, " - [deleted]         %s\n", dst)
			pushed = true
			continue
		}
		local := r.Branches[src]
		if src == "HEAD" {
			local = r.headCommit().ID
		}
		if c := r.resolve(src); local == "" && c != nil {
			local = c.ID
		}
		if local == "" {
			return outcome{err: "error: src refspec " + src + " does not match any\nerror: failed to push some refs to '" + url + "'\n", status: 1}, nil
		}
		if flags["delete"] == "true" || flags["d"] == "true" {
			delete(srv.Branches, src)
			delete(r.Tracking, remote+"/"+src)
			fmt.Fprintf(&b, " - [deleted]         %s\n", src)
			pushed = true
			continue
		}
		old := srv.Branches[dst]
		force := flags["force"] == "true" || flags["f"] == "true" || flags["force-with-lease"] != ""
		if old != "" && !r.ancestors(local)[old] && !force {
			hint := "hint: Updates were rejected because the remote contains work that you do not\nhint: have locally. This is usually caused by another repository pushing to\nhint: the same ref. If you want to integrate the remote changes, use\nhint: 'git pull' before pushing again.\nhint: See the 'Note about fast-forwards' in 'git push --help' for details.\n"
			reason := "fetch first"
			if r.Commits[old] != nil {
				reason = "non-fast-forward"
				hint = "hint: Updates were rejected because the tip of your current branch is behind\nhint: its remote counterpart. If you want to integrate the remote changes,\nhint: use 'git pull' before pushing again.\nhint: See the 'Note about fast-forwards' in 'git push --help' for details.\n"
			}
			fmt.Fprintf(&b, " ! [rejected]        %s -> %s (%s)\nerror: failed to push some refs to '%s'\n%s", src, dst, reason, url, hint)
			status = 1
			continue
		}
		for id := range r.ancestors(local) {
			srv.Commits[id] = r.Commits[id]
		}
		srv.Branches[dst] = local
		if r.Tracking == nil {
			r.Tracking = map[string]string{}
		}
		r.Tracking[remote+"/"+dst] = local
		switch {
		case old == "":
			fmt.Fprintf(&b, " * [new branch]      %s -> %s\n", src, dst)
		case old == local:
			continue
		case !r.ancestors(local)[old]:
			fmt.Fprintf(&b, " + %s...%s %s -> %s (forced update)\n", old[:7], local[:7], src, dst)
		default:
			fmt.Fprintf(&b, "   %s..%s  %s -> %s\n", old[:7], local[:7], src, dst)
		}
		pushed = true
		if flags["u"] == "true" || flags["set-upstream"] == "true" {
			if r.Upstream == nil {
				r.Upstream = map[string]string{}
			}
			r.Upstream[src] = remote + "/" + dst
			b.WriteString("branch '" + src + "' set up to track '" + remote + "/" + dst + "'.\n")
		}
	}
	if flags["follow-tags"] == "true" {
		for _, tag := range sortedKeys(r.TagInfo) {
			pushTag(tag)
			pushed = true
		}
	}
	if !pushed && status == 0 {
		return outcome{err: "Everything up-to-date\n"}, nil
	}
	return outcome{err: b.String(), status: status}, nil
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
		r.gitRecord(id, "clone: from "+url)
	}
	s.state.Cwd = old
	return outcome{err: "Cloning into '" + dir + "'...\ndone.\n"}, nil
}

func (s *Shell) gitReset(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	revs, paths := gitPathsAfterDash(flags, pos)
	rev := "HEAD"
	if len(revs) > 0 {
		rev = revs[0]
	}
	target := r.resolve(rev)
	if target == nil && len(revs) > 0 && len(paths) == 0 && s.gitIsPath(r, revs[0]) {
		// git reset PATH unstages it
		return s.gitRestore(g, r, append([]string{"--staged"}, revs...))
	}
	if len(revs) > 1 && target != nil && len(paths) == 0 {
		paths = revs[1:]
	}
	if len(paths) > 0 {
		// git reset [REV] [--] PATH: the index entry comes back from REV
		restore := []string{"--staged"}
		if target != nil && rev != "HEAD" {
			restore = append(restore, "--source="+target.ID)
		}
		if o, _ := s.gitRestore(g, r, append(restore, paths...)); o.status != 0 {
			return o, nil
		}
		if flags["q"] == "true" || flags["quiet"] == "true" {
			return outcome{}, nil
		}
		return outcome{out: s.gitUnstagedAfterReset(g, r)}, nil
	}
	if target == nil {
		if r.headCommit() == nil {
			r.Index = map[string]string{}
			return outcome{}, nil
		}
		return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\nUse '--' to separate paths from revisions, like this:\n'git <command> [<revision>...] -- [<file>...]'\n", status: 128}, nil
	}
	s.gitMoveHead(r, target.ID, "reset: moving to "+rev)
	switch {
	case flags["soft"] == "true":
		r.Merging, r.MergeMsg = "", ""
	case flags["hard"] == "true" || flags["merge"] == "true" || flags["keep"] == "true":
		s.gitHardReset(g, r, target.Tree)
		if flags["q"] == "true" {
			return outcome{}, nil
		}
		return outcome{out: "HEAD is now at " + target.ID[:7] + " " + gitSubject(target.Message) + "\n"}, nil
	default:
		r.Index = map[string]string{}
		for p, h := range target.Tree {
			r.Index[p] = h
		}
		r.Conflicts, r.Merging, r.MergeMsg = nil, "", ""
		if flags["q"] != "true" {
			return outcome{out: s.gitUnstagedAfterReset(g, r)}, nil
		}
	}
	return outcome{}, nil
}

// gitUnstagedAfterReset is the list a mixed reset prints.
func (s *Shell) gitUnstagedAfterReset(g *GitWorld, r *GitRepo) string {
	ch := s.changes(r)
	if len(ch.unstaged) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Unstaged changes after reset:\n")
	for _, p := range sortedKeys(ch.unstaged) {
		letter := "M"
		if ch.unstaged[p] == "deleted" {
			letter = "D"
		}
		b.WriteString(letter + "\t" + p + "\n")
	}
	return b.String()
}

// gitDate is git's default date format; helm prints its times the same way.
func gitDate(t float64) string {
	return time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Add(time.Duration(t) * time.Second).Format("Mon Jan 2 15:04:05 2006 -0700")
}
