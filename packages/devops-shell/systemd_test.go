package main

import "testing"

func TestSystemdJournalAndProcesses(t *testing.T) {
	l := newLab(t)
	l.ok("systemctl cat go-api.service", "# /etc/systemd/system/go-api.service", "ExecStart=/usr/local/bin/go-api")
	l.fails("systemctl is-active go-api.service", "inactive")
	l.ok("systemctl enable --now go-api.service", "Created symlink")
	l.ok("systemctl is-active go-api.service", "active")
	l.ok("systemctl status go-api.service --no-pager", "Active: active (running)", "Main PID: 1181")
	l.ok("systemctl show go-api.service -p MainPID -p ActiveState -p SubState", "MainPID=1181", "ActiveState=active", "SubState=running")
	l.ok("curl -s http://localhost:8080/healthz", "ok")
	l.ok("lsof -nP -iTCP:8080 -sTCP:LISTEN", "TCP *:8080 (LISTEN)", "1181")
	l.ok("api_pid=$(systemctl show go-api.service -p MainPID --value); ps -p \"$api_pid\" -o pid,etime,args && kill -0 \"$api_pid\" && echo alive", "/usr/local/bin/go-api", "alive")
	l.ok("kill -TERM 1181")
	l.ok("journalctl -u go-api.service -n 50 --no-pager", "Started go-api.service", "shutting down", "Deactivated successfully")
	l.fails("kill -0 1181", "No such process")
	l.ok("mkdir -p etc && printf '[Unit]\\nDescription=Broken\\n[Service]\\nExecStart=/lab/bin/missing\\n' > etc/broken.service")
	l.fails("systemctl start broken", "control process exited with error code")
	l.ok("journalctl -u broken.service --no-pager", "status=203/EXEC")
}
