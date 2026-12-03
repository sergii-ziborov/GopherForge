package main

// Writing history: the line-level three-way merge that merge, rebase,
// cherry-pick and revert share, and the sequencer that replays commits one
// at a time and stops on a conflict until --continue, --skip or --abort.
import (
	"fmt"
	"sort"
	"strings"
)

// GitSequence is a rebase, cherry-pick or revert in progress.
type GitSequence struct {
	Op       string   `json:"op"`             // rebase, cherry-pick, revert
	Todo     []string `json:"todo,omitempty"` // commits still to apply, in order
	Done     []string `json:"done,omitempty"`
	Current  string   `json:"current,omitempty"` // stopped here
	Message  string   `json:"message,omitempty"` // the message its commit gets
	Author   string   `json:"author,omitempty"`
	Onto     string   `json:"onto,omitempty"`
	Upstream string   `json:"upstream,omitempty"` // what the user rebased onto, for messages
	Branch   string   `json:"branch,omitempty"`   // rebase: the branch moved at the end
	Orig     string   `json:"orig"`               // HEAD before the operation
	OrigHead string   `json:"origHead"`           // the branch (or commit) HEAD named
	Mark     bool     `json:"mark,omitempty"`     // cherry-pick -x
	Mainline int      `json:"mainline,omitempty"` // -m N
	NoCommit bool     `json:"noCommit,omitempty"`
}

// ---- three-way merge

// gitMatch maps each base line kept in side to its position there.
func gitMatch(base, side []string) []int {
	m := make([]int, len(base))
	for i := range m {
		m[i] = -1
	}
	for _, op := range diffOps(base, side) {
		if op.kind == '=' {
			m[op.i] = op.j
		}
	}
	return m
}

func gitSameLines(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// gitMerge3 merges two edits of base line by line (diff3). Regions only one
// side changed take that side; regions both changed the same way merge;
// anything else becomes a conflict hunk with git's markers, after moving
// lines both sides share out of it.
func gitMerge3(base, ours, theirs []string, oursLabel, theirsLabel string) ([]string, bool) {
	ma, mb := gitMatch(base, ours), gitMatch(base, theirs)
	var out []string
	conflict := false
	i, ja, jb := 0, 0, 0
	for i < len(base) || ja < len(ours) || jb < len(theirs) {
		if i < len(base) && ma[i] == ja && mb[i] == jb {
			out = append(out, base[i])
			i, ja, jb = i+1, ja+1, jb+1
			continue
		}
		k := i
		for k < len(base) && (ma[k] < ja || mb[k] < jb) {
			k++
		}
		ea, eb := len(ours), len(theirs)
		if k < len(base) {
			ea, eb = ma[k], mb[k]
		}
		o, a, b := base[i:k], ours[ja:ea], theirs[jb:eb]
		switch {
		case gitSameLines(a, b):
			out = append(out, a...)
		case gitSameLines(o, a):
			out = append(out, b...)
		case gitSameLines(o, b):
			out = append(out, a...)
		default:
			pre := 0
			for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
				pre++
			}
			suf := 0
			for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
				suf++
			}
			out = append(out, a[:pre]...)
			out = append(out, "<<<<<<< "+oursLabel)
			out = append(out, a[pre:len(a)-suf]...)
			out = append(out, "=======")
			out = append(out, b[pre:len(b)-suf]...)
			out = append(out, ">>>>>>> "+theirsLabel)
			out = append(out, a[len(a)-suf:]...)
			conflict = true
		}
		i, ja, jb = k, ea, eb
	}
	return out, conflict
}

type gitMergeResult struct {
	tree      map[string]string // the merged files; a conflicted path holds its markers
	conflicts []string
	kinds     map[string]string // how git status names each conflict
	notes     string            // Auto-merging and CONFLICT lines
}

