package main

import (
	"strings"
	"testing"
)

func TestGitEverydayWorkflow(t *testing.T) {
	l := newLab(t)
	l.ok("mkdir api && cd api && git init", "Initialized empty Git repository in /lab/api/.git/")
	if out := l.ok("git init -q"); out != "" {
		t.Fatalf("git init -q printed %q", out)
	}
	l.ok("printf 'module example.com/api\\n\\ngo 1.27\\n' > go.mod && printf 'package main\\n\\nfunc main() {}\\n' > main.go")
	l.ok("git status --short", "?? go.mod", "?? main.go")
	l.ok("git add -- main.go go.mod && git commit -m 'Initial commit'", "(root-commit)", "2 files changed", "create mode 100644 main.go")
	l.ok("git status", "nothing to commit, working tree clean")
	l.ok("printf 'package main\\n\\nimport \"fmt\"\\n\\nfunc main() { fmt.Println(\"ok\") }\\n' > main.go && git diff -- main.go", "-func main() {}", "+import \"fmt\"")
	l.ok("git add main.go && git diff --staged", "diff --git a/main.go b/main.go")
	l.ok("git restore --staged -- main.go && git status --short", " M main.go")
	l.ok("git switch -c feature/health-check")
	l.ok("git commit -am 'Add health endpoint'", "[feature/health-check")
	l.ok("git log -5 --oneline", "(HEAD -> feature/health-check) Add health endpoint", "Initial commit")
	l.ok("echo wip > notes.txt && echo '// wip' >> main.go && git stash push -u -m 'WIP before syncing'", "Saved working directory and index state On feature/health-check: WIP before syncing")
	l.ok("git status --short && ls", "go.mod")
	l.ok("git stash list", "stash@{0}: On feature/health-check: WIP before syncing")
	l.ok("git stash show --stat 'stash@{0}'", "main.go")
	l.ok("git stash apply 'stash@{0}' && cat notes.txt", "wip")
	l.ok("git restore main.go && rm notes.txt && git stash drop")
	// remotes are simulated servers
	l.ok("git remote add origin https://git.example.com/team/api.git && git remote -v", "origin\thttps://git.example.com/team/api.git (fetch)")
	l.ok("git switch main && git push -u origin main 2>&1", "* [new branch]      main -> main", "set up to track 'origin/main'")
	l.ok("git push -u origin feature/health-check 2>&1", "feature/health-check -> feature/health-check")
	l.ok("cd .. && git clone https://git.example.com/team/api.git teammate 2>&1 && cd teammate && echo '# API' > README.md && git add README.md && git commit -m 'Add README' && git push 2>&1", "Add README")
	l.ok("cd ../api && git fetch origin 2>&1 && git log --oneline HEAD..origin/main", "Add README")
	l.ok("git status", "behind 'origin/main' by 1 commit")
	l.ok("git pull --ff-only origin main", "Fast-forward")
	l.ok("git diff origin/main...feature/health-check --stat", "main.go")
	// a conflict
	l.ok("git switch -c a && echo one > conflict.txt && git add . && git commit -m one && git switch main && git switch -c b && echo two > conflict.txt && git add . && git commit -m two")
	l.fails("git merge a", "CONFLICT (add/add): Merge conflict in conflict.txt")
	l.ok("git status", "both added:      conflict.txt")
	l.ok("cat conflict.txt", "<<<<<<< HEAD", ">>>>>>> a")
	l.ok("echo resolved > conflict.txt && git add conflict.txt && git commit -m 'Merge a'")
	l.ok("git log --oneline -3", "Merge a")
	l.fails("cd /lab && git status", "not a git repository")
}

// gitRepo starts a lab with one repository holding a seven-line file.
func gitRepo(t *testing.T) *lab {
	l := newLab(t)
	l.ok("mkdir r && cd r && git init -q && printf 'a\\nb\\nc\\nd\\ne\\nf\\ng\\n' > f.txt && git add f.txt && git commit -qm base")
	return l
}

