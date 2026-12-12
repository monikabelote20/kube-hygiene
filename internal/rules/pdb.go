package rules

import (
	"fmt"

	"github.com/monikabelote20/kube-hygiene/internal/manifest"
)

// PDBMissing flags Deployments and StatefulSets that run several replicas but
// have no PodDisruptionBudget selecting their pods. Without one, a node drain
// during a cluster upgrade may evict every replica at once, which defeats the
// point of running more than one.
//
// Single-replica workloads are left to single-replica: a budget can't keep one
// pod available through an eviction anyway.
type PDBMissing struct{}

// ID implements Rule.
func (PDBMissing) ID() string { return "pdb-missing" }

// Severity implements Rule.
func (PDBMissing) Severity() Severity { return Warning }

// Description implements Rule.
func (PDBMissing) Description() string {
	return "Multi-replica Deployments and StatefulSets have a PodDisruptionBudget"
}

// Check implements Rule.
func (r PDBMissing) Check(w manifest.Workload) []Finding {
	switch w.Object.Kind {
	case "Deployment", "StatefulSet":
	default:
		return nil
	}
	if w.Replicas == nil || *w.Replicas < 2 || len(w.Budgets) > 0 {
		return nil
	}
	msg := fmt.Sprintf("runs %d replicas but no PodDisruptionBudget selects its pods", *w.Replicas)
	if !w.BudgetsInInput {
		msg = fmt.Sprintf("runs %d replicas and the input has no PodDisruptionBudgets "+
			"(add one, or include pdb in the kubectl get)", *w.Replicas)
	}
	return []Finding{{Rule: r.ID(), Workload: w.Ref(), Message: msg}}
}
