package resetadmin

import (
	"os"

	"github.com/harvester/rancherd/pkg/auth"
	"github.com/spf13/cobra"
)

func NewResetAdmin() *cobra.Command {
	r := &ResetAdmin{}
	cmd := &cobra.Command{
		Use:   "reset-admin",
		Short: "Reset the Harvester admin password",
		RunE:  r.Run,
	}

	cmd.Flags().StringVar(&r.Password, "password", os.Getenv("PASSWORD"), "New admin password; a random one is generated when unset")
	cmd.Flags().StringVar(&r.PasswordFile, "password-file", os.Getenv("PASSWORD_FILE"), "File holding the new admin password")
	cmd.Flags().StringVar(&r.Kubeconfig, "kubeconfig", os.Getenv("KUBECONFIG"), "Kubeconfig file")

	return cmd
}

type ResetAdmin struct {
	Password     string
	PasswordFile string
	Kubeconfig   string
}

func (p *ResetAdmin) Run(cmd *cobra.Command, _ []string) error {
	return auth.ResetAdmin(cmd.Context(), &auth.Options{
		Password:     p.Password,
		PasswordFile: p.PasswordFile,
		Kubeconfig:   p.Kubeconfig,
	})
}
