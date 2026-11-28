package commands

import (
	"testing"

	"github.com/fu/kfs/internal/resources"
)

// TestGeneralCommands checks the every-kind commands are complete: unique
// names, each runnable, and delete is among them.
func TestGeneralCommands(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range All() {
		if seen[c.Name] || c.Run == nil {
			t.Errorf("command %q: duplicate or without Run", c.Name)
		}
		seen[c.Name] = true
	}
	for _, want := range []string{"describe", "yaml", "copy", "delete"} {
		if !seen[want] {
			t.Errorf("All() is missing %q", want)
		}
	}
}

// TestDeleteEnabled: delete offers itself only for a real object (a kind and
// a name); links and empty rows are skipped.
func TestDeleteEnabled(t *testing.T) {
	yes := resources.Target{Ref: resources.Ref{Kind: "Pod", Namespace: "ns", Name: "a"}}
	noName := resources.Target{Ref: resources.Ref{Kind: "Pod"}}
	noKind := resources.Target{Ref: resources.Ref{Name: "a"}}
	if !Delete.Enabled(yes) {
		t.Error("a real object should be deletable")
	}
	if Delete.Enabled(noName) || Delete.Enabled(noKind) {
		t.Error("no kind or no name: not deletable")
	}
}
