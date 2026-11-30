package main

// Creating and shaping the simulated cluster: `cluster` (the lab's own
// control panel), and the kind and minikube commands people use to make a
// local cluster, mapped onto it.
import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const kubeVersion = "v1.34.1"

type clusterShape struct {
	Name     string
	Workers  int
	CPU      int
	Memory   int
	Version  string
	Ingress  bool
	Metrics  bool
	Prefix   string // kind: NAME-control-plane; minikube: minikube, minikube-m02
	Labels   []map[string]string
	Context  string
}

func newCluster(w *World, shape clusterShape) *Cluster {
	c := &Cluster{Name: shape.Name, Version: shape.Version, Config: defaultConfig(), Created: w.Clock, Epoch: now().Unix(), NextPort: 30000, Stats: map[string]*Window{}}
	ctx := shape.Context
	if ctx == "" {
		ctx = "kind-" + shape.Name
	}
	c.Context = ctx
	c.Contexts = []*KubeContext{{Name: ctx, Cluster: ctx, User: ctx, Namespace: ""}}
	total := shape.Workers + 1
	for i := 0; i < total; i++ {
		name := shape.Prefix + "-control-plane"
		role := "control-plane"
		if i > 0 {
			role = "worker"
			name = shape.Prefix + "-worker"
			if i > 1 {
				name += strconv.Itoa(i)
			}
		}
		if strings.HasPrefix(ctx, "minikube") {
			name = "minikube"
			if i > 0 {
				name = fmt.Sprintf("minikube-m%02d", i+1)
			}
		}
		n := &Node{Name: name, Role: role, CPU: shape.CPU, Memory: shape.Memory, Ready: true, IP: fmt.Sprintf("172.18.0.%d", i+2), Since: w.Clock, Created: w.Clock,
			Labels: map[string]string{"kubernetes.io/hostname": name, "kubernetes.io/os": "linux", "kubernetes.io/arch": "arm64", "beta.kubernetes.io/os": "linux", "beta.kubernetes.io/arch": "arm64"}}
		if role == "control-plane" {
			n.Labels["node-role.kubernetes.io/control-plane"] = ""
			if shape.Workers > 0 {
				n.Taints = []Taint{{Key: "node-role.kubernetes.io/control-plane", Effect: "NoSchedule"}}
			}
			if shape.Ingress {
				n.Labels["ingress-ready"] = "true"
			}
		} else {
			n.Labels["topology.kubernetes.io/zone"] = []string{"zone-a", "zone-b", "zone-c"}[(i-1)%3]
		}
		if i < len(shape.Labels) {
			for k, v := range shape.Labels[i] {
				n.Labels[k] = v
			}
		}
		n.Images = systemImages(shape.Version)
		c.Nodes = append(c.Nodes, n)
	}
	for _, ns := range []string{"default", "kube-system", "kube-public", "kube-node-lease", "local-path-storage"} {
		_ = c.add(w, &Object{Kind: "Namespace", Name: ns, Labels: map[string]string{"kubernetes.io/metadata.name": ns}})
		_ = c.add(w, &Object{Kind: "ServiceAccount", Name: "default", NS: ns})
	}
	_ = c.add(w, &Object{Kind: "StorageClass", Name: "standard", Annotations: map[string]string{"storageclass.kubernetes.io/is-default-class": "true"},
		Extra: map[string]any{"provisioner": "rancher.io/local-path", "reclaimPolicy": "Delete", "volumeBindingMode": "WaitForFirstConsumer"}})
	all := []any{"get", "list", "watch", "create", "update", "patch", "delete"}
	read := []any{"get", "list", "watch"}
	everything := []any{"pods", "services", "deployments", "replicasets", "statefulsets", "daemonsets", "jobs", "cronjobs", "configmaps", "endpoints", "persistentvolumeclaims", "ingresses", "networkpolicies", "horizontalpodautoscalers", "events", "serviceaccounts", "poddisruptionbudgets"}
	for name, rules := range map[string][]any{
		"cluster-admin": {map[string]any{"apiGroups": []any{"*"}, "resources": []any{"*"}, "verbs": []any{"*"}}},
		"admin":         {map[string]any{"apiGroups": []any{"*"}, "resources": append(append([]any{}, everything...), "secrets", "roles", "rolebindings"), "verbs": all}},
		"edit":          {map[string]any{"apiGroups": []any{"*"}, "resources": append(append([]any{}, everything...), "secrets"), "verbs": all}},
		"view":          {map[string]any{"apiGroups": []any{"*"}, "resources": everything, "verbs": read}},
	} {
		_ = c.add(w, &Object{Kind: "ClusterRole", Name: name, Labels: map[string]string{"kubernetes.io/bootstrapping": "rbac-defaults"}, Extra: map[string]any{"rules": rules}})
	}
	_ = c.add(w, &Object{Kind: "ConfigMap", Name: "coredns", NS: "kube-system", Data: map[string]any{"Corefile": `.:53 {
    errors
    health {
       lameduck 5s
    }
    ready
    kubernetes cluster.local in-addr.arpa ip6.arpa {
       pods insecure
       fallthrough in-addr.arpa ip6.arpa
       ttl 30
    }
    prometheus :9153
    forward . /etc/resolv.conf {
       max_concurrent 1000
    }
    cache 30
    loop
    reload
    loadbalance
}
`}})
	cp := c.Nodes[0]
	cpRequests := map[string]string{"etcd": "100m", "kube-apiserver": "250m", "kube-controller-manager": "200m", "kube-scheduler": "100m"}
	for _, component := range []string{"etcd", "kube-apiserver", "kube-controller-manager", "kube-scheduler"} {
		image := "registry.k8s.io/" + component + ":" + shape.Version
		if component == "etcd" {
			image = "registry.k8s.io/etcd:3.5.21-0"
		}
		p := &Object{Kind: "Pod", Name: component + "-" + cp.Name, NS: "kube-system", Labels: map[string]string{"component": component, "tier": "control-plane"}, Owner: "Node/" + cp.Name,
			Spec: map[string]any{"nodeName": cp.Name, "priorityClassName": "system-node-critical", "hostNetwork": true, "containers": []any{map[string]any{"name": component, "image": image, "resources": map[string]any{"requests": map[string]any{"cpu": cpRequests[component]}}}}},
			Pod:  &PodRun{Node: cp.Name, IP: cp.IP, Stage: "creating", Reason: "ContainerCreating"}}
		_ = c.add(w, p)
	}
	tolerateAll := []any{map[string]any{"operator": "Exists"}}
	controlPlaneOK := []any{map[string]any{"key": "node-role.kubernetes.io/control-plane", "effect": "NoSchedule"}, map[string]any{"key": "CriticalAddonsOnly", "operator": "Exists"}}
	c.systemWorkload(w, "Deployment", "coredns", "kube-system", 2, map[string]string{"k8s-app": "kube-dns"}, "registry.k8s.io/coredns/coredns:v1.12.0", controlPlaneOK, "100m", "70Mi")
	c.systemWorkload(w, "DaemonSet", "kube-proxy", "kube-system", 0, map[string]string{"k8s-app": "kube-proxy"}, "registry.k8s.io/kube-proxy:"+shape.Version, tolerateAll, "", "")
	c.systemWorkload(w, "DaemonSet", "kindnet", "kube-system", 0, map[string]string{"app": "kindnet"}, "docker.io/kindest/kindnetd:v20250214-acbabc1a", tolerateAll, "100m", "50Mi")
	c.systemWorkload(w, "Deployment", "local-path-provisioner", "local-path-storage", 1, map[string]string{"app": "local-path-provisioner"}, "docker.io/rancher/local-path-provisioner:v0.0.30", controlPlaneOK, "", "")
	if shape.Metrics {
		c.enableAddon(w, "metrics-server")
	}
	if shape.Ingress {
		c.enableAddon(w, "ingress")
	}
	c.addService(w, "kubernetes", "default", "10.96.0.1", nil, []any{map[string]any{"name": "https", "port": float64(443), "protocol": "TCP", "targetPort": float64(6443)}})
	c.addService(w, "kube-dns", "kube-system", "10.96.0.10", map[string]any{"k8s-app": "kube-dns"}, []any{
		map[string]any{"name": "dns", "port": float64(53), "protocol": "UDP", "targetPort": float64(53)},
		map[string]any{"name": "dns-tcp", "port": float64(53), "protocol": "TCP", "targetPort": float64(53)},
		map[string]any{"name": "metrics", "port": float64(9153), "protocol": "TCP", "targetPort": float64(9153)}})
	return c
}