// gitMergeTrees merges two trees against their common base, file by file
// and, where both sides edited a file, line by line.
func (g *GitWorld) gitMergeTrees(base, ours, theirs map[string]string, oursLabel, theirsLabel string) gitMergeResult {
	res := gitMergeResult{tree: map[string]string{}, kinds: map[string]string{}}
	var notes strings.Builder
	paths := unionKeys(unionKeys2(ours, theirs), base)
	for _, p := range sortedKeys(paths) {
		o, a, b := base[p], ours[p], theirs[p]
		switch {
		case a == b:
			if a != "" {
				res.tree[p] = a
			}
		case a == o:
			if b != "" {
				res.tree[p] = b
			}
		case b == o:
			if a != "" {
				res.tree[p] = a
			}
		case a == "":
			fmt.Fprintf(&notes, "CONFLICT (modify/delete): %s deleted in %s and modified in %s.  Version %s of %s left in tree.\n", p, oursLabel, theirsLabel, theirsLabel, p)
			res.tree[p], res.conflicts, res.kinds[p] = b, append(res.conflicts, p), "deleted by us"
		case b == "":
			fmt.Fprintf(&notes, "CONFLICT (modify/delete): %s deleted in %s and modified in %s.  Version %s of %s left in tree.\n", p, theirsLabel, oursLabel, oursLabel, p)
			res.tree[p], res.conflicts, res.kinds[p] = a, append(res.conflicts, p), "deleted by them"
		default:
			fmt.Fprintf(&notes, "Auto-merging %s\n", p)
			merged, conflict := gitMerge3(splitLines(g.Blobs[o]), splitLines(g.Blobs[a]), splitLines(g.Blobs[b]), oursLabel, theirsLabel)
			res.tree[p] = g.blob(joinLines(merged))
			if conflict {
				kind := "content"
				res.kinds[p] = "both modified"
				if o == "" {
					kind, res.kinds[p] = "add/add", "both added"
				}
				fmt.Fprintf(&notes, "CONFLICT (%s): Merge conflict in %s\n", kind, p)
				res.conflicts = append(res.conflicts, p)
			}
		}
	}
	res.notes = notes.String()
	return res
}

// gitApplyMerge writes a merge result over the work tree and the index.
// Conflicted files get their markers in the work tree and stay unmerged.
func (s *Shell) gitApplyMerge(g *GitWorld, r *GitRepo, from map[string]string, res gitMergeResult) {
	for _, p := range sortedKeys(res.tree) {
		h := res.tree[p]
		s.ensureDirs(r.Root + "/" + p)
		_ = s.store(r.Root+"/"+p, g.Blobs[h])
		if !contains(res.conflicts, p) {
			r.Index[p] = h
		}
	}
	for p := range from {
		if _, ok := res.tree[p]; !ok {
			delete(s.state.Files, r.Root+"/"+p)
			delete(r.Index, p)
		}
	}
	r.Conflicts = res.conflicts
	r.ConflictKinds = nil
	for _, p := range res.conflicts {
		if res.kinds[p] != "both modified" {
			if r.ConflictKinds == nil {
				r.ConflictKinds = map[string]string{}
			}
			r.ConflictKinds[p] = res.kinds[p]
		}
	}
}

// gitOverwritten lists local changes a merge result would overwrite.
func (s *Shell) gitOverwritten(r *GitRepo, head, result map[string]string) []string {
	ch := s.changes(r)
	var hit []string
	for p := range unionKeys(ch.staged, ch.unstaged) {
		if head[p] != result[p] {
			hit = append(hit, p)
		}
	}
	for p := range ch.untracked {
		if _, ok := result[p]; ok && head[p] == "" {
			hit = append(hit, p)
		}
	}
	sort.Strings(hit)
	return hit
}

// ---- committing

