package auth

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

// TestHashPasswordMatchesRancher checks the derived key against one computed
// by an independent PBKDF2 implementation, with the parameters of Rancher
// v2.15.3 pkg/auth/providers/local/pbkdf2/pbkdf2.go:
//
//	python3 -c "import hashlib; print(hashlib.pbkdf2_hmac('sha3_512',
//	    b'correct horse battery staple', bytes(range(32)), 210000, 32).hex())"
func TestHashPasswordMatchesRancher(t *testing.T) {
	salt := make([]byte, 32)
	for i := range salt {
		salt[i] = byte(i)
	}

	got, err := hashPassword("correct horse battery staple", salt)
	if err != nil {
		t.Fatal(err)
	}

	want := "5589e7731b7fc8c857417aeb2f08423d63b7d26bc176d4af3d17bd7ff904e721"
	if hex.EncodeToString(got) != want {
		t.Errorf("hashPassword = %x, want %s", got, want)
	}
}

func TestResetAdminCreatesSecret(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset()

	if err := resetAdmin(ctx, client, "new-password"); err != nil {
		t.Fatal(err)
	}

	if _, err := client.CoreV1().Namespaces().Get(ctx, AdminSecretNamespace, metav1.GetOptions{}); err != nil {
		t.Fatalf("namespace %s: %v", AdminSecretNamespace, err)
	}
	checkAdminSecret(t, getAdminSecret(t, client), "new-password")
}

func TestResetAdminReplacesBcryptPassword(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      AdminSecretName,
			Namespace: AdminSecretNamespace,
			Labels:    map[string]string{"keep": "label"},
			Annotations: map[string]string{
				passwordHashAnnotation: "bcrypt",
				"keep":                 "annotation",
			},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"username":           []byte("admin"),
			"password":           []byte("$2a$10$copiedfromrancher"),
			"mustChangePassword": []byte("false"),
		},
	})

	if err := resetAdmin(ctx, client, "new-password"); err != nil {
		t.Fatal(err)
	}

	secret := getAdminSecret(t, client)
	checkAdminSecret(t, secret, "new-password")
	if secret.Labels["keep"] != "label" || secret.Annotations["keep"] != "annotation" {
		t.Errorf("reset dropped unrelated metadata: labels %v, annotations %v", secret.Labels, secret.Annotations)
	}
}

func getAdminSecret(t *testing.T, client *fake.Clientset) *corev1.Secret {
	t.Helper()
	secret, err := client.CoreV1().Secrets(AdminSecretNamespace).Get(context.Background(), AdminSecretName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func checkAdminSecret(t *testing.T, secret *corev1.Secret, password string) {
	t.Helper()
	if secret.Type != corev1.SecretTypeOpaque {
		t.Errorf("type = %s, want Opaque", secret.Type)
	}
	if got := secret.Annotations["harvesterhci.io/password-hash"]; got != "pbkdf2sha3512" {
		t.Errorf("password-hash annotation = %q, want pbkdf2sha3512", got)
	}
	if len(secret.Data) != 4 {
		t.Errorf("data keys = %d, want username, password, salt and mustChangePassword", len(secret.Data))
	}
	if got := string(secret.Data["username"]); got != "admin" {
		t.Errorf("username = %q, want admin", got)
	}
	if got := string(secret.Data["mustChangePassword"]); got != "true" {
		t.Errorf("mustChangePassword = %q, want true", got)
	}
	salt := secret.Data["salt"]
	if len(salt) != 32 {
		t.Errorf("salt is %d bytes, want 32", len(salt))
	}
	want, err := hashPassword(password, salt)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(secret.Data["password"], want) {
		t.Errorf("password = %x, want the pbkdf2 key %x", secret.Data["password"], want)
	}
}
