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
// Each workload records the file it came from.
func Load(paths []string, stdin io.Reader) ([]Workload, error) {
	if len(paths) == 0 {
		paths = []string{"-"}
	}
	files, err := expand(paths)
	if err != nil {
		return nil, err
	}
	var all []Workload
	for _, path := range files {
		ws, err := loadOne(path, stdin)
		if err != nil {
			return nil, err
		}
		all = append(all, ws...)
	}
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

func loadOne(path string, stdin io.Reader) ([]Workload, error) {
	in, source := stdin, "stdin"
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		in, source = f, path
	}
	objects, err := Decode(in)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	ws, err := Workloads(objects)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	for i := range ws {
		ws[i].Source = source
	}
	return ws, nil
}
