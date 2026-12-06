package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type kubeLab struct {
	ID     string `json:"id"`
	Setup  string `json:"setup"`
	Checks []struct {
		Description string  `json:"description"`
		Command     string  `json:"command"`
		Equals      *string `json:"equals"`
		Contains    *string `json:"contains"`
	} `json:"checks"`
	Initial map[string]string `json:"initialFiles"`
}

// The solutions live here, not in the lab files the app ships.
var kubeLabSolutions = map[string]string{
	"k8s-playground":       "kubectl create deployment web --image=gopherforge/web:v1 --replicas=3 --port=8080 && kubectl rollout status deploy/web",
	"k8s-first-deployment": "kubectl create deployment web --image=gopherforge/web:v1 --replicas=3 --port=8080\nkubectl expose deployment web --port=80 --target-port=8080\nkubectl rollout status deployment/web",
	"k8s-imagepull":        "kubectl set image deployment/shop nginx=nginx:1.27\nkubectl rollout status deployment/shop",
	"k8s-crashloop":        "kubectl create secret generic db --from-literal=POSTGRES_PASSWORD=s3cret\nkubectl set env deployment/db --from=secret/db\nkubectl rollout status deployment/db --timeout=3m",
	"k8s-rollback":         "kubectl rollout undo deployment/web\nkubectl rollout status deployment/web",
	"k8s-service-port":     "kubectl patch service web -p '{\"spec\":{\"ports\":[{\"port\":80,\"targetPort\":8080,\"protocol\":\"TCP\"}]}}'",
	"k8s-ingress": "cat > shop-ingress.yaml <<'YAML'\n" + `apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: shop
spec:
  ingressClassName: nginx
  rules:
  - host: shop.local
    http:
      paths:
      - path: /api
        pathType: Prefix
        backend:
          service:
            name: api
            port:
              number: 80
      - path: /
        pathType: Prefix
        backend:
          service:
            name: web
            port:
              number: 80
YAML
kubectl apply -f shop-ingress.yaml`,
	"k8s-network-policy": "cat > policy.yaml <<'YAML'\n" + `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: api-from-frontend
spec:
  podSelector:
    matchLabels:
      app: api
  policyTypes: [Ingress]
  ingress:
  - from:
    - podSelector:
        matchLabels:
          role: frontend
YAML
kubectl apply -f policy.yaml`,
	"k8s-autoscaling": "kubectl autoscale deployment web --min=1 --max=8 --cpu-percent=50\ncluster tick 2m",
	"k8s-drain":       "kubectl drain kind-worker2 --ignore-daemonsets\nkubectl rollout status deployment/web",
	"k8s-config":      "kubectl create configmap api-config --from-literal=LOG_LEVEL=info\nkubectl create secret generic api-db --from-literal=DATABASE_URL=postgres://app:s3cret@db:5432/app\nkubectl set env deployment/api --from=configmap/api-config\nkubectl set env deployment/api --from=secret/api-db\nkubectl rollout status deployment/api --timeout=3m",
}

func TestKubernetesLabsAreSolvable(t *testing.T) {
	data, err := os.ReadFile("../../GopherForge/Resources/KubernetesLabs.json")
	if err != nil {
		t.Fatal(err)
	}
	var labs []kubeLab
	if err := json.Unmarshal(data, &labs); err != nil {
		t.Fatal(err)
	}
	for _, lab := range labs {
		t.Run(lab.ID, func(t *testing.T) {
			l := newLab(t)
			for p, v := range lab.Initial {
				l.state.Files["/lab/"+p] = v
			}
			if r := l.run(lab.Setup); r.Status != 0 {
				t.Fatalf("setup failed: %s %s", r.Stdout, r.Stderr)
			}
			checkSetup := l.state
			passes := func() []bool {
				var out []bool
				var commands []string
				for _, c := range lab.Checks {
					commands = append(commands, c.Command)
				}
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
			reject := func(label string) {
				t.Helper()
				results := passes()
				if len(results) == 0 {
					return
				}
				for _, ok := range results {
					if !ok {
						return
					}
				}
				t.Fatalf("checks pass %s: %v", label, results)
			}
			reject("before the lab is solved")
			solution, ok := kubeLabSolutions[lab.ID]
			if !ok {
				t.Fatal("no solution recorded")
			}
			if r := l.run(solution); r.Status != 0 {
				t.Fatalf("solution failed:\n%s\n%s", r.Stdout, r.Stderr)
			}
			for i, ok := range passes() {
				if !ok {
					out := probe([]string{lab.Checks[i].Command}, l.state, nil)
					run := run(lab.Checks[i].Command, l.state, nil)
					t.Fatalf("check %q fails after the solution: got %q (exit %d: %s)", lab.Checks[i].Description, out[0], run.Status, run.Stderr)
				}
			}
			switch lab.ID {
			case "k8s-network-policy":
				solved := l.state
				l.state = checkSetup
				l.ok("kubectl delete pod other")
				reject("if the other client is deleted without a policy")
				l.state = solved
				l.ok("kubectl delete pod frontend")
				reject("if the frontend is deleted even with a policy")
				l.state = solved
				l.ok("kubectl delete networkpolicy api-from-frontend")
				reject("when the policy is removed and the clients are running")
			case "k8s-imagepull":
				l.state = checkSetup
				l.ok("kubectl set image deployment/shop nginx=nginx:latest\nkubectl rollout status deployment/shop")
				for i, ok := range passes() {
					if !ok {
						t.Errorf("a healthy nginx:latest failed check %q", lab.Checks[i].Description)
					}
				}
				l.ok("kubectl set image deployment/shop nginx=nginx:1.99\ncluster tick 20s")
				reject("with an unavailable nginx tag")
				l.ok("kubectl set image deployment/shop nginx=gopherforge/web:v1\nkubectl rollout status deployment/shop")
				reject("with a ready image from a different repository")
			}
		})
	}
}
