#!/usr/bin/env python3
"""Writes GopherForge/Resources/TerminalLabs.json: the terminal labs that ship
inside the app (no course download), and the hints, levels and solutions for
the labs that come with the DevOps and Kubernetes course packs.

  python3 scripts/terminal_labs.py

packages/devops-shell/labs_terminal_test.go checks every lab: its setup runs,
its checks fail before the solution and pass after it.
"""
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / 'GopherForge/Resources/TerminalLabs.json'


def check(description, command, equals=None, contains=None):
    c = {'path': None, 'description': description, 'command': command}
    if equals is not None:
        c['equals'] = equals
    if contains is not None:
        c['contains'] = contains
    return c


def lab(id, track, level, minutes, title, objective, instructions, starter, checks, hints, solution, files=None, setup=None):
    out = {'id': id, 'title': title, 'objective': objective, 'instructions': instructions,
           'initialFiles': files or {}, 'starter': starter, 'checks': checks,
           'track': track, 'level': level, 'minutes': minutes, 'hints': hints, 'solution': solution}
    if setup:
        out['setup'] = setup
    return out


ACCESS_LOG = '''10.0.0.7 - - [30/Nov/2026:09:00:01 +0000] "GET / HTTP/1.1" 200 512
10.0.0.3 - - [30/Nov/2026:09:00:02 +0000] "GET /api/orders HTTP/1.1" 200 1290
10.0.0.7 - - [30/Nov/2026:09:00:04 +0000] "POST /api/login HTTP/1.1" 500 87
10.0.0.9 - - [30/Nov/2026:09:00:05 +0000] "GET /health HTTP/1.1" 200 2
10.0.0.7 - - [30/Nov/2026:09:00:07 +0000] "GET /api/orders HTTP/1.1" 502 0
10.0.0.3 - - [30/Nov/2026:09:00:08 +0000] "GET /static/app.js HTTP/1.1" 200 40211
10.0.0.7 - - [30/Nov/2026:09:00:09 +0000] "POST /api/login HTTP/1.1" 500 87
10.0.0.5 - - [30/Nov/2026:09:00:11 +0000] "GET /api/orders/42 HTTP/1.1" 404 19
10.0.0.3 - - [30/Nov/2026:09:00:12 +0000] "GET /api/orders HTTP/1.1" 200 1301
10.0.0.9 - - [30/Nov/2026:09:00:15 +0000] "GET /health HTTP/1.1" 200 2
'''

GO_MAIN = '''package main

import (
	"fmt"
	"net/http"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, "orders ok")
	})
	http.ListenAndServe(":8080", nil)
}
'''

