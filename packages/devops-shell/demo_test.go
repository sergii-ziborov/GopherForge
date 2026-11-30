package main

import (
	"fmt"
	"os"
	"testing"
)

func TestDemoSession(t *testing.T) {
	if os.Getenv("DEMO") == "" {
		t.Skip()
	}
	l := newLab(t)
	for _, cmd := range []string{
		"kind create cluster --name demo",
		"kubectl get nodes -o wide",
		webDeployment, "kubectl apply -f web.yaml", "kubectl get pods", "cluster tick 3s", "kubectl get pods",
		"kubectl rollout status deploy/web", "kubectl get deploy,rs,svc",
		"kubectl describe deploy web",
		"kubectl set image deploy/web web=gopherforge/web:v2", "kubectl rollout status deploy/web",
		"kubectl rollout history deploy/web",
		"traffic run svc/web --rps 200 --duration 30s",
		"kubectl logs deploy/web --tail=3",
		"kubectl top pods",
		"kubectl create deployment db --image=postgres:16", "cluster tick 30s", "kubectl get pods -l app=db", "kubectl describe pod -l app=db",
		"kubectl get events --sort-by=.lastTimestamp",
		"cluster status",
	} {
		r := l.run(cmd)
		fmt.Printf("$ %s\n%s%s\n", cmd, r.Stdout, r.Stderr)
	}
}
