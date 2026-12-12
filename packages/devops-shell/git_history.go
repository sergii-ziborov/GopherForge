package main

// Reading history: log (formats, graph, filters), show, blame, shortlog,
// describe. Everything here only reads the repository.
import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type gitLogOpts struct {
	format                                    string // medium, oneline, short, full, fuller, format:..., tformat:...
	graph, all, patch, stat, nameOnly, nameSt bool
	reverse, firstParent, merges, noMerges    bool
	follow, topo, decorate, ignoreCase        bool
	abbrev                                    bool // --oneline abbreviates; --pretty=oneline does not
	limit, skip                               int
	authors, greps                            []string
	since, until                              float64
	hasSince, hasUntil                        bool
	date                                      string
	revs, paths                               []string
}

// gitLogArgs reads git log's options; most of them also apply to show.
func (s *Shell) gitLogArgs(args []string) (gitLogOpts, error) {
	o := gitLogOpts{format: "medium", limit: -1, decorate: true}
	value := func(i *int, a, name string) (string, bool) {
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v, true
		}
		if a == name && *i+1 < len(args) {
			*i++
			return args[*i], true
		}
		return "", false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if v, ok := value(&i, a, "--pretty"); ok {
			o.format = v
			if !strings.Contains(v, ":") && strings.Contains(v, "%") {
				o.format = "tformat:" + v
			}
			continue
		}
		if v, ok := value(&i, a, "--format"); ok {
			o.format = v
			if !strings.HasPrefix(v, "format:") && !strings.HasPrefix(v, "tformat:") && !contains([]string{"oneline", "short", "medium", "full", "fuller", "raw", "reference"}, v) {
				o.format = "tformat:" + v
			}
			continue
		}
		if v, ok := value(&i, a, "--author"); ok {
			o.authors = append(o.authors, v)
			continue
		}
		if v, ok := value(&i, a, "--grep"); ok {
			o.greps = append(o.greps, v)
			continue
		}
		if v, ok := value(&i, a, "--max-count"); ok {
			o.limit = asInt(v, -1)
			continue
		}
		if v, ok := value(&i, a, "--skip"); ok {
			o.skip = asInt(v, 0)
			continue
		}
		if v, ok := value(&i, a, "--date"); ok {
			o.date = v
			continue
		}
		matchedTime := false
		for _, name := range []string{"--since", "--after", "--until", "--before"} {
			if v, ok := value(&i, a, name); ok {
				t, err := s.gitParseDate(v)
				if err != nil {
					return o, err
				}
				if name == "--since" || name == "--after" {
					o.since, o.hasSince = t, true
				} else {
					o.until, o.hasUntil = t, true
				}
				matchedTime = true
				break
			}
		}
		if matchedTime {
			continue
		}
		switch {
		case a == "--":
			o.paths = append(o.paths, args[i+1:]...)
			i = len(args)
		case a == "--oneline":
			o.format, o.abbrev = "oneline", true
		case a == "-n" && i+1 < len(args):
			o.limit = asInt(args[i+1], -1)
			i++
		case strings.HasPrefix(a, "-n") && isNumber(a[2:]):
			o.limit = asInt(a[2:], -1)
		case len(a) > 1 && a[0] == '-' && isNumber(a[1:]):
			o.limit = asInt(a[1:], -1)
		case a == "--graph":
			o.graph, o.topo = true, true
		case a == "--all":
			o.all = true
		case a == "-p" || a == "-u" || a == "--patch":
			o.patch = true
		case a == "--stat" || strings.HasPrefix(a, "--stat="):
			o.stat = true
		case a == "--name-only":
			o.nameOnly = true
		case a == "--name-status":
			o.nameSt = true
		case a == "--reverse":
			o.reverse = true
		case a == "--first-parent":
			o.firstParent = true
		case a == "--merges" || a == "--min-parents=2":
			o.merges = true
		case a == "--no-merges" || a == "--max-parents=1":
			o.noMerges = true
		case a == "--follow":
			o.follow = true
		case a == "--topo-order":
			o.topo = true
		case a == "--decorate" || strings.HasPrefix(a, "--decorate="):
			o.decorate = a != "--decorate=no"
		case a == "--no-decorate":
			o.decorate = false
		case a == "-i" || a == "--regexp-ignore-case":
			o.ignoreCase = true
		case a == "--abbrev-commit":
			o.abbrev = true
		case a == "--no-color" || a == "--color" || strings.HasPrefix(a, "--color=") || a == "--date-order" || a == "--no-pager" || a == "--no-patch" || a == "-s" || a == "--all-match" || a == "--full-history" || a == "--simplify-by-decoration" || a == "--no-abbrev-commit" || a == "-q" || a == "--quiet" || a == "--relative-date" || a == "--branches" || a == "--tags" || a == "--remotes" || a == "-m" || a == "--cc" || a == "-c" || a == "--source" || a == "--left-right" || a == "--boundary" || a == "--ignore-missing" || a == "-E" || a == "-F" || a == "-P" || a == "--parents" || a == "--children" || a == "--shortstat" || a == "--numstat" || a == "--summary" || a == "--compact-summary" || a == "-g" || a == "--walk-reflogs":
			switch a {
			case "--relative-date":
				o.date = "relative"
			case "--branches", "--tags", "--remotes":
				o.all = true
			case "--shortstat", "--numstat", "--compact-summary":
				o.stat = true
			case "-g", "--walk-reflogs":
				return o, fmt.Errorf("lab: use git reflog to walk the reflog")
			case "--no-patch", "-s":
				o.patch, o.stat, o.nameOnly, o.nameSt = false, false, false, false
			}
		case strings.HasPrefix(a, "-"):
			return o, fmt.Errorf("fatal: unrecognized argument: %s", a)
		default:
			o.revs = append(o.revs, a)
		}
	}
	return o, nil
}

