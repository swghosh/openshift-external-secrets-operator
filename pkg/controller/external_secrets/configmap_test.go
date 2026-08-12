package external_secrets

import (
	"context"
	"testing"

	"github.com/openshift/external-secrets-operator/api/v1alpha1"
	"github.com/openshift/external-secrets-operator/pkg/controller/client/fakes"
	"github.com/openshift/external-secrets-operator/pkg/controller/commontest"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func TestEnsureTrustedCABundleConfigMap(t *testing.T) {
	esc := commontest.TestExternalSecretsConfig()
	// Set proxy so the configmap logic actually triggers. In the real code, getProxyConfiguration(esc) determines this.
	// Since getProxyConfiguration reads from esc.Spec.GlobalConfig (or similar) or from ESM, we might need to mock getProxyConfiguration.
	// Actually, wait, let's see how getProxyConfiguration handles it.
	esc.Spec.ApplicationConfig.Proxy = &v1alpha1.ProxyConfig{
		HTTPProxy: "http://proxy.example.com",
	}
	resourceMetadata := testResourceMetadata(esc)

	t.Run("creates configmap when uncached client returns not found", func(t *testing.T) {
		mockClient := &fakes.FakeCtrlClient{}
		mockUncachedClient := &fakes.FakeCtrlClient{}

		mockUncachedClient.GetCalls(func(ctx context.Context, key client.ObjectKey, obj client.Object) error {
			return errors.NewNotFound(schema.GroupResource{Group: "", Resource: "configmaps"}, key.Name)
		})

		created := false
		mockClient.CreateCalls(func(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
			created = true
			return nil
		})

		r := testReconciler(t)
		r.CtrlClient = mockClient
		r.UncachedClient = mockUncachedClient

		err := r.ensureTrustedCABundleConfigMap(esc, resourceMetadata)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !created {
			t.Fatalf("expected ConfigMap to be created")
		}
	})

	t.Run("updates configmap when uncached client finds it with missing label", func(t *testing.T) {
		mockClient := &fakes.FakeCtrlClient{}
		mockUncachedClient := &fakes.FakeCtrlClient{}

		mockUncachedClient.GetCalls(func(ctx context.Context, key client.ObjectKey, obj client.Object) error {
			cm, ok := obj.(*corev1.ConfigMap)
			if !ok {
				t.Fatalf("expected configmap object")
			}
			existing := &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					Name:      trustedCABundleConfigMapName,
					Namespace: esc.GetNamespace(),
					// Missing the expected app label
					Labels: map[string]string{
						trustedCABundleInjectLabel: "true",
					},
				},
			}
			existing.DeepCopyInto(cm)
			return nil
		})

		updated := false
		mockClient.UpdateWithRetryCalls(func(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
			updated = true
			cm, ok := obj.(*corev1.ConfigMap)
			if !ok {
				t.Fatalf("expected configmap object on update")
			}
			if cm.Labels["app"] != "external-secrets" {
				t.Errorf("expected updated configmap to have app label, got %v", cm.Labels)
			}
			return nil
		})

		r := testReconciler(t)
		r.CtrlClient = mockClient
		r.UncachedClient = mockUncachedClient

		err := r.ensureTrustedCABundleConfigMap(esc, resourceMetadata)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !updated {
			t.Fatalf("expected ConfigMap to be updated")
		}
	})
}