// gitNewCommit stores a commit; the caller moves HEAD.
func (s *Shell) gitNewCommit(g *GitWorld, r *GitRepo, msg, author string, parents []string, tree map[string]string) *GitCommit {
	g.Serial++
	copied := map[string]string{}
	for k, v := range tree {
		copied[k] = v
	}
	id := hashOf("commit", msg, strings.Join(parents, ","), fmt.Sprint(copied), fmt.Sprint(g.Serial))[:40]
	c := &GitCommit{ID: id, Parents: parents, Message: msg, Author: author, Time: s.sim.Clock + float64(g.Serial), Tree: copied}
	r.Commits[id] = c
	return c
}

// gitMoveHead points HEAD (its branch, or HEAD itself when detached) at id
// and records the move in the reflog.
func (s *Shell) gitMoveHead(r *GitRepo, id, reflog string) {
	if r.detached() {
		r.Head = id
	} else {
		r.Branches[r.Head] = id
	}
	s.writeHead(r)
	r.gitRecord(id, reflog)
}

// gitRenames pairs deleted and added paths with identical content.
func gitRenames(a, b map[string]string) map[string]string {
	renamed := map[string]string{} // new -> old
	used := map[string]bool{}
	for _, np := range sortedKeys(b) {
		if _, existed := a[np]; existed {
			continue
		}
		for _, op := range sortedKeys(a) {
			if _, kept := b[op]; !kept && !used[op] && a[op] == b[np] {
				renamed[np], used[op] = op, true
				break
			}
		}
	}
	return renamed
}