func TestGitLogFormatsAndGraph(t *testing.T) {
	l := gitRepo(t)
	l.ok("git switch -q -c feature && sed -i 's/^b$/B/' f.txt && git commit -qam 'Edit b' && git switch -q main && sed -i 's/^f$/F/' f.txt && git commit -qam 'Edit f'")
	// --oneline ends with the last commit, not a blank line
	if out := l.ok("git log --oneline"); out != "c3b5f1f (HEAD -> main) Edit f\n19b94f6 base\n" && strings.Count(out, "\n") != 2 {
		t.Fatalf("oneline:\n%q", out)
	}
	graph := l.ok("git log --oneline --graph --all")
	want := []string{"* ", " (HEAD -> main) Edit f", "| * ", " (feature) Edit b", "|/", "* ", " base"}
	for _, w := range want {
		if !strings.Contains(graph, w) {
			t.Fatalf("graph lacks %q:\n%s", w, graph)
		}
	}
	l.ok("git merge -q feature")
	graph = l.ok("git log --graph --oneline")
	lines := strings.Split(strings.TrimSuffix(graph, "\n"), "\n")
	shape := []string{"*   ", "|\\", "| * ", "* | ", "|/", "* "}
	if len(lines) != len(shape) {
		t.Fatalf("merge graph:\n%s", graph)
	}
	for i, prefix := range shape {
		if !strings.HasPrefix(lines[i], prefix) {
			t.Fatalf("line %d should start with %q:\n%s", i, prefix, graph)
		}
	}
	l.ok("git log -1 --pretty=format:'%h|%an|%ae|%s|%p'", "|Lab User|lab@example.com|Merge branch 'feature'|")
	if out := l.ok("git log -1 --pretty=oneline"); len(strings.Fields(out)[0]) != 40 {
		t.Fatalf("--pretty=oneline shows the full id: %q", out)
	}
	l.ok("git log -p -1 HEAD~1", "diff --git a/f.txt b/f.txt", "-f", "+F")
	l.ok("git log --stat -1 feature", " f.txt | 2 +-", " 1 file changed, 1 insertion(+), 1 deletion(-)")
	l.ok("git log --oneline --grep=Edit", "Edit f", "Edit b")
	if out := l.ok("git log --oneline --author=Nobody"); out != "" {
		t.Fatalf("author filter: %q", out)
	}
	l.ok("git mv f.txt letters.txt && git commit -qm Rename && git log --oneline --follow letters.txt", "Rename", "Edit f", "base")
	if out := l.ok("git log --oneline -- letters.txt"); strings.Count(out, "\n") != 1 {
		t.Fatalf("path filter without --follow: %q", out)
	}
}

func TestGitTagListAndAnnotated(t *testing.T) {
	l := gitRepo(t)
	l.ok("git tag -a v1.0 -m 'Release 1.0' && git tag v1.0-light && git tag other")
	if out := l.ok("git tag -l 'v1*'"); out != "v1.0\nv1.0-light\n" {
		t.Fatalf("tag -l: %q", out)
	}
	if out := l.ok("git tag --list"); out != "other\nv1.0\nv1.0-light\n" {
		t.Fatalf("listing must not create tags: %q", out)
	}
	l.ok("git show v1.0", "tag v1.0\nTagger: Lab User <lab@example.com>\nDate:   ", "\n\nRelease 1.0\n\ncommit ")
	l.ok("git tag -n", "v1.0            Release 1.0", "other           base")
	l.ok("git describe", "v1.0")
	l.ok("echo h >> f.txt && git commit -qam more && git describe --tags", "-1-g")
	l.fails("git tag -a v2", "no tag message")
	l.ok("git tag -d other", "Deleted tag 'other' (was ")
	l.fails("git tag -d other", "error: tag 'other' not found.")
	l.ok("git log --oneline -2", "(tag: v1.0, tag: v1.0-light) base")
}

