package rules

import (
	"testing"

	"github.com/monikabelote20/kube-hygiene/internal/manifest"
)

func withReplicas(kind string, n *int32) manifest.Workload {
	w := workload(kind, manifest.Container{Name: "app"})
	w.Replicas = n
	return w
}

func TestSingleReplica(t *testing.T) {
	one, three := int32(1), int32(3)
	cases := []struct {
		w    manifest.Workload
		want int
	}{
		{withReplicas("Deployment", &one), 1},
		{withReplicas("StatefulSet", &one), 1},
		{withReplicas("Deployment", &three), 0},
		{withReplicas("DaemonSet", nil), 0},
	}
	for _, tc := range cases {
		if got := (SingleReplica{}).Check(tc.w); len(got) != tc.want {
			t.Errorf("%s replicas=%v: got %d findings, want %d", tc.w.Object.Kind, tc.w.Replicas, len(got), tc.want)
		}
	}
}

func TestFindingsCarryTheirSource(t *testing.T) {
	one := int32(1)
	w := withReplicas("Deployment", &one)
	w.Source = "deploy/api.json"

	res := Evaluate([]Rule{SingleReplica{}}, []manifest.Workload{w}, Info)

	if len(res.Findings) != 1 || res.Findings[0].Source != "deploy/api.json" {
		t.Errorf("unexpected findings: %+v", res.Findings)
	}
}