// gitSummary is what git commit prints: "[branch id] subject" and the stat.
func (s *Shell) gitSummary(g *GitWorld, r *GitRepo, c *GitCommit, showDate bool) string {
	root := ""
	if len(c.Parents) == 0 {
		root = " (root-commit)"
	}
	var b strings.Builder
	label := r.Head
	if r.detached() {
		label = "detached HEAD"
	}
	fmt.Fprintf(&b, "[%s%s %s] %s\n", label, root, c.ID[:7], gitSubject(c.Message))
	if showDate {
		b.WriteString(" Date: " + s.gitWhen(c.Time, "") + "\n")
	}
	prev := parentTree(r, c.Parents)
	renamed := gitRenames(prev, c.Tree)
	files, ins, del := 0, 0, 0
	for p := range unionKeys(prev, c.Tree) {
		if prev[p] == c.Tree[p] || renamed[p] != "" {
			continue
		}
		if _, gone := c.Tree[p]; !gone && contains(mapValues(renamed), p) {
			continue
		}
		files++
		i, d := lineChanges(g.Blobs[prev[p]], g.Blobs[c.Tree[p]])
		ins, del = ins+i, del+d
	}
	files += len(renamed)
	if len(c.Parents) > 1 || files == 0 {
		return b.String() // git prints no diffstat for a merge or an empty commit
	}
	b.WriteString(gitStatSummary(files, ins, del) + "\n")
	for _, p := range sortedKeys(c.Tree) {
		if old := renamed[p]; old != "" {
			b.WriteString(" rename " + old + " => " + p + " (100%)\n")
		} else if _, ok := prev[p]; !ok {
			b.WriteString(" create mode 100644 " + p + "\n")
		}
	}
	for _, p := range sortedKeys(prev) {
		if _, ok := c.Tree[p]; !ok && !contains(mapValues(renamed), p) {
			b.WriteString(" delete mode 100644 " + p + "\n")
		}
	}
	return b.String()
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// ---- rebase, cherry-pick, revert

func gitPickLabel(c *GitCommit) string { return c.ID[:7] + " (" + gitSubject(c.Message) + ")" }

// gitChangeSet identifies what a commit changes, to drop commits a rebase
// finds already upstream.
func gitChangeSet(r *GitRepo, c *GitCommit) string {
	prev := parentTree(r, c.Parents)
	var parts []string
	for _, p := range sortedKeys(unionKeys(prev, c.Tree)) {
		if prev[p] != c.Tree[p] {
			parts = append(parts, p+":"+prev[p]+">"+c.Tree[p])
		}
	}
	return strings.Join(parts, ";")
}

func (s *Shell) gitDirtyForRebase(r *GitRepo) string {
	ch := s.changes(r)
	unstaged := 0
	for p := range ch.unstaged {
		if !contains(r.Conflicts, p) {
			unstaged++
		}
	}
	switch {
	case unstaged > 0:
		return "error: cannot rebase: You have unstaged changes.\nerror: Please commit or stash them.\n"
	case len(ch.staged) > 0:
		return "error: cannot rebase: Your index contains uncommitted changes.\nerror: Please commit or stash them.\n"
	}
	return ""
}

func (s *Shell) gitRebase(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "onto", "s", "strategy", "X", "x", "exec")
	if flags["i"] == "true" || flags["interactive"] == "true" {
		return outcome{err: "error: git rebase -i edits a todo list in an editor, and the lab has none.\n(lab: reshape history with git rebase UPSTREAM, git cherry-pick, git commit --amend,\n git reset --soft HEAD~N then one commit, or git revert)\n", status: 1}, nil
	}
	seq := r.Seq
	for _, verb := range []string{"continue", "abort", "skip", "quit", "edit-todo", "show-current-patch"} {
		if flags[verb] != "true" {
			continue
		}
		if seq == nil || seq.Op != "rebase" {
			return outcome{err: "fatal: No rebase in progress?\n", status: 128}, nil
		}
		switch verb {
		case "abort":
			s.gitHardReset(g, r, r.Commits[seq.Orig].Tree)
			r.Head = seq.OrigHead
			s.writeHead(r)
			r.gitRecord(seq.Orig, "rebase (abort): returning to refs/heads/"+seq.Branch)
			r.Seq, r.Conflicts = nil, nil
			return outcome{}, nil
		case "quit":
			r.Seq, r.Conflicts = nil, nil
			return outcome{}, nil
		case "skip":
			s.gitHardReset(g, r, r.headTree())
			seq.Current = ""
		case "continue":
			if len(r.Conflicts) > 0 {
				return outcome{err: "error: you must edit all merge conflicts and then\nmark them as resolved using git add\n", status: 1}, nil
			}
			if seq.Current != "" {
				if ch := s.changes(r); len(ch.staged) > 0 {
					c := s.gitNewCommit(g, r, seq.Message, seq.Author, []string{r.headCommit().ID}, r.Index)
					s.gitMoveHead(r, c.ID, "rebase (continue): "+gitSubject(c.Message))
				}
				seq.Done = append(seq.Done, seq.Current)
				seq.Current = ""
			}
		default:
			return failure("error: git rebase --" + verb + " is not simulated in the lab")
		}
		return s.gitRunSequence(g, r)
	}
	if seq != nil {
		return outcome{err: "fatal: It seems that there is already a " + seq.Op + " in progress.\n(use git " + seq.Op + " --continue, --skip or --abort)\n", status: 128}, nil
	}
	if r.Merging != "" {
		return outcome{err: "error: cannot rebase: You have unmerged files.\nerror: Please commit or stash them.\n", status: 1}, nil
	}
	if msg := s.gitDirtyForRebase(r); msg != "" {
		return outcome{err: msg, status: 1}, nil
	}
	upstreamName := ""
	if len(pos) > 0 {
		upstreamName = pos[0]
	} else if up := r.Upstream[r.Head]; up != "" {
		upstreamName = up
	} else if flags["root"] != "true" {
		return outcome{err: "There is no tracking information for the current branch.\nPlease specify which branch you want to rebase against.\nSee git-rebase(1) for details.\n\n    git rebase '<branch>'\n\nIf you wish to set tracking information for this branch you can do so with:\n\n    git branch --set-upstream-to=<remote>/<branch> " + r.Head + "\n\n", status: 1}, nil
	}
	if len(pos) > 1 {
		if o, _ := s.gitSwitch(g, r, "switch", []string{pos[1]}); o.status != 0 {
			return o, nil
		}
	}
	upstream := r.resolve(upstreamName)
	if upstream == nil {
		return outcome{err: "fatal: invalid upstream '" + upstreamName + "'\n", status: 128}, nil
	}
	onto := upstream
	if name := flags["onto"]; name != "" {
		if onto = r.resolve(name); onto == nil {
			return outcome{err: "fatal: Does not point to a valid commit '" + name + "'\n", status: 128}, nil
		}
	}
	head := r.headCommit()
	if head == nil {
		return outcome{err: "fatal: no commits on " + r.Head + " yet\n", status: 128}, nil
	}
	branch := r.Head
	if r.detached() {
		branch = ""
	}
	label := firstNonEmpty(branch, "HEAD")
	if r.mergeBase(head.ID, onto.ID) == onto.ID && onto == upstream {
		return outcome{out: "Current branch " + label + " is up to date.\n"}, nil
	}
	exclude := r.ancestors(upstream.ID)
	upstreamPatches := map[string]bool{}
	base := r.mergeBase(head.ID, upstream.ID)
	for id := range r.ancestors(upstream.ID) {
		if !r.ancestors(base)[id] {
			upstreamPatches[gitChangeSet(r, r.Commits[id])] = true
		}
	}
	var picks []*GitCommit
	var dropped strings.Builder
	for id := range r.ancestors(head.ID) {
		c := r.Commits[id]
		if exclude[id] || c == nil || len(c.Parents) > 1 {
			continue
		}
		picks = append(picks, c)
	}
	sort.Slice(picks, func(i, j int) bool { return picks[i].Time < picks[j].Time })
	r.Seq = &GitSequence{Op: "rebase", Onto: onto.ID, Upstream: upstreamName, Branch: branch, Orig: head.ID, OrigHead: r.Head}
	for _, c := range picks {
		if upstreamPatches[gitChangeSet(r, c)] {
			fmt.Fprintf(&dropped, "dropping %s %s -- patch contents already upstream\n", c.ID, gitSubject(c.Message))
			continue
		}
		r.Seq.Todo = append(r.Seq.Todo, c.ID)
	}
	if err := s.checkoutTree(g, r, onto.Tree); err != nil {
		r.Seq = nil
		return outcome{err: err.Error() + "\n", status: 1}, nil
	}
	r.Head = onto.ID
	s.writeHead(r)
	r.gitRecord(onto.ID, "rebase (start): checkout "+upstreamName)
	o, err := s.gitRunSequence(g, r)
	o.err = dropped.String() + o.err
	return o, err
}