func TestGitBranchRenameListAndSwitchBack(t *testing.T) {
	l := gitRepo(t)
	l.ok("git branch -m trunk && git branch", "* trunk")
	if out := l.ok("git branch"); strings.Contains(out, "main") {
		t.Fatalf("rename must not keep the old branch:\n%s", out)
	}
	l.ok("git branch topic && git branch -m topic feature && git branch", "  feature\n* trunk\n")
	l.fails("git branch -m nope other", "error: refname refs/heads/nope not found", "fatal: Branch rename failed")
	l.fails("git branch -m feature trunk", "fatal: a branch named 'trunk' already exists")
	l.ok("git switch feature 2>&1 && git switch - 2>&1", "Switched to branch 'trunk'")
	l.ok("git branch --show-current", "trunk")
	l.ok("git remote add origin https://git.lab/r.git && git push -u origin trunk 2>&1")
	l.ok("echo more >> f.txt && git commit -qam more && git branch -vv", "* trunk   ", "[origin/trunk: ahead 1] more")
	l.ok("git branch -a", "  remotes/origin/trunk")
	l.ok("git branch -r", "  origin/trunk")
	l.ok("git status -sb", "## trunk...origin/trunk [ahead 1]")
}

func TestGitConfigListGlobalAndAliases(t *testing.T) {
	l := newLab(t)
	l.ok("git config --global init.defaultBranch trunk && git config --global user.name 'Ada Lovelace'")
	l.ok("mkdir p && cd p && git init && git config user.email ada@example.com", "Initialized empty Git repository")
	l.ok("git config --list", "init.defaultbranch=trunk", "user.name=Ada Lovelace", "core.bare=false", "user.email=ada@example.com")
	l.ok("git config user.name", "Ada Lovelace")
	l.fails("git config no.such")
	l.ok("echo x > a && git add a && git commit -m first", "[trunk (root-commit) ")
	l.ok("git log -1 --format='%an <%ae>'", "Ada Lovelace <ada@example.com>")
	l.ok("git config alias.lg 'log --oneline' && git lg", "first")
}

func TestGitMergesLineByLineAndCommitsWithItsMessage(t *testing.T) {
	l := gitRepo(t)
	l.ok("git switch -q -c feature && sed -i 's/^b$/B/' f.txt && git commit -qam 'Edit b' && git switch -q main && sed -i 's/^f$/F/' f.txt && git commit -qam 'Edit f'")
	l.ok("git merge feature", "Auto-merging f.txt", "Merge made by the 'ort' strategy.")
	l.ok("cat f.txt", "a\nB\nc\nd\ne\nF\ng\n")
	l.ok("git reset -q --hard HEAD~1 && sed -i 's/^b$/X/' f.txt && git commit -qam 'Edit b on main'")
	l.fails("git merge feature", "CONFLICT (content): Merge conflict in f.txt")
	// only the clashing line is marked, as git does
	l.ok("cat f.txt", "a\n<<<<<<< HEAD\nX\n=======\nB\n>>>>>>> feature\nc\n")
	l.ok("git merge --abort && git status", "nothing to commit, working tree clean")
	l.fails("git merge feature")
	l.ok("sed -i '/^[<=>]/d;/^B$/d' f.txt && git add f.txt && git commit --no-edit", "] Merge branch 'feature'")
	l.ok("git log -1 --format=%P", " ")
}

