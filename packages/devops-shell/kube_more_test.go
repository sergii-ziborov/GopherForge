package main

import (
	"strings"
	"testing"
)

func TestImageCatalogVersionTags(t *testing.T) {
	for _, image := range []string{"nginx:1.14.2", "nginx:1.28", "nginx:1.29-alpine", "busybox:1.28", "alpine:3.21", "python:3.12-slim", "node:20-alpine", "perl:5.34.0", "postgres:16.4", "registry.k8s.io/nginx-slim:0.24", "gcr.io/google-samples/kubernetes-bootcamp:v1", "hello-world"} {
		if b := lookupImage(image, nil, map[string]string{"POSTGRES_PASSWORD": "x"}, 0); !b.Exists {
			t.Fatalf("%s should exist: %s", image, b.PullError)
		}
	}
	// typos and versions that were never published still fail to pull
	for _, image := range []string{"nginx:1.161", "nginx:1.99", "busybox:9.9", "python:4.0"} {
		if b := lookupImage(image, nil, nil, 0); b.Exists || !strings.Contains(b.PullError, "not found") {
			t.Fatalf("%s should not exist: %+v", image, b)
		}
	}
	if got := piDigits(20); got != "3.1415926535897932385" {
		t.Fatalf("pi to 20 digits: %s", got)
	}
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl create job pi --image=perl:5.34.0 -- perl -Mbignum=bpi -wle 'print bpi(30)'", "job.batch/pi created")
	l.ok("kubectl wait --for=condition=complete job/pi --timeout=60s", "condition met")
	l.ok("kubectl logs job/pi", "3.14159265358979323846264338328")
	l.ok("kubectl create deployment web --image=nginx:1.14.2 --replicas=2 && kubectl set image deploy/web nginx=nginx:1.16.1 && kubectl rollout status deploy/web", "successfully rolled out")
	l.ok("kubectl get jobs -o wide", "CONTAINERS", "perl:5.34.0", "controller-uid=")
}

func TestApplyRoundTripFromGetYAML(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl create deployment web --image=nginx --replicas=2 && kubectl expose deploy web --port=80 && kubectl create cm c --from-literal=a=1 && kubectl run p --image=nginx")
	l.ok("cluster tick 20s")
	// what get -o yaml prints (generation, status, uid...) applies back unchanged
	l.ok("kubectl get deploy web -o yaml > web.yaml && kubectl apply -f web.yaml", "deployment.apps/web unchanged")
	l.ok("kubectl get pods -o yaml > pods.yaml && kubectl apply -f pods.yaml", "pod/p unchanged", "pod/web-")
	if out := l.ok("kubectl apply -f pods.yaml"); strings.Contains(out, "configured") {
		t.Fatalf("controller pods should compare unchanged:\n%s", out)
	}
	l.ok("kubectl get deploy web -o json | sed 's/\"replicas\": 2/\"replicas\": 3/' | kubectl apply -f -", "deployment.apps/web configured")
	l.ok("kubectl get deploy web -o jsonpath='{.spec.replicas}'", "3")
	l.ok("kubectl get svc web -o yaml | kubectl apply -f -", "service/web unchanged")
}

func TestKubectlLogsFollowAndVersionClient(t *testing.T) {
	l := newLab(t)
	if out := l.ok("kubectl version --client"); strings.Contains(out, "Server") || !strings.Contains(out, "Client Version: v1.34.1") {
		t.Fatalf("--client prints only the client:\n%s", out)
	}
	l.ok("kind create cluster")
	l.ok("kubectl create deployment web --image=nginx --replicas=2 && kubectl rollout status deploy/web")
	// -f is --follow for logs, not a file
	if out := l.ok("kubectl logs -f deploy/web --tail 1"); strings.TrimSpace(out) != "start worker processes" {
		t.Fatalf("logs -f --tail 1:\n%s", out)
	}
	if out := l.ok("kubectl logs -l app=web"); strings.Contains(out, "[pod/") {
		t.Fatalf("no prefix without --prefix:\n%s", out)
	}
	l.ok("kubectl logs -l app=web --prefix", "[pod/web-")
}