func systemImages(version string) []string {
	return []string{"registry.k8s.io/coredns/coredns:v1.12.0", "registry.k8s.io/kube-proxy:" + version, "docker.io/kindest/kindnetd:v20250214-acbabc1a",
		"registry.k8s.io/etcd:3.5.21-0", "registry.k8s.io/kube-apiserver:" + version, "registry.k8s.io/kube-controller-manager:" + version, "registry.k8s.io/kube-scheduler:" + version,
		"docker.io/rancher/local-path-provisioner:v0.0.30", "registry.k8s.io/metrics-server/metrics-server:v0.7.2", "registry.k8s.io/ingress-nginx/controller:v1.12.0"}
}

func (c *Cluster) systemWorkload(w *World, kind, name, ns string, replicas int, labels map[string]string, image string, tolerations []any, cpu, mem string) *Object {
	ct := map[string]any{"name": name, "image": image}
	if cpu != "" {
		ct["resources"] = map[string]any{"requests": map[string]any{"cpu": cpu, "memory": mem}}
	}
	podSpec := map[string]any{"containers": []any{ct}, "priorityClassName": "system-cluster-critical"}
	if len(tolerations) > 0 {
		podSpec["tolerations"] = tolerations
	}
	if name == "kube-proxy" || name == "kindnet" {
		podSpec["hostNetwork"] = true
	}
	spec := map[string]any{"selector": map[string]any{"matchLabels": toAnyMap(labels)},
		"template": map[string]any{"metadata": map[string]any{"labels": toAnyMap(labels)}, "spec": podSpec}}
	if kind == "Deployment" {
		spec["replicas"] = float64(replicas)
	}
	o := &Object{Kind: kind, Name: name, NS: ns, Labels: labels, Spec: spec, Annotations: map[string]string{"deployment.kubernetes.io/revision": "1"}}
	if kind != "Deployment" {
		o.Annotations = nil
	}
	_ = c.add(w, o)
	return o
}

func (c *Cluster) addService(w *World, name, ns, ip string, selector map[string]any, ports []any) {
	spec := map[string]any{"type": "ClusterIP", "clusterIP": ip, "ports": ports}
	if selector != nil {
		spec["selector"] = selector
	}
	_ = c.add(w, &Object{Kind: "Service", Name: name, NS: ns, Spec: spec})
}