// gitHardReset makes the work tree and index match tree, dropping conflicts.
func (s *Shell) gitHardReset(g *GitWorld, r *GitRepo, tree map[string]string) {
	for p := range r.Index {
		if _, keep := tree[p]; !keep {
			delete(s.state.Files, r.Root+"/"+p)
		}
	}
	for _, p := range r.Conflicts {
		if _, keep := tree[p]; !keep {
			delete(s.state.Files, r.Root+"/"+p)
		}
	}
	r.Index = map[string]string{}
	for p, h := range tree {
		s.ensureDirs(r.Root + "/" + p)
		_ = s.store(r.Root+"/"+p, g.Blobs[h])
		r.Index[p] = h
	}
	r.Conflicts, r.ConflictKinds, r.Merging, r.MergeMsg = nil, nil, "", ""
}

func (s *Shell) gitPickStart(g *GitWorld, r *GitRepo, op string, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "m", "mainline", "s", "strategy", "X")
	seq := r.Seq
	for _, verb := range []string{"continue", "abort", "skip", "quit"} {
		if flags[verb] != "true" {
			continue
		}
		if seq == nil || seq.Op != op {
			return outcome{err: "error: no " + op + " in progress\nfatal: " + op + " failed\n", status: 128}, nil
		}
		switch verb {
		case "abort":
			s.gitHardReset(g, r, r.Commits[seq.Orig].Tree)
			if r.detached() {
				r.Head = seq.Orig
			} else {
				r.Branches[r.Head] = seq.Orig
			}
			s.writeHead(r)
			r.Seq = nil
			return outcome{}, nil
		case "quit":
			r.Seq, r.Conflicts = nil, nil
			return outcome{}, nil
		case "skip":
			s.gitHardReset(g, r, r.headTree())
			seq.Current = ""
		case "continue":
			if len(r.Conflicts) > 0 {
				return outcome{err: "error: Committing is not possible because you have unmerged files.\nhint: Fix them up in the work tree, and then use 'git add/rm <file>'\nhint: as appropriate to mark resolution and make a commit.\nfatal: Exiting because of an unresolved conflict.\n", status: 128}, nil
			}
			out := ""
			if seq.Current != "" {
				c := s.gitNewCommit(g, r, seq.Message, seq.Author, []string{r.headCommit().ID}, r.Index)
				s.gitMoveHead(r, c.ID, op+": "+gitSubject(c.Message))
				out = s.gitSummary(g, r, c, false)
				seq.Done = append(seq.Done, seq.Current)
				seq.Current = ""
			}
			o, err := s.gitRunSequence(g, r)
			o.out = out + o.out
			return o, err
		}
		return s.gitRunSequence(g, r)
	}
	if seq != nil {
		return outcome{err: "error: " + seq.Op + " is already in progress\nhint: try \"git " + seq.Op + " (--continue | --abort | --quit)\"\nfatal: " + op + " failed\n", status: 128}, nil
	}
	if len(pos) == 0 {
		return outcome{err: "usage: git " + op + " [--no-commit] COMMIT...\n", status: 129}, nil
	}
	head := r.headCommit()
	if head == nil {
		return outcome{err: "error: your current branch '" + r.Head + "' does not have any commits yet\nfatal: " + op + " failed\n", status: 128}, nil
	}
	var ids []string
	for _, p := range pos {
		if a, b, ok := strings.Cut(p, ".."); ok {
			left, right := r.resolve(firstNonEmpty(a, "HEAD")), r.resolve(firstNonEmpty(b, "HEAD"))
			if left == nil || right == nil {
				return outcome{err: "fatal: bad revision '" + p + "'\n", status: 128}, nil
			}
			var span []*GitCommit
			stop := r.ancestors(left.ID)
			for id := range r.ancestors(right.ID) {
				if !stop[id] && len(r.Commits[id].Parents) < 2 {
					span = append(span, r.Commits[id])
				}
			}
			sort.Slice(span, func(i, j int) bool { return span[i].Time < span[j].Time })
			if op == "revert" {
				sort.Slice(span, func(i, j int) bool { return span[i].Time > span[j].Time })
			}
			for _, c := range span {
				ids = append(ids, c.ID)
			}
			continue
		}
		c := r.resolve(p)
		if c == nil {
			return outcome{err: "fatal: bad revision '" + p + "'\n", status: 128}, nil
		}
		ids = append(ids, c.ID)
	}
	mainline := asInt(firstNonEmpty(flags["m"], flags["mainline"]), 0)
	for _, id := range ids {
		c := r.Commits[id]
		if len(c.Parents) > 1 && mainline == 0 {
			return outcome{err: "error: commit " + c.ID + " is a merge but no -m option was given.\nfatal: " + op + " failed\n", status: 128}, nil
		}
		if len(c.Parents) < 2 && mainline > 0 {
			return outcome{err: "error: mainline was specified but commit " + c.ID + " is not a merge.\nfatal: " + op + " failed\n", status: 128}, nil
		}
		if op == "revert" && len(c.Parents) == 0 {
			// reverting the root commit removes everything it added
			continue
		}
	}
	r.Seq = &GitSequence{Op: op, Todo: ids, Orig: head.ID, OrigHead: r.Head, Mark: flags["x"] == "true", Mainline: mainline, NoCommit: flags["n"] == "true" || flags["no-commit"] == "true"}
	return s.gitRunSequence(g, r)
}