func TestStaticPersistentVolumeBinding(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok(`cat > pv.yaml <<'EOF'
apiVersion: v1
kind: PersistentVolume
metadata:
  name: task-pv-volume
spec:
  storageClassName: manual
  capacity:
    storage: 10Gi
  accessModes:
  - ReadWriteOnce
  hostPath:
    path: /mnt/data
EOF`)
	l.ok("kubectl apply -f pv.yaml && kubectl get pv", "task-pv-volume", "Retain", "Available")
	l.ok(`cat > pvc.yaml <<'EOF'
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: task-pv-claim
spec:
  storageClassName: manual
  accessModes:
  - ReadWriteOnce
  resources:
    requests:
      storage: 3Gi
---
apiVersion: v1
kind: Pod
metadata:
  name: task-pv-pod
spec:
  volumes:
  - name: storage
    persistentVolumeClaim:
      claimName: task-pv-claim
  containers:
  - name: web
    image: nginx
    volumeMounts:
    - mountPath: /usr/share/nginx/html
      name: storage
EOF`)
	l.ok("kubectl apply -f pvc.yaml && cluster tick 10s")
	l.ok("kubectl get pvc task-pv-claim", "Bound", "task-pv-volume", "10Gi")
	l.ok("kubectl get pv task-pv-volume", "Bound", "default/task-pv-claim")
	l.ok("kubectl get pod task-pv-pod", "Running")
	// a Retain volume is Released, not deleted, when its claim goes
	l.ok("kubectl delete pod task-pv-pod --grace-period=0 --force && kubectl delete pvc task-pv-claim && cluster tick 5s")
	l.ok("kubectl get pv task-pv-volume", "Released")
}

func TestKubectlExecRunsShellScripts(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl create deployment web --image=nginx:1.27 && kubectl rollout status deploy/web")
	l.ok("kubectl exec deploy/web -- sh -c 'echo hello from $(hostname)'", "hello from web-")
	if out := l.ok("kubectl exec -it deploy/web -- /bin/bash -c 'env | grep -c KUBERNETES'"); strings.TrimSpace(out) != "3" {
		t.Fatalf("pipes inside the pod:\n%s", out)
	}
	l.ok("kubectl exec deploy/web -- ls /usr/share/nginx/html", "index.html", "50x.html")
	l.ok("kubectl exec deploy/web -- cat /etc/nginx/conf.d/default.conf", "listen       80;")
	l.ok("kubectl exec deploy/web -- nginx -v 2>&1", "nginx version: nginx/")
	l.ok("kubectl exec deploy/web -- cat /var/run/secrets/kubernetes.io/serviceaccount/namespace", "default")
	l.fails("kubectl exec deploy/web -- sh -c 'exit 3'", "command terminated with exit code 3")
	// several containers: the first is the default, and -c picks another
	l.ok(`cat > two.yaml <<'EOF'
apiVersion: v1
kind: Pod
metadata:
  name: two
spec:
  containers:
  - name: app
    image: nginx
  - name: sidecar
    image: busybox
    command: ["sleep", "3600"]
    env:
    - name: ROLE
      value: sidecar
EOF`)
	l.ok("kubectl apply -f two.yaml && kubectl wait --for=condition=Ready pod/two")
	r := l.run("kubectl exec two -- hostname")
	if r.Status != 0 || !strings.Contains(r.Stderr, `Defaulted container "app" out of: app, sidecar`) {
		t.Fatalf("%+v", r)
	}
	l.ok("kubectl exec two -c sidecar -- printenv ROLE", "sidecar")
}

