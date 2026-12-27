package clients

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// NewKubeClient returns the Kubernetes client of the controllers. It reads
// Secrets from the API server and not from the cache, in order not to keep a
// copy of every Secret of the cluster in memory.
func NewKubeClient(config *rest.Config, options client.Options) (client.Client, error) {
	if options.Cache == nil {
		options.Cache = &client.CacheOptions{}
	}
	options.Cache.DisableFor = append(options.Cache.DisableFor, &corev1.Secret{})
	c, err := client.New(config, options)
	if err != nil {
		return nil, err
	}
	return kubeClient{Client: c}, nil
}

// kubeClient answers NotFound for a Secret without a name, like the cache does.
// The API server client returns another error, and this breaks resources with a
// required secret reference: the Go type of spec.initProvider has no pointer for
// it, so every such resource that was written by the provider contains an empty
// reference, e.g. spec.initProvider.clientSecretSecretRef of an InstanceGithub.
// Upjet reads both references, and ignores only NotFound.
type kubeClient struct {
	client.Client
}

func (c kubeClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if _, ok := obj.(*corev1.Secret); ok && key.Name == "" {
		return kerrors.NewNotFound(corev1.Resource("secrets"), key.Name)
	}
	return c.Client.Get(ctx, key, obj, opts...)
}
