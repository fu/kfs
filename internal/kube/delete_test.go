package kube

import (
	"context"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	discoveryfake "k8s.io/client-go/discovery/fake"
	dynfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"
)

// TestDelete removes a namespaced object and a cluster-scoped one through the
// dynamic client, and refuses an unknown kind before any request.
func TestDelete(t *testing.T) {
	cs := fake.NewClientset()
	cs.Discovery().(*discoveryfake.FakeDiscovery).Resources = []*metav1.APIResourceList{
		{GroupVersion: "v1", APIResources: []metav1.APIResource{
			{Name: "pods", SingularName: "pod", Kind: "Pod", Namespaced: true},
			{Name: "persistentvolumes", SingularName: "persistentvolume", Kind: "PersistentVolume"},
		}},
	}

	pod := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": map[string]any{"namespace": "ns", "name": "a"},
	}}
	pv := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "v1", "kind": "PersistentVolume",
		"metadata": map[string]any{"name": "pv1"},
	}}

	scheme := runtime.NewScheme()
	metav1.AddToGroupVersion(scheme, schema.GroupVersion{Version: "v1"})
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{Version: "v1", Kind: "Pod"}, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(schema.GroupVersionKind{Version: "v1", Kind: "PersistentVolume"}, &unstructured.Unstructured{})
	pods := schema.GroupVersionResource{Version: "v1", Resource: "pods"}
	pvs := schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumes"}
	dc := dynfake.NewSimpleDynamicClientWithCustomListKinds(scheme,
		map[schema.GroupVersionResource]string{
			pods: "PodList",
			pvs:  "PersistentVolumeList",
		}, pod, pv)

	c := &Client{Kube: cs, Dynamic: dc, Config: &rest.Config{}}
	ctx := context.Background()

	if err := c.Delete(ctx, "Pod", "ns", "a"); err != nil {
		t.Fatalf("delete pod: %v", err)
	}
	if _, err := c.Dynamic.Resource(pods).Namespace("ns").Get(ctx, "a", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("pod still there after delete: %v", err)
	}

	// Cluster-scoped: the namespace passed is ignored (deleted by name).
	if err := c.Delete(ctx, "PersistentVolume", "ignored", "pv1"); err != nil {
		t.Fatalf("delete pv: %v", err)
	}
	if _, err := c.Dynamic.Resource(pvs).Get(ctx, "pv1", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("pv still there after delete: %v", err)
	}

	// A kind the cluster does not know is refused before any request.
	if err := c.Delete(ctx, "Nope", "ns", "x"); err == nil {
		t.Error("unknown kind: expected an error")
	}
}