// gitParseDate reads --since values: "2 weeks ago", "yesterday", a date.
func (s *Shell) gitParseDate(v string) (float64, error) {
	nowT := s.gitNow()
	v = strings.TrimSpace(strings.Trim(v, "\"'"))
	switch v {
	case "now":
		return nowT, nil
	case "yesterday":
		return nowT - 86400, nil
	case "today", "midnight":
		return nowT - float64(int(nowT+43200)%86400), nil
	}
	fields := strings.Fields(strings.ReplaceAll(strings.TrimSuffix(v, " ago"), ".", " "))
	if len(fields) == 2 {
		if n, err := strconv.ParseFloat(fields[0], 64); err == nil {
			unit := strings.TrimSuffix(fields[1], "s")
			secs := map[string]float64{"second": 1, "minute": 60, "hour": 3600, "day": 86400, "week": 7 * 86400, "month": 30 * 86400, "year": 365 * 86400}[unit]
			if secs > 0 {
				return nowT - n*secs, nil
			}
		}
	}
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.Sub(base).Seconds(), nil
		}
	}
	return 0, fmt.Errorf("fatal: could not parse date '%s'", v)
}

// gitNow is the repository clock: commits are stamped with the cluster
// clock plus a serial, so "now" is just after the newest one.
func (s *Shell) gitNow() float64 {
	return s.sim.Clock + float64(s.sim.git().Serial)
}

// gitStarts resolves the revisions a log walks from and the ones it stops at.
func (r *GitRepo) gitStarts(o gitLogOpts) (starts, stops []string, err error) {
	bad := func(rev string) error {
		return fmt.Errorf("fatal: ambiguous argument '%s': unknown revision or path not in the working tree.\nUse '--' to separate paths from revisions, like this:\n'git <command> [<revision>...] -- [<file>...]'", rev)
	}
	for _, rev := range o.revs {
		switch {
		case strings.HasPrefix(rev, "^"):
			c := r.resolve(rev[1:])
			if c == nil {
				return nil, nil, bad(rev)
			}
			stops = append(stops, c.ID)
		case strings.Contains(rev, "..."):
			a, b, _ := strings.Cut(rev, "...")
			left, right := r.resolve(firstNonEmpty(a, "HEAD")), r.resolve(firstNonEmpty(b, "HEAD"))
			if left == nil || right == nil {
				return nil, nil, bad(rev)
			}
			starts = append(starts, left.ID, right.ID)
			if base := r.mergeBase(left.ID, right.ID); base != "" {
				stops = append(stops, base)
			}
		case strings.Contains(rev, ".."):
			a, b, _ := strings.Cut(rev, "..")
			left, right := r.resolve(firstNonEmpty(a, "HEAD")), r.resolve(firstNonEmpty(b, "HEAD"))
			if left == nil || right == nil {
				return nil, nil, bad(rev)
			}
			starts, stops = append(starts, right.ID), append(stops, left.ID)
		default:
			c := r.resolve(rev)
			if c == nil {
				return nil, nil, bad(rev)
			}
			starts = append(starts, c.ID)
		}
	}
	if o.all {
		if c := r.headCommit(); c != nil {
			starts = append(starts, c.ID)
		}
		for _, m := range []map[string]string{r.Branches, r.Tracking, r.Tags} {
			for _, k := range sortedKeys(m) {
				starts = append(starts, m[k])
			}
		}
	}
	if len(starts) == 0 && len(o.revs) == 0 {
		if c := r.headCommit(); c != nil {
			starts = append(starts, c.ID)
		}
	}
	return starts, stops, nil
}

