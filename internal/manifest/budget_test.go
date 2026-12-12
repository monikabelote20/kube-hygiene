package manifest

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLabelSelectorMatches(t *testing.T) {
	labels := map[string]string{"app": "api", "tier": "web", "track": "stable"}
	cases := []struct {
		name string
		sel  *LabelSelector
		want bool
	}{
		{"nil selects nothing", nil, false},
		{"empty selects everything", &LabelSelector{}, true},
		{"matchLabels hit", &LabelSelector{MatchLabels: map[string]string{"app": "api"}}, true},
		{"matchLabels wrong value", &LabelSelector{MatchLabels: map[string]string{"app": "worker"}}, false},
		{"matchLabels missing key", &LabelSelector{MatchLabels: map[string]string{"team": "a"}}, false},
		{"In hit", expr("tier", "In", "web", "api"), true},
		{"In miss", expr("tier", "In", "db"), false},
		{"In absent key", expr("zone", "In", "a"), false},
		{"NotIn hit", expr("track", "NotIn", "canary"), true},
		{"NotIn miss", expr("track", "NotIn", "stable"), false},
		{"NotIn absent key matches", expr("zone", "NotIn", "a"), true},
		{"Exists", expr("tier", "Exists"), true},
		{"Exists absent", expr("zone", "Exists"), false},
		{"DoesNotExist", expr("zone", "DoesNotExist"), true},
		{"DoesNotExist present", expr("app", "DoesNotExist"), false},
		{"unknown operator", expr("app", "Like", "a*"), false},
		{"labels and expressions must all hold", &LabelSelector{
			MatchLabels:      map[string]string{"app": "api"},
			MatchExpressions: []LabelSelectorRequirement{{Key: "track", Operator: "In", Values: []string{"canary"}}},
		}, false},
	}
	for _, tc := range cases {
		if got := tc.sel.Matches(labels); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func expr(key, op string, values ...string) *LabelSelector {
	return &LabelSelector{MatchExpressions: []LabelSelectorRequirement{{Key: key, Operator: op, Values: values}}}
}

const deployment = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"%s","namespace":"%s"},
 "spec":{"replicas":3,"template":{"metadata":{"labels":{"app":"%s"}},"spec":{"containers":[{"name":"c","image":"x:1"}]}}}}`

const budget = `{"apiVersion":"policy/v1","kind":"PodDisruptionBudget","metadata":{"name":"%s","namespace":"%s"},
 "spec":{"minAvailable":1,"selector":{"matchLabels":{"app":"%s"}}}}`

func fill(tmpl string, args ...string) string {
	for _, a := range args {
		tmpl = strings.Replace(tmpl, "%s", a, 1)
	}
	return tmpl
}

func TestBudgetsAreMatchedByNamespaceAndLabels(t *testing.T) {
	objects, err := Decode(strings.NewReader(
		fill(deployment, "api", "shop", "api") +
			fill(deployment, "worker", "shop", "worker") +
			fill(deployment, "api", "staging", "api") +
			fill(budget, "api-pdb", "shop", "api") +
			fill(budget, "everything", "staging", "nothing-matches")))
	if err != nil {
		t.Fatal(err)
	}
	ws, err := Workloads(objects)
	if err != nil {
		t.Fatal(err)
	}
	bs, err := Budgets(objects)
	if err != nil {
		t.Fatal(err)
	}
	AttachBudgets(ws, bs)

	got := map[string][]string{}
	for _, w := range ws {
		if !w.BudgetsInInput {
			t.Errorf("%s: BudgetsInInput should be true", w.Ref())
		}
		got[w.Ref()] = w.Budgets
	}
	want := map[string][]string{
		"Deployment/shop/api":    {"api-pdb"},
		"Deployment/shop/worker": nil,
		"Deployment/staging/api": nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("budgets = %v, want %v", got, want)
	}
}

func TestTemplateLabelsPerKind(t *testing.T) {
	objects, err := Decode(strings.NewReader(`
{"kind":"Pod","metadata":{"name":"p","labels":{"app":"pod"}},"spec":{"containers":[]}}
{"kind":"CronJob","metadata":{"name":"c"},"spec":{"jobTemplate":{"spec":{"template":{"metadata":{"labels":{"app":"cron"}},"spec":{"containers":[]}}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	ws, err := Workloads(objects)
	if err != nil {
		t.Fatal(err)
	}
	if ws[0].TemplateLabels["app"] != "pod" || ws[1].TemplateLabels["app"] != "cron" {
		t.Errorf("unexpected labels: %v, %v", ws[0].TemplateLabels, ws[1].TemplateLabels)
	}
}

func TestLoadMatchesBudgetsAcrossFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "deploy.json"), fill(deployment, "api", "", "api"))
	write(t, filepath.Join(dir, "pdb.json"), fill(budget, "api-pdb", "default", "api"))

	ws, err := Load([]string{dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || !reflect.DeepEqual(ws[0].Budgets, []string{"api-pdb"}) {
		t.Fatalf("expected the deployment to be covered by api-pdb, got %+v", ws)
	}
}

func TestNoBudgetsInInput(t *testing.T) {
	ws, err := Load([]string{"-"}, strings.NewReader(fill(deployment, "api", "shop", "api")))
	if err != nil {
		t.Fatal(err)
	}
	if ws[0].BudgetsInInput || ws[0].Budgets != nil {
		t.Errorf("expected no budget information, got %+v", ws[0])
	}
}
