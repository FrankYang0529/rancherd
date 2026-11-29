package runtime

import (
	"fmt"
	"strings"

	"github.com/harvester/rancherd/pkg/config"
	"github.com/harvester/rancherd/pkg/images"
	"github.com/rancher/system-agent/pkg/applyinator"
)

func ToInstruction(imageOverride string, systemDefaultRegistry string, k8sVersion string) (*applyinator.OneTimeInstruction, error) {
	runtime := config.GetRuntime(k8sVersion)
	instruction := &applyinator.OneTimeInstruction{}
	instruction.Name = string(runtime)
	instruction.Env = []string{
		"RESTART_STAMP=" + images.GetInstallerImage(imageOverride, systemDefaultRegistry, k8sVersion),
	}
	instruction.Image = images.GetInstallerImage(imageOverride, systemDefaultRegistry, k8sVersion)
	instruction.SaveOutput = true
	return instruction, nil
}

// ToAgentInstruction installs the runtime as ToInstruction does, but starts it
// as an agent. The installer image's run.sh reads INSTALL_<RUNTIME>_EXEC, the
// variable that Rancher's CAPR sets for worker-only nodes.
func ToAgentInstruction(imageOverride string, systemDefaultRegistry string, k8sVersion string) (*applyinator.OneTimeInstruction, error) {
	instruction, err := ToInstruction(imageOverride, systemDefaultRegistry, k8sVersion)
	if err != nil {
		return nil, err
	}
	runtime := config.GetRuntime(k8sVersion)
	instruction.Env = append(instruction.Env, fmt.Sprintf("INSTALL_%s_EXEC=agent", strings.ToUpper(string(runtime))))
	return instruction, nil
}