func TestKubectlDiffKustomizeRawAndAPIResources(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl create deployment web --image=nginx --replicas=2")
	l.ok("kubectl get deploy web -o yaml > web.yaml")
	l.ok("kubectl diff -f web.yaml")
	r := l.run("sed -i 's/replicas: 2/replicas: 4/' web.yaml && kubectl diff -f web.yaml")
	if r.Status != 1 || !strings.Contains(r.Stdout, "-  replicas: 2\n+  replicas: 4") || !strings.Contains(r.Stdout, "diff -u -N /tmp/LIVE-") {
		t.Fatalf("diff:\n%+v", r)
	}
	l.ok("kubectl get deploy web -o jsonpath='{.spec.replicas}'", "2")
	// a new object is all additions
	l.ok("kubectl create cm c --from-literal=a=1 --dry-run=client -o yaml > cm.yaml")
	if r := l.run("kubectl diff -f cm.yaml"); r.Status != 1 || !strings.Contains(r.Stdout, "+kind: ConfigMap") {
		t.Fatalf("%+v", r)
	}
	// kustomize: overlays, generators with hashed names, patches by name
	l.ok("mkdir -p base prod && kubectl create deployment app --image=nginx:1.27 --dry-run=client -o yaml > base/deploy.yaml")
	l.ok("printf 'resources:\\n- deploy.yaml\\nconfigMapGenerator:\\n- name: app-config\\n  literals:\\n  - MODE=dev\\n' > base/kustomization.yaml")
	l.ok("printf 'resources:\\n- ../base\\nnamePrefix: prod-\\nimages:\\n- name: nginx\\n  newTag: \"1.28\"\\nreplicas:\\n- name: app\\n  count: 3\\npatches:\\n- path: env.yaml\\n  target:\\n    kind: Deployment\\n' > prod/kustomization.yaml")
	l.ok("printf 'apiVersion: apps/v1\\nkind: Deployment\\nmetadata:\\n  name: app\\nspec:\\n  template:\\n    spec:\\n      containers:\\n      - name: nginx\\n        envFrom:\\n        - configMapRef:\\n            name: app-config\\n' > prod/env.yaml")
	out := l.ok("kubectl kustomize prod", "name: prod-app\n", "image: nginx:1.28", "replicas: 3", "kind: ConfigMap")
	if !strings.Contains(out, "name: prod-app-config-") || strings.Contains(out, "origin-name") || strings.Count(out, "prod-app-config-") != 2 {
		t.Fatalf("generated names and references:\n%s", out)
	}
	l.ok("kubectl apply -k prod", "configmap/prod-app-config-", "deployment.apps/prod-app created")
	l.ok("kubectl get --raw /healthz", "ok")
	l.ok("kubectl get --raw /version", `"gitVersion": "v1.34.1"`)
	if out := l.ok("kubectl api-resources -o name"); !strings.HasPrefix(out, "pods\n") || !strings.Contains(out, "deployments.apps\n") {
		t.Fatalf("%s", out)
	}
	l.ok("kubectl api-resources --api-group=apps", "deployments", "statefulsets")
}

func TestKubectlExplainSchema(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl explain pod", "KIND:       Pod", "VERSION:    v1", "spec\t<PodSpec>")
	l.ok("kubectl explain pods.spec.containers.resources --recursive", "FIELD: resources <ResourceRequirements>", "limits\t<map[string]Quantity>", "claims\t<[]ResourceClaim>\n    name\t<string> -required-")
	l.ok("kubectl explain deploy.spec.template.spec.containers.livenessProbe.httpGet", "GROUP:      apps", "port\t<IntOrString> -required-")
	l.ok("kubectl explain deployment.spec.strategy.rollingUpdate.maxSurge", "FIELD: maxSurge <IntOrString>", "default 25%")
	l.fails("kubectl explain pod.spec.imagee", `field "imagee" does not exist`)
}

func TestCreateTypedSecrets(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.fails("kubectl create secret tls web-tls --cert=tls.crt --key=tls.key", "open tls.crt: no such file or directory")
	l.ok("printf -- '-----BEGIN CERTIFICATE-----\\nMIIB\\n-----END CERTIFICATE-----\\n' > tls.crt && printf -- '-----BEGIN PRIVATE KEY-----\\nMIIE\\n-----END PRIVATE KEY-----\\n' > tls.key")
	l.ok("kubectl create secret tls web-tls --cert=tls.crt --key=tls.key", "secret/web-tls created")
	l.ok("kubectl get secret web-tls", "kubernetes.io/tls", "2")
	l.ok("kubectl create secret docker-registry regcred --docker-server=registry.lab --docker-username=me --docker-password=pw", "secret/regcred created")
	l.ok("kubectl get secret regcred -o jsonpath='{.data.\\.dockerconfigjson}' | base64 -d", `{"auths":{"registry.lab":{"auth":"bWU6cHc=","password":"pw","username":"me"}}}`)
}

