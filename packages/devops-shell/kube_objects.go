package main

// Kubernetes objects as the emulator keeps them: metadata and the manifest's
// spec as plain maps, plus the runtime a pod needs. Kinds, aliases, schema
// checks and label selectors live here; controllers are in kube_controllers.go.
import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

type Object struct {
	Kind        string            `json:"kind"`
	APIVersion  string            `json:"apiVersion"`
	Name        string            `json:"name"`
	NS          string            `json:"ns,omitempty"`
	UID         string            `json:"uid"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
	Spec        map[string]any    `json:"spec,omitempty"`
	Data        map[string]any    `json:"data,omitempty"`
	Extra       map[string]any    `json:"extra,omitempty"`
	Status      map[string]any    `json:"status,omitempty"`
	Owner       string            `json:"owner,omitempty"` // Kind/name of the controller
	Created     float64           `json:"created"`
	Generation  int               `json:"generation"`
	Deleting    float64           `json:"deleting,omitempty"`
	Pod         *PodRun           `json:"pod,omitempty"`
	hash        string
	hashGen     int
}

// templateHashOf caches the pod-template hash for the object's generation;
// every change to a template bumps the generation.
func templateHashOf(o *Object) string {
	if o.hash == "" || o.hashGen != o.Generation {
		o.hash, o.hashGen = templateHash(asMap(o.Spec["template"])), o.Generation
	}
	return o.hash
}

// PodRun is what the kubelet knows about a pod.
type PodRun struct {
	Node       string   `json:"node,omitempty"`
	IP         string   `json:"ip,omitempty"`
	Stage      string   `json:"stage"`  // pending pulling creating init running backoff done failed terminating
	Reason     string   `json:"reason"` // what STATUS shows
	Ready      bool     `json:"ready,omitempty"`
	Restarts   int      `json:"restarts,omitempty"`
	Next       float64  `json:"next,omitempty"`
	Started    float64  `json:"started,omitempty"`
	InitDone   int      `json:"initDone,omitempty"`
	LastExit   int      `json:"lastExit,omitempty"`
	LastReason string   `json:"lastReason,omitempty"`
	LastLog    []string `json:"lastLog,omitempty"`
	Log        []string `json:"log,omitempty"`
	CPU        float64  `json:"cpu,omitempty"` // millicores in use
	Served     float64  `json:"served,omitempty"`
	Failed     float64  `json:"failed,omitempty"`
	Scheduled  float64  `json:"scheduled,omitempty"`
	// The environment each container started with, by container name.
	Env map[string]map[string]string `json:"env,omitempty"`
}

type kindInfo struct {
	Kind       string
	Plural     string
	Short      []string
	APIVersion string
	Namespaced bool
	ReadOnly   bool
}

var kindTable = []kindInfo{
	{"Pod", "pods", []string{"po"}, "v1", true, false},
	{"Service", "services", []string{"svc"}, "v1", true, false},
	{"Deployment", "deployments", []string{"deploy"}, "apps/v1", true, false},
	{"ReplicaSet", "replicasets", []string{"rs"}, "apps/v1", true, false},
	{"StatefulSet", "statefulsets", []string{"sts"}, "apps/v1", true, false},
	{"DaemonSet", "daemonsets", []string{"ds"}, "apps/v1", true, false},
	{"Job", "jobs", nil, "batch/v1", true, false},
	{"CronJob", "cronjobs", []string{"cj"}, "batch/v1", true, false},
	{"ConfigMap", "configmaps", []string{"cm"}, "v1", true, false},
	{"Secret", "secrets", nil, "v1", true, false},
	{"Namespace", "namespaces", []string{"ns"}, "v1", false, false},
	{"Node", "nodes", []string{"no"}, "v1", false, true},
	{"Ingress", "ingresses", []string{"ing"}, "networking.k8s.io/v1", true, false},
	{"NetworkPolicy", "networkpolicies", []string{"netpol"}, "networking.k8s.io/v1", true, false},
	{"HorizontalPodAutoscaler", "horizontalpodautoscalers", []string{"hpa"}, "autoscaling/v2", true, false},
	{"PersistentVolumeClaim", "persistentvolumeclaims", []string{"pvc"}, "v1", true, false},
	{"PersistentVolume", "persistentvolumes", []string{"pv"}, "v1", false, false},
	{"StorageClass", "storageclasses", []string{"sc"}, "storage.k8s.io/v1", false, false},
	{"ServiceAccount", "serviceaccounts", []string{"sa"}, "v1", true, false},
	{"Role", "roles", nil, "rbac.authorization.k8s.io/v1", true, false},
	{"RoleBinding", "rolebindings", nil, "rbac.authorization.k8s.io/v1", true, false},
	{"ClusterRole", "clusterroles", nil, "rbac.authorization.k8s.io/v1", false, false},
	{"ClusterRoleBinding", "clusterrolebindings", nil, "rbac.authorization.k8s.io/v1", false, false},
	{"IngressClass", "ingressclasses", nil, "networking.k8s.io/v1", false, false},
	{"PodDisruptionBudget", "poddisruptionbudgets", []string{"pdb"}, "policy/v1", true, false},
	{"ResourceQuota", "resourcequotas", []string{"quota"}, "v1", true, false},
	{"LimitRange", "limitranges", []string{"limits"}, "v1", true, false},
	{"EndpointSlice", "endpointslices", nil, "discovery.k8s.io/v1", true, true},
	{"Endpoints", "endpoints", []string{"ep"}, "v1", true, true},
	{"Event", "events", []string{"ev"}, "v1", true, true},
}

func lookupKind(name string) (kindInfo, bool) {
	n := strings.ToLower(name)
	if i := strings.Index(n, "."); i > 0 {
		n = n[:i] // deployments.apps
	}
	for _, k := range kindTable {
		if n == strings.ToLower(k.Kind) || n == k.Plural {
			return k, true
		}
		for _, s := range k.Short {
			if n == s {
				return k, true
			}
		}
	}
	return kindInfo{}, false
}

func kindByName(kind string) kindInfo {
	for _, k := range kindTable {
		if k.Kind == kind {
			return k
		}
	}
	return kindInfo{Kind: kind, Plural: strings.ToLower(kind) + "s", APIVersion: "v1", Namespaced: true}
}

// resourceName is how kubectl names a kind in messages: deployment.apps/web.
func resourceName(kind string) string {
	k := kindByName(kind)
	group := ""
	if i := strings.Index(k.APIVersion, "/"); i > 0 {
		group = "." + k.APIVersion[:i]
	}
	return strings.ToLower(kind) + group
}

// Generic access to manifest maps.
func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}
func asList(v any) []any {
	l, _ := v.([]any)
	return l
}
func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
	}
	return fmt.Sprint(v)
}
func asInt(v any, fallback int) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		if n, err := strconv.Atoi(x); err == nil {
			return n
		}
	}
	return fallback
}
func dig(v any, keys ...string) any {
	for _, k := range keys {
		m := asMap(v)
		if m == nil {
			return nil
		}
		v = m[k]
	}
	return v
}
func stringMap(v any) map[string]string {
	out := map[string]string{}
	for k, val := range asMap(v) {
		out[k] = asString(val)
	}
	return out
}
func toAnyMap(m map[string]string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// deepCopy copies a manifest value through its JSON shape.
func deepCopy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = deepCopy(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = deepCopy(val)
		}
		return out
	case int:
		return float64(x)
	case int64:
		return float64(x)
	}
	return v
}

func equalValues(a, b any) bool { return marshalYAML(deepCopy(a)) == marshalYAML(deepCopy(b)) }

// ---- the store

func (c *Cluster) find(kind, ns, name string) *Object {
	for _, o := range c.Objects {
		if o.Kind == kind && o.Name == name && (o.NS == ns || !kindByName(kind).Namespaced) {
			return o
		}
	}
	return nil
}

func (c *Cluster) list(kind, ns string) []*Object {
	var out []*Object
	for _, o := range c.Objects {
		if o.Kind == kind && (ns == "" || o.NS == ns) {
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].NS != out[j].NS {
			return out[i].NS < out[j].NS
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (c *Cluster) owned(owner *Object, kind string) []*Object {
	ref := owner.Kind + "/" + owner.Name
	var out []*Object
	for _, o := range c.Objects {
		if o.Kind == kind && o.NS == owner.NS && o.Owner == ref {
			out = append(out, o)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Created < out[j].Created || (out[i].Created == out[j].Created && out[i].Name < out[j].Name)
	})
	return out
}

func (c *Cluster) add(w *World, o *Object) error {
	if len(c.Objects) >= maxObjects {
		return errors.New("the lab cluster holds at most 400 objects; delete some first")
	}
	c.Serial++
	o.UID = fmt.Sprintf("%08x-%04x-4%03x-a%03x-%012x", c.Serial*2654435761&0xffffffff, c.Serial&0xffff, c.Serial%4096, (c.Serial*7)%4096, uint64(c.Serial)*0x9e3779b97f4a7c15&0xffffffffffff)
	o.Created = w.Clock
	if o.Generation == 0 {
		o.Generation = 1
	}
	o.APIVersion = kindByName(o.Kind).APIVersion
	if o.Status == nil {
		o.Status = map[string]any{}
	}
	c.Objects = append(c.Objects, o)
	return nil
}

func (c *Cluster) remove(o *Object) {
	for i, x := range c.Objects {
		if x == o {
			c.Objects = append(c.Objects[:i], c.Objects[i+1:]...)
			return
		}
	}
}

// suffix makes the random-looking names controllers give: web-7d4b9c8f6b.
func (w *World) suffix(n int) string {
	const alphabet = "bcdfghjklmnpqrstvwxz2456789"
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteByte(alphabet[int(w.random()*float64(len(alphabet)))%len(alphabet)])
	}
	return b.String()
}

// templateHash names a ReplicaSet after its pod template, as Deployments do.
func templateHash(template any) string {
	h := uint32(2166136261)
	data, _ := json.Marshal(template)
	for _, c := range data {
		h ^= uint32(c)
		h *= 16777619
	}
	const alphabet = "bcdfghjklmnpqrstvwxz2456789"
	var b strings.Builder
	for i := 0; i < 10; i++ {
		b.WriteByte(alphabet[h%uint32(len(alphabet))])
		h = h*1103515245 + 12345
	}
	return b.String()
}

// ---- label selectors

type requirement struct {
	key, op string
	values  []string
}

func parseSelector(text string) ([]requirement, error) {
	var out []requirement
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	// split on commas outside parentheses
	var parts []string
	depth, start := 0, 0
	for i, r := range text {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, text[start:i])
				start = i + 1
			}
		}
	}
	parts = append(parts, text[start:])
	for _, p := range parts {
		p = strings.TrimSpace(p)
		switch {
		case strings.HasPrefix(p, "!"):
			out = append(out, requirement{key: strings.TrimSpace(p[1:]), op: "DoesNotExist"})
		case strings.Contains(p, " notin "), strings.Contains(p, " in "):
			op := "In"
			sep := " in "
			if strings.Contains(p, " notin ") {
				op, sep = "NotIn", " notin "
			}
			i := strings.Index(p, sep)
			vals := strings.Trim(strings.TrimSpace(p[i+len(sep):]), "()")
			var values []string
			for _, v := range strings.Split(vals, ",") {
				values = append(values, strings.TrimSpace(v))
			}
			out = append(out, requirement{key: strings.TrimSpace(p[:i]), op: op, values: values})
		case strings.Contains(p, "!="):
			kv := strings.SplitN(p, "!=", 2)
			out = append(out, requirement{key: strings.TrimSpace(kv[0]), op: "NotIn", values: []string{strings.TrimSpace(kv[1])}})
		case strings.Contains(p, "=="), strings.Contains(p, "="):
			kv := strings.SplitN(strings.Replace(p, "==", "=", 1), "=", 2)
			out = append(out, requirement{key: strings.TrimSpace(kv[0]), op: "In", values: []string{strings.TrimSpace(kv[1])}})
		case p != "":
			out = append(out, requirement{key: p, op: "Exists"})
		}
	}
	for _, r := range out {
		if r.key == "" {
			return nil, fmt.Errorf("unable to parse requirement: %q", text)
		}
	}
	return out, nil
}

// selectorFrom reads a manifest selector: {matchLabels, matchExpressions}
// or, for Services, a plain map.
func selectorFrom(v any, plain bool) []requirement {
	var out []requirement
	m := asMap(v)
	if plain {
		for k, val := range m {
			out = append(out, requirement{key: k, op: "In", values: []string{asString(val)}})
		}
		return out
	}
	for k, val := range asMap(m["matchLabels"]) {
		out = append(out, requirement{key: k, op: "In", values: []string{asString(val)}})
	}
	for _, e := range asList(m["matchExpressions"]) {
		em := asMap(e)
		var values []string
		for _, v := range asList(em["values"]) {
			values = append(values, asString(v))
		}
		out = append(out, requirement{key: asString(em["key"]), op: asString(em["operator"]), values: values})
	}
	return out
}

func matches(reqs []requirement, labels map[string]string) bool {
	for _, r := range reqs {
		v, ok := labels[r.key]
		switch r.op {
		case "In":
			if !ok || !contains(r.values, v) {
				return false
			}
		case "NotIn":
			if ok && contains(r.values, v) {
				return false
			}
		case "Exists":
			if !ok {
				return false
			}
		case "DoesNotExist":
			if ok {
				return false
			}
		}
	}
	return true
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func formatSelector(reqs []requirement) string {
	var parts []string
	for _, r := range reqs {
		switch r.op {
		case "In":
			if len(r.values) == 1 {
				parts = append(parts, r.key+"="+r.values[0])
			} else {
				parts = append(parts, r.key+" in ("+strings.Join(r.values, ",")+")")
			}
		case "NotIn":
			parts = append(parts, r.key+" notin ("+strings.Join(r.values, ",")+")")
		case "Exists":
			parts = append(parts, r.key)
		case "DoesNotExist":
			parts = append(parts, "!"+r.key)
		}
	}
	sort.Strings(parts)
	return strings.Join(parts, ",")
}

func formatLabels(labels map[string]string) string {
	if len(labels) == 0 {
		return "<none>"
	}
	keys := sortedKeys(labels)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + "=" + labels[k]
	}
	return strings.Join(parts, ",")
}

// ---- strict decoding: the fields kubectl would reject as unknown

var schema = map[string][]string{
	"metadata":      {"name", "namespace", "labels", "annotations", "generateName", "uid", "resourceVersion", "creationTimestamp", "ownerReferences", "finalizers", "generation", "managedFields", "deletionTimestamp", "deletionGracePeriodSeconds", "selfLink"},
	"pod":           {"containers", "initContainers", "volumes", "restartPolicy", "nodeSelector", "nodeName", "affinity", "tolerations", "serviceAccountName", "serviceAccount", "terminationGracePeriodSeconds", "securityContext", "hostname", "subdomain", "dnsPolicy", "priorityClassName", "topologySpreadConstraints", "imagePullSecrets", "automountServiceAccountToken", "enableServiceLinks", "hostNetwork", "activeDeadlineSeconds", "schedulerName", "dnsConfig", "hostAliases", "readinessGates", "runtimeClassName", "preemptionPolicy", "overhead", "os", "shareProcessNamespace", "hostPID", "hostIPC", "ephemeralContainers", "setHostnameAsFQDN", "resourceClaims", "resources"},
	"container":     {"name", "image", "imagePullPolicy", "command", "args", "ports", "env", "envFrom", "resources", "readinessProbe", "livenessProbe", "startupProbe", "volumeMounts", "workingDir", "securityContext", "lifecycle", "stdin", "tty", "terminationMessagePath", "terminationMessagePolicy", "restartPolicy"},
	"deployment":    {"replicas", "selector", "template", "strategy", "minReadySeconds", "revisionHistoryLimit", "paused", "progressDeadlineSeconds"},
	"service":       {"selector", "ports", "type", "clusterIP", "clusterIPs", "externalTrafficPolicy", "sessionAffinity", "externalName", "loadBalancerIP", "ipFamilies", "ipFamilyPolicy", "internalTrafficPolicy", "publishNotReadyAddresses"},
	"servicePort":   {"name", "port", "targetPort", "protocol", "nodePort", "appProtocol"},
	"containerPort": {"name", "containerPort", "protocol", "hostPort", "hostIP"},
	"probe":         {"httpGet", "tcpSocket", "exec", "grpc", "initialDelaySeconds", "periodSeconds", "timeoutSeconds", "successThreshold", "failureThreshold", "terminationGracePeriodSeconds"},
	"resources":     {"requests", "limits", "claims"},
	"statefulset":   {"replicas", "selector", "template", "serviceName", "volumeClaimTemplates", "podManagementPolicy", "updateStrategy", "minReadySeconds", "revisionHistoryLimit", "persistentVolumeClaimRetentionPolicy", "ordinals"},
	"daemonset":     {"selector", "template", "updateStrategy", "minReadySeconds", "revisionHistoryLimit"},
	"job":           {"template", "completions", "parallelism", "backoffLimit", "activeDeadlineSeconds", "ttlSecondsAfterFinished", "completionMode", "suspend", "selector", "manualSelector", "podFailurePolicy", "backoffLimitPerIndex", "maxFailedIndexes"},
	"cronjob":       {"schedule", "jobTemplate", "concurrencyPolicy", "suspend", "successfulJobsHistoryLimit", "failedJobsHistoryLimit", "startingDeadlineSeconds", "timeZone"},
	"hpa":           {"scaleTargetRef", "minReplicas", "maxReplicas", "metrics", "behavior", "targetCPUUtilizationPercentage"},
	"ingress":       {"ingressClassName", "rules", "tls", "defaultBackend"},
	"networkpolicy": {"podSelector", "policyTypes", "ingress", "egress"},
	"pvc":           {"accessModes", "resources", "storageClassName", "volumeMode", "volumeName", "selector", "dataSource"},
	"envVar":        {"name", "value", "valueFrom"},
}

var specSchema = map[string]string{
	"Deployment": "deployment", "StatefulSet": "statefulset", "DaemonSet": "daemonset", "Job": "job", "CronJob": "cronjob",
	"Service": "service", "HorizontalPodAutoscaler": "hpa", "Ingress": "ingress", "NetworkPolicy": "networkpolicy",
	"PersistentVolumeClaim": "pvc", "Pod": "pod",
}

func checkFields(m map[string]any, kind, at string) error {
	allowed, ok := schema[kind]
	if !ok || m == nil {
		return nil
	}
	keys := sortedKeys(m)
	for _, k := range keys {
		if !contains(allowed, k) {
			return fmt.Errorf("strict decoding error: unknown field %q", strings.TrimPrefix(at+"."+k, "."))
		}
	}
	return nil
}

func checkPodSpec(spec map[string]any, at string) error {
	if err := checkFields(spec, "pod", at); err != nil {
		return err
	}
	for _, field := range []string{"initContainers", "containers"} {
		for i, c := range asList(spec[field]) {
			cm := asMap(c)
			where := fmt.Sprintf("%s.%s[%d]", at, field, i)
			if err := checkFields(cm, "container", where); err != nil {
				return err
			}
			for j, p := range asList(cm["ports"]) {
				if err := checkFields(asMap(p), "containerPort", fmt.Sprintf("%s.ports[%d]", where, j)); err != nil {
					return err
				}
			}
			for j, e := range asList(cm["env"]) {
				if err := checkFields(asMap(e), "envVar", fmt.Sprintf("%s.env[%d]", where, j)); err != nil {
					return err
				}
			}
			for _, probe := range []string{"readinessProbe", "livenessProbe", "startupProbe"} {
				if err := checkFields(asMap(cm[probe]), "probe", where+"."+probe); err != nil {
					return err
				}
			}
			if err := checkFields(asMap(cm["resources"]), "resources", where+".resources"); err != nil {
				return err
			}
		}
	}
	return nil
}

// podSpecOf finds the pod spec inside any workload's spec.
func podSpecOf(o *Object) map[string]any {
	switch o.Kind {
	case "Pod":
		return o.Spec
	case "CronJob":
		return asMap(dig(o.Spec, "jobTemplate", "spec", "template", "spec"))
	}
	return asMap(dig(o.Spec, "template", "spec"))
}

func containersOf(spec map[string]any) []map[string]any {
	var out []map[string]any
	for _, c := range asList(spec["containers"]) {
		if m := asMap(c); m != nil {
			out = append(out, m)
		}
	}
	return out
}

func podRequests(spec map[string]any) (cpu, mem int) {
	for _, c := range containersOf(spec) {
		r := asMap(dig(c, "resources", "requests"))
		if r == nil {
			r = asMap(dig(c, "resources", "limits"))
		}
		n, _ := parseCPU(r["cpu"])
		cpu += n
		m, _ := parseMemory(r["memory"])
		mem += m
	}
	return
}

func podLimits(spec map[string]any) (cpu, mem int) {
	for _, c := range containersOf(spec) {
		l := asMap(dig(c, "resources", "limits"))
		n, _ := parseCPU(l["cpu"])
		cpu += n
		m, _ := parseMemory(l["memory"])
		mem += m
	}
	return
}