// gitWalk lists the commits a log shows, newest first (or in topological
// order for --graph), filtered by its options.
func (s *Shell) gitWalk(g *GitWorld, r *GitRepo, o gitLogOpts) ([]*GitCommit, error) {
	starts, stops, err := r.gitStarts(o)
	if err != nil {
		return nil, err
	}
	excluded := map[string]bool{}
	for _, id := range stops {
		for x := range r.ancestors(id) {
			excluded[x] = true
		}
	}
	reach := map[string]bool{}
	for _, id := range starts {
		if o.firstParent {
			for c := r.Commits[id]; c != nil && !reach[c.ID]; {
				reach[c.ID] = true
				if len(c.Parents) == 0 {
					break
				}
				c = r.Commits[c.Parents[0]]
			}
			continue
		}
		for x := range r.ancestors(id) {
			reach[x] = true
		}
	}
	// --follow and paths: track the file's name back through exact renames
	var paths []string
	for _, p := range o.paths {
		paths = append(paths, s.relPath(r, p))
	}
	follow := ""
	if o.follow && len(paths) == 1 {
		follow = paths[0]
	}
	var commits []*GitCommit
	for id := range reach {
		c := r.Commits[id]
		if c == nil || excluded[id] {
			continue
		}
		commits = append(commits, c)
	}
	sort.SliceStable(commits, func(i, j int) bool {
		if commits[i].Time != commits[j].Time {
			return commits[i].Time > commits[j].Time
		}
		return commits[i].ID < commits[j].ID
	})
	var kept []*GitCommit
	for _, c := range commits {
		if o.merges && len(c.Parents) < 2 || o.noMerges && len(c.Parents) > 1 {
			continue
		}
		if o.hasSince && c.Time < o.since || o.hasUntil && c.Time > o.until {
			continue
		}
		if !gitTextMatches(o.authors, c.Author, o.ignoreCase) || !gitTextMatches(o.greps, c.Message, o.ignoreCase) {
			continue
		}
		if len(paths) > 0 {
			prev := parentTree(r, c.Parents)
			names := paths
			if follow != "" {
				names = []string{follow}
			}
			touched := false
			for p := range unionKeys(prev, c.Tree) {
				if prev[p] == c.Tree[p] {
					continue
				}
				for _, want := range names {
					if want == "" || p == want || strings.HasPrefix(p, want+"/") || globMatch(want, p) {
						touched = true
					}
				}
			}
			if !touched {
				continue
			}
			if follow != "" {
				// an exact rename: the content came from another name
				if h := c.Tree[follow]; h != "" && prev[follow] == "" {
					for p, ph := range prev {
						if ph == h && c.Tree[p] == "" {
							follow = p
						}
					}
				}
			}
		}
		kept = append(kept, c)
	}
	if o.topo {
		kept = r.gitTopoOrder(kept)
	}
	if o.skip > 0 {
		kept = kept[min(o.skip, len(kept)):]
	}
	if o.limit >= 0 && len(kept) > o.limit {
		kept = kept[:o.limit]
	}
	if o.reverse {
		for i, j := 0, len(kept)-1; i < j; i, j = i+1, j-1 {
			kept[i], kept[j] = kept[j], kept[i]
		}
	}
	return kept, nil
}

func gitTextMatches(patterns []string, text string, fold bool) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, p := range patterns {
		expr := breToRE2(p)
		if fold {
			expr = "(?i)" + expr
		}
		if re, err := compileRegexp(expr); err == nil && re.MatchString(text) {
			return true
		}
	}
	return false
}

// gitVisibleParents rewrites a commit's parents to the nearest ones in the
// shown set, so the graph never points at a commit that is not drawn.
func (r *GitRepo) gitVisibleParents(c *GitCommit, shown map[string]bool) []string {
	var out []string
	for _, p := range c.Parents {
		for x := r.Commits[p]; x != nil; {
			if shown[x.ID] {
				if !contains(out, x.ID) {
					out = append(out, x.ID)
				}
				break
			}
			if len(x.Parents) == 0 {
				break
			}
			x = r.Commits[x.Parents[0]]
		}
	}
	return out
}

// gitTopoOrder shows children before parents and keeps a branch's commits
// together, the order git log --graph uses: parents are released last-in
// first-out, so a merged branch follows its merge.
func (r *GitRepo) gitTopoOrder(commits []*GitCommit) []*GitCommit {
	shown := map[string]bool{}
	for _, c := range commits {
		shown[c.ID] = true
	}
	children := map[string]int{}
	for _, c := range commits {
		for _, p := range r.gitVisibleParents(c, shown) {
			children[p]++
		}
	}
	var stack []*GitCommit
	for i := len(commits) - 1; i >= 0; i-- { // oldest pushed first, newest on top
		if children[commits[i].ID] == 0 {
			stack = append(stack, commits[i])
		}
	}
	var out []*GitCommit
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		out = append(out, c)
		for _, p := range r.gitVisibleParents(c, shown) {
			if children[p]--; children[p] == 0 {
				stack = append(stack, r.Commits[p])
			}
		}
	}
	return out
}

// ---- the graph

// gitGraph draws git log --graph's columns: one per line of history that is
// still open, "*" for the commit, "|\" where a merge opens a column and "|/"
// where two columns meet again.
type gitGraph struct {
	cols    []string
	pending []string
	width   int // every line of an entry is padded to its commit row
}

func gitGraphRow(marks map[int]byte, width int) string {
	b := []byte(strings.Repeat(" ", width))
	for at, c := range marks {
		if at < len(b) {
			b[at] = c
		}
	}
	return string(b)
}