func (c *Cluster) enableAddon(w *World, name string) string {
	switch name {
	case "metrics-server":
		if c.find("Deployment", "kube-system", "metrics-server") != nil {
			return "metrics-server is already enabled"
		}
		d := c.systemWorkload(w, "Deployment", "metrics-server", "kube-system", 1, map[string]string{"k8s-app": "metrics-server"}, "registry.k8s.io/metrics-server/metrics-server:v0.7.2", nil, "100m", "200Mi")
		ct := asMap(asList(dig(d.Spec, "template", "spec", "containers"))[0])
		ct["readinessProbe"] = map[string]any{"httpGet": map[string]any{"path": "/", "port": float64(10250)}, "initialDelaySeconds": float64(5)}
		return "metrics-server enabled: kubectl top and HorizontalPodAutoscalers get CPU and memory in about 15 seconds"
	case "ingress":
		if c.find("Namespace", "", "ingress-nginx") != nil {
			return "ingress is already enabled"
		}
		_ = c.add(w, &Object{Kind: "Namespace", Name: "ingress-nginx", Labels: map[string]string{"kubernetes.io/metadata.name": "ingress-nginx", "app.kubernetes.io/name": "ingress-nginx"}})
		_ = c.add(w, &Object{Kind: "ServiceAccount", Name: "default", NS: "ingress-nginx"})
		_ = c.add(w, &Object{Kind: "IngressClass", Name: "nginx", Annotations: map[string]string{"ingressclass.kubernetes.io/is-default-class": "true"}, Extra: map[string]any{"spec": map[string]any{"controller": "k8s.io/ingress-nginx"}}})
		tol := []any{map[string]any{"operator": "Exists"}}
		c.systemWorkload(w, "Deployment", "ingress-nginx-controller", "ingress-nginx", 1, map[string]string{"app.kubernetes.io/name": "ingress-nginx", "app.kubernetes.io/component": "controller"}, "registry.k8s.io/ingress-nginx/controller:v1.12.0", tol, "100m", "90Mi")
		c.addService(w, "ingress-nginx-controller", "ingress-nginx", c.nextClusterIP(), map[string]any{"app.kubernetes.io/name": "ingress-nginx", "app.kubernetes.io/component": "controller"},
			[]any{map[string]any{"name": "http", "port": float64(80), "targetPort": float64(80), "protocol": "TCP", "nodePort": float64(c.allocNodePort())}, map[string]any{"name": "https", "port": float64(443), "targetPort": float64(443), "protocol": "TCP", "nodePort": float64(c.allocNodePort())}})
		if svc := c.find("Service", "ingress-nginx", "ingress-nginx-controller"); svc != nil {
			svc.Spec["type"] = "NodePort"
		}
		return "ingress enabled: the ingress-nginx controller answers on http://localhost (port 80) once it is Ready"
	}
	return ""
}

func (c *Cluster) disableAddon(w *World, name string) string {
	switch name {
	case "metrics-server":
		if d := c.find("Deployment", "kube-system", "metrics-server"); d != nil {
			c.deleteObject(w, d)
			return "metrics-server disabled: kubectl top and HPAs lose their metrics"
		}
	case "ingress":
		if ns := c.find("Namespace", "", "ingress-nginx"); ns != nil {
			c.deleteObject(w, ns)
			if ic := c.find("IngressClass", "", "nginx"); ic != nil {
				c.remove(ic)
			}
			return "ingress disabled"
		}
	}
	return name + " is not enabled"
}

func (c *Cluster) nextClusterIP() string {
	c.NextIP++
	return fmt.Sprintf("10.96.%d.%d", 1+(c.NextIP/250)%250, 2+c.NextIP%250)
}

func (c *Cluster) allocNodePort() int {
	used := map[int]bool{}
	for _, s := range c.list("Service", "") {
		for _, p := range asList(s.Spec["ports"]) {
			used[asInt(asMap(p)["nodePort"], 0)] = true
		}
	}
	for port := 30000 + (c.NextPort-30000)%2768; ; port++ {
		if port > 32767 {
			port = 30000
		}
		if !used[port] {
			c.NextPort = port + 1
			return port
		}
	}
}

// settle lets a fresh cluster come up before the prompt returns.
func (w *World) settle(seconds float64) { w.advance(seconds) }

// ---- the cluster command