LABS = [
    # ── Linux and text ──────────────────────────────────────────────
    lab('linux-find-logs', 'linux', 'Beginner', 5,
        'Find every log on a server',
        'List all .log files under /lab, sorted, in logs.txt.',
        'A server keeps logs in several places. Use find to locate every file whose name ends in .log anywhere under /lab, sort the paths, and save them to /lab/logs.txt (one path per line). Start with tree or ls -R to look around.',
        'tree\nfind . -name "*.log"\n',
        [check('logs.txt lists 3 log files', 'wc -l < /lab/logs.txt', equals='3'),
         check('The nginx access log is in the list', 'grep -c "nginx/access.log" /lab/logs.txt', equals='1'),
         check('Config files are not in the list', 'grep -c "\\.ini" /lab/logs.txt || true', equals='0')],
        ['find PATH -name "*.log" matches file names with a glob; quote the glob so the shell does not expand it.',
         'Pipe the result into sort and redirect with > to write the file: find … | sort > logs.txt'],
        'cd /lab\nfind . -name "*.log" | sort > logs.txt\ncat logs.txt',
        files={'var/log/nginx/access.log': ACCESS_LOG, 'var/log/app/app.log': 'INFO start\n',
               'var/log/app/worker.log': 'INFO idle\n', 'etc/app/config.ini': 'port=8080\n',
               'home/deploy/notes.txt': 'rotate logs weekly\n'}),
    lab('linux-count-errors', 'linux', 'Beginner', 5,
        'Count server errors in an access log',
        'Write the number of 5xx responses in access.log to errors.txt.',
        'access.log is in the nginx combined format: the status code is the 9th field. Count the requests that answered with a 5xx status and write only the number to /lab/errors.txt. Then list which paths failed.',
        'head -3 access.log\nawk \'{print $9}\' access.log\n',
        [check('errors.txt holds the number of 5xx responses', 'cat /lab/errors.txt', equals='3')],
        ['awk \'{print $9}\' prints the status column; grep "^5" keeps the 5xx ones.',
         'grep -c counts matching lines, and wc -l counts lines from a pipe.',
         'awk \'$9 >= 500\' access.log | wc -l > errors.txt'],
        "cd /lab\nawk '$9 >= 500' access.log | wc -l > errors.txt\ncat errors.txt",
        files={'access.log': ACCESS_LOG}),
    lab('linux-top-clients', 'linux', 'Intermediate', 8,
        'Find the noisiest client',
        'Rank client IPs by request count and save the top 3 to top.txt.',
        'Someone is hammering the login endpoint. From access.log, count requests per client IP (the first field), sort from most to fewest, and save the top three lines to /lab/top.txt. The classic pipeline is cut or awk, then sort, uniq -c, sort -rn and head.',
        "awk '{print $1}' access.log | sort\n",
        [check('top.txt has three lines', 'wc -l < /lab/top.txt', equals='3'),
         check('10.0.0.7 is the noisiest client', 'head -1 /lab/top.txt', contains='10.0.0.7'),
         check('Each line starts with a count', 'head -1 /lab/top.txt', contains='4')],
        ['uniq only collapses adjacent duplicates, so sort before uniq -c.',
         'sort -rn sorts numbers from largest to smallest; head -3 keeps three lines.'],
        "cd /lab\nawk '{print $1}' access.log | sort | uniq -c | sort -rn | head -3 > top.txt\ncat top.txt",
        files={'access.log': ACCESS_LOG}),
    lab('linux-sed-config', 'linux', 'Beginner', 5,
        'Edit a config without an editor',
        'Switch app.env to production values with sed -i.',
        'Automation cannot open nano. Using sed -i, change /lab/app.env so that LOG_LEVEL is info and PORT is 9090. Leave the other lines as they are. Check the result with cat or diff against app.env.example.',
        'cat app.env\n',
        [check('LOG_LEVEL is info', 'grep "^LOG_LEVEL=" /lab/app.env', equals='LOG_LEVEL=info'),
         check('PORT is 9090', 'grep "^PORT=" /lab/app.env', equals='PORT=9090'),
         check('The other settings are untouched', 'grep -c "^DATABASE_URL=postgres://orders@db/orders$" /lab/app.env', equals='1')],
        ["sed -i 's/OLD/NEW/' FILE rewrites the file in place.",
         "Anchor the match to the start of the line: sed -i 's/^PORT=.*/PORT=9090/' app.env"],
        "cd /lab\nsed -i 's/^LOG_LEVEL=.*/LOG_LEVEL=info/' app.env\nsed -i 's/^PORT=.*/PORT=9090/' app.env\ncat app.env",
        files={'app.env': 'PORT=8080\nLOG_LEVEL=debug\nDATABASE_URL=postgres://orders@db/orders\n',
               'app.env.example': 'PORT=9090\nLOG_LEVEL=info\nDATABASE_URL=postgres://orders@db/orders\n'}),
    lab('linux-safe-script', 'linux', 'Intermediate', 10,
        'Write a script that fails safely',
        'Finish rotate.sh: usage error without an argument, otherwise rotate the file.',
        'rotate.sh should take one argument, a file name. Without it, print a usage line to stderr and exit with status 2. With it, move FILE to FILE.1 and create an empty FILE. Start the script with set -euo pipefail. Open it with nano rotate.sh, then test it with sh rotate.sh and sh rotate.sh app.log.',
        'cat rotate.sh\nnano rotate.sh\n',
        [check('Without an argument it exits with status 2', 'sh /lab/rotate.sh >/dev/null 2>&1; echo $?', equals='2'),
         check('With a file it creates FILE.1 and an empty FILE', 'cd /lab && echo x > probe.txt && sh rotate.sh probe.txt >/dev/null 2>&1 && test -s probe.txt.1 && test ! -s probe.txt && echo rotated', equals='rotated'),
         check('The script uses strict mode', 'grep -c "set -euo pipefail" /lab/rotate.sh', equals='1')],
        ['if [ $# -ne 1 ]; then … fi checks the number of arguments; >&2 sends a message to stderr.',
         'exit 2 ends the script with status 2; mv "$1" "$1.1" and : > "$1" rotate the file.'],
        "cd /lab\ncat > rotate.sh <<'SH'\n#!/bin/sh\nset -euo pipefail\nif [ $# -ne 1 ]; then\n  echo \"usage: rotate.sh FILE\" >&2\n  exit 2\nfi\nmv \"$1\" \"$1.1\"\n: > \"$1\"\necho \"rotated $1\"\nSH\nsh rotate.sh app.log",
        files={'rotate.sh': '#!/bin/sh\n# usage: rotate.sh FILE\n# TODO: strict mode, usage check, rotate FILE to FILE.1\n',
               'app.log': 'INFO one\nINFO two\n'}),
    lab('linux-jq-health', 'linux', 'Intermediate', 8,
        'Query JSON with jq',
        'From deployments.json, list deployments that are not fully ready.',
        'deployments.json is the output of kubectl get deploy -o json. Write the names of deployments whose readyReplicas is lower than replicas to /lab/unhealthy.txt, one per line. jq -r prints raw strings without quotes.',
        "jq '.items[0]' deployments.json\njq -r '.items[].metadata.name' deployments.json\n",
        [check('unhealthy.txt names payments and search', 'tr "\\n" " " < /lab/unhealthy.txt', equals='payments search')],
        ["select(COND) keeps only the items where COND is true.",
         "jq -r '.items[] | select(.status.readyReplicas < .spec.replicas) | .metadata.name' deployments.json"],
        "cd /lab\njq -r '.items[] | select(.status.readyReplicas < .spec.replicas) | .metadata.name' deployments.json > unhealthy.txt\ncat unhealthy.txt",
        files={'deployments.json': json.dumps({'kind': 'List', 'items': [
            {'metadata': {'name': n}, 'spec': {'replicas': r}, 'status': {'readyReplicas': ready}}
            for n, r, ready in [('web', 3, 3), ('payments', 3, 1), ('search', 2, 0), ('worker', 1, 1)]]}, indent=2) + '\n'}),

    # ── Git ─────────────────────────────────────────────────────────
    lab('git-first-repo', 'git', 'Beginner', 5,
        'Start a repository',
        'Put the app under Git with a .gitignore and a first commit.',
        'In /lab/app, create a repository, add a .gitignore that keeps *.log files and the bin/ folder out, and make the first commit with the source files. git status should be clean afterwards.',
        'cd app\nls -a\ngit init\n',
        [check('There is exactly one commit', 'cd /lab/app && git log --oneline | wc -l', equals='1'),
         check('main.go and .gitignore are committed', 'cd /lab/app && git ls-files | tr "\\n" " "', contains='.gitignore'),
         check('No log file or binary is tracked', 'cd /lab/app && git ls-files | grep -c -E "log|bin/" || true', equals='0'),
         check('The working tree is clean', 'cd /lab/app && git status --porcelain | wc -l', equals='0')],
        ['printf "*.log\\nbin/\\n" > .gitignore writes both patterns.',
         'git add . respects .gitignore; git status shows what would be committed.'],
        'cd /lab/app\ngit init\nprintf "*.log\\nbin/\\n" > .gitignore\ngit add .\ngit commit -m "Initial commit"\ngit status',
        files={'app/main.go': GO_MAIN, 'app/go.mod': 'module orders\n\ngo 1.23\n', 'app/README.md': '# orders\n',
               'app/debug.log': 'panic: nil map\n', 'app/bin/orders': 'ELF\n'}),
    lab('git-feature-branch', 'git', 'Beginner', 8,
        'Ship a feature branch',
        'Add a health endpoint on a branch and merge it into main.',
        'The repository in /lab/app is on main. Create a branch feature/health, add a file health.go, commit it there, then switch back to main and merge the branch. Check the result with git log --oneline --graph.',
        'cd /lab/app\ngit log --oneline\ngit switch -c feature/health\n',
        [check('main contains health.go', 'cd /lab/app && git show main:health.go >/dev/null && echo yes', equals='yes'),
         check('feature/health is merged into main', 'cd /lab/app && git branch --merged main', contains='feature/health'),
         check('main is checked out', 'cd /lab/app && git branch --show-current', equals='main')],
        ['git switch -c NAME creates a branch and moves to it.',
         'After committing, git switch main, then git merge feature/health.'],
        'cd /lab/app\ngit switch -c feature/health\nprintf "package main\\n\\n// health answers load balancer checks.\\n" > health.go\ngit add health.go\ngit commit -m "Add health endpoint"\ngit switch main\ngit merge feature/health\ngit log --oneline --graph',
        files={'app/main.go': GO_MAIN},
        setup='cd /lab/app && git init -q && git add . && git commit -qm "Initial commit" && cd /lab'),
    lab('git-merge-conflict', 'git', 'Intermediate', 10,
        'Resolve a merge conflict',
        'Merge feature/timeouts into main and keep both changes.',
        'Both branches changed config.yaml. Merge feature/timeouts into main. The file will contain conflict markers: keep port 9090 from main and the timeout line from the branch, remove the markers, then git add and git commit to finish the merge.',
        'cd /lab/app\ngit status\ngit merge feature/timeouts\n',
        [check('The merge is committed (two parents)', 'cd /lab/app && git log -1 --format=%p | wc -w | tr -d " "', equals='2'),
         check('No conflict markers remain', 'cd /lab/app && grep -c -E "^(<<<<<<<|=======|>>>>>>>)" config.yaml || true', equals='0'),
         check('port is 9090', 'cd /lab/app && grep "^port:" config.yaml', equals='port: 9090'),
         check('The timeout from the branch is kept', 'cd /lab/app && grep -c "^timeout: 5s" config.yaml', equals='1')],
        ['cat config.yaml shows both sides between <<<<<<< and >>>>>>>.',
         'Write the resolved file (nano config.yaml or cat > config.yaml), then git add config.yaml and git commit.'],
        "cd /lab/app\ngit merge feature/timeouts\nprintf 'name: orders\\nport: 9090\\ntimeout: 5s\\n' > config.yaml\ngit add config.yaml\ngit commit -m \"Merge feature/timeouts\"\ngit log --oneline --graph",
        files={'app/config.yaml': 'name: orders\nport: 8080\n'},
        setup="cd /lab/app && git init -q && git add . && git commit -qm 'Initial config' && git switch -q -c feature/timeouts && printf 'name: orders\\nport: 8080\\ntimeout: 5s\\n' > config.yaml && git commit -qam 'Add request timeout' && git switch -q main && printf 'name: orders\\nport: 9090\\n' > config.yaml && git commit -qam 'Move to port 9090' && cd /lab"),
    lab('git-revert', 'git', 'Intermediate', 6,
        'Undo a bad commit on a shared branch',
        'Take back the commit that logs passwords, without rewriting history.',
        'main has already been pushed, so the history must not change. Find the commit "Log login requests" with git log, and undo it with a new commit. The password logging line must be gone from login.go while the commits after it stay.',
        'cd /lab/app\ngit log --oneline\ngit show HEAD~1\n',
        [check('login.go no longer logs passwords', 'cd /lab/app && grep -c password login.go || true', equals='0'),
         check('History was kept: four commits', 'cd /lab/app && git log --oneline | wc -l', equals='4'),
         check('The last commit is a revert', 'cd /lab/app && git log -1 --format=%s', contains='Revert')],
        ['git revert COMMIT makes a new commit that does the opposite of COMMIT.',
         'Use the hash from git log --oneline, or HEAD~1 for the commit before the last.'],
        'cd /lab/app\ngit revert --no-edit HEAD~1\ngit log --oneline',
        files={'app/login.go': 'package main\n\nfunc login(user, pass string) {\n}\n'},
        setup="cd /lab/app && git init -q && git add . && git commit -qm 'Add login' && printf 'package main\\n\\nimport \"log\"\\n\\nfunc login(user, pass string) {\\n\\tlog.Println(\"login\", user, \"password\", pass)\\n}\\n' > login.go && git commit -qam 'Log login requests' && echo '# orders' > README.md && git add README.md && git commit -qm 'Add README' && cd /lab"),
    lab('git-reflog', 'git', 'Advanced', 8,
        'Recover a lost commit',
        'Bring back the metrics commit that a hard reset threw away.',
        'Someone ran git reset --hard HEAD~1 and the commit "Add metrics" vanished from git log. Git still remembers where HEAD has been: find the commit in git reflog and move main back to it.',
        'cd /lab/app\ngit log --oneline\ngit reflog\n',
        [check('"Add metrics" is back on main', 'cd /lab/app && git log --oneline main | grep -c "Add metrics"', equals='1'),
         check('metrics.go exists again', 'test -f /lab/app/metrics.go && echo yes', equals='yes')],
        ['git reflog lists every position of HEAD, newest first, as HEAD@{N}.',
         'git reset --hard HEAD@{1} (or the commit hash) moves the branch back.'],
        'cd /lab/app\ngit reflog\ngit reset --hard HEAD@{1}\ngit log --oneline',
        files={'app/main.go': GO_MAIN},
        setup="cd /lab/app && git init -q && git add . && git commit -qm 'Initial commit' && echo 'package main' > metrics.go && git add metrics.go && git commit -qm 'Add metrics' && git reset -q --hard HEAD~1 && cd /lab"),

    # ── Docker ──────────────────────────────────────────────────────
    lab('docker-first-image', 'docker', 'Beginner', 10,
        'Containerise a Go service',
        'Build orders:1.0 from a Dockerfile and run it on port 8080.',
        'The Go service in /lab/app listens on :8080. Write app/Dockerfile with a multi-stage build (golang:1.23 to compile, gcr.io/distroless/static-debian12 to run), build it as orders:1.0, and run a container named orders that publishes port 8080. curl localhost:8080 should answer.',
        'cd /lab/app\ncat main.go\nnano Dockerfile\n',
        [check('Image orders:1.0 exists', "docker images orders:1.0 --format '{{.Repository}}:{{.Tag}}'", equals='orders:1.0'),
         check('Container orders is running', "docker inspect orders --format '{{.State.Status}}'", equals='running'),
         check('localhost:8080 answers 200', "curl -s -o /dev/null -w '%{http_code}' localhost:8080", equals='200')],
        ['A build stage: FROM golang:1.23 AS build, WORKDIR /src, COPY . ., RUN CGO_ENABLED=0 go build -o /app .',
         'The final stage: FROM gcr.io/distroless/static-debian12, COPY --from=build /app /app, EXPOSE 8080, ENTRYPOINT ["/app"].',
         'docker build -t orders:1.0 . then docker run -d --name orders -p 8080:8080 orders:1.0'],
        "cd /lab/app\ncat > Dockerfile <<'EOF'\nFROM golang:1.23 AS build\nWORKDIR /src\nCOPY . .\nRUN CGO_ENABLED=0 go build -o /app .\n\nFROM gcr.io/distroless/static-debian12\nCOPY --from=build /app /app\nEXPOSE 8080\nENTRYPOINT [\"/app\"]\nEOF\ndocker build -t orders:1.0 .\ndocker run -d --name orders -p 8080:8080 orders:1.0\ncurl -s localhost:8080",
        files={'app/main.go': GO_MAIN, 'app/go.mod': 'module orders\n\ngo 1.23\n'}),
    lab('docker-slim-image', 'docker', 'Intermediate', 8,
        'Shrink an 800 MB image',
        'Rebuild orders as orders:slim under 20 MB with a multi-stage build.',
        'app/Dockerfile ships the whole Go toolchain in the final image. Look at docker images and docker history to see why it is large, then change the Dockerfile so the final stage holds only the binary, and build it as orders:slim.',
        'cd /lab/app\ncat Dockerfile\ndocker build -t orders:fat .\ndocker images orders\n',
        [check('orders:slim is 9.8MB', "docker images orders:slim --format '{{.Size}}'", equals='9.8MB'),
         check('The Dockerfile has two stages', 'grep -c "^FROM" /lab/app/Dockerfile', equals='2')],
        ['Name the first stage: FROM golang:1.23 AS build.',
         'Start the second stage FROM scratch or a distroless image and COPY --from=build only the binary; build it with CGO_ENABLED=0.'],
        "cd /lab/app\ncat > Dockerfile <<'EOF'\nFROM golang:1.23 AS build\nWORKDIR /src\nCOPY . .\nRUN CGO_ENABLED=0 go build -o /app .\n\nFROM scratch\nCOPY --from=build /app /app\nENTRYPOINT [\"/app\"]\nEOF\ndocker build -t orders:slim .\ndocker images orders",
        files={'app/main.go': GO_MAIN, 'app/go.mod': 'module orders\n\ngo 1.23\n',
               'app/Dockerfile': 'FROM golang:1.23\nWORKDIR /src\nCOPY . .\nRUN go build -o /app .\nCMD ["/app"]\n'}),
    lab('docker-crash-env', 'docker', 'Beginner', 6,
        'A database container keeps exiting',
        'Find why db exited and run it again with a password and a named volume.',
        'A teammate started Postgres as a container named db and it stopped at once. Read its logs to find out why. Then remove it and start db again from postgres:16 with the missing setting, and keep its data in a volume named pgdata mounted at /var/lib/postgresql/data.',
        'docker ps -a\ndocker logs db\n',
        [check('db is running', "docker inspect db --format '{{.State.Status}}'", equals='running'),
         check('db stores its data in the pgdata volume', "docker inspect db --format '{{range .Mounts}}{{.Name}}{{end}}'", equals='pgdata')],
        ['The log says which environment variable is missing; pass it with -e NAME=value.',
         'docker rm db frees the name. -v pgdata:/var/lib/postgresql/data creates and mounts the volume.'],
        'docker logs db\ndocker rm db\ndocker run -d --name db -e POSTGRES_PASSWORD=s3cret -v pgdata:/var/lib/postgresql/data postgres:16\ndocker ps',
        setup='docker run -d --name db postgres:16 >/dev/null && sleep 2'),
    lab('docker-network', 'docker', 'Intermediate', 8,
        'Connect containers by name',
        'Put web and cache on one network so web reaches cache by name.',
        'Containers on the default bridge cannot find each other by name. Create a network called shop, run redis:7 as cache and nginx:1.27 as web on it, and confirm from inside web that the name cache resolves (docker exec web sh -c "getent hosts cache").',
        'docker network ls\ndocker network create shop\n',
        [check('cache is on the shop network', "docker inspect cache --format '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}'", contains='shop'),
         check('web is on the shop network', "docker inspect web --format '{{range $k, $v := .NetworkSettings.Networks}}{{$k}} {{end}}'", contains='shop'),
         check('web resolves cache by name', "docker exec web sh -c 'getent hosts cache'", contains='cache')],
        ['docker run --network shop puts a container on the network at start.',
         'docker network connect shop web adds a running container to it.'],
        "docker network create shop\ndocker run -d --name cache --network shop redis:7\ndocker run -d --name web --network shop nginx:1.27\ndocker exec web sh -c 'getent hosts cache'"),
    lab('docker-compose', 'docker', 'Intermediate', 10,
        'Run a stack with Compose',
        'Describe web and cache in compose.yaml and start both with one command.',
        'In /lab/stack, write compose.yaml with two services: web from nginx:1.27 publishing port 8080 to 80, and cache from redis:7, with web depending on cache. Start it with docker compose up -d and check it with docker compose ps and curl localhost:8080.',
        'cd /lab/stack\nnano compose.yaml\n',
        [check('Both services are running', "cd /lab/stack && docker compose ps --format '{{.Service}} {{.State}}' | sort | tr '\\n' ' '", equals='cache running web running'),
         check('localhost:8080 answers 200', "curl -s -o /dev/null -w '%{http_code}' localhost:8080", equals='200')],
        ['Top level key services:, then one key per service with image: and, for web, ports: ["8080:80"].',
         'depends_on: [cache] starts cache first; docker compose up -d runs everything in the background.'],
        "cd /lab/stack\ncat > compose.yaml <<'EOF'\nservices:\n  web:\n    image: nginx:1.27\n    ports:\n      - \"8080:80\"\n    depends_on: [cache]\n  cache:\n    image: redis:7\nEOF\ndocker compose up -d\ndocker compose ps",
        files={'stack/README.md': 'Write compose.yaml here.\n'}),

    # ── Services (systemd) ──────────────────────────────────────────
    lab('systemd-fix-unit', 'services', 'Intermediate', 8,
        'Fix a service that will not start',
        'orders.service fails with 203/EXEC: fix it, start it and enable it at boot.',
        'The orders service fails right after boot. Use systemctl status orders and journalctl -u orders to find the cause. The binary was installed to /lab/bin/orders. Fix the unit file, reload systemd, restart the service and enable it so it starts at boot.',
        'systemctl status orders\njournalctl -u orders -n 10\ncat orders.service\n',
        [check('orders is active', 'systemctl is-active orders', equals='active'),
         check('orders starts at boot', 'systemctl is-enabled orders', equals='enabled'),
         check('It listens on port 9090', 'lsof -nP -iTCP:9090 -sTCP:LISTEN', contains='orders')],
        ['status=203/EXEC means systemd could not find or run the ExecStart program.',
         "Fix ExecStart in orders.service (sed -i or nano), then systemctl daemon-reload.",
         'systemctl enable --now orders enables and starts in one go.'],
        "sed -i 's#/usr/local/bin/orders#/lab/bin/orders#' /lab/orders.service\nsystemctl daemon-reload\nsystemctl enable --now orders\nsystemctl status orders",
        files={'bin/orders': '#!/bin/sh\n# the orders binary\n',
               'orders.service': '[Unit]\nDescription=Orders API\nAfter=network.target\n\n[Service]\nExecStart=/usr/local/bin/orders --port 9090\nRestart=on-failure\n\n[Install]\nWantedBy=multi-user.target\n'},
        setup='systemctl start orders >/dev/null 2>&1 || true'),
    lab('systemd-new-unit', 'services', 'Intermediate', 10,
        'Run a worker as a service',
        'Write reports.service so the worker restarts on failure and starts at boot.',
        'The report worker is installed at /lab/bin/reports and listens on port 7070. Write /lab/reports.service with a Description, ExecStart running the binary with --port 7070, Restart=on-failure, and an [Install] section for multi-user.target. Then enable and start it.',
        'ls bin\ncat /lab/bin/reports\nnano reports.service\n',
        [check('reports is active', 'systemctl is-active reports', equals='active'),
         check('reports starts at boot', 'systemctl is-enabled reports', equals='enabled'),
         check('It restarts on failure', 'systemctl show reports -p Restart', equals='Restart=on-failure'),
         check('It listens on port 7070', 'lsof -nP -iTCP:7070 -sTCP:LISTEN', contains='reports')],
        ['A unit has three sections: [Unit], [Service] and [Install].',
         'WantedBy=multi-user.target in [Install] is what enable hooks into.'],
        "cat > /lab/reports.service <<'EOF'\n[Unit]\nDescription=Report worker\n\n[Service]\nExecStart=/lab/bin/reports --port 7070\nRestart=on-failure\n\n[Install]\nWantedBy=multi-user.target\nEOF\nsystemctl daemon-reload\nsystemctl enable --now reports\nsystemctl status reports",
        files={'bin/reports': '#!/bin/sh\n# the report worker\n'}),

    # ── Helm ────────────────────────────────────────────────────────
    lab('helm-install', 'helm', 'Intermediate', 10,
        'Install a chart with your own values',
        'Create a chart and install it as release web with 3 replicas from prod.yaml.',
        'A cluster is running. Create a chart named web with helm create, write prod.yaml that sets replicaCount to 3, and install the release web with -f prod.yaml. Check it with helm list and kubectl get deploy web.',
        'helm create web\ncat web/values.yaml\n',
        [check('Release web is deployed', 'helm list -q', contains='web'),
         check('Deployment web has 3 ready replicas', "kubectl get deploy web -o jsonpath='{.status.readyReplicas}'", equals='3'),
         check('The values came from a file', 'helm get values web', contains='replicaCount: 3')],
        ['A values file only needs the keys you change: echo "replicaCount: 3" > prod.yaml',
         'helm install web ./web -f prod.yaml, then kubectl rollout status deploy/web.'],
        'helm create web\necho "replicaCount: 3" > prod.yaml\nhelm install web ./web -f prod.yaml\nkubectl rollout status deploy/web\nhelm list',
        setup='kind create cluster >/dev/null'),
    lab('helm-rollback', 'helm', 'Advanced', 8,
        'Roll back a bad release',
        'Upgrade 2 of release web broke it: roll back to the working revision.',
        'Release web was upgraded with an image tag that does not exist and its pods cannot start. Use helm history web to find the last good revision and roll back to it. Then confirm the Deployment runs nginx:1.27.3 again.',
        'helm history web\nkubectl get pods\n',
        [check('Deployment web runs nginx:1.27.3', "kubectl get deploy web -o jsonpath='{.spec.template.spec.containers[0].image}'", equals='nginx:1.27.3'),
         check('The latest revision is a rollback to 1', 'helm history web', contains='Rollback to 1')],
        ['helm history shows every revision and its status.',
         'helm rollback web 1 creates a new revision with revision 1\'s values.'],
        'helm history web\nhelm rollback web 1\nhelm history web\nkubectl rollout status deploy/web',
        setup='kind create cluster >/dev/null && helm create web >/dev/null && helm install web ./web --set replicaCount=2 >/dev/null && helm upgrade web ./web --set replicaCount=2 --set image.tag=1.99-broken >/dev/null'),
]