// commit returns the row for c's first line; follow-up rows come from next.
func (gr *gitGraph) commit(c *GitCommit, parents []string) string {
	i := -1
	for j, id := range gr.cols {
		if id == c.ID {
			i = j
			break
		}
	}
	if i < 0 {
		gr.cols = append(gr.cols, c.ID)
		i = len(gr.cols) - 1
	}
	next := append(append(append([]string(nil), gr.cols[:i]...), parents...), gr.cols[i+1:]...)
	marks := map[int]byte{}
	for j := range gr.cols {
		marks[2*j] = '|'
	}
	marks[2*i] = '*'
	row := gitGraphRow(marks, 2*max(len(gr.cols), len(next)))
	gr.width = len(row)
	if len(parents) > 1 {
		connector := map[int]byte{}
		for j := 0; j <= i; j++ {
			connector[2*j] = '|'
		}
		connector[2*i+1] = '\\'
		for k := 2; k < len(parents); k++ {
			connector[2*i+2*k-1] = '\\'
		}
		for j := i + 1; j < len(gr.cols); j++ {
			connector[2*j+2*(len(parents)-1)-1] = '\\'
		}
		gr.pending = append(gr.pending, gitGraphRow(connector, 2*len(next)))
	}
	// columns that now wait for the same commit join up
	for k := 1; k < len(next); k++ {
		dup := false
		for m := 0; m < k; m++ {
			dup = dup || next[m] == next[k]
		}
		if !dup {
			continue
		}
		join := map[int]byte{}
		for j := range next {
			switch {
			case j < k:
				join[2*j] = '|'
			case j == k:
				join[2*j-1] = '/'
			default:
				join[2*j-1] = '/'
			}
		}
		gr.pending = append(gr.pending, gitGraphRow(join, 2*len(next)))
		next = append(next[:k], next[k+1:]...)
		k--
	}
	gr.cols = next
	return row
}

// next is the prefix for the following line of the same entry.
func (gr *gitGraph) next() string {
	row := ""
	if len(gr.pending) > 0 {
		row = gr.pending[0]
		gr.pending = gr.pending[1:]
	} else {
		marks := map[int]byte{}
		for j := range gr.cols {
			marks[2*j] = '|'
		}
		row = gitGraphRow(marks, 2*len(gr.cols))
	}
	if pad := gr.width - len(row); pad > 0 {
		row += strings.Repeat(" ", pad)
	}
	return row
}

// ---- formatting one commit

func (s *Shell) gitWhen(t float64, style string) string {
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Add(time.Duration(t * float64(time.Second)))
	switch style {
	case "short":
		return at.Format("2006-01-02")
	case "iso", "iso8601":
		return at.Format("2006-01-02 15:04:05 -0700")
	case "iso-strict", "iso8601-strict":
		return at.Format("2006-01-02T15:04:05Z07:00")
	case "rfc", "rfc2822":
		return at.Format("Mon, 2 Jan 2006 15:04:05 -0700")
	case "unix":
		return strconv.FormatInt(at.Unix(), 10)
	case "relative":
		return gitRelative(s.gitNow() - t)
	}
	return at.Format("Mon Jan 2 15:04:05 2006 -0700")
}

// gitRelative follows git's thresholds for "N units ago".
func gitRelative(diff float64) string {
	d := int(max(diff, 0))
	unit := func(n int, name string) string {
		if n == 1 {
			return "1 " + name + " ago"
		}
		return strconv.Itoa(n) + " " + name + "s ago"
	}
	switch {
	case d < 90:
		return unit(d, "second")
	case d < 90*60:
		return unit((d+30)/60, "minute")
	case d < 36*3600:
		return unit((d+1800)/3600, "hour")
	case d < 14*86400:
		return unit((d+43200)/86400, "day")
	case d < 70*86400:
		return unit((d+3*86400)/(7*86400), "week")
	case d < 365*86400:
		return unit((d+15*86400)/(30*86400), "month")
	}
	return unit((d+182*86400)/(365*86400), "year")
}

func gitAuthorParts(author string) (string, string) {
	name, mail, _ := strings.Cut(author, " <")
	return name, strings.TrimSuffix(mail, ">")
}

