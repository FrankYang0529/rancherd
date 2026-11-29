package runtime

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/harvester/rancherd/pkg/config"
	"github.com/rancher/system-agent/pkg/applyinator"
	"github.com/rancher/wrangler/v3/pkg/data/convert"
	"sigs.k8s.io/yaml"
)

var (
	normalizeNames = map[string]string{
		"tlsSans":         "tls-san",
		"nodeName":        "node-name",
		"address":         "node-external-ip",
		"internalAddress": "node-ip",
		"taints":          "node-taint",
		"labels":          "node-label",
	}
)

func ToBootstrapFile(runtime config.Runtime) (*applyinator.File, error) {
	if runtime != config.RuntimeK3S {
		return nil, nil
	}
	data, err := json.Marshal(map[string]interface{}{
		"cluster-init": "true",
	})
	if err != nil {
		return nil, err
	}
	return &applyinator.File{
		Content: base64.StdEncoding.EncodeToString(data),
		Path:    GetRancherConfigLocation(runtime),
	}, nil
}

// ToFile renders the runtime config of the node. server is the supervisor URL
// of the cluster to join, and empty on the node that starts the cluster.
func ToFile(config *config.RuntimeConfig, runtime config.Runtime, server string) (*applyinator.File, error) {
	data, err := ToConfig(config, server)
	if err != nil {
		return nil, err
	}
	return &applyinator.File{
		Content: base64.StdEncoding.EncodeToString(data),
		Path:    GetConfigLocation(runtime),
	}, nil
}

func ToConfig(config *config.RuntimeConfig, server string) ([]byte, error) {
	configObjects := []interface{}{
		config.ConfigValues,
		config,
	}

	result := map[string]interface{}{}
	for _, data := range configObjects {
		data, err := convert.EncodeToMap(data)
		if err != nil {
			return nil, err
		}
		delete(data, "extraConfig")
		delete(data, "role")
		for oldKey, newKey := range normalizeNames {
			value, ok := data[oldKey]
			if !ok {
				continue
			}
			delete(data, oldKey)
			data[newKey] = value
		}
		for k, v := range data {
			newKey := strings.ReplaceAll(convert.ToYAMLKey(k), "_", "-")
			result[newKey] = v
		}
	}
	if server != "" {
		result["server"] = server
	}

	return yaml.Marshal(result)
}

// SupervisorURL turns the server in the rancherd config, which installers
// write with the UI port, such as https://<VIP>:443, into the URL of the
// supervisor that a joining node registers with.
func SupervisorURL(server string, runtime config.Runtime) (string, error) {
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	u, err := url.Parse(server)
	if err != nil {
		return "", fmt.Errorf("parsing server %q: %w", server, err)
	}
	if u.Hostname() == "" {
		return "", fmt.Errorf("server %q has no host", server)
	}
	port := "9345"
	if runtime == config.RuntimeK3S {
		port = "6443"
	}
	return "https://" + net.JoinHostPort(u.Hostname(), port), nil
}

func GetConfigLocation(runtime config.Runtime) string {
	return fmt.Sprintf("/etc/rancher/%s/config.yaml.d/40-rancherd.yaml", runtime)
}

func GetRancherConfigLocation(runtime config.Runtime) string {
	return fmt.Sprintf("/etc/rancher/%s/config.yaml.d/50-rancher.yaml", runtime)
}
