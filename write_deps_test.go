package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func depsFileCapabilities(t *testing.T, path string) (build, runtime []string) {
	t.Helper()
	deps, errorsFound, err := readRepositorySpec(path, "x86_64")
	if err != nil || len(errorsFound) != 0 {
		t.Fatalf("repo-query cannot read %s: %v, %v", path, errorsFound, err)
	}
	for _, dep := range deps {
		if dep.Scope == "build" {
			build = append(build, dep.Capability)
		} else {
			runtime = append(runtime, dep.Capability)
		}
	}
	return build, runtime
}

func TestWriteDepsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deps")
	if err := writeDepsFile(path, "go-x", []string{"example.org/a/sub", "example.org/test"}, []string{"example.org/a/sub"}); err != nil {
		t.Fatal(err)
	}
	build, runtime := depsFileCapabilities(t, path)
	if !slices.Equal(build, []string{"go(example.org/a/sub)", "go(example.org/test)"}) || !slices.Equal(runtime, []string{"go(example.org/a/sub)"}) {
		t.Fatalf("build=%q runtime=%q", build, runtime)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkNewDepsFile(path); err == nil {
		t.Error("existing file not reported")
	}
	if err := writeDepsFile(path, "go-y", nil, nil); err == nil {
		t.Error("existing file replaced")
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Errorf("existing file changed: %q, %v", after, err)
	}
}

func TestWriteDepsCombine(t *testing.T) {
	req, proxy := aggregateFixture(t)
	aggregateProxyModule(t, proxy, req.Modules[0], map[string]string{
		"go.mod":        "module " + req.Modules[0].Path + "\n\ngo 1.18\n",
		"LICENSE":       "Fixture license text\n",
		"value.go":      "package value\nimport _ \"example.other/runtime/sub\"\n",
		"value_test.go": "package value\nimport _ \"example.other/test/sub\"\n",
	})
	req.DepsFile = filepath.Join(t.TempDir(), "deps")
	output, err := prepareAggregate(context.Background(), req, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	build, runtime := depsFileCapabilities(t, req.DepsFile)
	if !slices.Equal(build, []string{"go(example.other/runtime/sub)", "go(example.other/test/sub)"}) || !slices.Equal(runtime, []string{"go(example.other/runtime/sub)"}) {
		t.Fatalf("build=%q runtime=%q", build, runtime)
	}
	// The spec itself holds none of them, so repo-query must not call it complete.
	_, errorsFound, err := readRepositorySpec(filepath.Join(output, req.Name+".spec"), "x86_64")
	if err != nil || len(errorsFound) != 1 || !strings.Contains(errorsFound[0], "-write_deps") {
		t.Fatalf("generated dependencies not reported: %q, %v", errorsFound, err)
	}
}

func TestWriteDepsFlag(t *testing.T) {
	existing := filepath.Join(t.TempDir(), "deps")
	if err := os.WriteFile(existing, nil, 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-write_deps", "new", "example.org/a", "example.org/b"},
		{"-write_deps", "new", "-list", "packages.go.mod"},
		{"-write_deps", existing, "example.org/a"},
		{"-write_deps", existing, "-combine", "example.org/sdk"},
	} {
		if code := mainPack(args, func() {}); code != 1 {
			t.Errorf("mainPack(%q) = %d, want 1", args, code)
		}
	}
}

func TestFindNestedModules(t *testing.T) {
	repo := t.TempDir()
	for dir, path := range map[string]string{
		".": "example.org/mono", "v2": "example.org/mono/v2", "remote": "example.org/mono/remote",
		"remote/deep": "example.org/mono/remote/deep", "testdata/mod": "example.org/fixture",
		"_tools": "example.org/tools", ".github/x": "example.org/x",
	} {
		aggregateWriteFile(t, filepath.Join(repo, dir, "go.mod"), []byte("module "+path+"\n"))
	}
	for importPath, want := range map[string][]string{
		"example.org/mono":        {"remote", "remote/deep", "v2"},
		"example.org/mono/v2/sub": {"remote", "remote/deep"},
	} {
		if got, err := findNestedModules(repo, importPath); err != nil || !slices.Equal(got, want) {
			t.Errorf("findNestedModules(%q) = %q, %v; want %q", importPath, got, err, want)
		}
	}
}
