package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The labs that ship inside the app (GopherForge/Resources/TerminalLabs.json,
// written by scripts/terminal_labs.py): each setup runs, the checks fail on
// the untouched lab and pass once the published solution has run, prompt by
// prompt, the way a learner types it.
func TestTerminalLabsAreSolvable(t *testing.T) {
	data, err := os.ReadFile("../../GopherForge/Resources/TerminalLabs.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Labs []struct {
			ID       string            `json:"id"`
			Setup    string            `json:"setup"`
			Starter  string            `json:"starter"`
			Solution string            `json:"solution"`
			Initial  map[string]string `json:"initialFiles"`
			Checks   []struct {
				Description string  `json:"description"`
				Command     string  `json:"command"`
				Equals      *string `json:"equals"`
				Contains    *string `json:"contains"`
			} `json:"checks"`
		} `json:"labs"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Labs) < 15 {
		t.Fatalf("only %d labs", len(file.Labs))
	}
	for _, lab := range file.Labs {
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
			if lab.Setup != "" {
				if r := l.run(lab.Setup); r.Status != 0 {
					t.Fatalf("setup failed (%d): %s %s", r.Status, r.Stdout, r.Stderr)
				}
			}
			passes := func() []bool {
				var commands []string
				for _, c := range lab.Checks {
					commands = append(commands, c.Command)
				}
				var out []bool
				for i, got := range probe(commands, l.state, nil) {
					c := lab.Checks[i]
					switch {
					case c.Equals != nil:
						out = append(out, got == strings.TrimSpace(*c.Equals))
					case c.Contains != nil:
						out = append(out, strings.Contains(got, *c.Contains))
					default:
						out = append(out, got != "")
					}
				}
				return out
			}
			all := func(v []bool) bool {
				for _, ok := range v {
					if !ok {
						return false
					}
				}
				return len(v) > 0
			}
			if all(passes()) {
				t.Fatal("checks pass before the lab is solved")
			}
			for _, line := range strings.Split(lab.Starter, "\n") {
				// the starter's first lines are suggestions a learner taps; none may fail badly
				if strings.HasPrefix(line, "nano ") || strings.TrimSpace(line) == "" {
					continue
				}
				_ = run(line, l.state, nil) // run on a copy: suggestions must not crash the shell
			}
			if r := l.run(lab.Solution); r.Status != 0 {
				t.Fatalf("solution failed (%d):\n%s\n%s", r.Status, r.Stdout, r.Stderr)
			}
			for i, ok := range passes() {
				if !ok {
					c := lab.Checks[i]
					r := run(c.Command, l.state, nil)
					t.Errorf("check %q fails after the solution: %q (exit %d: %s)", c.Description, strings.TrimSpace(r.Stdout), r.Status, r.Stderr)
				}
			}
		})
	}
}
