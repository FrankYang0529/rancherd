package resources

import (
	"encoding/base64"
	"fmt"
	"os"

	v1 "github.com/rancher/rancher/pkg/apis/rke.cattle.io/v1"
	"github.com/rancher/system-agent/pkg/applyinator"
	"github.com/rancher/wrangler/v3/pkg/data/convert"
	"github.com/rancher/wrangler/v3/pkg/yaml"
	"github.com/sirupsen/logrus"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/harvester/rancherd/pkg/config"
	"github.com/harvester/rancherd/pkg/kubectl"
	"github.com/harvester/rancherd/pkg/self"
)

const (
	// HarvesterClusterRepoConfig is the rancherd config in the Harvester OS
	// image that holds the harvester-cluster-repo Deployment and Service.
	HarvesterClusterRepoConfig = "/usr/share/rancher/rancherd/config.yaml.d/91-harvester-bootstrap-repo.yaml"
	// harvesterClusterRepoNamespace holds harvester-cluster-repo. Nothing else
	// creates it before the repo runs.
	harvesterClusterRepoNamespace = "cattle-system"
)

// ToHarvesterClusterRepoFile writes the Deployment and Service of
// harvester-cluster-repo found in src to path, after their namespace. It
// returns nil when src is missing or has neither.
func ToHarvesterClusterRepoFile(src, path string) (*applyinator.File, error) {
	bytes, err := os.ReadFile(src)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	logrus.Infof("Loading config file [%s]", src)
	values := map[string]interface{}{}
	if err := yaml.Unmarshal(bytes, &values); err != nil {
		return nil, err
	}

	result := config.Config{}
	if err := convert.ToObj(values, &result); err != nil {
		return nil, err
	}

	var resources []v1.GenericMap
	for _, resource := range result.Resources {
		if resource.Data["kind"] == "Deployment" || resource.Data["kind"] == "Service" {
			resources = append(resources, resource)
		}
	}
	if len(resources) == 0 {
		return nil, nil
	}

	namespace := v1.GenericMap{
		Data: map[string]interface{}{
			"apiVersion": "v1",
			"kind":       "Namespace",
			"metadata": map[string]interface{}{
				"name": harvesterClusterRepoNamespace,
			},
		},
	}
	return ToFile(append([]v1.GenericMap{namespace}, resources...), path)
}

func ToFile(resources []v1.GenericMap, path string) (*applyinator.File, error) {
	if len(resources) == 0 {
		return nil, nil
	}

	var objs []runtime.Object
	for _, resource := range resources {
		objs = append(objs, &unstructured.Unstructured{
			Object: resource.Data,
		})
	}

	data, err := yaml.ToBytes(objs)
	if err != nil {
		return nil, err
	}

	return &applyinator.File{
		Content: base64.StdEncoding.EncodeToString(data),
		Path:    path,
	}, nil
}

func GetBootstrapManifests(dataDir string) string {
	return fmt.Sprintf("%s/bootstrapmanifests/rancherd.yaml", dataDir)
}

// ToInstruction applies the bootstrap resources, retrying until every object
// applies. Some objects need CRDs that charts install later.
func ToInstruction(k8sVersion, dataDir string) (*applyinator.OneTimeInstruction, error) {
	bootstrap := GetBootstrapManifests(dataDir)
	cmd, err := self.Self()
	if err != nil {
		return nil, fmt.Errorf("resolving location of %s: %w", os.Args[0], err)
	}
	instruction := &applyinator.OneTimeInstruction{}
	instruction.Name = "bootstrap"
	instruction.SaveOutput = true
	instruction.Args = []string{"retry", kubectl.Command(k8sVersion), "apply", "--validate=false", "-f", bootstrap}
	instruction.Command = cmd
	instruction.Env = kubectl.Env(k8sVersion)
	return instruction, nil
}

func GetHarvesterClusterRepoManifests(dataDir string) string {
	return fmt.Sprintf("%s/bootstrapmanifests/harvester-cluster-repo.yaml", dataDir)
}

func ToHarvesterClusterRepoInstruction(k8sVersion, dataDir string) (*applyinator.OneTimeInstruction, error) {
	bootstrap := GetHarvesterClusterRepoManifests(dataDir)
	cmd, err := self.Self()
	if err != nil {
		return nil, fmt.Errorf("resolving location of %s: %w", os.Args[0], err)
	}
	instruction := &applyinator.OneTimeInstruction{}
	instruction.Name = "harvester-cluster-repo"
	instruction.SaveOutput = true
	instruction.Args = []string{"retry", kubectl.Command(k8sVersion), "apply", "--validate=false", "-f", bootstrap}
	instruction.Command = cmd
	instruction.Env = kubectl.Env(k8sVersion)
	return instruction, nil
}

func ToWaitHarvesterClusterRepoInstruction(k8sVersion string) (*applyinator.OneTimeInstruction, error) {
	cmd, err := self.Self()
	if err != nil {
		return nil, fmt.Errorf("resolving location of %s: %w", os.Args[0], err)
	}
	instruction := &applyinator.OneTimeInstruction{}
	instruction.Name = "wait-harvester-cluster-repo"
	instruction.SaveOutput = true
	instruction.Args = []string{"retry", kubectl.Command(k8sVersion), "-n", harvesterClusterRepoNamespace, "rollout", "status", "-w", "deploy/harvester-cluster-repo"}
	instruction.Env = kubectl.Env(k8sVersion)
	instruction.Command = cmd
	return instruction, nil
}
