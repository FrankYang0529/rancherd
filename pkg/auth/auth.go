package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha3"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/rancher/wrangler/v3/pkg/randomtoken"
	"github.com/sirupsen/logrus"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/harvester/rancherd/pkg/kubectl"
)

const (
	// AdminSecretNamespace and AdminSecretName locate the admin credential
	// that Harvester's authenticator reads.
	AdminSecretNamespace = "harvester-system"
	AdminSecretName      = "harvester-admin"

	adminUsername          = "admin"
	passwordHashAnnotation = "harvesterhci.io/password-hash"
	pbkdf2SHA3512          = "pbkdf2sha3512"

	// The pbkdf2 parameters of Rancher v2.15.3
	// pkg/auth/providers/local/pbkdf2/pbkdf2.go, so that Harvester verifies a
	// password copied from Rancher and one set here the same way.
	pbkdf2Iterations = 210000
	pbkdf2KeyLength  = 32
	pbkdf2SaltLength = 32
)

type Options struct {
	Password     string
	PasswordFile string
	Kubeconfig   string
}

// ResetAdmin sets a new admin password, which the user must change at the
// next login.
func ResetAdmin(ctx context.Context, opts *Options) error {
	if opts == nil {
		opts = &Options{}
	}
	if opts.Password != "" && opts.PasswordFile != "" {
		return errors.New("only one option can be set for password and password-file")
	}

	password, generated, err := newPassword(opts)
	if err != nil {
		return err
	}

	client, err := kubectl.NewClient(opts.Kubeconfig)
	if err != nil {
		return err
	}
	if err := resetAdmin(ctx, client, password); err != nil {
		return fmt.Errorf("writing %s/%s, the cluster may not be ready yet: %w", AdminSecretNamespace, AdminSecretName, err)
	}

	if generated {
		logrus.Infof("Default admin reset. Username: %s, Password: %s", adminUsername, password)
	} else {
		logrus.Infof("Default admin reset. Username: %s", adminUsername)
	}
	logrus.Info("The password must be changed at the next login")
	return nil
}

func newPassword(opts *Options) (password string, generated bool, _ error) {
	if opts.Password != "" {
		return opts.Password, false, nil
	}
	if opts.PasswordFile != "" {
		data, err := os.ReadFile(opts.PasswordFile)
		if err != nil {
			return "", false, err
		}
		return strings.TrimSuffix(string(data), "\n"), false, nil
	}
	password, err := randomtoken.Generate()
	return password, true, err
}

func resetAdmin(ctx context.Context, client kubernetes.Interface, password string) error {
	salt := make([]byte, pbkdf2SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	secret, err := adminSecret(password, salt)
	if err != nil {
		return err
	}
	return kubectl.ApplySecret(ctx, client, secret)
}

func adminSecret(password string, salt []byte) (*corev1.Secret, error) {
	key, err := hashPassword(password, salt)
	if err != nil {
		return nil, err
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      AdminSecretName,
			Namespace: AdminSecretNamespace,
			Annotations: map[string]string{
				passwordHashAnnotation: pbkdf2SHA3512,
			},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"username":           []byte(adminUsername),
			"password":           key,
			"salt":               salt,
			"mustChangePassword": []byte("true"),
		},
	}, nil
}

func hashPassword(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha3.New512, password, salt, pbkdf2Iterations, pbkdf2KeyLength)
}
