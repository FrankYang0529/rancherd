package runtime

import (
	"testing"

	"github.com/harvester/rancherd/pkg/config"
)

func TestSupervisorURL(t *testing.T) {
	tests := map[string]string{
		"https://10.0.0.100:443":       "https://10.0.0.100:9345",
		"https://10.0.0.100:8443":      "https://10.0.0.100:9345",
		"https://10.0.0.100:9345":      "https://10.0.0.100:9345",
		"https://vip.example.com":      "https://vip.example.com:9345",
		"https://vip.example.com/path": "https://vip.example.com:9345",
		"10.0.0.100":                   "https://10.0.0.100:9345",
		"10.0.0.100:443":               "https://10.0.0.100:9345",
		"https://[fd00::100]:443":      "https://[fd00::100]:9345",
	}
	for server, want := range tests {
		got, err := SupervisorURL(server, config.RuntimeRKE2)
		if err != nil {
			t.Errorf("SupervisorURL(%q): %v", server, err)
			continue
		}
		if got != want {
			t.Errorf("SupervisorURL(%q) = %q, want %q", server, got, want)
		}
	}
}

func TestSupervisorURLWithoutHost(t *testing.T) {
	if got, err := SupervisorURL("https://", config.RuntimeRKE2); err == nil {
		t.Errorf("SupervisorURL(https://) = %q, want an error", got)
	}
}