func (s *Shell) cluster(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("cluster: " + err.Error())
	}
	if len(args) == 0 {
		args = []string{"status"}
	}
	sub, rest := args[0], args[1:]
	flags, pos := splitFlags(rest)
	switch sub {
	case "create", "up":
		if w.Cluster != nil {
			return failure("cluster: a cluster named " + w.Cluster.Name + " already exists; cluster delete or cluster reset first")
		}
		shape := clusterShape{Name: "kind", Workers: 2, CPU: 4000, Memory: 8192, Version: kubeVersion, Metrics: true, Prefix: "kind"}
		if len(pos) > 0 {
			shape.Name, shape.Prefix = pos[0], pos[0]
		}
		if err := shapeFlags(&shape, flags); err != nil {
			return failure("cluster: " + err.Error())
		}
		w.Cluster = newCluster(w, shape)
		w.Cluster.world = w
		w.settle(25)
		return outcome{out: describeCreated(w.Cluster)}, nil
	case "delete", "down":
		if w.Cluster == nil {
			return failure("cluster: there is no cluster")
		}
		name := w.Cluster.Name
		w.Cluster = nil
		return outcome{out: "Deleted cluster " + name + ".\n"}, nil
	case "reset":
		shape := clusterShape{Name: "kind", Workers: 2, CPU: 4000, Memory: 8192, Version: kubeVersion, Metrics: true, Prefix: "kind"}
		if c := w.Cluster; c != nil {
			shape.Name, shape.Workers, shape.Version = c.Name, len(c.Nodes)-1, c.Version
			shape.Prefix = strings.TrimSuffix(c.Nodes[0].Name, "-control-plane")
			shape.CPU, shape.Memory = c.Nodes[len(c.Nodes)-1].CPU, c.Nodes[len(c.Nodes)-1].Memory
			shape.Ingress = c.find("Namespace", "", "ingress-nginx") != nil
			shape.Context = c.Context
		}
		if err := shapeFlags(&shape, flags); err != nil {
			return failure("cluster: " + err.Error())
		}
		w.Cluster = newCluster(w, shape)
		w.Cluster.world = w
		w.settle(25)
		return outcome{out: "Reset: an empty cluster with the same shape.\n" + describeCreated(w.Cluster)}, nil
	}
	c := w.Cluster
	if c == nil {
		return failure("cluster: there is no cluster yet. Create one with: cluster create   (or kind create cluster)")
	}
	switch sub {
	case "status", "info":
		return outcome{out: clusterStatus(w)}, nil
	case "config":
		if len(pos) == 0 && len(flags) == 0 {
			return outcome{out: formatConfig(c.Config)}, nil
		}
		for _, kv := range append(pos, flagPairs(flags)...) {
			if err := setConfig(&c.Config, kv); err != nil {
				return failure("cluster config: " + err.Error())
			}
		}
		return outcome{out: formatConfig(c.Config)}, nil
	case "tick", "wait", "advance":
		d := 30.0
		if len(pos) > 0 {
			if d, err = parseDuration(pos[0]); err != nil {
				return failure("cluster tick: " + err.Error())
			}
		}
		if d > 3600 {
			return failure("cluster tick: up to 1h at a time")
		}
		w.advance(d)
		return outcome{out: fmt.Sprintf("Advanced the cluster clock by %s (cluster age %s).\n", age(d), age(w.Clock-c.Created))}, nil
	case "time", "clock":
		return outcome{out: fmt.Sprintf("cluster age %s · speed %gx (virtual seconds per real second between prompts)\n", age(w.Clock-c.Created), c.Config.Speed)}, nil
	case "node", "nodes":
		return s.clusterNode(w, pos, flags)
	case "addon", "addons":
		if len(pos) == 0 || pos[0] == "list" {
			return outcome{out: fmt.Sprintf("ADDON            STATUS\ningress          %s\nmetrics-server   %s\n", onOff(c.find("Namespace", "", "ingress-nginx") != nil), onOff(c.find("Deployment", "kube-system", "metrics-server") != nil))}, nil
		}
		if len(pos) < 2 || (pos[1] != "ingress" && pos[1] != "metrics-server") {
			return failure("cluster addon: usage: cluster addon enable|disable ingress|metrics-server")
		}
		msg := ""
		if pos[0] == "enable" {
			msg = c.enableAddon(w, pos[1])
		} else {
			msg = c.disableAddon(w, pos[1])
		}
		return outcome{out: msg + "\n"}, nil
	case "chaos":
		if len(pos) > 0 && (pos[0] == "kill" || pos[0] == "kill-pod") {
			sel := flags["l"] + flags["selector"]
			reqs, err := parseSelector(sel)
			if err != nil {
				return failure("cluster chaos: " + err.Error())
			}
			ns := firstNonEmpty(flags["n"], flags["namespace"], "default")
			for _, p := range c.list("Pod", ns) {
				if p.Deleting == 0 && matches(reqs, p.Labels) && p.Pod != nil && p.Pod.Stage == "running" {
					c.event(w, "Pod", p.Name, p.NS, "Warning", "Chaos", "pod killed by cluster chaos kill", "chaos")
					c.deletePod(w, p, 0)
					return outcome{out: "Killed pod " + p.Name + ". Its controller will notice and replace it.\n"}, nil
				}
			}
			return failure("cluster chaos: no running pod matched")
		}
		return failure("cluster chaos: usage: cluster chaos kill [-l app=web] [-n NS]   (continuous chaos: cluster config chaos=2)")
	}
	return failure("cluster: unknown subcommand " + sub + ". Type help cluster")
}

func onOff(b bool) string {
	if b {
		return "enabled"
	}
	return "disabled"
}