// gitPlaceholders expands a --pretty=format: string for one commit.
func (s *Shell) gitPlaceholders(r *GitRepo, c *GitCommit, format, dateStyle string) string {
	name, mail := gitAuthorParts(c.Author)
	subject, body, _ := strings.Cut(c.Message, "\n")
	body = strings.TrimLeft(body, "\n")
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 >= len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		two := ""
		if i+1 < len(format) {
			two = format[i : i+2]
		}
		switch {
		case format[i] == '%':
			b.WriteByte('%')
		case format[i] == 'n':
			b.WriteByte('\n')
		case format[i] == 'H':
			b.WriteString(c.ID)
		case format[i] == 'h':
			b.WriteString(c.ID[:7])
		case format[i] == 'T':
			b.WriteString(hashOf("tree", fmt.Sprint(c.Tree))[:40])
		case format[i] == 't':
			b.WriteString(hashOf("tree", fmt.Sprint(c.Tree))[:7])
		case format[i] == 'P' || format[i] == 'p':
			var ps []string
			for _, p := range c.Parents {
				if format[i] == 'p' {
					p = p[:7]
				}
				ps = append(ps, p)
			}
			b.WriteString(strings.Join(ps, " "))
		case format[i] == 's':
			b.WriteString(subject)
		case format[i] == 'b':
			if body != "" {
				b.WriteString(strings.TrimRight(body, "\n") + "\n")
			}
		case format[i] == 'B':
			b.WriteString(strings.TrimRight(c.Message, "\n") + "\n")
		case format[i] == 'd':
			if d := r.decorations(c.ID); d != "" {
				b.WriteString(d)
			}
		case format[i] == 'D':
			b.WriteString(strings.TrimSuffix(strings.TrimPrefix(r.decorations(c.ID), " ("), ")"))
		case format[i] == 'a' || format[i] == 'c':
			if i+1 >= len(format) {
				b.WriteString("%" + format[i:])
				continue
			}
			i++
			switch format[i] {
			case 'n', 'N':
				b.WriteString(name)
			case 'e', 'E', 'l':
				b.WriteString(mail)
			case 'd':
				b.WriteString(s.gitWhen(c.Time, dateStyle))
			case 'D':
				b.WriteString(s.gitWhen(c.Time, "rfc"))
			case 'r':
				b.WriteString(s.gitWhen(c.Time, "relative"))
			case 't':
				b.WriteString(s.gitWhen(c.Time, "unix"))
			case 'i':
				b.WriteString(s.gitWhen(c.Time, "iso"))
			case 'I':
				b.WriteString(s.gitWhen(c.Time, "iso-strict"))
			case 's':
				b.WriteString(s.gitWhen(c.Time, "short"))
			default:
				b.WriteString("%" + format[i-1:i+1])
			}
		case format[i] == 'C':
			// colours: the lab terminal prints plain text
			if strings.HasPrefix(format[i:], "C(") {
				if end := strings.IndexByte(format[i:], ')'); end > 0 {
					i += end
					continue
				}
			}
			for _, color := range []string{"Creset", "Cred", "Cgreen", "Cblue"} {
				if strings.HasPrefix(format[i:], color) {
					i += len(color) - 1
					break
				}
			}
		case format[i] == 'x' && len(two) == 2 && i+2 < len(format):
			if v, err := strconv.ParseUint(format[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(v))
				i += 2
			}
		default:
			b.WriteString("%" + string(format[i]))
		}
	}
	return b.String()
}

// gitEntry renders one commit for log or show, without the graph.
func (s *Shell) gitEntry(g *GitWorld, r *GitRepo, c *GitCommit, o gitLogOpts) string {
	decor := ""
	if o.decorate {
		decor = r.decorations(c.ID)
	}
	var b strings.Builder
	format := o.format
	switch {
	case format == "oneline":
		id := c.ID
		if o.abbrev {
			id = id[:7]
		}
		fmt.Fprintf(&b, "%s%s %s\n", id, decor, gitSubject(c.Message))
	case strings.HasPrefix(format, "format:") || strings.HasPrefix(format, "tformat:"):
		_, f, _ := strings.Cut(format, ":")
		b.WriteString(s.gitPlaceholders(r, c, f, o.date) + "\n")
	default:
		fmt.Fprintf(&b, "commit %s%s\n", c.ID, decor)
		if len(c.Parents) > 1 {
			fmt.Fprintf(&b, "Merge: %s %s\n", c.Parents[0][:7], c.Parents[1][:7])
		}
		switch format {
		case "short":
			fmt.Fprintf(&b, "Author: %s\n", c.Author)
		case "full":
			fmt.Fprintf(&b, "Author: %s\nCommit: %s\n", c.Author, c.Author)
		case "fuller":
			fmt.Fprintf(&b, "Author:     %s\nAuthorDate: %s\nCommit:     %s\nCommitDate: %s\n", c.Author, s.gitWhen(c.Time, o.date), c.Author, s.gitWhen(c.Time, o.date))
		default:
			fmt.Fprintf(&b, "Author: %s\nDate:   %s\n", c.Author, s.gitWhen(c.Time, o.date))
		}
		b.WriteString("\n")
		msg := c.Message
		if format == "short" {
			msg = gitSubject(msg)
		}
		for _, l := range strings.Split(strings.TrimRight(msg, "\n"), "\n") {
			b.WriteString(strings.TrimRight("    "+l, " ") + "\n")
		}
	}
	changes := s.gitChangesText(g, r, c, o)
	if changes != "" {
		if format != "oneline" && !strings.HasPrefix(format, "format:") && !strings.HasPrefix(format, "tformat:") {
			b.WriteString("\n")
		}
		b.WriteString(changes)
	}
	return b.String()
}

// gitChangesText is the --stat, --name-only, --name-status and -p part.
func (s *Shell) gitChangesText(g *GitWorld, r *GitRepo, c *GitCommit, o gitLogOpts) string {
	if !o.stat && !o.patch && !o.nameOnly && !o.nameSt {
		return ""
	}
	if len(c.Parents) > 1 {
		return "" // merges show no diff unless asked for a combined one
	}
	prev := parentTree(r, c.Parents)
	var b strings.Builder
	rows := gitTreeStat(g, prev, c.Tree)
	switch {
	case o.nameOnly:
		for _, row := range rows {
			b.WriteString(row.path + "\n")
		}
	case o.nameSt:
		for _, row := range rows {
			b.WriteString(gitNameStatus(prev, c.Tree, row.path) + "\t" + row.path + "\n")
		}
	case o.stat:
		b.WriteString(gitStatTable(rows))
	}
	if o.patch {
		if o.stat {
			b.WriteString("\n")
		}
		for _, row := range rows {
			b.WriteString(unified(row.path, g.Blobs[prev[row.path]], g.Blobs[c.Tree[row.path]], prev[row.path], c.Tree[row.path], false))
		}
	}
	return b.String()
}

