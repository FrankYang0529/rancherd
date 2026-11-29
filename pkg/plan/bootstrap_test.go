package plan

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	v1 "github.com/rancher/rancher/pkg/apis/rke.cattle.io/v1"
	"github.com/rancher/system-agent/pkg/applyinator"
	"github.com/rancher/wrangler/v3/pkg/yaml"
	"k8s.io/apimachinery/pkg/api/meta"
	k8syaml "sigs.k8s.io/yaml"

	"github.com/harvester/rancherd/pkg/config"
)

const (
	testK8sVersion     = "v1.36.6+rke2r1"
	testInstallerImage = "rancher/system-agent-installer-rke2:v1.36.6-rke2r1"
	testRuntimeConfig  = "/etc/rancher/rke2/config.yaml.d/40-rancherd.yaml"
	testFullToken      = "K10" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + "::server:my-cluster-secret"
)

// A trimmed copy of 91-harvester-bootstrap-repo.yaml in the Harvester OS image.
const testClusterRepoConfig = `resources:
- apiVersion: apps/v1
  kind: Deployment
  metadata:
    name: harvester-cluster-repo
    namespace: cattle-system
- apiVersion: v1
  kind: Service
  metadata:
    name: harvester-cluster-repo
    namespace: cattle-system
- apiVersion: catalog.cattle.io/v1
  kind: ClusterRepo
  metadata:
    name: harvester-charts
`

func TestToInitPlan(t *testing.T) {
	dataDir := t.TempDir()
	repoConfig := filepath.Join(t.TempDir(), "91-harvester-bootstrap-repo.yaml")
	if err := os.WriteFile(repoConfig, []byte(testClusterRepoConfig), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		RuntimeConfig: config.RuntimeConfig{
			Role:     "cluster-init",
			Token:    "my-cluster-secret",
			NodeName: "node-0",
			Labels:   []string{"harvesterhci.io/managed=true"},
		},
		KubernetesVersion: testK8sVersion,
		Resources: []v1.GenericMap{{Data: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "ConfigMap",
			"metadata":   map[string]interface{}{"name": "bootstrap", "namespace": "harvester-system"},
		}}},
	}

	p, err := toInitPlan(cfg, dataDir, repoConfig)
	if err != nil {
		t.Fatal(err)
	}

	wantInstructions := []string{"rke2", "probes", "harvester-cluster-repo", "wait-harvester-cluster-repo", "cluster-token", "bootstrap"}
	if got := instructionNames(p); !slices.Equal(got, wantInstructions) {
		t.Fatalf("instructions = %v, want %v", got, wantInstructions)
	}

	install := instruction(t, p, "rke2")
	if install.Image != testInstallerImage {
		t.Errorf("install image = %s, want %s", install.Image, testInstallerImage)
	}
	if want := []string{"RESTART_STAMP=" + testInstallerImage}; !slices.Equal(install.Env, want) {
		t.Errorf("install env = %v, want %v", install.Env, want)
	}

	clusterToken := instruction(t, p, "cluster-token")
	if got := clusterToken.Args[len(clusterToken.Args)-3:]; !slices.Equal(got, []string{"write-cluster-token", "--server-token-file", "/var/lib/rancher/rke2/server/token"}) {
		t.Errorf("cluster-token args end with %v", got)
	}
	if !slices.Contains(clusterToken.Env, "KUBECONFIG=/etc/rancher/rke2/rke2.yaml") {
		t.Errorf("cluster-token env = %v, want the rke2 kubeconfig", clusterToken.Env)
	}

	repoManifest := filepath.Join(dataDir, "bootstrapmanifests", "harvester-cluster-repo.yaml")
	bootstrapManifest := filepath.Join(dataDir, "bootstrapmanifests", "rancherd.yaml")
	wantFiles := []string{testRuntimeConfig, repoManifest, bootstrapManifest}
	if got := filePaths(p); !slices.Equal(got, wantFiles) {
		t.Fatalf("files = %v, want %v", got, wantFiles)
	}

	wantConfig := map[string]interface{}{
		"token":      "my-cluster-secret",
		"node-name":  "node-0",
		"node-label": []interface{}{"harvesterhci.io/managed=true"},
	}
	if got := runtimeConfig(t, p); !reflect.DeepEqual(got, wantConfig) {
		t.Errorf("runtime config = %v, want %v", got, wantConfig)
	}

	if got, want := manifestKinds(t, p, repoManifest), []string{"Namespace/cattle-system", "Deployment/harvester-cluster-repo", "Service/harvester-cluster-repo"}; !slices.Equal(got, want) {
		t.Errorf("cluster repo manifest = %v, want %v", got, want)
	}
	if got, want := manifestKinds(t, p, bootstrapManifest), []string{"ConfigMap/bootstrap"}; !slices.Equal(got, want) {
		t.Errorf("bootstrap manifest = %v, want only the configured resources %v", got, want)
	}
	if got := instruction(t, p, "bootstrap").Args; !slices.Contains(got, bootstrapManifest) {
		t.Errorf("bootstrap args = %v, want them to apply %s", got, bootstrapManifest)
	}

	if _, ok := p.Probes["kube-apiserver"]; !ok {
		t.Errorf("probes = %v, want kube-apiserver among them", p.Probes)
	}
}

