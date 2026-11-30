package main

import "testing"

func TestHelmChartsReleasesAndRollback(t *testing.T) {
	l := newLab(t)
	l.fails("helm list", "Kubernetes cluster unreachable")
	l.ok("kind create cluster")
	l.ok("helm repo add lab https://charts.lab.example", "has been added")
	l.ok("helm search repo lab", "lab/web", "lab/redis")
	l.ok("helm install web lab/web --set replicaCount=3 --wait", "STATUS: deployed", "REVISION: 1", "kubectl port-forward svc/web")
	l.ok("kubectl get deploy web", "3/3")
	l.ok("kubectl get deploy web -o jsonpath='{.metadata.labels.app\\.kubernetes\\.io/managed-by}'", "Helm")
	l.ok("helm upgrade web lab/web --reuse-values --set image.tag=v2 --wait", "has been upgraded", "REVISION: 2")
	l.ok("kubectl get deploy web -o wide", "gopherforge/web:v2")
	l.ok("helm history web", "superseded", "deployed", "Upgrade complete")
	l.ok("helm rollback web 1 && kubectl rollout status deploy/web", "Rollback was a success")
	l.ok("kubectl get deploy web -o wide", "gopherforge/web:v1")
	l.ok("helm get values web", "replicaCount: 3")
	l.ok("helm list", "web", "default", "3", "deployed", "web-0.3.0")
	l.ok("helm create shop", "Creating shop")
	l.ok("ls shop/templates", "deployment.yaml", "_helpers.tpl")
	l.ok("helm lint shop", "0 chart(s) failed")
	l.ok("helm template demo shop --set service.port=8080", "# Source: shop/templates/service.yaml", "port: 8080", "name: demo-shop")
	l.ok("helm install shop ./shop -n web --create-namespace --wait", "NAMESPACE: web")
	l.ok("kubectl get pods -n web", "shop-")
	l.ok("helm uninstall web", "uninstalled")
	l.fails("kubectl get deploy web", "not found")
	l.ok("sed -i 's/replicas: {{ .Values.replicaCount }}/replicas: {{ .Values.replicaCount | required \"set replicaCount\" }}/' shop/templates/deployment.yaml")
	l.fails("helm template x shop --set replicaCount=", "set replicaCount")
}
