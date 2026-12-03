package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type devopsLab struct {
	ID      string            `json:"id"`
	Starter string            `json:"starter"`
	Initial map[string]string `json:"initialFiles"`
	Checks  []struct {
		Path     string  `json:"path"`
		Equals   *string `json:"equals"`
		SameAs   string  `json:"sameAs"`
		Sha256Of string  `json:"sha256Of"`
	} `json:"checks"`
}

// What a learner types after reading the starter; the app ships only the
// starter, so the answers live here.
var devopsLabSolutions = map[string]string{
	"files-contract":      "",
	"logs-pipeline":       "",
	"artifact-digest":     "",
	"readiness-gate":      "touch health/ready.flag && if test -f health/ready.flag; then echo healthy > rollout.txt; else echo blocked > rollout.txt; fi",
	"restore-with-writes": "cp backups/settings.conf live/settings.conf",
	"ci-evidence":         "cp src/app.conf release/app.conf && sh verify.sh",
}

// The starters run as written, and each lab's documented commands satisfy
// its checks, so a change to the shell cannot quietly break a course lab.
func TestDevOpsLabsAreSolvable(t *testing.T) {
	data, err := os.ReadFile("../../GopherForge/Resources/DevOpsLabs.json")
	if err != nil {
		t.Fatal(err)
	}
	var labs []devopsLab
	if err := json.Unmarshal(data, &labs); err != nil {
		t.Fatal(err)
	}
	for _, lab := range labs {
		t.Run(lab.ID, func(t *testing.T) {
			l := newLab(t)
			for p, v := range lab.Initial {
				dir := "/lab"
				for _, part := range strings.Split(p, "/")[:strings.Count(p, "/")] {
					dir += "/" + part
					l.state.Dirs[dir] = true
				}
				l.state.Files["/lab/"+p] = v
			}
			r := l.run(lab.Starter)
			// the CI lab's starter runs verify.sh before promotion on purpose
			if r.Status != 0 && lab.ID != "ci-evidence" {
				t.Fatalf("starter failed (%d):\n%s%s", r.Status, r.Stdout, r.Stderr)
			}
			solution, ok := devopsLabSolutions[lab.ID]
			if !ok {
				t.Fatal("no solution recorded")
			}
			if solution != "" {
				if r := l.run(solution); r.Status != 0 {
					t.Fatalf("solution failed:\n%s%s", r.Stdout, r.Stderr)
				}
			}
			files := l.state.Files
			for _, c := range lab.Checks {
				got, exists := files["/lab/"+c.Path]
				switch {
				case !exists:
					t.Fatalf("%s is missing", c.Path)
				case c.Equals != nil && got != *c.Equals:
					t.Fatalf("%s = %q, want %q", c.Path, got, *c.Equals)
				case c.SameAs != "" && got != files["/lab/"+c.SameAs]:
					t.Fatalf("%s differs from %s", c.Path, c.SameAs)
				case c.Sha256Of != "":
					sum := sha256.Sum256([]byte(files["/lab/"+c.Sha256Of]))
					if !strings.Contains(got, hex.EncodeToString(sum[:])) {
						t.Fatalf("%s = %q does not hold the digest of %s", c.Path, got, c.Sha256Of)
					}
				}
			}
		})
	}
}
