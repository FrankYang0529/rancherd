package plan

import (
	"fmt"

	"github.com/rancher/system-agent/pkg/applyinator"
	"github.com/sirupsen/logrus"

	"github.com/harvester/rancherd/pkg/config"
	"github.com/harvester/rancherd/pkg/kubectl"
	"github.com/harvester/rancherd/pkg/probe"
	"github.com/harvester/rancherd/pkg/registry"
	"github.com/harvester/rancherd/pkg/resources"
	"github.com/harvester/rancherd/pkg/roles"
	"github.com/harvester/rancherd/pkg/runtime"
	"github.com/harvester/rancherd/pkg/token"
	"github.com/harvester/rancherd/pkg/versions"
)

type plan applyinator.Plan

// toInitPlan starts the cluster. It installs and starts the runtime, serves
// harvester-cluster-repo from clusterRepoConfig, writes the cluster token
// Secret and applies the bootstrap resources, in that order.
func toInitPlan(cfg *config.Config, dataDir, clusterRepoConfig string) (*applyinator.Plan, error) {
	if err := assignTokenIfUnset(cfg); err != nil {
		return nil, err
	}
	k8sVersion, err := versions.K8sVersion(cfg.KubernetesVersion)
	if err != nil {
		return nil, err
	}
	runtimeName := config.GetRuntime(k8sVersion)

	p := plan{}
	if err := p.addFile(runtime.ToFile(&cfg.RuntimeConfig, runtimeName, "")); err != nil {
		return nil, err
	}
	if err := p.addFile(runtime.ToBootstrapFile(runtimeName)); err != nil {
		return nil, err
	}
	if err := p.addFile(registry.ToFile(cfg.Registries, runtimeName)); err != nil {
		return nil, err
	}
	if err := p.addInstruction(runtime.ToInstruction(cfg.RuntimeInstallerImage, cfg.SystemDefaultRegistry, k8sVersion)); err != nil {
		return nil, err
	}
	if err := p.addInstruction(probe.ToInstruction()); err != nil {
		return nil, err
	}

	repo, err := resources.ToHarvesterClusterRepoFile(clusterRepoConfig, resources.GetHarvesterClusterRepoManifests(dataDir))
	if err != nil {
		return nil, err
	}
	if repo != nil {
		p.Files = append(p.Files, *repo)
		if err := p.addInstruction(resources.ToHarvesterClusterRepoInstruction(k8sVersion, dataDir)); err != nil {
			return nil, err
		}
		if err := p.addInstruction(resources.ToWaitHarvesterClusterRepoInstruction(k8sVersion)); err != nil {
			return nil, err
		}
	}

	if err := p.addInstruction(token.ToInstruction(k8sVersion)); err != nil {
		return nil, err
	}

	bootstrap, err := resources.ToFile(cfg.Resources, resources.GetBootstrapManifests(dataDir))
	if err != nil {
		return nil, err
	}
	if bootstrap != nil {
		p.Files = append(p.Files, *bootstrap)
		if err := p.addInstruction(resources.ToInstruction(k8sVersion, dataDir)); err != nil {
			return nil, err
		}
	}

	p.addPrePostInstructions(cfg, k8sVersion)
	p.Probes = probe.AllProbes(runtimeName)
	return (*applyinator.Plan)(&p), nil
}

// toJoinPlan installs the runtime and points it at the supervisor of the
// cluster.
func toJoinPlan(cfg *config.Config) (*applyinator.Plan, error) {
	if cfg.Server == "" {
		return nil, fmt.Errorf("server is required in config for all roles besides cluster-init")
	}
	if cfg.Token == "" {
		return nil, fmt.Errorf("token is required in config for all roles besides cluster-init")
	}
	k8sVersion, err := versions.K8sVersion(cfg.KubernetesVersion)
	if err != nil {
		return nil, err
	}
	runtimeName := config.GetRuntime(k8sVersion)

	server, err := runtime.SupervisorURL(cfg.Server, runtimeName)
	if err != nil {
		return nil, err
	}
	if !token.HasCAHash(cfg.Token) {
		logrus.Warnf("The token has no CA hash, so this node trusts whatever certificate %s presents on first contact. "+
			"Join with the full token from 'rancherd get-token --full' to verify the cluster CA.", server)
	}

	p := plan{}
	if err := p.addFile(runtime.ToFile(&cfg.RuntimeConfig, runtimeName, server)); err != nil {
		return nil, err
	}
	if err := p.addFile(registry.ToFile(cfg.Registries, runtimeName)); err != nil {
		return nil, err
	}
	if err := p.addInstruction(joinInstruction(cfg, k8sVersion)); err != nil {
		return nil, err
	}
	if err := p.addInstruction(probe.ToInstruction()); err != nil {
		return nil, err
	}
	p.Probes = probe.ProbesForJoin(&cfg.RuntimeConfig)
	return (*applyinator.Plan)(&p), nil
}

// joinInstruction installs the runtime as a server for a server role and as an
// agent for a worker-only role. An etcd-only or control-plane-only node needs
// disable flags that rancherd does not write.
func joinInstruction(cfg *config.Config, k8sVersion string) (*applyinator.OneTimeInstruction, error) {
	etcd := roles.IsEtcd(cfg.Role)
	controlPlane := roles.IsControlPlane(cfg.Role)
	switch {
	case etcd && controlPlane:
		return runtime.ToInstruction(cfg.RuntimeInstallerImage, cfg.SystemDefaultRegistry, k8sVersion)
	case etcd || controlPlane:
		return nil, fmt.Errorf("role (%s) is not supported to join a cluster, use server or agent", cfg.Role)
	case roles.IsWorker(cfg.Role):
		return runtime.ToAgentInstruction(cfg.RuntimeInstallerImage, cfg.SystemDefaultRegistry, k8sVersion)
	}
	return nil, fmt.Errorf("invalid role (%s) defined", cfg.Role)
}

func ToPlan(cfg *config.Config, dataDir string) (*applyinator.Plan, error) {
	newCfg := *cfg
	if newCfg.Server == "" && newCfg.Role == "server" {
		newCfg.Role = "cluster-init"
	}
	if newCfg.Role == "cluster-init" {
		return toInitPlan(&newCfg, dataDir, resources.HarvesterClusterRepoConfig)
	}
	return toJoinPlan(&newCfg)
}

func (p *plan) addPrePostInstructions(cfg *config.Config, k8sVersion string) {
	var instructions []applyinator.OneTimeInstruction

	for _, inst := range cfg.PreInstructions {
		if k8sVersion != "" {
			inst.Env = append(inst.Env, kubectl.Env(k8sVersion)...)
		}
		instructions = append(instructions, inst)
	}

	instructions = append(instructions, p.OneTimeInstructions...)

	for _, inst := range cfg.PostInstructions {
		inst.Env = append(inst.Env, kubectl.Env(k8sVersion)...)
		instructions = append(instructions, inst)
	}

	p.OneTimeInstructions = instructions
}

func (p *plan) addInstruction(instruction *applyinator.OneTimeInstruction, err error) error {
	if err != nil || instruction == nil {
		return err
	}

	p.OneTimeInstructions = append(p.OneTimeInstructions, *instruction)
	return nil
}

func (p *plan) addFile(file *applyinator.File, err error) error {
	if err != nil || file == nil {
		return err
	}
	p.Files = append(p.Files, *file)
	return nil
}