// gitRender lays entries out with or without the graph. Multi-line formats
// are separated by a blank line; oneline and format: are not.
func (s *Shell) gitRender(g *GitWorld, r *GitRepo, commits []*GitCommit, o gitLogOpts) string {
	compact := o.format == "oneline" || strings.HasPrefix(o.format, "format:") || strings.HasPrefix(o.format, "tformat:")
	compact = compact && !o.patch
	var b strings.Builder
	var gr *gitGraph
	shown := map[string]bool{}
	if o.graph {
		gr = &gitGraph{}
		for _, c := range commits {
			shown[c.ID] = true
		}
	}
	for n, c := range commits {
		entry := s.gitEntry(g, r, c, o)
		if gr == nil {
			if n > 0 && !compact {
				b.WriteString("\n")
			}
			b.WriteString(entry)
			continue
		}
		parents := r.gitVisibleParents(c, shown)
		if o.firstParent && len(parents) > 1 {
			parents = parents[:1]
		}
		// rows left over from the previous entry come first
		for len(gr.pending) > 0 && n > 0 {
			b.WriteString(strings.TrimRight(gr.next(), " ") + "\n")
		}
		if n > 0 && !compact {
			b.WriteString(strings.TrimRight(gr.next(), " ") + "\n")
		}
		lines := strings.Split(strings.TrimSuffix(entry, "\n"), "\n")
		b.WriteString(gr.commit(c, parents) + lines[0] + "\n")
		for _, l := range lines[1:] {
			prefix := gr.next()
			if l == "" {
				prefix = strings.TrimRight(prefix, " ")
			}
			b.WriteString(prefix + l + "\n")
		}
	}
	return b.String()
}

func (s *Shell) gitLog(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	o, err := s.gitLogArgs(args)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 128}, nil
	}
	// a word that is not a revision but a tracked path filters by path
	var revs []string
	for _, rev := range o.revs {
		if !strings.Contains(rev, "..") && !strings.HasPrefix(rev, "^") && r.resolve(rev) == nil && s.gitIsPath(r, rev) {
			o.paths = append(o.paths, rev)
			continue
		}
		revs = append(revs, rev)
	}
	o.revs = revs
	if r.headCommit() == nil && len(o.revs) == 0 && !o.all {
		return outcome{err: "fatal: your current branch '" + r.Head + "' does not have any commits yet\n", status: 128}, nil
	}
	commits, err := s.gitWalk(g, r, o)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 128}, nil
	}
	return outcome{out: s.gitRender(g, r, commits, o)}, nil
}

// gitRevList prints the full hashes git log would walk, newest first, or
// with --count only how many there are. Unlike log it needs a revision.
func (s *Shell) gitRevList(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	count := false
	var rest []string
	for _, a := range args {
		if a == "--count" {
			count = true
			continue
		}
		rest = append(rest, a)
	}
	o, err := s.gitLogArgs(rest)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 128}, nil
	}
	if len(o.revs) == 0 && !o.all {
		return outcome{err: "usage: git rev-list [<options>] <commit>... [--] [<path>...]\nfatal: rev-list requires a revision, e.g. git rev-list --count HEAD\n", status: 129}, nil
	}
	commits, err := s.gitWalk(g, r, o)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 128}, nil
	}
	if count {
		return outcome{out: strconv.Itoa(len(commits)) + "\n"}, nil
	}
	var b strings.Builder
	for _, c := range commits {
		b.WriteString(c.ID + "\n")
	}
	return outcome{out: b.String()}, nil
}

// gitIsPath: a tracked file or directory, or a file in the work tree.
func (s *Shell) gitIsPath(r *GitRepo, p string) bool {
	rel := s.relPath(r, p)
	if _, ok := r.Index[rel]; ok || s.hasFile(r.Root+"/"+rel) || s.state.Dirs[r.Root+"/"+rel] {
		return true
	}
	for _, c := range r.Commits {
		if _, ok := c.Tree[rel]; ok {
			return true
		}
	}
	return false
}

// ---- show

