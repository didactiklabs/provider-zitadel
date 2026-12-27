package clients

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestKubeClientEmptySecretReference(t *testing.T) {
	calls := 0
	c := kubeClient{Client: fake.NewClientBuilder().
		WithObjects(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "a", Name: "s"}}).
		WithInterceptorFuncs(interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			calls++
			return c.Get(ctx, key, obj, opts...)
		}}).Build()}
	ctx := context.Background()

	if err := c.Get(ctx, client.ObjectKey{}, &corev1.Secret{}); !kerrors.IsNotFound(err) || calls != 0 {
		t.Errorf("got %v after %d calls for an empty reference", err, calls)
	}
	if err := c.Get(ctx, client.ObjectKey{Namespace: "a", Name: "s"}, &corev1.Secret{}); err != nil || calls != 1 {
		t.Errorf("got %v after %d calls for a secret", err, calls)
	}
	if err := c.Get(ctx, client.ObjectKey{}, &corev1.ConfigMap{}); err == nil || calls != 2 {
		t.Errorf("got %v after %d calls for another kind", err, calls)
	}
}
