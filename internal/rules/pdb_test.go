package rules

import (
	"strings"
	"testing"

	"github.com/monikabelote20/kube-hygiene/internal/manifest"
)

func replicated(kind string, n int32, budgets []string, inInput bool) manifest.Workload {
	w := workload(kind, manifest.Container{Name: "app"})
	w.Replicas = &n
	w.Budgets = budgets
	w.BudgetsInInput = inInput
	return w
}

func TestPDBMissing(t *testing.T) {
	cases := []struct {
		name string
		w    manifest.Workload
		want string // "" means no finding
	}{
		{"covered deployment", replicated("Deployment", 3, []string{"api"}, true), ""},
		{"uncovered deployment", replicated("Deployment", 3, nil, true), "runs 3 replicas but no PodDisruptionBudget"},
		{"uncovered statefulset", replicated("StatefulSet", 2, nil, true), "runs 2 replicas"},
		{"no budgets in input", replicated("Deployment", 4, nil, false), "include pdb in the kubectl get"},
		{"single replica is left to single-replica", replicated("Deployment", 1, nil, true), ""},
		{"replicaset is owned by a deployment", replicated("ReplicaSet", 3, nil, true), ""},
		{"daemonset has no replicas", workload("DaemonSet", manifest.Container{Name: "agent"}), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := (PDBMissing{}).Check(tc.w)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("expected no finding, got %+v", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0].Message, tc.want) {
				t.Fatalf("expected one finding containing %q, got %+v", tc.want, got)
			}
			if got[0].Rule != "pdb-missing" || got[0].Container != "" {
				t.Errorf("unexpected finding shape: %+v", got[0])
			}
		})
	}
}

func TestPDBMissingIsInDefaultRulesAsWarning(t *testing.T) {
	for _, r := range Default() {
		if r.ID() == "pdb-missing" {
			if r.Severity() != Warning {
				t.Errorf("severity = %v, want warning", r.Severity())
			}
			return
		}
	}
	t.Fatal("pdb-missing is not registered in Default()")
}