func (s *Shell) clusterNode(w *World, pos []string, flags map[string]string) (outcome, error) {
	c := w.Cluster
	if len(pos) == 0 {
		return failure("cluster node: usage: cluster node add|fail|recover|remove [NAME] [--cpu 4 --memory 8Gi]")
	}
	find := func() (*Node, error) {
		if len(pos) < 2 {
			return nil, fmt.Errorf("name a node: kubectl get nodes")
		}
		n := c.node(pos[1])
		if n == nil {
			return nil, fmt.Errorf("node %q not found", pos[1])
		}
		return n, nil
	}
	switch pos[0] {
	case "add":
		cpu, mem := c.Nodes[len(c.Nodes)-1].CPU, c.Nodes[len(c.Nodes)-1].Memory
		if v := flags["cpu"]; v != "" {
			n, err := parseCPU(v)
			if err != nil || n <= 0 {
				return failure("cluster node add: --cpu like 4 or 2500m")
			}
			cpu = n
		}
		if v := flags["memory"]; v != "" {
			n, err := parseMemory(v)
			if err != nil || n <= 0 {
				return failure("cluster node add: --memory like 8Gi")
			}
			mem = n
		}
		if len(c.Nodes) >= 10 {
			return failure("cluster node add: the lab cluster has at most 10 nodes")
		}
		prefix := strings.TrimSuffix(c.Nodes[0].Name, "-control-plane")
		name := firstNonEmpty(flags["name"], fmt.Sprintf("%s-worker%d", prefix, len(c.Nodes)))
		if len(c.Nodes) == 1 {
			name = firstNonEmpty(flags["name"], prefix+"-worker")
		}
		if c.node(name) != nil {
			return failure("cluster node add: node " + name + " already exists")
		}
		n := &Node{Name: name, Role: "worker", CPU: cpu, Memory: mem, Ready: true, IP: fmt.Sprintf("172.18.0.%d", len(c.Nodes)+2), Since: w.Clock, Created: w.Clock,
			Labels: map[string]string{"kubernetes.io/hostname": name, "kubernetes.io/os": "linux", "kubernetes.io/arch": "arm64", "topology.kubernetes.io/zone": []string{"zone-a", "zone-b", "zone-c"}[len(c.Nodes)%3]}, Images: systemImages(c.Version)}
		for _, kv := range strings.Split(flags["labels"], ",") {
			if k, v, ok := strings.Cut(kv, "="); ok {
				n.Labels[k] = v
			}
		}
		c.Nodes = append(c.Nodes, n)
		if len(c.Nodes) == 2 && len(c.Nodes[0].Taints) == 0 {
			c.Nodes[0].Taints = []Taint{{Key: "node-role.kubernetes.io/control-plane", Effect: "NoSchedule"}}
		}
		w.advance(3)
		return outcome{out: fmt.Sprintf("Node %s joined (%s CPU, %s memory). Pending pods can now be scheduled there.\n", name, formatCPU(cpu), formatMemory(mem))}, nil
	case "fail", "stop", "down":
		n, err := find()
		if err != nil {
			return failure("cluster node: " + err.Error())
		}
		if !n.Ready {
			return outcome{out: "Node " + n.Name + " is already NotReady.\n"}, nil
		}
		n.Ready, n.Since = false, w.Clock
		c.event(w, "Node", n.Name, "", "Normal", "NodeNotReady", "Node "+n.Name+" status is now: NodeNotReady", "node-controller")
		return outcome{out: fmt.Sprintf("Node %s stopped answering (NotReady). Its pods stay put for %s, then are evicted and replaced elsewhere.\n", n.Name, age(c.Config.Eviction))}, nil
	case "recover", "start", "up":
		n, err := find()
		if err != nil {
			return failure("cluster node: " + err.Error())
		}
		n.Ready, n.Since = true, w.Clock
		c.event(w, "Node", n.Name, "", "Normal", "NodeReady", "Node "+n.Name+" status is now: NodeReady", "kubelet")
		return outcome{out: "Node " + n.Name + " is Ready again.\n"}, nil
	case "remove", "delete":
		n, err := find()
		if err != nil {
			return failure("cluster node: " + err.Error())
		}
		if n.Role == "control-plane" {
			return failure("cluster node: the control-plane node cannot be removed")
		}
		for i, x := range c.Nodes {
			if x == n {
				c.Nodes = append(c.Nodes[:i], c.Nodes[i+1:]...)
				break
			}
		}
		for _, p := range c.list("Pod", "") {
			if p.Pod != nil && p.Pod.Node == n.Name {
				c.deletePod(w, p, 0)
			}
		}
		return outcome{out: "Node " + n.Name + " removed; its pods were deleted and controllers will replace them.\n"}, nil
	}
	return failure("cluster node: unknown action " + pos[0])
}

func shapeFlags(shape *clusterShape, flags map[string]string) error {
	for k, v := range flags {
		switch k {
		case "workers", "nodes":
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 9 {
				return fmt.Errorf("--%s takes 0 to 9", k)
			}
			shape.Workers = n
		case "cpu", "cpus":
			n, err := parseCPU(v)
			if err != nil || n < 500 {
				return fmt.Errorf("--cpu takes at least 500m")
			}
			shape.CPU = n
		case "memory":
			n, err := parseMemory(v)
			if err != nil || n < 512 {
				return fmt.Errorf("--memory takes at least 512Mi")
			}
			shape.Memory = n
		case "version", "kubernetes-version":
			shape.Version = "v" + strings.TrimPrefix(v, "v")
		case "ingress":
			shape.Ingress = v != "false"
		case "metrics":
			shape.Metrics = v != "false"
		case "name":
			shape.Name, shape.Prefix = v, v
		default:
			return fmt.Errorf("unknown flag --%s", k)
		}
	}
	return nil
}

func describeCreated(c *Cluster) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Creating cluster %q ...\n", c.Name)
	fmt.Fprintf(&b, " ✓ Ensuring node image (kindest/node:%s)\n ✓ Preparing nodes %s\n ✓ Writing configuration\n ✓ Starting control-plane\n ✓ Installing CNI\n ✓ Installing StorageClass\n", c.Version, strings.Repeat("📦 ", len(c.Nodes)))
	if len(c.Nodes) > 1 {
		fmt.Fprintf(&b, " ✓ Joining worker nodes\n")
	}
	fmt.Fprintf(&b, "Set kubectl context to %q\nYou can now use your cluster with:\n\nkubectl cluster-info --context %s\n\n", c.Context, c.Context)
	b.WriteString("(lab: a simulated cluster — nothing runs, but kubectl, traffic and curl behave like the real thing. cluster status and cluster config shape it.)\n")
	return b.String()
}

