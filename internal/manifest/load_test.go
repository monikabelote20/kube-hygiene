package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pod = `{"kind":"Pod","metadata":{"name":"%s"},"spec":{"containers":[{"name":"c","image":"x:1"}]}}`

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadDirectoryAndFiles(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "b.json"), strings.Replace(pod, "%s", "b", 1))
	write(t, filepath.Join(dir, "nested", "a.json"), strings.Replace(pod, "%s", "a", 1))
	write(t, filepath.Join(dir, "README.md"), "not a manifest")
	extra := filepath.Join(t.TempDir(), "extra.json")
	write(t, extra, strings.Replace(pod, "%s", "extra", 1))

	ws, err := Load([]string{dir, extra}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var names, sources []string
	for _, w := range ws {
		names = append(names, w.Object.Metadata.Name)
		sources = append(sources, filepath.Base(w.Source))
	}
	if strings.Join(names, ",") != "b,a,extra" {
		t.Errorf("names = %v (want lexical file order, then extra)", names)
	}
	if strings.Join(sources, ",") != "b.json,a.json,extra.json" {
		t.Errorf("sources = %v", sources)
	}
}

func TestLoadStdinByDefault(t *testing.T) {
	ws, err := Load(nil, strings.NewReader(strings.Replace(pod, "%s", "piped", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || ws[0].Source != "stdin" {
		t.Fatalf("unexpected workloads: %+v", ws)
	}
}

func TestLoadErrors(t *testing.T) {
	if _, err := Load([]string{"/does/not/exist.json"}, nil); err == nil {
		t.Error("expected an error for a missing file")
	}
	empty := t.TempDir()
	if _, err := Load([]string{empty}, nil); err == nil || !strings.Contains(err.Error(), "no .json files") {
		t.Errorf("expected a no-files error, got %v", err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	write(t, bad, "{")
	if _, err := Load([]string{bad}, nil); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Errorf("decode errors should name the file, got %v", err)
	}
}

func TestReplicasDefaultToOne(t *testing.T) {
	in := `{"kind":"List","items":[
{"kind":"Deployment","metadata":{"name":"api"},"spec":{"template":{"spec":{"containers":[]}}}},
{"kind":"StatefulSet","metadata":{"name":"db"},"spec":{"replicas":3,"template":{"spec":{"containers":[]}}}},
{"kind":"DaemonSet","metadata":{"name":"agent"},"spec":{"template":{"spec":{"containers":[]}}}}]}`
	objects, err := Decode(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	ws, err := Workloads(objects)
	if err != nil {
		t.Fatal(err)
	}
	if *ws[0].Replicas != 1 || *ws[1].Replicas != 3 || ws[2].Replicas != nil {
		t.Errorf("replicas: %v %v %v", ws[0].Replicas, ws[1].Replicas, ws[2].Replicas)
	}
}