func TestGitRebaseCherryPickAndRevert(t *testing.T) {
	l := gitRepo(t)
	l.ok("git switch -q -c topic && sed -i 's/^b$/B/' f.txt && git commit -qam 'Edit b' && echo n > n.txt && git add n.txt && git commit -qm 'Add n'")
	l.ok("git switch -q main && sed -i 's/^f$/F/' f.txt && git commit -qam 'Edit f'")
	l.ok("git switch -q topic && git rebase main 2>&1", "Successfully rebased and updated refs/heads/topic.")
	l.ok("git log --oneline", "Add n", "Edit b", "Edit f", "base")
	l.ok("cat f.txt", "B\nc\nd\ne\nF\n")
	l.ok("git rebase main", "Current branch topic is up to date.")
	// a conflict stops the rebase until it is resolved
	l.ok("git switch -q main && sed -i 's/^b$/X/' f.txt && git commit -qam 'Edit b on main' && git switch -q topic")
	r := l.run("git rebase main")
	if r.Status != 1 || !strings.Contains(r.Stdout, "CONFLICT (content): Merge conflict in f.txt") || !strings.Contains(r.Stderr, "error: could not apply") {
		t.Fatalf("rebase conflict: %+v", r)
	}
	l.ok("git status", "interactive rebase in progress; onto ", "You are currently rebasing branch 'topic' on ")
	l.fails("git rebase --continue", "you must edit all merge conflicts")
	l.ok("git rebase --abort && git log --oneline -1 && git status", "Add n", "On branch topic")
	l.fails("git rebase main")
	l.ok("sed -i '/^[<=>]/d;/^B$/d' f.txt && git add f.txt && git rebase --continue 2>&1", "Successfully rebased")
	l.ok("git log --oneline -3", "Add n", "Edit b", "Edit b on main")
	l.fails("git rebase -i HEAD~2", "the lab has none")
	// cherry-pick and revert on main
	l.ok("git switch -q main && git cherry-pick -x topic", "[main ", "] Add n", " Date: ", "create mode 100644 n.txt")
	l.ok("git log -1 --format=%B", "(cherry picked from commit ")
	l.ok("git revert --no-edit HEAD", "Revert \"Add n\"", "delete mode 100644 n.txt")
	l.ok("git log -1 --format=%B", "Revert \"Add n\"\n\nThis reverts commit ")
	l.fails("git cherry-pick nope", "fatal: bad revision 'nope'")
	l.ok("git switch -q -c side HEAD~3 && sed -i 's/^c$/side/' f.txt && git commit -qam 'Side c' && git switch -q main && sed -i 's/^c$/main/' f.txt && git commit -qam 'Main c'")
	l.fails("git cherry-pick side", "CONFLICT (content)", "git cherry-pick --continue")
	l.ok("git status", "You are currently cherry-picking commit ")
	l.ok("git cherry-pick --abort && git status --short && git log --oneline -1", "Main c")
	l.fails("git cherry-pick --abort", "no cherry-pick in progress")
}

func TestGitReflogResetAndRm(t *testing.T) {
	l := gitRepo(t)
	l.ok("echo h >> f.txt && git commit -qam second && git switch -q -c side && git switch -q main")
	l.ok("git reflog", "HEAD@{0}: checkout: moving from side to main", "HEAD@{1}: checkout: moving from main to side", "HEAD@{2}: commit: second", "HEAD@{3}: commit (initial): base")
	l.ok("git reset --hard HEAD~1", "HEAD is now at ")
	l.ok("git reset --hard HEAD@{1} && git log --oneline -1", "second")
	l.ok("git reflog -1", "HEAD@{0}: reset: moving to HEAD@{1}")
	l.fails("git rm untracked.txt", "fatal: pathspec 'untracked.txt' did not match any files")
	l.ok("mkdir d && echo x > d/x && git add d && git commit -qm dir")
	l.fails("git rm d", "fatal: not removing 'd' recursively without -r")
	l.ok("git rm -r --cached d && git status --short", "D  d/x", "?? d/")
	l.ok("echo changed >> f.txt")
	l.fails("git rm f.txt", "the following file has local modifications", "f.txt")
	l.ok("git rm -f f.txt && ls", "d")
	l.ok("git reset -q HEAD f.txt && git restore f.txt && git status --short", "?? d/")
}

func TestGitCleanIgnoreBlameGrepShortlog(t *testing.T) {
	l := gitRepo(t)
	l.ok("printf 'tmp/\\n*.o\\n!keep.o\\n' > .gitignore && git add .gitignore && git commit -qm ignore && mkdir tmp src && touch tmp/x a.o keep.o src/new.c junk.txt")
	l.fails("git clean", "refusing to clean")
	if out := l.ok("git clean -n"); out != "Would remove junk.txt\nWould remove keep.o\n" {
		t.Fatalf("clean -n: %q", out)
	}
	l.ok("git clean -nd", "Would remove src/")
	l.ok("git clean -ndx", "Would remove a.o", "Would remove tmp/")
	l.ok("git check-ignore -v a.o tmp/x", ".gitignore:2:*.o\ta.o", ".gitignore:1:tmp/\ttmp/x")
	l.fails("git check-ignore keep.o junk.txt")
	l.ok("git clean -fd && ls", "a.o", "f.txt")
	if out := l.ok("ls"); strings.Contains(out, "junk.txt") || strings.Contains(out, "src") {
		t.Fatalf("clean -fd left files:\n%s", out)
	}
	l.ok("git config user.name 'Grace Hopper' && sed -i 's/^c$/C/' f.txt && git commit -qam 'Upper c'")
	blame := l.ok("git blame f.txt")
	if !strings.Contains(blame, "^19b94f6 (Lab User     2026-11-30 12:00:01 +0000 1) a\n") || !strings.Contains(blame, "(Grace Hopper 2026-11-30 ") || !strings.Contains(blame, " 3) C\n") {
		t.Fatalf("blame:\n%s", blame)
	}
	l.ok("git grep -n C", "f.txt:3:C")
	l.fails("git grep nothing-here")
	l.ok("git shortlog -sn", "     2\tLab User\n     1\tGrace Hopper\n")
}

