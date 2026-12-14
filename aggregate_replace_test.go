package main

import (
	"context"
	"path/filepath"
	"testing"

	"golang.org/x/mod/module"
)

func TestReplacesSibling(t *testing.T) {
	for _, tc := range []struct {
		declaring, old, dir string
		want                bool
	}{
		{"example.test/sdk/a", "example.test/sdk", "..", true},
		{"example.test/sdk/a/b", "example.test/sdk", "../../", true},
		{"example.test/sdk/a", "example.test/sdk/b", "../b", true},
		{"example.test/sdk", "example.test/sdk/a", "./a", true},
		{"example.test/sdk/client/v3", "example.test/sdk/api/v3", "../../api", true},
		{"example.test/sdk/client/v3", "example.test/sdk/client/pkg/v3", "../pkg", true},
		// A sibling outside the combined import root, as in a single nested module.
		{"go.example/collector/exporter", "go.example/collector/component", "../component", true},
		// A patched copy kept in the repository is not the replaced module.
		{"example.test/sdk", "example.test/sdk/a", "./third_party/a", false},
		{"example.test/sdk/a", "example.test/other", "../../other", false},
		{"example.test/sdk/a", "example.test/sdk/b", "../c", false},
	} {
		if got := replacesSibling(tc.declaring, localReplace{tc.old, tc.dir}); got != tc.want {
			t.Errorf("replacesSibling(%q, %q => %q) = %v", tc.declaring, tc.old, tc.dir, got)
		}
	}
}

func TestCheckLocalReplaces(t *testing.T) {
	dir := t.TempDir()
	aggregateWriteFile(t, filepath.Join(dir, "fork", "fork.go"), []byte("package fork\n"))
	plan := func(replaces ...localReplace) aggregatePlan {
		return aggregatePlan{
			Request: aggregateRequest{Root: "example.test/sdk"},
			Sources: []moduleSource{{Module: module.Version{Path: "example.test/sdk/a"}, Dir: dir, Replaces: replaces}},
		}
	}
	forbidden, err := checkLocalReplaces(plan(
		localReplace{"example.test/sdk", ".."},
		localReplace{"example.test/old", "./FORBIDDEN_DEPENDENCY"},
	))
	if err != nil || len(forbidden["example.test/sdk/a"]) != 1 || !forbidden["example.test/sdk/a"]["example.test/old"] {
		t.Fatalf("forbidden = %v, err = %v", forbidden, err)
	}
	for _, r := range []localReplace{
		{"example.test/other", "../other"},
		{"example.test/other", "./fork"},
		{"example.test/other", "."},
	} {
		// Only reported: the module is still taken from its own package.
		if forbidden, err := checkLocalReplaces(plan(r)); err != nil || len(forbidden) != 0 {
			t.Errorf("replace %v: forbidden = %v, err = %v", r, forbidden, err)
		}
	}
}

func TestForbiddenImport(t *testing.T) {
	plan := aggregatePlan{Sources: []moduleSource{
		{Module: module.Version{Path: "example.test/sdk/a"}, Requires: []module.Version{{Path: "example.test/old/server/v3"}}},
		{Module: module.Version{Path: "example.test/sdk/b"}},
	}}
	forbidden := map[string]map[string]bool{"example.test/sdk/a": {"example.test/old": true}}
	for _, tc := range []struct {
		pkg, dep string
		want     bool
	}{
		{"example.test/sdk/a", "example.test/old", true},
		{"example.test/sdk/a/x", "example.test/old/pkg", true},
		{"example.test/sdk/a", "example.test/old/server/v3/etcd", false},
		{"example.test/sdk/a", "example.test/older", false},
		// The tripwire of one module does not restrict another.
		{"example.test/sdk/b", "example.test/old/pkg", false},
	} {
		if got := forbiddenImport(plan, forbidden, tc.pkg, tc.dep); got != tc.want {
			t.Errorf("forbiddenImport(%q, %q) = %v", tc.pkg, tc.dep, got)
		}
	}
}

func TestVerifyModuleSourceVersionedReplace(t *testing.T) {
	for _, tc := range []struct {
		directives string
		replaces   int
	}{
		{"require example.test/old v1.2.4\nreplace example.test/old v1.2.3 => ./FORBIDDEN_DEPENDENCY\n", 0},
		{"require example.test/old v1.2.4\nreplace example.test/old v1.2.3 => example.test/fork v1.0.0\n", 0},
		{"require example.test/old v1.2.3\nreplace example.test/old v1.2.3 => ./FORBIDDEN_DEPENDENCY\n", 1},
		{"replace example.test/old v1.2.3 => ./FORBIDDEN_DEPENDENCY\n", 1},
		// Directives of a library do not apply to its users.
		{"replace example.test/old => example.test/fork v1.0.0\n", 0},
		{"exclude example.test/old v1.0.0\n", 0},
	} {
		work, mod, result, files := moduleSourceFixture(t)
		files["go.mod"] += tc.directives
		aggregateWriteFile(t, result.GoMod, []byte(files["go.mod"]))
		aggregateWriteFile(t, result.Zip, aggregateZIP(t, mod, files))
		fetchPublicModuleZip = func(context.Context, string, module.Version, string, int) (string, error) {
			return result.Zip, nil
		}
		source, err := verifyModuleSource(context.Background(), work, mod, "20261019", 0, result)
		if err != nil || len(source.Replaces) != tc.replaces {
			t.Errorf("%q: replaces = %v, err = %v", tc.directives, source.Replaces, err)
		}
	}
}
