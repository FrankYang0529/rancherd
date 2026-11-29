package token

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/rancher/system-agent/pkg/applyinator"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/harvester/rancherd/pkg/config"
	"github.com/harvester/rancherd/pkg/kubectl"
	"github.com/harvester/rancherd/pkg/self"
)

const (
	// SecretNamespace and SecretName locate the cluster token Secret that
	// Harvester reads to join and promote nodes.
	SecretNamespace = "harvester-system"
	SecretName      = "harvester-cluster-token"

	bareKey = "token"
	fullKey = "fullToken"

	fullTokenPrefix = "K10"
	// caHashLength is the length of the hex sha256 digest that a full token
	// carries between the K10 prefix and "::".
	caHashLength = 64
)

// ServerTokenFile is where the Kubernetes server writes the full token of the
// cluster, K10<ca-hash>::server:<secret>.
func ServerTokenFile(runtime config.Runtime) string {
	return fmt.Sprintf("/var/lib/rancher/%s/server/token", runtime)
}

// HasCAHash reports whether token is a full K10<ca-hash>::<creds> token. Only
// a full token lets a joining node verify the CA of the server it joins.
func HasCAHash(token string) bool {
	rest, ok := strings.CutPrefix(token, fullTokenPrefix)
	if !ok {
		return false
	}
	hash, _, ok := strings.Cut(rest, "::")
	if !ok || len(hash) != caHashLength {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

// GetToken returns the bare cluster token, or the full K10 token when full is set.
func GetToken(ctx context.Context, kubeconfig string, full bool) (string, error) {
	client, err := kubectl.NewClient(kubeconfig)
	if err != nil {
		return "", err
	}
	return getToken(ctx, client, full)
}

func getToken(ctx context.Context, client kubernetes.Interface, full bool) (string, error) {
	secret, err := client.CoreV1().Secrets(SecretNamespace).Get(ctx, SecretName, metav1.GetOptions{})
	if err != nil {
		return "", err
	}
	key := bareKey
	if full {
		key = fullKey
	}
	value := secret.Data[key]
	if len(value) == 0 {
		return "", fmt.Errorf("secret %s/%s has no %s", SecretNamespace, SecretName, key)
	}
	return string(value), nil
}

// WriteClusterToken publishes the token in serverTokenFile as the cluster
// token Secret, both bare and in full.
func WriteClusterToken(ctx context.Context, kubeconfig, serverTokenFile string) error {
	fullToken, err := readServerToken(serverTokenFile)
	if err != nil {
		return err
	}
	client, err := kubectl.NewClient(kubeconfig)
	if err != nil {
		return err
	}
	return writeClusterToken(ctx, client, fullToken)
}

// readServerToken reads the token file without the newline that the server
// writes after the token.
func readServerToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func writeClusterToken(ctx context.Context, client kubernetes.Interface, fullToken string) error {
	bare, err := bareToken(fullToken)
	if err != nil {
		return err
	}
	return kubectl.ApplySecret(ctx, client, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      SecretName,
			Namespace: SecretNamespace,
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			bareKey: []byte(bare),
			fullKey: []byte(fullToken),
		},
	})
}

// bareToken returns the secret of a K10<ca-hash>::<user>:<secret> token, which
// is the token the user typed at install time.
func bareToken(fullToken string) (string, error) {
	_, creds, ok := strings.Cut(fullToken, "::")
	if !ok || !HasCAHash(fullToken) {
		return "", errors.New("server token is not in the K10<ca-hash>::<user>:<secret> form")
	}
	_, secret, ok := strings.Cut(creds, ":")
	if !ok || secret == "" {
		return "", errors.New("server token has no secret")
	}
	return secret, nil
}

// ToInstruction writes the cluster token Secret. It runs as a rancherd
// subcommand, so that the token never shows on a command line.
func ToInstruction(k8sVersion string) (*applyinator.OneTimeInstruction, error) {
	cmd, err := self.Self()
	if err != nil {
		return nil, fmt.Errorf("resolving location of %s: %w", os.Args[0], err)
	}
	instruction := &applyinator.OneTimeInstruction{}
	instruction.Name = "cluster-token"
	instruction.SaveOutput = true
	instruction.Args = []string{"retry", cmd, "write-cluster-token",
		"--server-token-file", ServerTokenFile(config.GetRuntime(k8sVersion))}
	instruction.Env = kubectl.Env(k8sVersion)
	instruction.Command = cmd
	return instruction, nil
}