func TestHelmUpgradeInstallAtomicAndDependencies(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("helm create shop")
	l.ok("helm template shop", "name: release-name-shop")
	out := l.ok("helm template web shop -s templates/service.yaml", "# Source: shop/templates/service.yaml")
	if strings.Contains(out, "kind: Deployment") {
		t.Fatalf("--show-only kept other templates:\n%s", out)
	}
	l.fails("helm template web shop -s templates/nope.yaml", "could not find template templates/nope.yaml in chart")
	l.ok("helm upgrade --install web shop", `Release "web" does not exist. Installing it now.`, "REVISION: 1")
	l.ok("helm upgrade --install web shop --set replicaCount=2", `Release "web" has been upgraded.`, "REVISION: 2")
	l.ok("helm install web2 shop --dry-run", "STATUS: pending-install", "MANIFEST:", "# Source: shop/templates/deployment.yaml")
	l.fails("helm install bad shop --set replicaCount=x", "cannot unmarshal string into Go struct field DeploymentSpec.spec.replicas")
	// --atomic: an upgrade that never becomes ready is rolled back
	l.fails("helm upgrade web shop --set image.tag=1.99 --atomic --timeout 30s", "has been rolled back due to atomic being set: context deadline exceeded")
	hist := l.ok("helm history web", "failed", "Rollback to 2")
	if !strings.Contains(hist, "2          ") || strings.Count(hist, "deployed") != 1 {
		t.Fatalf("%s", hist)
	}
	l.ok("kubectl get deploy web-shop -o wide", "nginx:1.27.3")
	l.fails("helm install broken shop --set image.tag=1.99 --wait --timeout 20s", "INSTALLATION FAILED: context deadline exceeded")
	l.ok("helm history broken", "failed")
	// dependencies from a repository become a packaged subchart
	l.ok("helm repo add lab https://charts.lab.example")
	l.ok("printf 'dependencies:\\n- name: redis\\n  version: \"1.x\"\\n  repository: https://charts.lab.example\\n' >> shop/Chart.yaml")
	l.ok("helm dependency list shop", "redis", "missing")
	l.ok("helm dependency update shop", "Saving 1 charts", "Downloading redis from repo https://charts.lab.example")
	l.ok("ls shop/charts && cat shop/Chart.lock", "redis-1.0.0.tgz", "version: 1.0.0")
	l.ok("helm dependency list shop", "ok")
	l.ok("helm template web shop --set redis.port=6380", "# Source: shop/charts/redis/templates/statefulset.yaml", "containerPort: 6380")
	// package, pull and install from the archive or the unpacked chart
	l.ok("helm package shop", "Successfully packaged chart and saved it to: /lab/shop-0.1.0.tgz")
	l.ok("helm install packed ./shop-0.1.0.tgz -n pk --create-namespace", "STATUS: deployed")
	l.ok("helm pull lab/web --untar && ls web", "Chart.yaml", "templates/")
	l.ok("helm pull lab/redis && ls", "redis-1.0.0.tgz")
	l.ok("helm list -A", "packed", "pk")
}