func clusterStatus(w *World) string {
	c := w.Cluster
	var b strings.Builder
	fmt.Fprintf(&b, "Cluster %s · Kubernetes %s · context %s · age %s · speed %gx\n", c.Name, c.Version, c.Context, age(w.Clock-c.Created), c.Config.Speed)
	b.WriteString("NODE                    ROLE           STATUS     CPU (req/total)   MEMORY (req/total)  PODS\n")
	for _, n := range c.Nodes {
		cpu, mem, count := c.nodeUsage(n.Name)
		status := "Ready"
		if !n.Ready {
			status = "NotReady"
		} else if n.Unschedulable {
			status = "Ready,SchedulingDisabled"
		}
		fmt.Fprintf(&b, "%-23s %-14s %-10s %-17s %-19s %d\n", n.Name, n.Role, status, formatCPU(cpu)+"/"+formatCPU(n.CPU), formatMemory(mem)+"/"+formatMemory(n.Memory), count)
	}
	counts := map[string]int{}
	for _, p := range c.list("Pod", "") {
		if p.NS != "kube-system" && p.Pod != nil {
			counts[p.Pod.Reason]++
		}
	}
	if len(counts) > 0 {
		keys := sortedKeys(counts)
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = fmt.Sprintf("%s %d", k, counts[k])
		}
		b.WriteString("Your pods: " + strings.Join(parts, " · ") + "\n")
	}
	active := 0
	for _, l := range c.Loads {
		if l.Until == 0 || w.Clock <= l.Until {
			active++
		}
	}
	if active > 0 {
		fmt.Fprintf(&b, "Traffic: %d load(s) running · traffic status\n", active)
	}
	return b.String()
}

func formatConfig(cfg ClusterConfig) string {
	return fmt.Sprintf("speed=%g          virtual seconds per real second between prompts\npull=%gs          first pull of an image on a node\nstart=%gs         container create and start\neviction=%gs      how long a NotReady node keeps its pods\nlatency=%gms      network latency per hop\nchaos=%g          random pod kills per minute (0 = off)\npods-per-node=%d  pod limit per node\n",
		cfg.Speed, cfg.PullSeconds, cfg.StartSeconds, cfg.Eviction, cfg.LatencyMs, cfg.ChaosPerMin, cfg.PodsPerNode)
}

func setConfig(cfg *ClusterConfig, kv string) error {
	k, v, ok := strings.Cut(kv, "=")
	if !ok {
		return fmt.Errorf("write KEY=VALUE, for example speed=5")
	}
	num := func(lo, hi float64) (float64, error) {
		d, err := parseDuration(strings.TrimSuffix(v, "ms"))
		if strings.HasSuffix(v, "ms") {
			d, err = strconv.ParseFloat(strings.TrimSuffix(v, "ms"), 64)
		}
		if err != nil || d < lo || d > hi {
			return 0, fmt.Errorf("%s takes %g to %g", k, lo, hi)
		}
		return d, nil
	}
	var err error
	switch k {
	case "speed":
		cfg.Speed, err = num(0, 60)
	case "pull":
		cfg.PullSeconds, err = num(0, 120)
	case "start":
		cfg.StartSeconds, err = num(0, 60)
	case "eviction":
		cfg.Eviction, err = num(5, 600)
	case "latency":
		cfg.LatencyMs, err = num(0, 2000)
	case "chaos":
		cfg.ChaosPerMin, err = num(0, 30)
	case "pods-per-node":
		var n float64
		n, err = num(1, 110)
		cfg.PodsPerNode = int(n)
	default:
		return fmt.Errorf("unknown key %s (speed, pull, start, eviction, latency, chaos, pods-per-node)", k)
	}
	return err
}

// splitFlags separates --name value, --name=value and -n value from
// positional words. Flags without a value read as "true".
func splitFlags(args []string) (map[string]string, []string) {
	flags := map[string]string{}
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" || isNumber(a) {
			pos = append(pos, a)
			continue
		}
		name := strings.TrimLeft(a, "-")
		if k, v, ok := strings.Cut(name, "="); ok {
			flags[k] = v
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") && !booleanFlag(name) {
			flags[name] = args[i+1]
			i++
			continue
		}
		flags[name] = "true"
	}
	return flags, pos
}

var booleanFlags = []string{"A", "all-namespaces", "show-labels", "wide", "watch", "w", "ingress", "metrics", "force", "all", "s", "silent", "i", "include", "I", "head", "v", "verbose", "f", "fail", "L", "location", "k", "insecure", "previous", "p", "it", "stdin", "tty", "t", "dry-run", "overwrite", "record", "ignore-daemonsets", "delete-emptydir-data", "current", "minify", "raw", "q", "stop", "no-headers", "help", "S", "show-error", "url", "follow", "timestamps", "prefix", "recursive", "R", "empty", "list", "detach", "d", "rm", "a"}

func booleanFlag(name string) bool { return contains(booleanFlags, name) }

func flagPairs(flags map[string]string) []string {
	var out []string
	for _, k := range sortedKeys(flags) {
		out = append(out, k+"="+flags[k])
	}
	return out
}

// ---- kind and minikube

