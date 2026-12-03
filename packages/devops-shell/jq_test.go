package main

import (
	"strings"
	"testing"
)

func TestJQSubset(t *testing.T) {
	l := newLab(t)
	// pretty output keeps the input's key order, like jq
	if out := l.ok(`echo '{"name":"web","a":{"b":[1,2]},"e":{},"f":[]}' | jq .`); out != "{\n  \"name\": \"web\",\n  \"a\": {\n    \"b\": [\n      1,\n      2\n    ]\n  },\n  \"e\": {},\n  \"f\": []\n}\n" {
		t.Fatalf("%q", out)
	}
	cases := []struct{ filter, input, want string }{
		{`-r .name`, `{"name":"web"}`, "web\n"},
		{`-r '.items[].metadata.name'`, `{"items":[{"metadata":{"name":"a"}},{"metadata":{"name":"b"}}]}`, "a\nb\n"},
		{`'.items | length'`, `{"items":[1,2,3]}`, "3\n"},
		{`'.[] | select(.s == "Running") | .n'`, `[{"n":1,"s":"Running"},{"n":2,"s":"Failed"}]`, "1\n"},
		{`-c '{b: .a, c: "x", d: (.a + 1)}'`, `{"a":1}`, "{\"b\":1,\"c\":\"x\",\"d\":2}\n"},
		{`-c 'keys, keys_unsorted, to_entries'`, `{"z":1,"a":2}`, "[\"a\",\"z\"]\n[\"z\",\"a\"]\n[{\"key\":\"z\",\"value\":1},{\"key\":\"a\",\"value\":2}]\n"},
		{`-c 'with_entries(.value += 1)'`, `{"z":1,"a":2}`, "{\"z\":2,\"a\":3}\n"},
		{`-c 'sort, sort_by(-.), min, max, add, unique, map(. * 2), first, last, .[1:], .[-1]'`, `[3,1,2,1]`, "[1,1,2,3]\n[3,2,1,1]\n1\n3\n7\n[1,2,3]\n[6,2,4,2]\n3\n1\n[1,2,1]\n1\n"},
		{`-r '"\(.n)=\(.v)"'`, `{"n":"x","v":2}`, "x=2\n"},
		{`-c 'split(" "), ascii_upcase, test("WOR"; "i"), ltrimstr("hello "), @base64'`, `"hello world"`, "[\"hello\",\"world\"]\n\"HELLO WORLD\"\ntrue\n\"world\"\n\"aGVsbG8gd29ybGQ=\"\n"},
		{`-r '.[] | [.name, .ready] | @tsv'`, `[{"name":"a","ready":true},{"name":"b","ready":false}]`, "a\ttrue\nb\tfalse\n"},
		{`-r '@csv'`, `["a",1,null]`, "\"a\",1,\n"},
		{`-c 'group_by(.k) | map({k: .[0].k, total: (map(.v) | add)})'`, `[{"k":"a","v":1},{"k":"b","v":2},{"k":"a","v":3}]`, "[{\"k\":\"a\",\"total\":4},{\"k\":\"b\",\"total\":2}]\n"},
		{`-c '.a.b = 5 | .c |= 3 | del(.x)'`, `{"a":{"b":1},"x":2}`, "{\"a\":{\"b\":5},\"c\":3}\n"},
		{`-c '[.[] // 0], map(. // 0)'`, `[1,null,false,2]`, "[1,2]\n[1,0,0,2]\n"},
		{`'if . > 1 then "big" elif . == 1 then "one" else "small" end'`, `1`, "\"one\"\n"},
		{`'reduce .[] as $x (0; . + $x)'`, `[1,2,3,4]`, "10\n"},
		{`-c '[limit(2; .[])], [paths], [.. | numbers]'`, `{"a":[1,{"b":2}]}`, "[[1,{\"b\":2}]]\n[[\"a\"],[\"a\",0],[\"a\",1],[\"a\",1,\"b\"]]\n[1,2]\n"},
		{`-c 'sub("-"; "+"), gsub("(?<d>[0-9])"; "<\(.d)>")'`, `"a-1-2"`, "\"a+1-2\"\n\"a-<1>-<2>\"\n"},
		{`-r 'to_entries[] | "\(.key)=\(.value)"'`, `{"app":"web","tier":"fe"}`, "app=web\ntier=fe\n"},
		{`'has("a"), has("b"), (.a | tostring), ([.a] | contains([1]))'`, `{"a":1}`, "true\nfalse\n\"1\"\ntrue\n"},
		{`-r '.s | split("-") | map(tonumber) | join("/")'`, `{"s":"2026-01-02"}`, "2026/1/2\n"},
		{`-S -c .`, `{"b":2,"a":1}`, "{\"a\":1,\"b\":2}\n"},
		{`'.items[0].metadata.name'`, `{"items":[]}`, "null\n"},
		{`'try error("boom") catch .'`, `null`, "\"boom\"\n"},
		{`-c 'capture("(?<major>[0-9]+)\\.(?<minor>[0-9]+)")'`, `"v1.27"`, "{\"major\":\"1\",\"minor\":\"27\"}\n"},
	}
	for _, c := range cases {
		cmd := "echo '" + c.input + "' | jq " + c.filter
		if out := l.ok(cmd); out != c.want {
			t.Fatalf("%s\nwant %q\ngot  %q", cmd, c.want, out)
		}
	}
	// options and inputs
	l.ok(`jq -n --arg name web --argjson n 2 '{name: $name, n: ($n * 2)}' -c`, `{"name":"web","n":4}`)
	l.ok(`printf '{"a":1}\n{"a":2}\n' | jq -s 'map(.a) | add'`, "3")
	l.ok(`printf 'x\ny\n' | jq -R .`, "\"x\"\n\"y\"")
	l.ok(`echo 1 2 3 | jq -n '[inputs]' -c`, "[1,2,3]")
	l.ok(`jq -n '$ENV.USER, env.HOME'`, "\"lab\"\n\"/lab\"")
	l.ok(`echo '{"a":[1,2]}' | jq --tab .`, "{\n\t\"a\": [\n\t\t1,")
	l.ok(`echo '{"a":1}' > f.json && jq .a f.json`, "1")
	// errors and exit codes match jq's
	r := l.run(`echo '{"a":1}' | jq '.a.b'`)
	if r.Status != 5 || r.Stderr != "jq: error (at <stdin>:1): Cannot index number with \"b\"\n" {
		t.Fatalf("%+v", r)
	}
	r = l.run(`echo '{}' | jq '.a +'`)
	if r.Status != 3 || !strings.Contains(r.Stderr, "jq: 1 compile error") {
		t.Fatalf("%+v", r)
	}
	r = l.run(`echo '{"a":false}' | jq -e .a`)
	if r.Status != 1 || r.Stdout != "false\n" {
		t.Fatalf("%+v", r)
	}
	l.fails(`echo '{bad' | jq .`, "jq: error")
	l.fails(`jq -n 'def f: 1; f'`, "not available")

	// the main use: kubectl's JSON
	l.ok("kind create cluster")
	l.ok("kubectl create deployment web --image=nginx:1.27 --replicas=2 && kubectl rollout status deploy/web")
	names := l.ok(`kubectl get pods -o json | jq -r '.items[].metadata.name'`)
	if strings.Count(names, "web-") != 2 {
		t.Fatalf("%q", names)
	}
	l.ok(`kubectl get pods -o json | jq -r '.items[] | select(.status.phase == "Running") | "\(.metadata.name) \(.status.podIP)"'`, "10.244.")
	l.ok(`kubectl get deploy web -o json | jq '.spec.replicas, .status.readyReplicas'`, "2\n2")
	l.ok(`kubectl get deploy web -o yaml | yq '.spec.replicas'`, "2")
}

func TestYQOverYAML(t *testing.T) {
	l := newLab(t)
	l.ok(`printf 'a: 1\nb:\n  c: two\nlist: [x, y]\n' > f.yaml`)
	l.ok(`yq '.b.c' f.yaml`, "two")
	l.ok(`yq e '.list[1]' f.yaml`, "y")
	l.ok(`yq '.b' f.yaml`, "c: two")
	l.ok(`yq -o json '.b' f.yaml`, "{\n  \"c\": \"two\"\n}")
	l.ok(`cat f.yaml | yq '.a'`, "1")
	l.ok(`yq -i '.a = 5 | .b.d = "new"' f.yaml && cat f.yaml`, "a: 5\nb:\n  c: two\n  d: new")
	l.ok(`yq --version`, "version v4")
}
