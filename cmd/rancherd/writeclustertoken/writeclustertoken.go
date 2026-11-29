package writeclustertoken

import (
	"os"

	"github.com/harvester/rancherd/pkg/config"
	"github.com/harvester/rancherd/pkg/token"
	"github.com/spf13/cobra"
)

func NewWriteClusterToken() *cobra.Command {
	w := &WriteClusterToken{}
	cmd := &cobra.Command{
		Use:    "write-cluster-token",
		Short:  "Publish the cluster token in the harvester-system/harvester-cluster-token Secret",
		Hidden: true,
		RunE:   w.Run,
	}

	cmd.Flags().StringVar(&w.Kubeconfig, "kubeconfig", os.Getenv("KUBECONFIG"), "Kubeconfig file")
	cmd.Flags().StringVar(&w.ServerTokenFile, "server-token-file", token.ServerTokenFile(config.RuntimeRKE2), "Token file written by the Kubernetes server")

	return cmd
}

type WriteClusterToken struct {
	Kubeconfig      string
	ServerTokenFile string
}

func (w *WriteClusterToken) Run(cmd *cobra.Command, _ []string) error {
	return token.WriteClusterToken(cmd.Context(), w.Kubeconfig, w.ServerTokenFile)
}
