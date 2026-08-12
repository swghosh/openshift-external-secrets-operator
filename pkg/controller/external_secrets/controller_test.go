package external_secrets

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
)

func TestManagedOrWatchedResourcesPredicate(t *testing.T) {
	managedOrWatchedResources := predicate.Funcs{
		CreateFunc: func(e event.CreateEvent) bool {
			return e.Object != nil && e.Object.GetLabels() != nil && hasManagedOrWatchLabel(e.Object.GetLabels())
		},
		UpdateFunc: func(e event.UpdateEvent) bool {
			if e.ObjectOld != nil && e.ObjectOld.GetLabels() != nil && hasManagedOrWatchLabel(e.ObjectOld.GetLabels()) {
				return true
			}
			if e.ObjectNew != nil && e.ObjectNew.GetLabels() != nil && hasManagedOrWatchLabel(e.ObjectNew.GetLabels()) {
				return true
			}
			return false
		},
		DeleteFunc: func(e event.DeleteEvent) bool {
			return e.Object != nil && e.Object.GetLabels() != nil && hasManagedOrWatchLabel(e.Object.GetLabels())
		},
		GenericFunc: func(e event.GenericEvent) bool {
			return e.Object != nil && e.Object.GetLabels() != nil && hasManagedOrWatchLabel(e.Object.GetLabels())
		},
	}

	// Create a mock UpdateEvent where the old object has the label and the new object doesn't
	oldObj := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{
				WatchedResourceLabelKey: "true",
			},
		},
	}
	newObj := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Labels: map[string]string{}, // Label removed
		},
	}

	e := event.UpdateEvent{
		ObjectOld: oldObj,
		ObjectNew: newObj,
	}

	if !managedOrWatchedResources.Update(e) {
		t.Errorf("Expected UpdateFunc to return true (catching the label removal), but it returned false")
	}
}
