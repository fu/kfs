package kube

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Delete removes one object, like "kubectl delete <kind> <name>". ns is
// ignored for cluster-scoped kinds (a PersistentVolume has none).
func (c *Client) Delete(ctx context.Context, kind, ns, name string) error {
	m, err := c.mappingFor(kind)
	if err != nil {
		return err
	}
	res := c.Dynamic.Resource(m.Resource)
	if m.Scope.Name() == "namespace" {
		return res.Namespace(ns).Delete(ctx, name, metav1.DeleteOptions{})
	}
	return res.Delete(ctx, name, metav1.DeleteOptions{})
}
