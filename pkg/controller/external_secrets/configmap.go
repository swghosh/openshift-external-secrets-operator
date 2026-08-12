package external_secrets

import (
	"fmt"
	"maps"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	operatorv1alpha1 "github.com/openshift/external-secrets-operator/api/v1alpha1"
	"github.com/openshift/external-secrets-operator/pkg/controller/common"
)

// ensureTrustedCABundleConfigMap creates or ensures the trusted CA bundle ConfigMap exists
// in the operand namespace when proxy configuration is present. The ConfigMap is labeled
// with the injection label required by the Cluster Network Operator (CNO), which watches
// for this label and injects the cluster's trusted CA bundle into the ConfigMap's data.
// This function ensures the correct labels are present so that CNO can manage the CA bundle
// content as expected.
func (r *Reconciler) ensureTrustedCABundleConfigMap(esc *operatorv1alpha1.ExternalSecretsConfig, resourceMetadata common.ResourceMetadata) error {
	proxyConfig, err := r.getProxyConfiguration(esc)
	if err != nil {
		return fmt.Errorf("failed to get proxy configuration: %w", err)
	}

	// Only create ConfigMap if proxy is configured
	if proxyConfig == nil {
		// TODO: ConfigMap removal when proxy configuration is removed
		// will be revisited in a follow-up implementation.
		r.log.V(4).Info("no proxy configuration found, skipping trusted CA bundle ConfigMap creation")
		return nil
	}

	namespace := getNamespace(esc)
	expectedLabels := getTrustedCABundleLabels(resourceMetadata.Labels)

	desiredConfigMap := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      trustedCABundleConfigMapName,
			Namespace: namespace,
			Labels:    expectedLabels,
		},
	}

	// Apply managed annotations from ResourceMetadataAnnotations
	common.ApplyResourceMetadata(desiredConfigMap, resourceMetadata)

	configMapName := fmt.Sprintf("%s/%s", desiredConfigMap.GetNamespace(), desiredConfigMap.GetName())
	r.log.V(4).Info("reconciling trusted CA bundle ConfigMap resource", "name", configMapName)

	// Check if the ConfigMap already exists in the API server
	// We use the uncached client here because the cached client uses a label selector
	// that filters out resources not explicitly managed (e.g. if a user removed the
	// app=external-secrets label, the cached Exists would return false, leading to
	// a Create conflict).
	existingConfigMap := &corev1.ConfigMap{}
	err = r.UncachedClient.Get(r.ctx, client.ObjectKeyFromObject(desiredConfigMap), existingConfigMap)
	if err != nil {
		if !errors.IsNotFound(err) {
			return common.FromClientError(err, "failed to get %s trusted CA bundle ConfigMap resource", configMapName)
		}
		// Create the ConfigMap since it truly doesn't exist
		if err := r.Create(r.ctx, desiredConfigMap); err != nil {
			return common.FromClientError(err, "failed to create %s trusted CA bundle ConfigMap resource", configMapName)
		}
		r.eventRecorder.Eventf(esc, corev1.EventTypeNormal, "Reconciled", "trusted CA bundle ConfigMap resource %s created", configMapName)
		return nil
	}

	// ConfigMap exists, ensure it has the correct labels and annotations.
	// Do not update the data of the ConfigMap since it is managed by CNO.
	// MergeFetchedAnnotations preserves external annotations (e.g., CNO's openshift.io/owning-component).
	if common.ObjectMetadataModified(desiredConfigMap, existingConfigMap, &resourceMetadata) {
		r.log.V(1).Info("trusted CA bundle ConfigMap has been modified, updating to desired state", "name", configMapName)
		// Preserve data from existing ConfigMap (managed by CNO)
		desiredConfigMap.Data = existingConfigMap.Data
		desiredConfigMap.BinaryData = existingConfigMap.BinaryData
		common.RemoveObsoleteAnnotations(desiredConfigMap, resourceMetadata)
		// Set the ResourceVersion from the existing ConfigMap for the update
		desiredConfigMap.ResourceVersion = existingConfigMap.ResourceVersion
		if err := r.UpdateWithRetry(r.ctx, desiredConfigMap); err != nil {
			return common.FromClientError(err, "failed to update %s trusted CA bundle ConfigMap resource", configMapName)
		}
		r.eventRecorder.Eventf(esc, corev1.EventTypeNormal, "Reconciled", "trusted CA bundle ConfigMap resource %s reconciled back to desired state", configMapName)
	} else {
		r.log.V(4).Info("trusted CA bundle ConfigMap resource already exists and is in expected state", "name", configMapName)
	}

	return nil
}

// getTrustedCABundleLabels merges resource labels with the injection label.
func getTrustedCABundleLabels(resourceLabels map[string]string) map[string]string {
	labels := make(map[string]string)
	maps.Copy(labels, resourceLabels)
	labels[trustedCABundleInjectLabel] = "true"
	return labels
}