func TestGitShowPathsDiffNamesAndRestoreSource(t *testing.T) {
	l := gitRepo(t)
	l.ok("echo h >> f.txt && echo n > n.txt && git add . && git commit -qm second")
	l.ok("git show HEAD~1:f.txt", "a\nb\nc\nd\ne\nf\ng\n")
	l.fails("git show HEAD~1:n.txt", "fatal: path 'n.txt' does not exist in 'HEAD~1'")
	if out := l.ok("git diff --name-status HEAD~1 HEAD"); out != "M\tf.txt\nA\tn.txt\n" {
		t.Fatalf("name-status: %q", out)
	}
	l.ok("git diff --stat HEAD~1", " f.txt | 1 +", " n.txt | 1 +", " 2 files changed, 2 insertions(+)")
	l.fails("git diff HEAD~5", "fatal: ambiguous argument 'HEAD~5'")
	l.ok("git restore --source=HEAD~1 f.txt && git status --short", " M f.txt")
	l.ok("git checkout HEAD -- f.txt && git status --short")
	l.ok("git show --name-only --oneline HEAD", "second", "f.txt", "n.txt")
}

func TestGitRevList(t *testing.T) {
	l := gitRepo(t)
	l.ok("echo more >> f.txt && git commit -qam second && echo again >> f.txt && git commit -qam third")
	if out := l.ok("git rev-list --count HEAD"); out != "3\n" {
		t.Fatalf("count: %q", out)
	}
	hashes := strings.Fields(l.ok("git rev-list HEAD"))
	if len(hashes) != 3 || len(hashes[0]) != 40 {
		t.Fatalf("rev-list: %q", hashes)
	}
	if head := strings.TrimSpace(l.ok("git rev-parse HEAD")); hashes[0] != head {
		t.Fatalf("newest first: %s vs HEAD %s", hashes[0], head)
	}
	if out := l.ok("git rev-list -n 1 HEAD"); out != hashes[0]+"\n" {
		t.Fatalf("-n 1: %q", out)
	}
	if out := l.ok("git rev-list --max-count=2 --count HEAD"); out != "2\n" {
		t.Fatalf("--max-count: %q", out)
	}
	if out := l.ok("git rev-list --count HEAD~2..HEAD"); out != "2\n" {
		t.Fatalf("range: %q", out)
	}
	l.fails("git rev-list --count", "requires a revision")
}

func TestGitBranchMergedTakesACommit(t *testing.T) {
	l := newLab(t)
	l.ok("git init -q app && cd app && echo a>a && git add . && git commit -qm one && git switch -c feature/health && echo b>b && git add b && git commit -qm two && git switch main && git merge feature/health")
	if out := l.ok("git branch --merged main"); out != "  feature/health\n* main\n" {
		t.Fatalf("--merged main: %q", out)
	}
	if out := l.ok("git branch --merged"); out != "  feature/health\n* main\n" {
		t.Fatalf("--merged: %q", out)
	}
	l.ok("git switch -q -c wip && echo c>c && git add c && git commit -qm three && git switch -q main")
	if out := l.ok("git branch --no-merged main"); out != "  wip\n" {
		t.Fatalf("--no-merged main: %q", out)
	}
	if out := l.ok("git branch --merged main 'feat*'"); out != "  feature/health\n" {
		t.Fatalf("--merged with pattern: %q", out)
	}
	if out := l.ok("git branch --merged wip"); out != "  feature/health\n* main\n  wip\n" {
		t.Fatalf("--merged wip: %q", out)
	}
}
