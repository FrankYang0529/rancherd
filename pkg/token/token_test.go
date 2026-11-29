package token

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	testCAHash    = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testFullToken = "K10" + testCAHash + "::server:my-cluster-secret"
)

func TestHasCAHash(t *testing.T) {
	tests := map[string]bool{
		testFullToken:                                       true,
		"my-cluster-secret":                                 false,
		"K10::server:my-cluster-secret":                     false,
		"K10" + testCAHash[1:] + "::server:secret":          false,
		"K10" + strings.Repeat("z", 64) + "::server:secret": false,
		"K10" + testCAHash:                                  false,
	}
	for token, want := range tests {
		if got := HasCAHash(token); got != want {
			t.Errorf("HasCAHash(%q) = %v, want %v", token, got, want)
		}
	}
}

func TestWriteClusterToken(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset()

	if err := writeClusterToken(ctx, client, testFullToken); err != nil {
		t.Fatal(err)
	}

	if _, err := client.CoreV1().Namespaces().Get(ctx, SecretNamespace, metav1.GetOptions{}); err != nil {
		t.Fatalf("namespace %s: %v", SecretNamespace, err)
	}
	secret, err := client.CoreV1().Secrets(SecretNamespace).Get(ctx, SecretName, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if secret.Type != corev1.SecretTypeOpaque {
		t.Errorf("type = %s, want Opaque", secret.Type)
	}
	if got := string(secret.Data["token"]); got != "my-cluster-secret" {
		t.Errorf("token = %q, want the bare secret", got)
	}
	if got := string(secret.Data["fullToken"]); got != testFullToken {
		t.Errorf("fullToken = %q, want %q", got, testFullToken)
	}

	bare, err := getToken(ctx, client, false)
	if err != nil || bare != "my-cluster-secret" {
		t.Errorf("getToken(bare) = %q, %v", bare, err)
	}
	full, err := getToken(ctx, client, true)
	if err != nil || full != testFullToken {
		t.Errorf("getToken(full) = %q, %v", full, err)
	}
}

func TestWriteClusterTokenUpdatesSecret(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: SecretName, Namespace: SecretNamespace},
		Type:       corev1.SecretTypeOpaque,
		Data:       map[string][]byte{"token": []byte("old")},
	})

	if err := writeClusterToken(ctx, client, testFullToken); err != nil {
		t.Fatal(err)
	}

	full, err := getToken(ctx, client, true)
	if err != nil || full != testFullToken {
		t.Errorf("getToken(full) = %q, %v", full, err)
	}
}

func TestWriteClusterTokenRejectsTokenWithoutCAHash(t *testing.T) {
	ctx := context.Background()
	client := fake.NewClientset()

	if err := writeClusterToken(ctx, client, "my-cluster-secret"); err == nil {
		t.Fatal("want an error for a server token without a CA hash")
	}
	if _, err := getToken(ctx, client, false); err == nil {
		t.Error("want no Secret after a rejected token")
	}
}

func TestReadServerTokenDropsNewline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(testFullToken+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	got, err := readServerToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != testFullToken {
		t.Errorf("readServerToken = %q, want %q", got, testFullToken)
	}
}
