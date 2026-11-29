package kubectl

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

// NewClient connects to the cluster with the given kubeconfig, or with the
// local k3s/rke2 admin kubeconfig when it is empty.
func NewClient(kubeconfig string) (kubernetes.Interface, error) {
	kubeconfig, err := GetKubeconfig(kubeconfig)
	if err != nil {
		return nil, err
	}
	conf, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		return nil, err
	}
	return kubernetes.NewForConfig(conf)
}

// ApplySecret creates the Secret, and its namespace when missing. An existing
// Secret gets the new data and annotations and keeps its other metadata.
func ApplySecret(ctx context.Context, client kubernetes.Interface, secret *corev1.Secret) error {
	_, err := client.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: secret.Namespace},
	}, metav1.CreateOptions{})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}

	secrets := client.CoreV1().Secrets(secret.Namespace)
	existing, err := secrets.Get(ctx, secret.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		_, err = secrets.Create(ctx, secret, metav1.CreateOptions{})
		return err
	} else if err != nil {
		return err
	}

	existing.Data = secret.Data
	if existing.Annotations == nil {
		existing.Annotations = map[string]string{}
	}
	for k, v := range secret.Annotations {
		existing.Annotations[k] = v
	}
	_, err = secrets.Update(ctx, existing, metav1.UpdateOptions{})
	return err
}