// gitRunSequence applies the remaining commits of a rebase, cherry-pick or
// revert, and stops at the first conflict.
func (s *Shell) gitRunSequence(g *GitWorld, r *GitRepo) (outcome, error) {
	seq := r.Seq
	var out, errs strings.Builder
	for len(seq.Todo) > 0 {
		id := seq.Todo[0]
		seq.Todo = seq.Todo[1:]
		c := r.Commits[id]
		head := r.headCommit()
		var base, theirs map[string]string
		theirsLabel := gitPickLabel(c)
		parent := map[string]string{}
		if len(c.Parents) > 0 {
			idx := max(seq.Mainline-1, 0)
			if idx < len(c.Parents) && r.Commits[c.Parents[idx]] != nil {
				parent = r.Commits[c.Parents[idx]].Tree
			}
		}
		msg, author := c.Message, c.Author
		switch seq.Op {
		case "revert":
			base, theirs = c.Tree, parent
			theirsLabel = "parent of " + theirsLabel
			msg = "Revert \"" + gitSubject(c.Message) + "\"\n\nThis reverts commit " + c.ID + "."
			if seq.Mainline > 0 {
				msg = strings.TrimSuffix(msg, ".") + ", reversing\nchanges made to " + c.Parents[seq.Mainline-1] + "."
			}
			author = s.gitAuthor(r)
		default:
			base, theirs = parent, c.Tree
			if seq.Mark {
				msg = strings.TrimRight(msg, "\n") + "\n\n(cherry picked from commit " + c.ID + ")"
			}
		}
		if seq.Op != "rebase" {
			if hit := s.gitOverwritten(r, head.Tree, g.gitMergeTrees(base, head.Tree, theirs, "HEAD", theirsLabel).tree); len(hit) > 0 {
				r.Seq = nil
				return outcome{out: out.String(), err: errs.String() + "error: your local changes would be overwritten by " + seq.Op + ".\nhint: commit your changes or stash them to proceed.\nfatal: " + seq.Op + " failed\n", status: 128}, nil
			}
		}
		res := g.gitMergeTrees(base, head.Tree, theirs, "HEAD", theirsLabel)
		s.gitApplyMerge(g, r, head.Tree, res)
		seq.Message, seq.Author = msg, author
		if len(res.conflicts) > 0 {
			seq.Current = id
			out.WriteString(res.notes)
			verb := map[string]string{"revert": "revert"}[seq.Op]
			if verb == "" {
				verb = "apply"
			}
			fmt.Fprintf(&errs, "error: could not %s %s... %s\n", verb, c.ID[:7], gitSubject(c.Message))
			if seq.Op == "rebase" {
				errs.WriteString("hint: Resolve all conflicts manually, mark them as resolved with\nhint: \"git add/rm <conflicted_files>\", then run \"git rebase --continue\".\nhint: You can instead skip this commit: run \"git rebase --skip\".\nhint: To abort and get back to the state before \"git rebase\", run \"git rebase --abort\".\n")
				fmt.Fprintf(&errs, "Could not apply %s... %s\n", c.ID[:7], gitSubject(c.Message))
			} else {
				fmt.Fprintf(&errs, "hint: After resolving the conflicts, mark them with\nhint: \"git add/rm <pathspec>\", then run\nhint: \"git %s --continue\".\nhint: You can instead skip this commit with \"git %s --skip\".\nhint: To abort and get back to the state before \"git %s\",\nhint: run \"git %s --abort\".\n", seq.Op, seq.Op, seq.Op, seq.Op)
			}
			return outcome{out: out.String(), err: errs.String(), status: 1}, nil
		}
		if seq.NoCommit {
			continue
		}
		if equalTrees(r.Index, head.Tree) {
			if seq.Op == "rebase" {
				fmt.Fprintf(&errs, "dropping %s %s -- patch contents already upstream\n", c.ID, gitSubject(c.Message))
				continue
			}
			seq.Current = id
			status, _ := s.gitStatus(g, r, nil)
			return outcome{out: out.String() + status.out, err: errs.String() + "The previous " + seq.Op + " is now empty, possibly due to conflict resolution.\nIf you wish to commit it anyway, use:\n\n    git commit --allow-empty\n\nOtherwise, please use 'git " + seq.Op + " --skip'\n", status: 1}, nil
		}
		nc := s.gitNewCommit(g, r, msg, author, []string{head.ID}, r.Index)
		reflog := seq.Op + ": " + gitSubject(msg)
		if seq.Op == "rebase" {
			reflog = "rebase (pick): " + gitSubject(msg)
		}
		s.gitMoveHead(r, nc.ID, reflog)
		seq.Done = append(seq.Done, id)
		if seq.Op != "rebase" {
			out.WriteString(s.gitSummary(g, r, nc, seq.Op == "cherry-pick"))
		}
	}
	if seq.Op == "rebase" {
		head := r.headCommit()
		if seq.Branch != "" {
			r.Branches[seq.Branch] = head.ID
			r.Head = seq.Branch
			s.writeHead(r)
			r.gitRecord(head.ID, "rebase (finish): returning to refs/heads/"+seq.Branch)
			errs.WriteString("Successfully rebased and updated refs/heads/" + seq.Branch + ".\n")
		} else {
			errs.WriteString("Successfully rebased and updated detached HEAD.\n")
		}
	}
	r.Seq = nil
	return outcome{out: out.String(), err: errs.String()}, nil
}

