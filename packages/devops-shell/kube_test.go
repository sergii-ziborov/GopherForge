package main

import (
	"strings"
	"testing"
	"time"
)

// lab runs prompts one after another, the way the terminal does, with the
// wall clock frozen so only commands move virtual time.
type lab struct {
	t     *testing.T
	state State
}

func newLab(t *testing.T) *lab {
	t.Helper()
	fixed := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	old := now
	now = func() time.Time { return fixed }
	t.Cleanup(func() { now = old })
	return &lab{t: t, state: initialState()}
}

func (l *lab) run(source string) Result {
	l.t.Helper()
	r := run(source, l.state, nil)
	l.state = r.State
	return r
}

func (l *lab) ok(source string, want ...string) string {
	l.t.Helper()
	r := l.run(source)
	if r.Status != 0 {
		l.t.Fatalf("%s\nstatus %d\nstdout:\n%s\nstderr:\n%s", source, r.Status, r.Stdout, r.Stderr)
	}
	for _, w := range want {
		if !strings.Contains(r.Stdout, w) {
			l.t.Fatalf("%s\nwant %q in stdout:\n%s\nstderr:\n%s", source, w, r.Stdout, r.Stderr)
		}
	}
	return r.Stdout
}

func (l *lab) fails(source string, want ...string) string {
	l.t.Helper()
	r := l.run(source)
	if r.Status == 0 {
		l.t.Fatalf("%s should fail\nstdout:\n%s", source, r.Stdout)
	}
	for _, w := range want {
		if !strings.Contains(r.Stderr+r.Stdout, w) {
			l.t.Fatalf("%s\nwant %q in output:\nstdout:\n%s\nstderr:\n%s", source, w, r.Stdout, r.Stderr)
		}
	}
	return r.Stderr
}

const webDeployment = `cat > web.yaml <<'EOF'
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  labels:
    app: web
spec:
  replicas: 3
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
      - name: web
        image: gopherforge/web:v1
        ports:
        - containerPort: 8080
        readinessProbe:
          httpGet:
            path: /readyz
            port: 8080
        resources:
          requests:
            cpu: 100m
            memory: 64Mi
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  selector:
    app: web
  ports:
  - port: 80
    targetPort: 8080
EOF`

func TestClusterDeploymentServiceAndRollout(t *testing.T) {
	l := newLab(t)
	l.fails("kubectl get pods", "connection to the server localhost:8080 was refused")
	l.ok("kind create cluster --name lab", "Set kubectl context to \"kind-lab\"")
	l.ok("kubectl get nodes", "lab-control-plane", "Ready", "control-plane")
	l.ok("kubectl get pods -n kube-system", "coredns-", "kube-proxy-", "etcd-lab-control-plane")
	l.ok(webDeployment)
	l.ok("kubectl apply -f web.yaml", "deployment.apps/web created", "service/web created")
	l.ok("kubectl rollout status deployment/web", "successfully rolled out")
	pods := l.ok("kubectl get pods -l app=web", "1/1", "Running")
	if strings.Count(pods, "web-") != 3 {
		t.Fatalf("want 3 pods:\n%s", pods)
	}
	l.ok("kubectl apply -f web.yaml", "deployment.apps/web unchanged", "service/web unchanged")
	l.ok("kubectl get endpoints web", "10.244.")
	l.ok("kubectl get deploy web -o jsonpath='{.status.readyReplicas}'", "3")
	l.ok("kubectl get pods -o jsonpath='{range .items[*]}{.metadata.name}{\"\\n\"}{end}'", "web-")

	// a port-forward makes the service reachable from the terminal
	l.ok("kubectl port-forward svc/web 8080:80", "Forwarding from 127.0.0.1:8080 -> 8080")
	l.ok("curl -s http://localhost:8080/", "gopherforge web v1 served by web-")
	l.ok("curl -s -o /dev/null -w '%{http_code}' http://localhost:8080/missing", "404")

	// a broken version: readiness never passes, the rollout stalls, old pods keep serving
	l.ok("kubectl set image deployment/web web=gopherforge/web:v2-broken", "image updated")
	l.fails("kubectl rollout status deployment/web --timeout=40s", "timed out")
	l.ok("kubectl get pods -l app=web", "0/1")
	l.ok("kubectl get deploy web", "3/3")
	l.ok("kubectl rollout history deployment/web", "REVISION", "1", "2")
	l.ok("kubectl rollout undo deployment/web", "rolled back")
	l.ok("kubectl rollout status deployment/web", "successfully rolled out")
	l.ok("kubectl get deploy web -o wide", "gopherforge/web:v1")
}

