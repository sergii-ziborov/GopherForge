package main

import (
	"strings"
	"testing"
)

func TestIFSAssignment(t *testing.T) {
	l := newLab(t)
	// a prefix IFS splits only for read, and what read sets stays
	l.ok(`while IFS=, read -r a b; do echo "$a|$b"; done <<< "x,y"`, "x|y")
	l.ok(`IFS=: read -r user rest <<< "root:x:0"; echo "$user $rest"`, "root x:0")
	if out := l.ok(`echo "[$IFS]"`); out != "[ \t\n]\n" {
		t.Fatalf("a prefix IFS must not persist: %q", out)
	}
	// saving and restoring the default keeps splitting working
	l.ok(`old="$IFS"; IFS=:; set -- a:b; echo $1; IFS="$old"; v="x y"; for w in $v; do echo "<$w>"; done`, "a b\n<x>\n<y>")
	l.ok(`while IFS= read -r line; do echo "[$line]"; done <<< "  indented"`, "[  indented]")
	// IFS as a variable changes word splitting until it is unset
	if out := l.ok(`IFS=,; v="1,2,3"; for x in $v; do echo "[$x]"; done; unset IFS; for x in $v; do echo "<$x>"; done`); out != "[1]\n[2]\n[3]\n<1,2,3>\n" {
		t.Fatalf("%q", out)
	}
	// read keeps leading spaces only in REPLY, and -n/-d read part of a line
	l.ok(`read line <<< "  spaced  out  "; echo "[$line]"`, "[spaced  out]")
	l.ok(`read <<< "  keep  "; echo "[$REPLY]"`, "[  keep  ]")
	l.ok(`read -n 3 c <<< abcdef; read -d , d <<< "ab,cd"; echo "$c $d"`, "abc ab")
	l.ok(`read -p "Name: " name <<< bob; echo "$name"`, "bob")
	// base64's GNU long options
	l.ok(`echo aGVsbG8= | base64 --decode`, "hello")
	l.ok(`echo hello | base64 --wrap=0`, "aGVsbG8K")
}

func TestIndexedAndAssocArrays(t *testing.T) {
	l := newLab(t)
	l.ok(`fruits=(apple banana cherry); echo ${fruits[1]} ${#fruits[@]}`, "banana 3")
	if out := l.ok(`for f in "${fruits[@]}"; do echo "- $f"; done`); out != "- apple\n- banana\n- cherry\n" {
		t.Fatalf("%q", out)
	}
	l.ok(`fruits+=(date "elder berry"); echo "${fruits[@]}" ${#fruits[@]}`, "apple banana cherry date elder berry 5")
	l.ok(`unset 'fruits[1]'; echo ${!fruits[@]}`, "0 2 3 4")
	l.ok(`a=(x); a[3]=z; declare -p a`, `declare -a a=([0]="x" [3]="z")`)
	l.ok(`echo "${fruits[-1]}" "${fruits[@]:2:1}"`, "elder berry cherry")
	l.ok(`declare -A ages=([alice]=30 [bob]=25); ages[carol]=41; echo ${ages[alice]} ${#ages[@]}`, "30 3")
	if out := l.ok(`for k in "${!ages[@]}"; do echo "$k=${ages[$k]}"; done`); out != "alice=30\nbob=25\ncarol=41\n" {
		t.Fatalf("%q", out)
	}
	l.ok(`declare -p ages`, `declare -A ages=([alice]="30" [bob]="25" [carol]="41" )`)
	l.ok(`str="a,b,c"; IFS=, read -ra parts <<< "$str"; echo ${parts[2]} ${#parts[@]}`, "c 3")
	l.ok(`printf 'one\ntwo\n' > l.txt; mapfile -t lines < l.txt; readarray -t again < l.txt; echo ${#lines[@]} "${again[1]}"`, "2 two")
	l.ok(`f() { local -a tmp=(1 2); echo ${tmp[1]}; }; f; echo "[${tmp[@]}]"`, "2\n[]")
	// arrays stay out of env and are refused where bash needs a scalar
	if out := l.ok("env"); strings.Contains(out, "@a:") || strings.Contains(out, "fruits") {
		t.Fatalf("arrays leaked into env:\n%s", out)
	}
	l.ok(`n=fruits; echo ${!n}`, "apple")
	l.fails(`big=($(seq 1 600))`, "limits")
	r := l.run(`arr=(1 2 3); ((arr[1]++))`)
	if r.Status == 0 || !strings.Contains(r.Stderr, "arr[i]=$((arr[i] + 1))") {
		t.Fatalf("element arithmetic should explain the workaround: %+v", r)
	}
}