func (s *Shell) kind(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("kind: " + err.Error())
	}
	flags, pos := splitFlags(args)
	verb := strings.Join(pos, " ")
	switch {
	case verb == "create cluster":
		name := firstNonEmpty(flags["name"], "kind")
		if w.Cluster != nil {
			if w.Cluster.Name == name {
				return failure("ERROR: failed to create cluster: node(s) already exist for a cluster with the name \"" + name + "\"")
			}
			return failure("ERROR: the lab runs one simulated cluster at a time (" + w.Cluster.Name + " exists): kind delete cluster --name " + w.Cluster.Name)
		}
		shape := clusterShape{Name: name, Workers: 0, CPU: 4000, Memory: 8192, Version: kubeVersion, Metrics: true, Prefix: name}
		if img := flags["image"]; img != "" {
			if _, v, ok := strings.Cut(img, ":"); ok {
				shape.Version = "v" + strings.TrimPrefix(v, "v")
			}
		}
		if file := flags["config"]; file != "" {
			p, err := s.resolve(file)
			if err != nil {
				return failure("ERROR: failed to create cluster: " + err.Error())
			}
			data, ok := s.state.Files[p]
			if !ok {
				return failure("ERROR: failed to create cluster: open " + file + ": no such file or directory")
			}
			if err := kindConfig(&shape, data); err != nil {
				return failure("ERROR: failed to create cluster: " + err.Error())
			}
		}
		w.Cluster = newCluster(w, shape)
		w.Cluster.world = w
		w.settle(25)
		return outcome{out: describeCreated(w.Cluster)}, nil
	case verb == "delete cluster", verb == "delete clusters":
		name := firstNonEmpty(flags["name"], "kind")
		if w.Cluster == nil || (w.Cluster.Name != name && flags["all"] != "true") {
			return outcome{out: "Deleting cluster \"" + name + "\" ...\n"}, nil
		}
		var nodes []string
		for _, n := range w.Cluster.Nodes {
			nodes = append(nodes, strconv.Quote(n.Name))
		}
		w.Cluster = nil
		return outcome{out: "Deleting cluster \"" + name + "\" ...\nDeleted nodes: [" + strings.Join(nodes, " ") + "]\n"}, nil
	case verb == "get clusters":
		if w.Cluster == nil {
			return outcome{err: "No kind clusters found.\n"}, nil
		}
		return outcome{out: w.Cluster.Name + "\n"}, nil
	case verb == "get nodes":
		if w.Cluster == nil {
			return outcome{err: "No kind nodes found for cluster \"kind\".\n"}, nil
		}
		var b strings.Builder
		for _, n := range w.Cluster.Nodes {
			b.WriteString(n.Name + "\n")
		}
		return outcome{out: b.String()}, nil
	case verb == "get kubeconfig":
		if w.Cluster == nil {
			return failure("ERROR: could not locate any control plane nodes for cluster named 'kind'")
		}
		return outcome{out: kubeconfig(w.Cluster)}, nil
	case strings.HasPrefix(verb, "load docker-image"):
		return s.kindLoad(w, pos[2:])
	case verb == "version" || flags["version"] == "true":
		return outcome{out: "kind v0.29.0 go1.27.3 linux/arm64 (lab simulation)\n"}, nil
	}
	return failure("kind: usage: kind create cluster [--name N] [--config FILE] · kind delete cluster · kind get clusters|nodes|kubeconfig · kind load docker-image IMAGE")
}

func kindConfig(shape *clusterShape, data string) error {
	docs, err := parseYAMLDocuments(data)
	if err != nil || len(docs) == 0 {
		return fmt.Errorf("unable to decode config: %v", err)
	}
	cfg := asMap(docs[0])
	if asString(cfg["kind"]) != "Cluster" || !strings.HasPrefix(asString(cfg["apiVersion"]), "kind.x-k8s.io/") {
		return fmt.Errorf("unknown apiVersion/kind: want apiVersion: kind.x-k8s.io/v1alpha4 and kind: Cluster")
	}
	nodes := asList(cfg["nodes"])
	if len(nodes) > 0 {
		shape.Workers = 0
		shape.Labels = nil
		cps := 0
		for _, n := range nodes {
			m := asMap(n)
			labels := stringMap(m["labels"])
			switch asString(m["role"]) {
			case "control-plane", "":
				cps++
				if cps > 1 {
					return fmt.Errorf("the lab cluster has one control-plane node")
				}
				for _, pm := range asList(m["extraPortMappings"]) {
					if asInt(asMap(pm)["containerPort"], 0) == 80 {
						shape.Ingress = false // the user installs ingress-nginx; the port mapping is what makes it reachable
					}
				}
				shape.Labels = append([]map[string]string{labels}, shape.Labels...)
			case "worker":
				shape.Workers++
				shape.Labels = append(shape.Labels, labels)
			default:
				return fmt.Errorf("invalid node role %q", asString(m["role"]))
			}
		}
		if shape.Workers > 9 {
			return fmt.Errorf("the lab cluster has at most 9 workers")
		}
	}
	if n := asString(cfg["name"]); n != "" {
		shape.Name, shape.Prefix = n, n
	}
	return nil
}

func kubeconfig(c *Cluster) string {
	return fmt.Sprintf("apiVersion: v1\nclusters:\n- cluster:\n    certificate-authority-data: DATA+OMITTED\n    server: https://127.0.0.1:6443\n  name: %s\ncontexts:\n- context:\n    cluster: %s\n    user: %s\n  name: %s\ncurrent-context: %s\nkind: Config\npreferences: {}\nusers:\n- name: %s\n  user:\n    client-certificate-data: DATA+OMITTED\n    client-key-data: DATA+OMITTED\n", c.Context, c.Context, c.Context, c.Context, c.Context, c.Context)
}