func TestFailureModesTeachTheirFix(t *testing.T) {
	l := newLab(t)
	l.ok("cluster create --workers 2")
	// a typo in a field is rejected by strict decoding
	l.ok(`printf 'apiVersion: v1\nkind: Pod\nmetadata:\n  name: typo\nspec:\n  containers:\n  - name: app\n    imagee: nginx\n' > typo.yaml`)
	l.fails("kubectl apply -f typo.yaml", `unknown field "spec.containers[0].imagee"`)
	// a selector that does not match the template labels
	l.ok(`printf 'apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: bad\nspec:\n  selector:\n    matchLabels:\n      app: bad\n  template:\n    metadata:\n      labels:\n        app: other\n    spec:\n      containers:\n      - name: app\n        image: nginx\n' > bad.yaml`)
	l.fails("kubectl apply -f bad.yaml", "`selector` does not match template `labels`")
	// a wrong kind or version
	l.ok(`printf 'apiVersion: apps/v1\nkind: Deploymnt\nmetadata:\n  name: x\n' > kind.yaml`)
	l.fails("kubectl apply -f kind.yaml", `no matches for kind "Deploymnt" in version "apps/v1"`)

	// image that does not exist
	l.ok("kubectl create deployment ghost --image=nginx:1.99", "deployment.apps/ghost created")
	l.ok("cluster tick 20s")
	l.ok("kubectl get pods -l app=ghost", "ImagePullBackOff")
	l.ok("kubectl describe pod -l app=ghost", "Failed to pull image", "not found")
	l.ok("kubectl set image deploy/ghost nginx=nginx:1.27")
	l.ok("kubectl rollout status deploy/ghost", "successfully rolled out")

	// a database without its password crashes; the log says why
	l.ok("kubectl create deployment db --image=postgres:16")
	l.ok("cluster tick 45s")
	l.ok("kubectl get pods -l app=db", "CrashLoopBackOff")
	l.ok("kubectl logs deploy/db --previous", "superuser password is not specified")
	l.ok("kubectl create secret generic db --from-literal=POSTGRES_PASSWORD=s3cret", "secret/db created")
	l.ok("kubectl set env deploy/db --from=secret/db", "env updated")
	l.ok("kubectl rollout status deploy/db --timeout=120s", "successfully rolled out")
	l.ok("kubectl exec deploy/db -- env", "POSTGRES_PASSWORD=s3cret")

	// asking for more CPU than any node has leaves the pod Pending
	l.ok("kubectl run huge --image=nginx --dry-run=client -o yaml > huge.yaml && sed -i 's/    name: huge/    name: huge\\n    resources:\\n      requests:\\n        cpu: \"16\"/' huge.yaml && cat huge.yaml")
	l.ok("kubectl apply -f huge.yaml")
	l.ok("cluster tick 5s")
	l.ok("kubectl get pod huge", "Pending")
	l.ok("kubectl describe pod huge", "Insufficient cpu")
}