func TestSetServiceAccountInitLogsAndDescribeIngress(t *testing.T) {
	l := newLab(t)
	l.ok("kind create cluster")
	l.ok("kubectl create deploy api --image=nginx --replicas=1")
	l.ok("kubectl set serviceaccount deploy api robot", "deployment.apps/api serviceaccount updated")
	l.ok("kubectl get deploy api -o jsonpath='{.spec.template.spec.serviceAccountName}'", "robot")
	l.ok("kubectl set resources deploy api -c=nginx --limits=memory=256Mi", "resource requirements updated")
	l.fails("kubectl set resources deploy api -c=nope --limits=memory=256Mi", "unable to find container named nope")
	l.ok(`cat > init.yaml <<'Y'
apiVersion: v1
kind: Pod
metadata:
  name: web
  labels:
    app: web
spec:
  initContainers:
  - name: init
    image: busybox:1.36
    command: ["sh", "-c", "echo init done"]
  containers:
  - name: web
    image: nginx
Y`)
	l.ok("kubectl apply -f init.yaml && kubectl wait --for=condition=Ready pod/web")
	if out := l.ok("kubectl logs web -c init"); strings.TrimSpace(out) != "init done" {
		t.Fatalf("init container log: %q", out)
	}
	l.ok("kubectl expose pod web --port=8080 --target-port=80 --name=web-svc")
	l.ok("kubectl create ingress web --class=nginx --rule='web.example.com/*=web-svc:8080'")
	l.ok("kubectl describe ingress web", "Ingress Class:", "nginx", "Rules:\n  Host        Path  Backends", "web-svc:8080 (10.244.")
	l.ok("kubectl create sa deployer && kubectl create rolebinding rb --clusterrole=view --serviceaccount=default:deployer")
	l.ok("kubectl get rolebinding rb -o wide", "SERVICEACCOUNTS", "default/deployer")
}

func TestGrepContextAndRepeatedPatterns(t *testing.T) {
	l := newLab(t)
	l.ok("seq 1 10 > n.txt")
	if out := l.ok("grep -n -A1 3 n.txt"); out != "3:3\n4-4\n" {
		t.Fatalf("%q", out)
	}
	if out := l.ok("grep -C1 -e 2 -e 8 n.txt"); out != "1\n2\n3\n--\n7\n8\n9\n" {
		t.Fatalf("%q", out)
	}
	if out := l.ok("grep --color=auto -B2 5 n.txt"); out != "3\n4\n5\n" {
		t.Fatalf("%q", out)
	}
	if out := l.ok("printf -- '-x %s\\n' y"); out != "-x y\n" {
		t.Fatalf("printf -- keeps a dash format: %q", out)
	}
}

func TestCommandPanicFailsOnlyThatCommand(t *testing.T) {
	utilities["lab-panics"] = func(*Shell, string, []string, *stream) (outcome, error) { panic("boom") }
	defer delete(utilities, "lab-panics")
	l := newLab(t)
	r := l.run("lab-panics; echo still here")
	if r.Stdout != "still here\n" || !strings.Contains(r.Stderr, "lab-panics: internal error in the lab simulation (boom)") {
		t.Fatalf("%+v", r)
	}
	// a global option with nothing after it used to index past the arguments
	l.ok("docker -c x", "docker")
}

func TestContainerListsMountPoints(t *testing.T) {
	l := newLab(t)
	l.ok("mkdir html && echo hi > html/index.html && docker run -d --name w -v ./html:/usr/share/nginx/html:ro nginx")
	if out := l.ok("docker exec w ls /usr/share/nginx/html"); out != "index.html\n" {
		t.Fatalf("a bind mount lists its files only: %q", out)
	}
	if out := l.ok("docker exec w ls -la /usr/share/nginx/"); strings.Count(out, "html") != 1 || !strings.Contains(out, "drwxr-xr-x") {
		t.Fatalf("the mount point is one directory:\n%s", out)
	}
	l.ok("kind create cluster")
	l.ok("printf 'apiVersion: v1\\nkind: Pod\\nmetadata:\\n  name: scratch\\nspec:\\n  containers:\\n  - name: app\\n    image: busybox\\n    command: [sleep, \"3600\"]\\n    volumeMounts:\\n    - name: tmp\\n      mountPath: /scratch\\n  volumes:\\n  - name: tmp\\n    emptyDir: {}\\n' > p.yaml && kubectl apply -f p.yaml && kubectl wait --for=condition=Ready pod/scratch")
	if out := l.ok("kubectl exec scratch -- ls -a /scratch"); strings.Contains(out, ".keep") {
		t.Fatalf("an empty volume is empty: %q", out)
	}
	l.ok("kubectl exec scratch -- ls /", "scratch\n")
}
