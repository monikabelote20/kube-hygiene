package rules

import "github.com/monikabelote20/kube-hygiene/internal/manifest"

// SingleReplica flags Deployments, StatefulSets and ReplicaSets that run one
// replica. Draining the node or rolling out a change then takes the service down.
// It is informational because single-replica workloads are normal in dev.
type SingleReplica struct{}

// ID implements Rule.
func (SingleReplica) ID() string { return "single-replica" }

// Severity implements Rule.
func (SingleReplica) Severity() Severity { return Info }

// Description implements Rule.
func (SingleReplica) Description() string {
	return "Workloads that must stay available should run at least two replicas"
}

// Check implements Rule.
func (r SingleReplica) Check(w manifest.Workload) []Finding {
	if w.Replicas == nil || *w.Replicas != 1 {
		return nil
	}
	return []Finding{{
		Rule:     r.ID(),
		Workload: w.Ref(),
		Message:  "runs a single replica; a node drain or rollout makes it unavailable",
	}}
}