func equalTrees(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// gitSequenceStatus is the part of git status that explains a stopped
// rebase, cherry-pick or revert.
func (r *GitRepo) gitSequenceStatus() string {
	seq := r.Seq
	if seq == nil {
		return ""
	}
	var b strings.Builder
	short := func(id string) string {
		if c := r.Commits[id]; c != nil {
			return c.ID[:7] + " " + gitSubject(c.Message)
		}
		return id
	}
	resolved := len(r.Conflicts) == 0
	switch seq.Op {
	case "rebase":
		fmt.Fprintf(&b, "interactive rebase in progress; onto %s\n", seq.Onto[:7])
		done := append(append([]string(nil), seq.Done...), seq.Current)
		if seq.Current == "" {
			done = seq.Done
		}
		if len(done) > 0 {
			fmt.Fprintf(&b, "Last command done (%d command%s done):\n   pick %s\n", len(done), plural(len(done)), short(done[len(done)-1]))
		}
		if len(seq.Todo) > 0 {
			fmt.Fprintf(&b, "Next command to do (%d remaining command%s):\n   pick %s\n  (use \"git rebase --edit-todo\" to view and edit)\n", len(seq.Todo), plural(len(seq.Todo)), short(seq.Todo[0]))
		} else {
			b.WriteString("No commands remaining.\n")
		}
		fmt.Fprintf(&b, "You are currently rebasing branch '%s' on '%s'.\n", seq.Branch, seq.Onto[:7])
		if resolved {
			b.WriteString("  (all conflicts fixed: run \"git rebase --continue\")\n")
		} else {
			b.WriteString("  (fix conflicts and then run \"git rebase --continue\")\n  (use \"git rebase --skip\" to skip this patch)\n  (use \"git rebase --abort\" to check out the original branch)\n")
		}
	default:
		verb := map[string]string{"cherry-pick": "cherry-picking", "revert": "reverting"}[seq.Op]
		fmt.Fprintf(&b, "You are currently %s commit %s.\n", verb, firstNonEmpty(seq.Current, seq.Orig)[:7])
		if resolved {
			fmt.Fprintf(&b, "  (all conflicts fixed: run \"git %s --continue\")\n", seq.Op)
		} else {
			fmt.Fprintf(&b, "  (fix conflicts and run \"git %s --continue\")\n", seq.Op)
		}
		fmt.Fprintf(&b, "  (use \"git %s --skip\" to skip this patch)\n  (use \"git %s --abort\" to cancel the %s operation)\n", seq.Op, seq.Op, seq.Op)
	}
	return b.String()
}
