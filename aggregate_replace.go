package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/mod/module"
)

// localReplace is a go.mod "replace old => ./dir" directive without a version.
type localReplace struct {
	Old string
	Dir string
}

// checkLocalReplaces decides whether the local replace directives of the
// selected modules can be ignored by the GOPATH build. Two forms are accepted:
//
//   - the target is where the replaced module itself lives in the same
//     repository (the usual monorepo development setup);
//   - the target is a directory inside the module that is not part of its
//     source, a tripwire such as "./FORBIDDEN_DEPENDENCY". No selected package
//     may then import the replaced module.
//
// It returns the module paths covered by the second form, keyed by the path of
// the declaring module: a replace directive only affects its own module.
func checkLocalReplaces(plan aggregatePlan) (map[string]map[string]bool, error) {
	forbidden := make(map[string]map[string]bool)
	for _, source := range plan.Sources {
		for _, r := range source.Replaces {
			if replacesSibling(source.Module.Path, r) {
				continue
			}
			dir := path.Clean(r.Dir)
			if dir != "." && dir != ".." && !strings.HasPrefix(dir, "../") {
				_, err := os.Lstat(filepath.Join(source.Dir, filepath.FromSlash(dir)))
				if errors.Is(err, fs.ErrNotExist) {
					if forbidden[source.Module.Path] == nil {
						forbidden[source.Module.Path] = make(map[string]bool)
					}
					forbidden[source.Module.Path][r.Old] = true
					continue
				}
				if err != nil {
					return nil, err
				}
			}
			return nil, fmt.Errorf("%s: replace %s => %s is not a sibling module of the same repository; manual source and dependency review required", source.Module.Path, r.Old, r.Dir)
		}
	}
	return forbidden, nil
}

// replacesSibling reports whether the target directory of r, relative to the
// declaring module, is the directory implied by the replaced module path. A
// major version suffix may or may not be a directory, so both layouts match.
func replacesSibling(declaring string, r localReplace) bool {
	// The replaced module must come from the same project as the declaring
	// one; a shared host alone is not enough.
	if commonPathElements(declaring, r.Old) < 2 {
		return false
	}
	for _, base := range []string{declaring, withoutMajorSuffix(declaring)} {
		target := path.Join(base, r.Dir)
		if target == r.Old || target == withoutMajorSuffix(r.Old) {
			return true
		}
	}
	return false
}

func commonPathElements(a, b string) int {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	n := 0
	for n < len(as) && n < len(bs) && as[n] == bs[n] {
		n++
	}
	return n
}

func withoutMajorSuffix(modulePath string) string {
	prefix, major, ok := module.SplitPathVersion(modulePath)
	if ok && strings.HasPrefix(major, "/") {
		return prefix
	}
	return modulePath
}

// forbiddenImport reports whether dep, imported by pkg, belongs to a module that
// a tripwire of pkg's own module replaces, taking longer required module paths
// into account.
func forbiddenImport(plan aggregatePlan, forbidden map[string]map[string]bool, pkg, dep string) bool {
	var declaring moduleSource
	for _, source := range plan.Sources {
		if importWithin(pkg, source.Module.Path) && len(source.Module.Path) > len(declaring.Module.Path) {
			declaring = source
		}
	}
	owner := ""
	for old := range forbidden[declaring.Module.Path] {
		if importWithin(dep, old) && len(old) > len(owner) {
			owner = old
		}
	}
	if owner == "" {
		return false
	}
	for _, required := range declaring.Requires {
		if importWithin(dep, required.Path) && len(required.Path) > len(owner) {
			return false
		}
	}
	return true
}