func TestArraysPersistAcrossPrompts(t *testing.T) {
	l := newLab(t)
	l.ok(`servers=(web api db); declare -A port=([web]=80 [api]=8080)`)
	l.ok(`echo ${servers[2]} ${port[api]}`, "db 8080")
	l.ok(`servers+=(cache)`)
	l.ok(`echo ${#servers[@]}`, "4")
	// probes (lab checks) see the arrays too, without changing them
	got := probe([]string{`echo "${servers[@]}"`}, l.state, nil)
	if got[0] != "web api db cache" {
		t.Fatalf("%q", got)
	}
	for k := range l.state.Vars {
		if k == "servers" || k == "port" {
			t.Fatalf("array stored as a scalar under %q", k)
		}
	}
	if err := validateState(l.state); err != nil {
		t.Fatal(err)
	}
	l.ok(`unset servers; echo "[${servers[@]}]"`, "[]")
}

func TestBashRematchAndPipestatus(t *testing.T) {
	l := newLab(t)
	l.ok(`[[ "v1.27.3" =~ ^v([0-9]+)\.([0-9]+) ]] && echo "major ${BASH_REMATCH[1]} minor ${BASH_REMATCH[2]} all ${BASH_REMATCH[0]}"`, "major 1 minor 27 all v1.27")
	l.ok(`[[ nope =~ ([0-9]+) ]]; echo "[${#BASH_REMATCH[@]}]"`, "[0]")
	l.ok(`true | false | true; echo ${PIPESTATUS[@]}`, "0 1 0")
	l.ok(`false; echo ${PIPESTATUS[0]}`, "1")
}

func TestTrapExit(t *testing.T) {
	l := newLab(t)
	if out := l.ok(`trap 'echo cleanup' EXIT; echo working`); out != "working\ncleanup\n" {
		t.Fatalf("%q", out)
	}
	// the trap runs after exit and after a set -e failure, with $? intact
	r := l.run(`trap 'echo "cleanup $?"' EXIT; echo start; exit 3`)
	if r.Status != 3 || r.Stdout != "start\ncleanup 3\n" {
		t.Fatalf("%+v", r)
	}
	r = l.run(`set -e; trap 'echo "cleanup $?"' EXIT; false; echo never`)
	if r.Status != 1 || r.Stdout != "cleanup 1\n" {
		t.Fatalf("%+v", r)
	}
	// scripts and subshells have their own EXIT trap
	l.ok(`printf 'trap "echo bye from script" EXIT\necho in script\n' > t.sh`)
	if out := l.ok(`sh t.sh; echo after`); out != "in script\nbye from script\nafter\n" {
		t.Fatalf("%q", out)
	}
	if out := l.ok(`(trap 'echo sub' EXIT; echo in-sub); echo out`); out != "in-sub\nsub\nout\n" {
		t.Fatalf("%q", out)
	}
	l.ok(`trap 'echo "failed with $?"' ERR; false; echo next`, "failed with 1\nnext")
	l.ok(`f() { trap 'echo returned' RETURN; echo in; }; f`, "in\nreturned")
	l.ok(`trap 'echo bye' EXIT INT; trap - INT; trap -p`, "trap -- 'echo bye' EXIT\nbye")
	l.ok(`trap '' TERM HUP`)
	l.fails(`trap 'echo x' FOO`, "invalid signal specification")
}

func TestProcessSubstitution(t *testing.T) {
	l := newLab(t)
	r := l.run(`diff <(echo a) <(echo b)`)
	if r.Status != 1 || r.Stdout != "1c1\n< a\n---\n> b\n" {
		t.Fatalf("%+v", r)
	}
	l.ok(`diff <(echo same) <(echo same) && echo equal`, "equal")
	l.ok(`while read l; do echo "got $l"; done < <(printf 'a\nb\n')`, "got a\ngot b")
	l.ok(`cat <(echo one) <(echo two)`, "one\ntwo")
	l.ok(`comm -12 <(printf 'a\nb\n') <(printf 'b\nc\n')`, "b")
	l.ok(`paste <(printf '1\n2\n') <(printf 'x\ny\n')`, "1\tx\n2\ty")
	l.ok(`echo 'export FROM_SUBST=yes' > env.sh; source <(cat env.sh); echo $FROM_SUBST`, "yes")
	l.fails(`echo hi > >(cat)`, ">(...) is unavailable")
	if _, ok := l.state.Files["/lab/dev/fd/63"]; ok {
		t.Fatal("process substitution must not write lab files")
	}
}

