package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadIgnoresRancherKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	data := `role: agent
server: https://10.0.0.100:443
token: my-cluster-secret
kubernetesVersion: v1.36.6+rke2r1
rancherVersion: v2.15.3
rancherInstallerImage: rancher/system-agent-installer-rancher:v2.15.3
rancherValues:
  hostPort: 0
  features: multi-cluster-management=false
discovery:
  expectedServers: 3
  params:
    provider: mdns
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Role != "agent" || cfg.Server != "https://10.0.0.100:443" ||
		cfg.Token != "my-cluster-secret" || cfg.KubernetesVersion != "v1.36.6+rke2r1" {
		t.Errorf("Load = %+v, want the role, server, token and kubernetesVersion from %s", cfg, path)
	}
}