func TestTrafficAutoscalingAndNodeFailure(t *testing.T) {
	l := newLab(t)
	l.ok("cluster create --workers 3 --ingress")
	l.ok(webDeployment)
	l.ok("kubectl apply -f web.yaml")
	l.ok("kubectl rollout status deploy/web")
	out := l.ok("traffic run svc/web --rps 300 --duration 20s", "Requests per pod", "100.0% ok")
	if strings.Count(out, "web-") < 3 {
		t.Fatalf("traffic should spread over 3 pods:\n%s", out)
	}
	// overload: one pod with a small CPU budget
	l.ok("kubectl scale deploy/web --replicas=1", "scaled")
	l.ok("kubectl set resources deploy/web --limits=cpu=100m --requests=cpu=100m")
	l.ok("kubectl rollout status deploy/web")
	l.ok("kubectl autoscale deploy web --min=1 --max=6 --cpu-percent=50", "horizontalpodautoscaler.autoscaling/web autoscaled")
	l.ok("traffic start svc/web --rps 400", "in the background")
	l.ok("cluster tick 2m")
	hpa := l.ok("kubectl get hpa web", "cpu:")
	if strings.Contains(hpa, " 1   ") && strings.HasSuffix(strings.TrimSpace(hpa), "1") {
		t.Fatalf("HPA should have scaled up:\n%s", hpa)
	}
	l.ok("kubectl get deploy web -o jsonpath='{.spec.replicas}'")
	l.ok("kubectl get events --for hpa/web", "SuccessfulRescale")
	l.ok("traffic status", "sent")
	l.ok("traffic stop all", "Stopped")

	// a node dies: pods are replaced elsewhere after the eviction timeout
	l.ok("kubectl get pods -o wide -l app=web")
	l.ok("cluster node fail kind-worker", "NotReady")
	l.ok("kubectl get nodes", "NotReady")
	l.ok("cluster tick 60s")
	wide := l.ok("kubectl get pods -o wide -l app=web")
	for _, line := range strings.Split(wide, "\n") {
		if strings.Contains(line, "kind-worker ") && strings.Contains(line, "Running") {
			t.Fatalf("pods should have left the failed node:\n%s", wide)
		}
	}
	// ingress
	l.ok(`printf 'apiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  name: web\nspec:\n  ingressClassName: nginx\n  rules:\n  - host: web.local\n    http:\n      paths:\n      - path: /\n        pathType: Prefix\n        backend:\n          service:\n            name: web\n            port:\n              number: 80\n' > ing.yaml && kubectl apply -f ing.yaml`, "ingress.networking.k8s.io/web created")
	l.ok("curl -s -H 'Host: web.local' http://localhost/", "gopherforge web v1")
	l.ok("curl -s http://web.local/", "gopherforge web")
}

func TestNetworkPolicyDNSAndExec(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl create deployment api --image=gopherforge/web:v1 --port=8080 && kubectl expose deploy api --port=80 --target-port=8080", "service/api exposed")
	l.ok("kubectl run client --image=busybox -- sleep 3600")
	l.ok("kubectl wait --for=condition=Ready pod/client --timeout=60s", "condition met")
	l.ok("kubectl rollout status deploy/api")
	l.ok("kubectl exec client -- nslookup api", "api.default.svc.cluster.local", "10.96.")
	l.ok("kubectl exec client -- wget -qO- http://api", "gopherforge web v1")
	l.ok(`printf 'apiVersion: networking.k8s.io/v1\nkind: NetworkPolicy\nmetadata:\n  name: api-only-frontend\nspec:\n  podSelector:\n    matchLabels:\n      app: api\n  ingress:\n  - from:\n    - podSelector:\n        matchLabels:\n          role: frontend\n' > np.yaml && kubectl apply -f np.yaml`)
	l.fails("kubectl exec client -- curl -sS http://api", "timed out")
	l.ok("kubectl label pod client role=frontend", "pod/client labeled")
	l.ok("kubectl exec client -- curl -s http://api", "gopherforge web v1")
	l.fails("kubectl run tmp --rm -it --image=busybox --restart=Never -- wget -qO- http://api", "timed out")
	l.ok("kubectl run tmp --rm -it --image=busybox --restart=Never --labels=role=frontend -- wget -qO- http://api", "gopherforge web v1", "pod \"tmp\" deleted")
	l.ok("kubectl get all", "deployment.apps/api", "service/api", "pod/client")
	l.ok("kubectl create deployment web --image=nginx --dry-run=client -o yaml", "kind: Deployment", "image: nginx")
}

