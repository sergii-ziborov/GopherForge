package main

import "testing"

func TestAwkArrays(t *testing.T) {
	l := newLab(t)
	logs := `printf '10.0.0.1 GET /a 200 120\n10.0.0.2 GET /b 500 30\n10.0.0.1 GET /c 200 50\n'`
	if out := l.ok(logs + ` | awk '{n[$1]++; b[$1]+=$5} END {for (k in n) print k, n[k], b[k]}'`); out != "10.0.0.1 2 170\n10.0.0.2 1 30\n" {
		t.Fatalf("per-IP totals: %q", out)
	}
	if out := l.ok(logs + ` | awk '{c[$4]++} END {for (s in c) printf "%s %d\n", s, c[s]}'`); out != "200 2\n500 1\n" {
		t.Fatalf("status counts: %q", out)
	}
	if out := l.ok(`printf 'a,x:y\nb,p:q\n' | awk -F, '{split($2, p, ":"); print p[1]}'`); out != "x\np\n" {
		t.Fatalf("split: %q", out)
	}
	// split returns the count, defaults to FS, and refills the array
	if out := l.ok(`awk 'BEGIN { n = split("a b  c", w); m = split("1-2", w, /-/); print n, m, length(w), w[2] }'`); out != "3 2 2 2\n" {
		t.Fatalf("split count: %q", out)
	}
	// numeric keys walk in numeric order
	if out := l.ok(`awk 'BEGIN { split("j k l m n o p q r s t", a); for (i in a) printf "%s", i; print "" }'`); out != "1234567891011\n" {
		t.Fatalf("numeric for-in: %q", out)
	}
	// membership, multi-subscript, delete, compound assignment, --
	prog := `BEGIN {
		g["web", "prod"] = 3; g["web", "prod"] *= 2; g["db", "dev"]--
		if (("web", "prod") in g) print "yes", g["web", "prod"]
		if (!("x" in g)) print "no x", length(g)
		for (k in g) { split(k, parts, SUBSEP); print parts[1] "/" parts[2] "=" g[k] }
		delete g["db", "dev"]; print length(g)
		delete g; print length(g)
	}`
	if out := l.ok("awk '" + prog + "'"); out != "yes 6\nno x 2\ndb/dev=-1\nweb/prod=6\n1\n0\n" {
		t.Fatalf("multi-subscript: %q", out)
	}
	l.fails(`awk 'BEGIN { while (1) a[i++] = 1 }'`, "10000 elements")
	l.fails(`awk 'BEGIN { x = 1; x[1] = 2 }'`, "scalar x")
	l.fails(`awk 'BEGIN { a[1] = 1; print a }'`, "array a")
	l.ok("help awk", "for (k in a)")
}