func TestEnvsubstWatchTimeout(t *testing.T) {
	l := newLab(t)
	l.ok(`export GREETING=hi; echo 'say ${GREETING} to $USER, $MISSING.' | envsubst`, "say hi to lab, .")
	l.ok(`echo 'a=$A b=$B' | A=1 B=2 envsubst '$A'`, "a=1 b=$B")
	r := l.run(`watch -n 5 echo hello`)
	if r.Status != 0 || !strings.HasPrefix(r.Stdout, "Every 5.0s: echo hello") || !strings.HasSuffix(r.Stdout, "\n\nhello\n") || !strings.Contains(r.Stderr, "does not repeat") {
		t.Fatalf("%+v", r)
	}
	l.ok(`timeout 5 echo hi`, "hi")
	l.ok(`timeout 1 sleep 3; echo "status $?"`, "status 124")
	r = l.run(`timeout x echo`)
	if r.Status != 125 || !strings.Contains(r.Stderr, "invalid time interval 'x'") {
		t.Fatalf("%+v", r)
	}
}

func TestSmallUtilities(t *testing.T) {
	l := newLab(t)
	l.ok(`printf 'a\nb\n' > p1; printf '1\n2\n3\n' > p2`)
	l.ok(`seq 1 5 | paste -sd+ | bc`, "15")
	if out := l.ok(`paste -d, p1 p2`); out != "a,1\nb,2\n,3\n" {
		t.Fatalf("%q", out)
	}
	l.ok(`tac p2`, "3\n2\n1")
	l.ok(`seq -f 'node-%02g' 1 2; echo -ne "a\tb\n"`, "node-01\nnode-02\na\tb")
	if out := l.ok(`printf 'NAME AGE\nalice 30\nbob 4\n' | column -t`); out != "NAME   AGE\nalice  30\nbob    4\n" {
		t.Fatalf("%q", out)
	}
	l.ok(`stat -c '%n %s %F %a' p1 .`, "p1 4 regular file 644\n. 4096 directory 755")
	l.ok(`stat p1`, "  File: p1\n  Size: 4", "Access: (0644/-rw-r--r--)")
	l.fails(`stat missing`, "cannot statx 'missing'")
	l.ok(`md5sum p1; echo -n hi | sha1sum`, "dd8c6a395b5dd36c56d23275028f526c  p1", "c22b5f9178342609428d6f51b2c5af4c0bde6a42  -")
	if out := l.ok(`yes | head -2`); out != "y\ny\n" {
		t.Fatalf("%q", out)
	}
	l.ok(`expr 1 + 2; expr 5 \* 4; expr length hello; expr substr hello 2 3; expr hello : 'h\(.*\)o'`, "3\n20\n5\nell\nell")
	r := l.run(`expr 0`)
	if r.Status != 1 || r.Stdout != "0\n" {
		t.Fatalf("%+v", r)
	}
	l.ok(`OPTIND=1; f() { while getopts "vn:" opt; do case $opt in v) echo verbose;; n) echo "name=$OPTARG";; esac; done; shift $((OPTIND-1)); echo "rest: $*"; }; f -v -n bob file1`, "verbose\nname=bob\nrest: file1")
	l.ok(`echo 'scale=2; 10/3' | bc; echo '2^10' | bc; echo '1/4' | bc -l`, "3.33\n1024\n.25")
	l.ok(`less p1; more p2`, "a\nb\n1\n2\n3")
	l.ok(`pushd /lab >/dev/null; mkdir -p sub; pushd sub; popd; pwd`, "~/sub ~ ~\n~ ~\n/lab")
	l.ok(`shopt -s nullglob; for f in *.nomatch; do echo "$f"; done; echo done`, "done")
	l.ok(`shopt nullglob`, "nullglob       \ton")
	l.ok(`shopt -u nullglob; for f in *.nomatch; do echo "$f"; done`, "*.nomatch")
	l.ok(`type -t cd; f() { :; }; type -t f; type -t if`, "builtin\nfunction\nkeyword")
	l.ok(`printf '#!/bin/bash\necho\n' > s.sh; echo '{}' > j.json; file s.sh j.json`, "s.sh: Bourne-Again shell script, ASCII text executable", "j.json: JSON text data")
	l.fails(`tar czf a.tgz p1`, "archives are not modelled")
}