func TestJobsStatefulSetsAndConfig(t *testing.T) {
	l := newLab(t)
	l.ok("cluster create")
	l.ok("kubectl create job batch --image=gopherforge/worker:v1", "job.batch/batch created")
	l.ok("kubectl wait --for=condition=Complete job/batch --timeout=60s", "condition met")
	l.ok("kubectl get jobs", "Complete", "1/1")
	l.ok("kubectl logs job/batch", "batch complete")
	l.ok("kubectl create cronjob tick --image=busybox --schedule='*/1 * * * *' -- echo hello", "cronjob.batch/tick created")
	l.ok("cluster tick 3m")
	l.ok("kubectl get jobs", "tick-")
	l.ok(`printf 'apiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  name: db\nspec:\n  serviceName: db\n  replicas: 2\n  selector:\n    matchLabels:\n      app: db\n  template:\n    metadata:\n      labels:\n        app: db\n    spec:\n      containers:\n      - name: redis\n        image: redis:7\n  volumeClaimTemplates:\n  - metadata:\n      name: data\n    spec:\n      accessModes: [ReadWriteOnce]\n      resources:\n        requests:\n          storage: 1Gi\n' > sts.yaml && kubectl apply -f sts.yaml`)
	l.ok("kubectl rollout status sts/db --timeout=120s")
	l.ok("kubectl get pods -l app=db", "db-0", "db-1")
	l.ok("kubectl get pvc", "data-db-0", "Bound")
	l.ok("kubectl create configmap app --from-literal=MODE=prod --from-literal=LEVEL=debug", "configmap/app created")
	l.ok("kubectl get cm app -o yaml", "MODE: prod")
	l.ok("kubectl config set-context --current --namespace=dev", "modified")
	l.fails("kubectl create deployment x --image=nginx", "namespaces \"dev\" not found")
	l.ok("kubectl create namespace dev && kubectl create deployment x --image=nginx", "deployment.apps/x created")
	l.ok("kubectl get deploy", "x")
	l.ok("kubectl get deploy -A", "NAMESPACE", "coredns")
	l.ok("kubectl auth can-i delete pods", "yes")
	l.fails("kubectl auth can-i delete pods --as=system:serviceaccount:dev:default", "no")
	l.ok("kubectl create role reader --verb=get,list --resource=pods && kubectl create rolebinding reader --role=reader --serviceaccount=dev:default")
	l.ok("kubectl auth can-i list pods --as=system:serviceaccount:dev:default", "yes")
	l.ok("cluster status", "Cluster kind")
	l.ok("cluster config speed=5 chaos=0", "speed=5")
}

func TestYAMLSubset(t *testing.T) {
	docs, err := parseYAMLDocuments("a: 1\nb:\n- x\n- y: 2\n  z: [1, \"two\"]\nc: |\n  line1\n  line2\nd: 'it''s'\n---\nkind: X\n")
	if err != nil || len(docs) != 2 {
		t.Fatalf("%v %v", docs, err)
	}
	m := asMap(docs[0])
	if asInt(m["a"], 0) != 1 || asString(asMap(asList(m["b"])[1])["y"]) != "2" || asString(m["c"]) != "line1\nline2\n" || asString(m["d"]) != "it's" {
		t.Fatalf("%#v", m)
	}
	if out := marshalYAML(m); !strings.Contains(out, "- x\n- y: 2\n  z:\n  - 1\n  - two\n") {
		t.Fatalf("%s", out)
	}
	if _, err := parseYAMLDocuments("a:\n\tb: 1\n"); err == nil {
		t.Fatal("tabs must be rejected")
	}
}
