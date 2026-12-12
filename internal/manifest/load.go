package manifest

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Load reads workloads from each path. "-" reads stdin, a directory means
// every *.json file below it (in lexical order), anything else is a file.
// Each workload records the file it came from. PodDisruptionBudgets from any
// of the inputs are matched against workloads from all of them.
func Load(paths []string, stdin io.Reader) ([]Workload, error) {
	if len(paths) == 0 {
		paths = []string{"-"}
	}
	files, err := expand(paths)
	if err != nil {
		return nil, err
	}
	var all []Workload
	var budgets []DisruptionBudget
	for _, path := range files {
		ws, bs, err := loadOne(path, stdin)
		if err != nil {
			return nil, err
		}
		all = append(all, ws...)
		budgets = append(budgets, bs...)
	}
	AttachBudgets(all, budgets)
	return all, nil
}

func expand(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		if p == "-" {
			out = append(out, p)
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			out = append(out, p)
			continue
		}
		var found []string
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".json") {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, fmt.Errorf("%s: no .json files found", p)
		}
		sort.Strings(found)
		out = append(out, found...)
	}
	return out, nil
}

func loadOne(path string, stdin io.Reader) ([]Workload, []DisruptionBudget, error) {
	in, source := stdin, "stdin"
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, nil, err
		}
		defer f.Close()
		in, source = f, path
	}
	objects, err := Decode(in)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", source, err)
	}
	ws, err := Workloads(objects)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", source, err)
	}
	budgets, err := Budgets(objects)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", source, err)
	}
	for i := range ws {
		ws[i].Source = source
	}
	return ws, budgets, nil
}
