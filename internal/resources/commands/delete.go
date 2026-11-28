package commands

import (
	"fmt"
	"strings"

	"github.com/fu/kfs/internal/resources"
)

// Delete removes the row's object ("kubectl delete"), whatever its kind. It
// is destructive and immediate: once the API accepts it the object is gone
// (a workload replaces its pods, a GitOps app re-applies it). The watch sees
// the deletion and drops the row, so no manual refresh is needed.
var Delete = resources.Command{
	Name:    "delete",
	Enabled: func(t resources.Target) bool { return t.Ref.Kind != "" && t.Ref.Name != "" },
	Run: func(t resources.Target) resources.Step {
		if err := t.Host.Client().Delete(t.Host.Context(), t.Ref.Kind, t.Ref.Namespace, t.Ref.Name); err != nil {
			t.Host.Notice("delete " + t.Ref.Name + ": " + err.Error())
			return nil
		}
		t.Host.Notice("deleted " + fmt.Sprintf("%s %s", strings.ToLower(t.Ref.Kind), named(t.Ref.Namespace, t.Ref.Name)))
		return nil
	},
}

// named is "ns/name", or just "name" for a cluster-scoped object.
func named(ns, name string) string {
	if ns == "" {
		return name
	}
	return ns + "/" + name
}