func (s *Shell) minikube(cmd string, args []string, in *stream) (outcome, error) {
	w, err := s.world()
	if err != nil {
		return failure("minikube: " + err.Error())
	}
	flags, pos := splitFlags(args)
	if len(pos) == 0 {
		return failure("minikube: usage: minikube start|stop|delete|status|ip|service NAME --url|addons enable NAME")
	}
	switch pos[0] {
	case "start":
		if w.Cluster != nil {
			return outcome{out: "😄  minikube is already running (" + w.Cluster.Name + ")\n"}, nil
		}
		shape := clusterShape{Name: "minikube", Workers: 0, CPU: 2000, Memory: 4096, Version: kubeVersion, Metrics: false, Prefix: "minikube", Context: "minikube"}
		if n := flags["nodes"]; n != "" {
			v, err := strconv.Atoi(n)
			if err != nil || v < 1 || v > 10 {
				return failure("minikube: --nodes takes 1 to 10")
			}
			shape.Workers = v - 1
		}
		for k, v := range map[string]string{"cpus": flags["cpus"], "memory": flags["memory"], "version": flags["kubernetes-version"]} {
			if v != "" {
				if err := shapeFlags(&shape, map[string]string{k: v}); err != nil {
					return failure("minikube: " + err.Error())
				}
			}
		}
		w.Cluster = newCluster(w, shape)
		w.Cluster.world = w
		w.settle(25)
		return outcome{out: "😄  minikube v1.36.0 (lab simulation)\n✨  Using the docker driver\n👍  Starting \"minikube\" primary control-plane node in \"minikube\" cluster\n🐳  Preparing Kubernetes " + shape.Version + " on Docker ...\n🔎  Verifying Kubernetes components...\n🌟  Enabled addons: storage-provisioner, default-storageclass\n🏄  Done! kubectl is now configured to use \"minikube\" cluster and \"default\" namespace by default\n"}, nil
	case "stop", "delete":
		if w.Cluster == nil {
			return outcome{out: "🤷  The control-plane node minikube host does not exist\n"}, nil
		}
		w.Cluster = nil
		return outcome{out: "🔥  Deleting \"minikube\" ...\n💀  Removed all traces of the \"minikube\" cluster.\n"}, nil
	}
	c := w.Cluster
	if c == nil {
		return failure("🤷  The control-plane node minikube host does not exist\n👉  To start a cluster, run: \"minikube start\"")
	}
	switch pos[0] {
	case "status":
		return outcome{out: "minikube\ntype: Control Plane\nhost: Running\nkubelet: Running\napiserver: Running\nkubeconfig: Configured\n"}, nil
	case "ip":
		return outcome{out: c.Nodes[0].IP + "\n"}, nil
	case "addons":
		if len(pos) >= 3 && (pos[1] == "enable" || pos[1] == "disable") {
			name := pos[2]
			if name != "ingress" && name != "metrics-server" {
				return failure("❌  Exiting due to MK_ADDON_ENABLE: the lab simulates the ingress and metrics-server addons")
			}
			if pos[1] == "enable" {
				return outcome{out: "🌟  The '" + name + "' addon is enabled\n(" + c.enableAddon(w, name) + ")\n"}, nil
			}
			return outcome{out: c.disableAddon(w, name) + "\n"}, nil
		}
		return outcome{out: fmt.Sprintf("| ingress        | minikube | %s |\n| metrics-server | minikube | %s |\n", onOff(c.find("Namespace", "", "ingress-nginx") != nil), onOff(c.find("Deployment", "kube-system", "metrics-server") != nil))}, nil
	case "service":
		if len(pos) < 2 {
			return failure("minikube service: name a service")
		}
		ns := firstNonEmpty(flags["n"], flags["namespace"], "default")
		svc := c.find("Service", ns, pos[1])
		if svc == nil {
			return failure("❌  Exiting due to SVC_NOT_FOUND: Service '" + pos[1] + "' was not found in '" + ns + "' namespace.")
		}
		var urls []string
		for _, p := range asList(svc.Spec["ports"]) {
			if np := asInt(asMap(p)["nodePort"], 0); np > 0 {
				urls = append(urls, fmt.Sprintf("http://%s:%d", c.Nodes[0].IP, np))
			}
		}
		if len(urls) == 0 {
			return failure("😿  service " + ns + "/" + pos[1] + " has no node port")
		}
		sort.Strings(urls)
		return outcome{out: strings.Join(urls, "\n") + "\n"}, nil
	}
	return failure("minikube: unknown command " + pos[0])
}

// kindLoad copies an image into the nodes' image stores, so pods using it
// with imagePullPolicy IfNotPresent start without a registry.
func (s *Shell) kindLoad(w *World, images []string) (outcome, error) {
	if w.Cluster == nil {
		return failure("ERROR: no nodes found for cluster \"kind\"")
	}
	if len(images) == 0 {
		return failure("ERROR: kind load docker-image IMAGE [IMAGE...]")
	}
	var b strings.Builder
	for _, img := range images {
		if !w.hasLocalImage(img) {
			return failure("ERROR: image: \"" + img + "\" not present locally (build it first: docker build -t " + img + " .)")
		}
		for _, n := range w.Cluster.Nodes {
			if !contains(n.Images, img) {
				n.Images = append(n.Images, img)
			}
		}
		fmt.Fprintf(&b, "Image: \"%s\" with ID \"sha256:%x\" not yet present on node \"%s\", loading...\n", img, len(img)*7919, w.Cluster.Nodes[0].Name)
	}
	return outcome{out: b.String()}, nil
}
