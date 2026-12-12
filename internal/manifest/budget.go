package manifest

import (
	"encoding/json"
	"fmt"
	"sort"
)

// DisruptionBudget is a PodDisruptionBudget reduced to what matching needs.
type DisruptionBudget struct {
	Namespace string
	Name      string
	// Selector is nil when the budget has no selector, which selects no pods.
	Selector *LabelSelector
}

// LabelSelector is a Kubernetes label selector (matchLabels and matchExpressions).
type LabelSelector struct {
	MatchLabels      map[string]string          `json:"matchLabels"`
	MatchExpressions []LabelSelectorRequirement `json:"matchExpressions"`
}

// LabelSelectorRequirement is one matchExpressions entry.
type LabelSelectorRequirement struct {
	Key      string   `json:"key"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

// Matches reports whether the selector selects a pod with the given labels.
// Every matchLabels pair and every expression must hold; an empty selector
// ({} in policy/v1) selects every pod in the namespace.
func (s *LabelSelector) Matches(labels map[string]string) bool {
	if s == nil {
		return false
	}
	for k, v := range s.MatchLabels {
		if got, ok := labels[k]; !ok || got != v {
			return false
		}
	}
	for _, req := range s.MatchExpressions {
		value, present := labels[req.Key]
		switch req.Operator {
		case "In":
			if !present || !contains(req.Values, value) {
				return false
			}
		case "NotIn":
			if present && contains(req.Values, value) {
				return false
			}
		case "Exists":
			if !present {
				return false
			}
		case "DoesNotExist":
			if present {
				return false
			}
		default:
			// The API server rejects unknown operators; treat one as a non-match
			// rather than silently selecting pods.
			return false
		}
	}
	return true
}

func contains(values []string, v string) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}

// Budgets extracts the PodDisruptionBudgets from decoded objects.
func Budgets(objects []Object) ([]DisruptionBudget, error) {
	var out []DisruptionBudget
	for _, obj := range objects {
		if obj.Kind != "PodDisruptionBudget" {
			continue
		}
		var spec struct {
			Selector *LabelSelector `json:"selector"`
		}
		if len(obj.Spec) > 0 {
			if err := json.Unmarshal(obj.Spec, &spec); err != nil {
				return nil, fmt.Errorf("PodDisruptionBudget/%s: %w", obj.Metadata.Name, err)
			}
		}
		out = append(out, DisruptionBudget{
			Namespace: namespaceOf(obj.Metadata),
			Name:      obj.Metadata.Name,
			Selector:  spec.Selector,
		})
	}
	return out, nil
}

// AttachBudgets records, on each workload, the budgets in its namespace whose
// selector matches its pod template labels. BudgetsInInput is set on every
// workload when the input contained at least one budget, so rules can tell
// "no budget covers this" apart from "no budgets were supplied at all".
func AttachBudgets(workloads []Workload, budgets []DisruptionBudget) {
	for i := range workloads {
		w := &workloads[i]
		w.BudgetsInInput = len(budgets) > 0
		w.Budgets = nil
		ns := namespaceOf(w.Object.Metadata)
		for _, b := range budgets {
			if b.Namespace == ns && b.Selector.Matches(w.TemplateLabels) {
				w.Budgets = append(w.Budgets, b.Name)
			}
		}
		sort.Strings(w.Budgets)
	}
}

func namespaceOf(m Metadata) string {
	if m.Namespace == "" {
		return "default"
	}
	return m.Namespace
}