func TestToInitPlanWithoutClusterRepoOrResources(t *testing.T) {
	cfg := &config.Config{
		RuntimeConfig:     config.RuntimeConfig{Role: "cluster-init", Token: "my-cluster-secret"},
		KubernetesVersion: testK8sVersion,
	}

	p, err := toInitPlan(cfg, t.TempDir(), filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	if got, want := instructionNames(p), []string{"rke2", "probes", "cluster-token"}; !slices.Equal(got, want) {
		t.Errorf("instructions = %v, want %v", got, want)
	}
	if got, want := filePaths(p), []string{testRuntimeConfig}; !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

func TestToJoinPlan(t *testing.T) {
	cfg := &config.Config{
		RuntimeConfig: config.RuntimeConfig{
			Role:            "agent",
			Token:           testFullToken,
			NodeName:        "node-3",
			Address:         "192.0.2.10",
			InternalAddress: "10.0.0.13",
			Labels:          []string{"harvesterhci.io/managed=true"},
			Taints:          []string{"dedicated=storage:NoSchedule"},
			ConfigValues:    map[string]interface{}{"kubelet-arg": []interface{}{"max-pods=200"}},
		},
		KubernetesVersion: testK8sVersion,
		Server:            "https://10.0.0.100:443",
	}

	p, err := toJoinPlan(cfg)
	if err != nil {
		t.Fatal(err)
	}

	if got, want := instructionNames(p), []string{"rke2", "probes"}; !slices.Equal(got, want) {
		t.Fatalf("instructions = %v, want %v", got, want)
	}
	install := instruction(t, p, "rke2")
	if install.Image != testInstallerImage {
		t.Errorf("install image = %s, want %s", install.Image, testInstallerImage)
	}
	if want := []string{"RESTART_STAMP=" + testInstallerImage, "INSTALL_RKE2_EXEC=agent"}; !slices.Equal(install.Env, want) {
		t.Errorf("install env = %v, want %v", install.Env, want)
	}

	if got, want := filePaths(p), []string{testRuntimeConfig}; !slices.Equal(got, want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	wantConfig := map[string]interface{}{
		"server":           "https://10.0.0.100:9345",
		"token":            testFullToken,
		"node-name":        "node-3",
		"node-external-ip": "192.0.2.10",
		"node-ip":          "10.0.0.13",
		"node-label":       []interface{}{"harvesterhci.io/managed=true"},
		"node-taint":       []interface{}{"dedicated=storage:NoSchedule"},
		"kubelet-arg":      []interface{}{"max-pods=200"},
	}
	if got := runtimeConfig(t, p); !reflect.DeepEqual(got, wantConfig) {
		t.Errorf("runtime config = %v, want %v", got, wantConfig)
	}

	if len(p.Probes) != 1 || p.Probes["kubelet"].HTTPGetAction.URL == "" {
		t.Errorf("probes = %v, want only kubelet", p.Probes)
	}
}

func TestToJoinPlanRoles(t *testing.T) {
	tests := []struct {
		role      string
		wantAgent bool
		wantErr   bool
	}{
		{role: "agent", wantAgent: true},
		{role: "worker", wantAgent: true},
		{role: "server"},
		{role: "etcd", wantErr: true},
		{role: "control-plane", wantErr: true},
		{role: "nonsense", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			cfg := &config.Config{
				RuntimeConfig:     config.RuntimeConfig{Role: tt.role, Token: "my-cluster-secret"},
				KubernetesVersion: testK8sVersion,
				Server:            "https://10.0.0.100:443",
			}

			p, err := toJoinPlan(cfg)
			if tt.wantErr {
				if err == nil {
					t.Fatal("want an error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			agent := slices.Contains(instruction(t, p, "rke2").Env, "INSTALL_RKE2_EXEC=agent")
			if agent != tt.wantAgent {
				t.Errorf("installs as agent = %v, want %v", agent, tt.wantAgent)
			}
		})
	}
}

func TestToJoinPlanRequiresServerAndToken(t *testing.T) {
	for name, cfg := range map[string]*config.Config{
		"no server": {RuntimeConfig: config.RuntimeConfig{Role: "agent", Token: "t"}, KubernetesVersion: testK8sVersion},
		"no token":  {RuntimeConfig: config.RuntimeConfig{Role: "agent"}, KubernetesVersion: testK8sVersion, Server: "https://10.0.0.100"},
	} {
		if _, err := toJoinPlan(cfg); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func instructionNames(p *applyinator.Plan) []string {
	var names []string
	for _, i := range p.OneTimeInstructions {
		names = append(names, i.Name)
	}
	return names
}

func instruction(t *testing.T, p *applyinator.Plan, name string) applyinator.OneTimeInstruction {
	t.Helper()
	for _, i := range p.OneTimeInstructions {
		if i.Name == name {
			return i
		}
	}
	t.Fatalf("no instruction %s", name)
	return applyinator.OneTimeInstruction{}
}

func filePaths(p *applyinator.Plan) []string {
	var paths []string
	for _, f := range p.Files {
		paths = append(paths, f.Path)
	}
	return paths
}

func fileContent(t *testing.T, p *applyinator.Plan, path string) []byte {
	t.Helper()
	for _, f := range p.Files {
		if f.Path == path {
			data, err := base64.StdEncoding.DecodeString(f.Content)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
	}
	t.Fatalf("no file %s", path)
	return nil
}

func runtimeConfig(t *testing.T, p *applyinator.Plan) map[string]interface{} {
	t.Helper()
	values := map[string]interface{}{}
	if err := k8syaml.Unmarshal(fileContent(t, p, testRuntimeConfig), &values); err != nil {
		t.Fatal(err)
	}
	return values
}

func manifestKinds(t *testing.T, p *applyinator.Plan, path string) []string {
	t.Helper()
	objs, err := yaml.ToObjects(bytes.NewReader(fileContent(t, p, path)))
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, obj := range objs {
		accessor, err := meta.Accessor(obj)
		if err != nil {
			t.Fatal(err)
		}
		kinds = append(kinds, obj.GetObjectKind().GroupVersionKind().Kind+"/"+accessor.GetName())
	}
	return kinds
}
