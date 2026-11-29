package gettoken

import (
	"fmt"
	"os"

	"github.com/harvester/rancherd/pkg/token"
	"github.com/spf13/cobra"
)

func NewGetToken() *cobra.Command {
	g := &GetToken{}
	cmd := &cobra.Command{
		Use:   "get-token",
		Short: "Print token to join nodes to the cluster",
		RunE:  g.Run,
	}

	cmd.Flags().StringVar(&g.Kubeconfig, "kubeconfig", os.Getenv("KUBECONFIG"), "Kubeconfig file")
	cmd.Flags().BoolVar(&g.Full, "full", false, "Print the full token (K10<ca-hash>::server:<secret>), which lets a joining node verify the cluster CA")

	return cmd
}

type GetToken struct {
	Kubeconfig string
	Full       bool
}

func (p *GetToken) Run(cmd *cobra.Command, _ []string) error {
	str, err := token.GetToken(cmd.Context(), p.Kubeconfig, p.Full)
	if err != nil {
		return err
	}
	fmt.Println(str)
	return nil
}