# Hints, levels and solutions for the labs inside the course packs, whose
# own files stay as they shipped.
EXTRAS = {
    'files-contract': {'track': 'delivery', 'level': 'Beginner', 'minutes': 5},
    'logs-pipeline': {'track': 'delivery', 'level': 'Beginner', 'minutes': 5,
                      'hints': ['grep ERROR keeps the error lines; sort | uniq removes duplicates.']},
    'artifact-digest': {'track': 'delivery', 'level': 'Intermediate', 'minutes': 8},
    'readiness-gate': {'track': 'delivery', 'level': 'Intermediate', 'minutes': 6,
                       'hints': ['test -f FILE succeeds when the file exists; touch creates it.'],
                       'solution': 'touch health/ready.flag && if test -f health/ready.flag; then echo healthy > rollout.txt; else echo blocked > rollout.txt; fi'},
    'restore-with-writes': {'track': 'delivery', 'level': 'Intermediate', 'minutes': 6,
                            'solution': 'cp backups/settings.conf live/settings.conf'},
    'ci-evidence': {'track': 'delivery', 'level': 'Intermediate', 'minutes': 8,
                    'solution': 'cp src/app.conf release/app.conf && sh verify.sh'},
    'k8s-playground': {'track': 'kubernetes', 'level': 'Beginner', 'minutes': 5},
    'k8s-first-deployment': {'track': 'kubernetes', 'level': 'Beginner', 'minutes': 8,
                             'hints': ['kubectl expose deployment web --port=80 --target-port=8080 creates the Service.'],
                             'solution': 'kubectl create deployment web --image=gopherforge/web:v1 --replicas=3 --port=8080\nkubectl expose deployment web --port=80 --target-port=8080\nkubectl rollout status deployment/web'},
    'k8s-imagepull': {'track': 'kubernetes', 'level': 'Beginner', 'minutes': 6,
                      'hints': ['kubectl describe pod shows the image it failed to pull.', 'kubectl set image deployment/shop nginx=nginx:1.27 fixes the tag.'],
                      'solution': 'kubectl set image deployment/shop nginx=nginx:1.27\nkubectl rollout status deployment/shop'},
    'k8s-crashloop': {'track': 'kubernetes', 'level': 'Intermediate', 'minutes': 10,
                      'hints': ['kubectl logs deploy/db --previous shows why the last run crashed.', 'Store the password in a Secret, then kubectl set env deployment/db --from=secret/db.'],
                      'solution': 'kubectl create secret generic db --from-literal=POSTGRES_PASSWORD=s3cret\nkubectl set env deployment/db --from=secret/db\nkubectl rollout status deployment/db --timeout=3m'},
    'k8s-rollback': {'track': 'kubernetes', 'level': 'Beginner', 'minutes': 5,
                     'hints': ['kubectl rollout history deployment/web lists revisions.', 'kubectl rollout undo goes back one revision.'],
                     'solution': 'kubectl rollout undo deployment/web\nkubectl rollout status deployment/web'},
    'k8s-service-port': {'track': 'kubernetes', 'level': 'Intermediate', 'minutes': 8,
                         'hints': ['kubectl get endpoints web and the pod\'s containerPort tell you where traffic should go.', 'The Service\'s targetPort must match the port the container listens on.'],
                         'solution': 'kubectl patch service web -p \'{"spec":{"ports":[{"port":80,"targetPort":8080,"protocol":"TCP"}]}}\''},
    'k8s-ingress': {'track': 'kubernetes', 'level': 'Intermediate', 'minutes': 12,
                    'hints': ['One Ingress, host shop.local, two paths: /api to Service api and / to Service web.', 'kubectl explain ingress.spec.rules shows the fields.']},
    'k8s-network-policy': {'track': 'kubernetes', 'level': 'Advanced', 'minutes': 12,
                           'hints': ['podSelector chooses the pods the policy protects (app: api).', 'ingress.from.podSelector with role: frontend allows only the frontend.']},
    'k8s-autoscaling': {'track': 'kubernetes', 'level': 'Intermediate', 'minutes': 8,
                        'hints': ['kubectl autoscale deployment web --min=1 --max=8 --cpu-percent=50', 'cluster tick 2m lets virtual time pass so the autoscaler reacts.'],
                        'solution': 'kubectl autoscale deployment web --min=1 --max=8 --cpu-percent=50\ncluster tick 2m'},
    'k8s-drain': {'track': 'kubernetes', 'level': 'Intermediate', 'minutes': 8,
                  'hints': ['kubectl drain NODE --ignore-daemonsets evicts the pods and cordons the node.'],
                  'solution': 'kubectl drain kind-worker2 --ignore-daemonsets\nkubectl rollout status deployment/web'},
    'k8s-config': {'track': 'kubernetes', 'level': 'Intermediate', 'minutes': 10,
                   'hints': ['kubectl create configmap api-config --from-literal=LOG_LEVEL=info', 'kubectl set env deployment/api --from=configmap/api-config (and --from=secret/api-db).']},
}

