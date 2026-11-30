package main

import "testing"

func TestGitEverydayWorkflow(t *testing.T) {
	l := newLab(t)
	l.ok("mkdir api && cd api && git init", "Initialized empty Git repository in /lab/api/.git/")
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
	l.fails("git merge a", "CONFLICT (content): Merge conflict in conflict.txt")
	l.ok("git status", "both modified:   conflict.txt")
	l.ok("cat conflict.txt", "<<<<<<< HEAD", ">>>>>>> a")
	l.ok("echo resolved > conflict.txt && git add conflict.txt && git commit -m 'Merge a'")
	l.ok("git log --oneline -3", "Merge a")
	l.fails("cd /lab && git status", "not a git repository")
}