func (s *Shell) gitShow(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	o, err := s.gitLogArgs(args)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 128}, nil
	}
	noPatch := contains(args, "-s") || contains(args, "--no-patch")
	if !o.stat && !o.nameOnly && !o.nameSt && !noPatch {
		o.patch = true
	}
	if len(o.revs) == 0 {
		o.revs = []string{"HEAD"}
	}
	var b strings.Builder
	for i, rev := range o.revs {
		if i > 0 && !strings.HasPrefix(o.format, "format:") && o.format != "oneline" {
			b.WriteString("\n")
		}
		// REV:path shows a file as it was
		if at, file, ok := strings.Cut(rev, ":"); ok && !strings.HasPrefix(rev, "HEAD@{") {
			tree := r.Index
			if at != "" {
				c := r.resolve(at)
				if c == nil {
					return outcome{err: "fatal: invalid object name '" + at + "'.\n", status: 128}, nil
				}
				tree = c.Tree
			}
			file = strings.TrimPrefix(strings.TrimPrefix(file, "./"), "/")
			h, found := tree[file]
			if !found {
				var under []string
				for p := range tree {
					if strings.HasPrefix(p, file+"/") || file == "" {
						rest := strings.TrimPrefix(strings.TrimPrefix(p, file), "/")
						name, _, isDir := strings.Cut(rest, "/")
						if isDir {
							name += "/"
						}
						if !contains(under, name) {
							under = append(under, name)
						}
					}
				}
				if len(under) == 0 {
					return outcome{err: "fatal: path '" + file + "' does not exist in '" + firstNonEmpty(at, "the index") + "'\n", status: 128}, nil
				}
				sort.Strings(under)
				b.WriteString("tree " + rev + "\n\n" + strings.Join(under, "\n") + "\n")
				continue
			}
			b.WriteString(g.Blobs[h])
			continue
		}
		c := r.resolve(rev)
		if c == nil {
			return outcome{err: "fatal: ambiguous argument '" + rev + "': unknown revision or path not in the working tree.\nUse '--' to separate paths from revisions, like this:\n'git <command> [<revision>...] -- [<file>...]'\n", status: 128}, nil
		}
		if t := r.TagInfo[rev]; t != nil && r.Tags[rev] == c.ID {
			fmt.Fprintf(&b, "tag %s\nTagger: %s\nDate:   %s\n\n%s\n\n", rev, t.Tagger, s.gitWhen(t.Time, o.date), strings.TrimRight(t.Message, "\n"))
		}
		b.WriteString(s.gitEntry(g, r, c, o))
	}
	return outcome{out: b.String()}, nil
}

// ---- blame

func (s *Shell) gitBlame(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlagsWith(args, "L")
	revs, paths := gitPathsAfterDash(flags, pos)
	if len(paths) == 0 && len(revs) > 0 {
		paths, revs = revs[len(revs)-1:], revs[:len(revs)-1]
	}
	if len(paths) == 0 {
		return outcome{err: "usage: git blame [REV] [-L N,M] FILE\n", status: 129}, nil
	}
	file := s.relPath(r, paths[0])
	start := r.headCommit()
	if len(revs) > 0 {
		start = r.resolve(revs[0])
		if start == nil {
			return outcome{err: "fatal: bad revision '" + revs[0] + "'\n", status: 128}, nil
		}
	}
	if start == nil || start.Tree[file] == "" {
		return outcome{err: "fatal: no such path '" + file + "' in HEAD\n", status: 128}, nil
	}
	content := g.Blobs[start.Tree[file]]
	if len(revs) == 0 {
		if v, ok := s.state.Files[r.Root+"/"+file]; ok {
			content = v
		}
	}
	lines := splitLines(content)
	owner := gitBlameOwners(g, r, start, file, lines)
	from, to := 1, len(lines)
	if l := flags["L"]; l != "" {
		a, b, _ := strings.Cut(l, ",")
		from = max(1, asInt(a, 1))
		if strings.HasPrefix(b, "+") {
			to = from + asInt(b[1:], 1) - 1
		} else if b != "" {
			to = asInt(b, len(lines))
		}
		to = min(to, len(lines))
	}
	nameWidth, numWidth := 0, len(strconv.Itoa(len(lines)))
	for _, id := range owner {
		author := "Not Committed Yet"
		if c := r.Commits[id]; c != nil {
			author, _ = gitAuthorParts(c.Author)
		}
		nameWidth = max(nameWidth, len(author))
	}
	var b strings.Builder
	for i := from - 1; i < to && i < len(lines); i++ {
		id, author, when := "00000000", "Not Committed Yet", s.gitWhen(s.gitNow(), "iso")
		if c := r.Commits[owner[i]]; c != nil {
			author, _ = gitAuthorParts(c.Author)
			when = s.gitWhen(c.Time, "iso")
			id = c.ID[:8]
			if len(c.Parents) == 0 {
				id = "^" + c.ID[:7]
			}
		}
		if flags["s"] == "true" {
			fmt.Fprintf(&b, "%s %*d) %s\n", id, numWidth, i+1, lines[i])
			continue
		}
		fmt.Fprintf(&b, "%s (%-*s %s %*d) %s\n", id, nameWidth, author, when, numWidth, i+1, lines[i])
	}
	return outcome{out: b.String()}, nil
}