TRACKS = [
    {'id': 'linux', 'title': 'Linux and text', 'symbol': 'terminal', 'summary': 'Find files, read logs, edit configs and script safely.'},
    {'id': 'git', 'title': 'Git', 'symbol': 'arrow.triangle.branch', 'summary': 'Commit, branch, merge, resolve conflicts and undo.'},
    {'id': 'docker', 'title': 'Docker', 'symbol': 'shippingbox', 'summary': 'Build images, debug containers, networks and Compose.'},
    {'id': 'services', 'title': 'Linux services', 'symbol': 'gearshape.2', 'summary': 'systemd units, journals and ports.'},
    {'id': 'kubernetes', 'title': 'Kubernetes', 'symbol': 'server.rack', 'summary': 'Deploy, break and repair a simulated cluster.'},
    {'id': 'helm', 'title': 'Helm', 'symbol': 'helm', 'summary': 'Charts, values, upgrades and rollbacks.'},
    {'id': 'delivery', 'title': 'Delivery', 'symbol': 'checkmark.shield', 'summary': 'Artifacts, readiness gates and CI evidence.'},
]


def main():
    ids = [l['id'] for l in LABS]
    assert len(ids) == len(set(ids)), 'duplicate lab ids'
    track_ids = {t['id'] for t in TRACKS}
    for l in LABS:
        assert l['track'] in track_ids, l['id']
        assert l['level'] in ('Beginner', 'Intermediate', 'Advanced'), l['id']
        assert l['checks'] and l['hints'] and l['solution'], l['id']
        for c in l['checks']:
            assert c['command'].strip(), l['id']
    for e in EXTRAS.values():
        assert e['track'] in track_ids
    OUT.write_text(json.dumps({'tracks': TRACKS, 'labs': LABS, 'extras': EXTRAS}, indent=1, ensure_ascii=False) + '\n')
    print(f'{OUT.relative_to(ROOT)}: {len(LABS)} labs, {len(EXTRAS)} extras')


if __name__ == '__main__':
    main()
