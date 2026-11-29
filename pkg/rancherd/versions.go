package rancherd

import (
	"context"

	"github.com/harvester/rancherd/pkg/kubectl"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func getK8sVersion(ctx context.Context) string {
	k8s, err := kubectl.NewClient("")
	if err != nil {
		return ""
	}
	nodes, err := k8s.CoreV1().Nodes().List(ctx, metav1.ListOptions{
		LabelSelector: "node-role.kubernetes.io/control-plane=true",
	})
	if err != nil || len(nodes.Items) == 0 {
		return ""
	}
	return nodes.Items[0].Status.NodeInfo.KubeletVersion
}