// gitBlameOwners finds, for each line, the commit that introduced it: lines
// pass to whichever parent already had them, through merges and exact
// renames, and stay with the first commit no parent explains. Lines not in
// start at all belong to no commit (the work tree's own edits).
func gitBlameOwners(g *GitWorld, r *GitRepo, start *GitCommit, file string, lines []string) []string {
	owner := make([]string, len(lines))
	type visit struct {
		name    string
		pending map[int]int // line shown -> line in this commit's version
	}
	queue := map[string]*visit{start.ID: {file, map[int]int{}}}
	for _, op := range diffOps(splitLines(g.Blobs[start.Tree[file]]), lines) {
		if op.kind == '=' {
			queue[start.ID].pending[op.j] = op.i
		}
	}
	for steps := 0; len(queue) > 0 && steps < 2000; steps++ {
		// newest first, so a commit has heard from all its children
		var c *GitCommit
		for id := range queue {
			if x := r.Commits[id]; c == nil || x.Time > c.Time || x.Time == c.Time && x.ID > c.ID {
				c = x
			}
		}
		v := queue[c.ID]
		delete(queue, c.ID)
		cur := splitLines(g.Blobs[c.Tree[v.name]])
		left := v.pending
		for _, pid := range c.Parents {
			parent := r.Commits[pid]
			if parent == nil || len(left) == 0 {
				continue
			}
			name := v.name
			if parent.Tree[name] == "" {
				for p, h := range parent.Tree {
					if h == c.Tree[v.name] {
						name = p
					}
				}
			}
			if parent.Tree[name] == "" {
				continue
			}
			back := map[int]int{}
			for _, op := range diffOps(splitLines(g.Blobs[parent.Tree[name]]), cur) {
				if op.kind == '=' {
					back[op.j] = op.i
				}
			}
			rest := map[int]int{}
			for shown, at := range left {
				before, ok := back[at]
				if !ok {
					rest[shown] = at
					continue
				}
				next := queue[pid]
				if next == nil {
					next = &visit{name, map[int]int{}}
					queue[pid] = next
				}
				next.pending[shown] = before
			}
			left = rest
		}
		for shown := range left {
			owner[shown] = c.ID
		}
	}
	return owner
}

// ---- shortlog

func (s *Shell) gitShortlog(g *GitWorld, r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	o := gitLogOpts{format: "medium", limit: -1, revs: pos}
	if r.headCommit() == nil {
		return outcome{err: "fatal: your current branch '" + r.Head + "' does not have any commits yet\n", status: 128}, nil
	}
	commits, err := s.gitWalk(g, r, o)
	if err != nil {
		return outcome{err: err.Error() + "\n", status: 128}, nil
	}
	email := flags["e"] == "true" || flags["email"] == "true"
	groups := map[string][]string{}
	for i := len(commits) - 1; i >= 0; i-- { // oldest first
		name, mail := gitAuthorParts(commits[i].Author)
		if email {
			name += " <" + mail + ">"
		}
		groups[name] = append(groups[name], gitSubject(commits[i].Message))
	}
	names := sortedKeys(groups)
	if flags["n"] == "true" || flags["numbered"] == "true" {
		sort.SliceStable(names, func(i, j int) bool { return len(groups[names[i]]) > len(groups[names[j]]) })
	}
	var b strings.Builder
	for _, name := range names {
		if flags["s"] == "true" || flags["summary"] == "true" {
			fmt.Fprintf(&b, "%6d\t%s\n", len(groups[name]), name)
			continue
		}
		fmt.Fprintf(&b, "%s (%d):\n", name, len(groups[name]))
		for _, subject := range groups[name] {
			b.WriteString("      " + subject + "\n")
		}
		b.WriteString("\n")
	}
	return outcome{out: b.String()}, nil
}

// ---- describe

func (s *Shell) gitDescribe(r *GitRepo, args []string) (outcome, error) {
	flags, pos := gitFlags(args)
	rev := "HEAD"
	if len(pos) > 0 {
		rev = pos[0]
	}
	c := r.resolve(rev)
	if c == nil {
		return outcome{err: "fatal: Not a valid object name " + rev + "\n", status: 128}, nil
	}
	abbrev := 7
	if a := flags["abbrev"]; a != "" {
		abbrev = min(max(asInt(a, 7), 4), 40)
	}
	reach := r.ancestors(c.ID)
	best, bestDepth, lightweight := "", -1, false
	for _, name := range sortedKeys(r.Tags) {
		if r.TagInfo[name] == nil && flags["tags"] != "true" {
			lightweight = true
			continue
		}
		id := r.Tags[name]
		if !reach[id] {
			continue
		}
		depth := 0
		under := r.ancestors(id)
		for x := range reach {
			if !under[x] {
				depth++
			}
		}
		if bestDepth < 0 || depth < bestDepth {
			best, bestDepth = name, depth
		}
	}
	dirty := ""
	if flags["dirty"] == "true" {
		if ch := s.changes(r); len(ch.staged)+len(ch.unstaged) > 0 {
			dirty = "-dirty"
		}
	}
	switch {
	case best != "" && bestDepth == 0 && flags["long"] != "true":
		return outcome{out: best + dirty + "\n"}, nil
	case best != "":
		return outcome{out: fmt.Sprintf("%s-%d-g%s%s\n", best, bestDepth, c.ID[:abbrev], dirty)}, nil
	case flags["always"] == "true":
		return outcome{out: c.ID[:abbrev] + dirty + "\n"}, nil
	case lightweight:
		return outcome{err: "fatal: No annotated tags can describe '" + c.ID + "'.\nHowever, there were unannotated tags: try --tags.\n", status: 128}, nil
	}
	return outcome{err: "fatal: No names found, cannot describe anything.\n", status: 128}, nil
}
