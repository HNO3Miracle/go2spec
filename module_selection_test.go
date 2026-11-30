package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"golang.org/x/mod/module"
	"golang.org/x/mod/sumdb/dirhash"
)

func moduleSelectionWork(t *testing.T) string {
	t.Helper()
	work := t.TempDir()
	t.Cleanup(func() { _ = removeAggregateWork(work) })
	return work
}

func moduleSelectionFixtureGoSum(t *testing.T, proxy string, modules []module.Version) string {
	t.Helper()
	var lines []string
	for _, mod := range modules {
		path, err := module.EscapePath(mod.Path)
		if err != nil {
			t.Fatal(err)
		}
		version, err := module.EscapeVersion(mod.Version)
		if err != nil {
			t.Fatal(err)
		}
		moduleDir := filepath.Join(proxy, filepath.FromSlash(path), "@v")
		goMod, err := os.ReadFile(filepath.Join(moduleDir, version+".mod"))
		if err != nil {
			t.Fatal(err)
		}
		goModSum, err := dirhash.Hash1([]string{"go.mod"}, func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(goMod)), nil
		})
		if err != nil {
			t.Fatal(err)
		}
		zipSum, err := dirhash.HashZip(filepath.Join(moduleDir, version+".zip"), dirhash.DefaultHash)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("%s %s %s", mod.Path, mod.Version, zipSum))
		lines = append(lines, fmt.Sprintf("%s %s/go.mod %s", mod.Path, mod.Version, goModSum))
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n") + "\n"
}

func moduleSelectionFixture(t *testing.T) moduleSelectionRequest {
	t.Helper()
	proxy := t.TempDir()
	root := module.Version{Path: "example.test/project", Version: "v1.0.0"}
	direct := module.Version{Path: "example.test/direct", Version: "v1.2.0"}
	transitive := module.Version{Path: "example.test/transitive", Version: "v1.1.0"}
	testOnly := module.Version{Path: "example.test/testonly", Version: "v1.0.0"}
	unused := module.Version{Path: "example.test/unused", Version: "v1.3.0"}
	amdOnly := module.Version{Path: "example.test/amdonly", Version: "v1.0.0"}
	riscvOnly := module.Version{Path: "example.test/riscvonly", Version: "v1.0.0"}
	cliOnly := module.Version{Path: "example.test/cli-only", Version: "v1.0.0"}
	modules := []struct {
		mod   module.Version
		files map[string]string
	}{
		{root, map[string]string{
			"go.mod":              "module example.test/project\n\ngo 1.24.0\n\nrequire (\n\texample.test/direct v1.2.0\n\texample.test/testonly v1.0.0\n\texample.test/unused v1.3.0 // indirect\n\texample.test/transitive v1.1.0 // indirect\n\texample.test/amdonly v1.0.0\n\texample.test/riscvonly v1.0.0\n\texample.test/cli-only v1.0.0\n)\n",
			"project.go":          "package project\nimport _ \"example.test/direct/pkg\"\n",
			"platform_amd64.go":   "package project\nimport _ \"example.test/amdonly/pkg\"\n",
			"platform_riscv64.go": "package project\nimport _ \"example.test/riscvonly/pkg\"\n",
			"cmd/main.go":         "package main\nimport _ \"example.test/cli-only/pkg\"\nfunc main() {}\n",
			"project_test.go":     "package project\nimport (\n\t\"testing\"\n\t_ \"example.test/testonly/pkg\"\n)\nfunc TestFixture(t *testing.T) {}\n",
		}},
		{direct, map[string]string{
			"go.mod":        "module example.test/direct\n\ngo 1.24.0\n\nrequire (\n\texample.test/transitive v1.1.0\n\texample.test/unused v1.3.0\n)\n",
			"pkg/direct.go": "package pkg\nimport _ \"example.test/transitive/pkg\"\n",
		}},
		{transitive, map[string]string{
			"go.mod":            "module example.test/transitive\n\ngo 1.23.0\n",
			"pkg/transitive.go": "package pkg\n",
		}},
		{testOnly, map[string]string{
			"go.mod":          "module example.test/testonly\n\ngo 1.23.0\n",
			"pkg/testonly.go": "package pkg\n",
		}},
		{unused, map[string]string{
			"go.mod":    "module example.test/unused\n\ngo 1.23.0\n",
			"unused.go": "package unused\n",
		}},
	}
	modules = append(modules,
		struct {
			mod   module.Version
			files map[string]string
		}{amdOnly, map[string]string{
			"go.mod":     "module example.test/amdonly\n\ngo 1.23.0\n",
			"pkg/amd.go": "package pkg\n",
		}},
		struct {
			mod   module.Version
			files map[string]string
		}{riscvOnly, map[string]string{
			"go.mod":       "module example.test/riscvonly\n\ngo 1.23.0\n",
			"pkg/riscv.go": "package pkg\n",
		}},
	)
	modules = append(modules, struct {
		mod   module.Version
		files map[string]string
	}{cliOnly, map[string]string{
		"go.mod":     "module example.test/cli-only\n\ngo 1.23.0\n",
		"pkg/cli.go": "package pkg\n",
	}})
	for _, item := range modules[1:] {
		aggregateProxyModule(t, proxy, item.mod, item.files)
	}
	escapedDirectPath, err := module.EscapePath(direct.Path)
	if err != nil {
		t.Fatal(err)
	}
	aggregateWriteFile(t, filepath.Join(proxy, filepath.FromSlash(escapedDirectPath), "@v", "list"), []byte("v1.2.0\nv1.2.1\n"))
	aggregateProxyModule(t, proxy, module.Version{Path: direct.Path, Version: "v1.2.1"}, map[string]string{
		"go.mod":        "module example.test/direct\n\ngo 1.23.0\n\nretract v1.2.0 // security fix\n",
		"pkg/direct.go": "package pkg\nimport _ \"example.test/transitive/pkg\"\n",
	})
	modules[0].files["go.sum"] = moduleSelectionFixtureGoSum(t, proxy, []module.Version{direct, transitive, testOnly, unused, amdOnly, riscvOnly, cliOnly, module.Version{Path: direct.Path, Version: "v1.2.1"}})
	aggregateProxyModule(t, proxy, modules[0].mod, modules[0].files)
	unreferencedNested := module.Version{Path: "example.test/project/nested", Version: "v0.1.0"}
	aggregateProxyModule(t, proxy, unreferencedNested, map[string]string{
		"go.mod":    "module example.test/project/nested\n\ngo 1.23.0\n",
		"nested.go": "package nested\n",
	})
	aggregateProxyEnv(t, proxy)
	request, err := parseModuleSelectionRequest(root.Path + "@" + root.Version)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

func TestValidateModuleSelectionResolvedPinRequiresExactCommitOrigin(t *testing.T) {
	pin := "0123456789abcdef0123456789abcdef01234567"
	request, err := parseModuleSelectionRequest("example.test/project@" + pin)
	if err != nil {
		t.Fatal(err)
	}
	resolved := "v1.0.1-0.20200101000000-0123456789ab"
	if err := validateModuleSelectionResolvedPin(request, resolved, &moduleOrigin{Hash: pin}); err != nil {
		t.Fatalf("matching full commit origin was rejected: %v", err)
	}
	for _, origins := range [][]*moduleOrigin{
		{nil},
		{{Hash: "0123456789ab0000000000000000000000000000"}},
	} {
		if err := validateModuleSelectionResolvedPin(request, resolved, origins...); err == nil {
			t.Errorf("unverified commit origin accepted: %+v", origins)
		}
	}

	versionRequest, err := parseModuleSelectionRequest("example.test/project@v1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if err := validateModuleSelectionResolvedPin(versionRequest, "v1.2.4"); err == nil {
		t.Fatal("Go version resolution silently changed the requested release")
	}
}

func TestParseModuleSelectionRequestRequiresPinnedVersionOrFullCommit(t *testing.T) {
	for _, input := range []string{
		"example.test/project@latest",
		"example.test/project@main",
		"example.test/project@v1.2",
		"example.test/project@abcdef",
		"example.test/project@v1.0.0+meta",
		"example.test/../project@v1.0.0",
	} {
		if _, err := parseModuleSelectionRequest(input); err == nil {
			t.Errorf("accepted unpinned or invalid request %q", input)
		}
	}
	request, err := parseModuleSelectionRequest("example.test/project@v1.2.3")
	if err != nil || request.RequestedPin != "v1.2.3" || request.CommitRequest {
		t.Fatalf("canonical version request = %+v, %v", request, err)
	}
	request, err = parseModuleSelectionRequest("example.test/project@0123456789abcdef0123456789abcdef01234567")
	if err != nil || !request.CommitRequest {
		t.Fatalf("full commit request = %+v, %v", request, err)
	}
}

func TestValidateModuleSelectionPackageScope(t *testing.T) {
	got, err := validateModuleSelectionPackages("example.test/project", []string{"example.test/project/z", "example.test/project/a", "example.test/project/z"})
	if err != nil || !reflect.DeepEqual(got, []string{"example.test/project/a", "example.test/project/z"}) {
		t.Fatalf("normalized package scope=%v err=%v", got, err)
	}
	for _, pkg := range []string{"example.test/project-extra/pkg", "example.test/outside", "./...", "example.test/project/../outside"} {
		if _, err := validateModuleSelectionPackages("example.test/project", []string{pkg}); err == nil {
			t.Errorf("accepted package outside the project module: %q", pkg)
		}
	}
}

func TestModuleSelectionCandidatesUseGoPackageOwnershipAndReportGraphOnlyModules(t *testing.T) {
	root := "example.test/project"
	graph := []moduleSelectionGraphModule{
		{Path: root, Main: true},
		{Path: "example.test/direct", Version: "v1.2.0", GoVersion: "1.24.0", Retracted: []string{"security fix"}},
		{Path: "example.test/transitive", Version: "v1.1.0"},
		{Path: "example.test/testonly", Version: "v1.0.0"},
		{Path: "example.test/unused", Version: "v1.3.0"},
	}
	byArch := map[string][]moduleSelectionGoPackage{
		"amd64": {
			{ImportPath: root, Module: &moduleSelectionGraphModule{Path: root, Main: true}, Imports: []string{"example.test/direct/pkg"}, TestImports: []string{"example.test/testonly/pkg"}},
			{ImportPath: "example.test/direct/pkg", Module: &moduleSelectionGraphModule{Path: "example.test/direct", Version: "v1.2.0"}, Imports: []string{"example.test/transitive/pkg"}},
			{ImportPath: "example.test/transitive/pkg", Module: &moduleSelectionGraphModule{Path: "example.test/transitive", Version: "v1.1.0"}},
			{ImportPath: "example.test/testonly/pkg", Module: &moduleSelectionGraphModule{Path: "example.test/testonly", Version: "v1.0.0"}},
		},
		"riscv64": {
			{ImportPath: root, Module: &moduleSelectionGraphModule{Path: root, Main: true}, Imports: []string{"example.test/direct/pkg"}, TestImports: []string{"example.test/testonly/pkg"}},
			{ImportPath: "example.test/direct/pkg", Module: &moduleSelectionGraphModule{Path: "example.test/direct", Version: "v1.2.0"}, Imports: []string{"example.test/transitive/pkg"}},
			{ImportPath: "example.test/transitive/pkg", Module: &moduleSelectionGraphModule{Path: "example.test/transitive", Version: "v1.1.0"}},
			{ImportPath: "example.test/testonly/pkg", Module: &moduleSelectionGraphModule{Path: "example.test/testonly", Version: "v1.0.0"}},
		},
	}
	requirements := map[string]moduleSelectionRequirement{
		"example.test/direct":   {Version: "v1.0.0"},
		"example.test/testonly": {Version: "v1.0.0", Indirect: true},
		"example.test/unused":   {Version: "v1.3.0"},
	}
	candidates, err := moduleSelectionCandidates(root, "1.23.0", graph, requirements, byArch)
	if err != nil {
		t.Fatal(err)
	}
	byPath := make(map[string]moduleSelectionCandidate)
	for _, candidate := range candidates {
		byPath[candidate.Path] = candidate
	}
	if got := byPath["example.test/direct"]; got.SelectedVersion != "v1.2.0" || got.DeclaredRequirement != "v1.0.0" || got.RequirementDirectness != "direct" || !slicesContains(got.Usage, "production-import") {
		t.Errorf("direct candidate does not report MVS/version/use evidence: %+v", got)
	}
	if got := byPath["example.test/direct"]; got.GoVersion != "1.24.0" || !got.RequiresNewerGo || !reflect.DeepEqual(got.Retracted, []string{"security fix"}) {
		t.Errorf("candidate omits minimum Go/retraction metadata: %+v", got)
	}
	if got := byPath["example.test/transitive"]; !slicesContains(got.Usage, "transitive") || !reflect.DeepEqual(got.Architectures[0].TransitiveImports, []string{"example.test/transitive/pkg"}) {
		t.Errorf("transitive candidate evidence is incorrect: %+v", got)
	}
	if got := byPath["example.test/testonly"]; !slicesContains(got.Usage, "test-import") || got.RequirementDirectness != "indirect" {
		t.Errorf("test-only candidate evidence is incorrect: %+v", got)
	}
	if got := byPath["example.test/unused"]; !slicesContains(got.Usage, "declared-unused") || len(got.Architectures) != 0 {
		t.Errorf("unused module was treated as used: %+v", got)
	}
}

func slicesContains(values []string, value string) bool {
	for _, current := range values {
		if current == value {
			return true
		}
	}
	return false
}

func TestModuleSelectionReportUsesLocalFileProxyAndExcludesNestedModuleFromRootScan(t *testing.T) {
	request := moduleSelectionFixture(t)
	work := moduleSelectionWork(t)
	report, err := moduleSelectionReportFor(context.Background(), work, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Project.Path != request.Path || report.Project.RequestedPin != request.RequestedPin || report.Project.Resolved != request.RequestedPin {
		t.Fatalf("report changed the pinned project identity: %+v", report.Project)
	}
	if !reflect.DeepEqual(report.PackageScope, []string{"./..."}) {
		t.Fatalf("default package scope=%v", report.PackageScope)
	}
	if report.ProjectGoVersion != "1.24.0" || report.ProjectGoVersionDefaulted {
		t.Fatalf("explicit project go directive was not reported accurately: version=%q defaulted=%t", report.ProjectGoVersion, report.ProjectGoVersionDefaulted)
	}
	byPath := make(map[string]moduleSelectionCandidate)
	for _, candidate := range report.Candidates {
		byPath[candidate.Path] = candidate
	}
	if got := byPath["example.test/direct"]; got.GoVersion != "1.24.0" || got.RequiresNewerGo || len(got.Retracted) == 0 {
		t.Fatalf("real module graph omitted Go/retraction metadata: %+v", got)
	}
	for _, want := range []string{"example.test/direct", "example.test/transitive", "example.test/testonly", "example.test/unused", "example.test/amdonly", "example.test/riscvonly"} {
		if _, ok := byPath[want]; !ok {
			t.Errorf("module graph candidate %q missing; got %v", want, moduleSelectionCandidatePaths(report.Candidates))
		}
	}
	if _, ok := byPath["example.test/project/nested"]; ok {
		t.Fatal("unreferenced nested go.mod was selected as a project module")
	}
	if !slicesContains(byPath["example.test/unused"].Usage, "declared-unused") {
		t.Fatalf("unimported direct requirement was not marked unused: %+v", byPath["example.test/unused"])
	}
	if !slicesContains(byPath["example.test/cli-only"].Usage, "production-import") {
		t.Fatalf("subpackage-only import was not visible in the default ./... scope: %+v", byPath["example.test/cli-only"])
	}
	selectedReport, err := moduleSelectionReportFor(context.Background(), moduleSelectionWork(t), request, []string{request.Path})
	if err != nil {
		t.Fatal(err)
	}
	var selectedCLICandidate *moduleSelectionCandidate
	for i := range selectedReport.Candidates {
		if selectedReport.Candidates[i].Path == "example.test/cli-only" {
			selectedCLICandidate = &selectedReport.Candidates[i]
			break
		}
	}
	if selectedCLICandidate == nil || !slicesContains(selectedCLICandidate.Usage, "declared-unused") || len(selectedCLICandidate.Architectures) != 0 {
		t.Fatalf("package-scoped analysis attributed an unselected subpackage dependency: %+v", selectedCLICandidate)
	}
	amdEvidence := byPath["example.test/amdonly"].Architectures
	riscvEvidence := byPath["example.test/riscvonly"].Architectures
	if len(amdEvidence) != 1 || amdEvidence[0].Architecture != "amd64" || !reflect.DeepEqual(amdEvidence[0].ProductionImports, []string{"example.test/amdonly/pkg"}) {
		t.Fatalf("amd64-specific dependency evidence is incorrect: %+v", byPath["example.test/amdonly"])
	}
	if len(riscvEvidence) != 1 || riscvEvidence[0].Architecture != "riscv64" || !reflect.DeepEqual(riscvEvidence[0].ProductionImports, []string{"example.test/riscvonly/pkg"}) {
		t.Fatalf("riscv64-specific dependency evidence is incorrect: %+v", byPath["example.test/riscvonly"])
	}
	if _, err := os.Stat(filepath.Join(work, "go-example.spec")); !os.IsNotExist(err) {
		t.Fatalf("module selection created an RPM spec: %v", err)
	}
	first, err := moduleSelectionReportJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	second, err := moduleSelectionReportJSON(report)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatalf("report JSON was not stable: %v", err)
	}
	var decoded moduleSelectionReport
	if err := json.Unmarshal(first, &decoded); err != nil || len(decoded.Candidates) != len(report.Candidates) {
		t.Fatalf("JSON report decode failed: %v", err)
	}
}

func moduleSelectionCandidatePaths(candidates []moduleSelectionCandidate) []string {
	paths := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		paths = append(paths, candidate.Path)
	}
	return paths
}

func TestModuleSelectionRejectsReplaceAndExcludeWithoutPartialReport(t *testing.T) {
	for _, directive := range []string{
		"replace example.test/direct => example.test/fork v1.2.0",
		"exclude example.test/direct v1.2.0",
	} {
		t.Run(directive, func(t *testing.T) {
			proxy := t.TempDir()
			mod := module.Version{Path: "example.test/replace-project", Version: "v1.0.0"}
			aggregateProxyModule(t, proxy, mod, map[string]string{
				"go.mod":  "module " + mod.Path + "\n\ngo 1.23.0\n\n" + directive + "\n",
				"main.go": "package project\n",
			})
			aggregateProxyEnv(t, proxy)
			request, err := parseModuleSelectionRequest(mod.Path + "@" + mod.Version)
			if err != nil {
				t.Fatal(err)
			}
			work := moduleSelectionWork(t)
			report, err := moduleSelectionReportFor(context.Background(), work, request, nil)
			if err == nil || !strings.Contains(err.Error(), "replace or exclude") {
				t.Fatalf("unsupported directive was not rejected: %v", err)
			}
			if report.Schema != 0 || len(report.Candidates) != 0 {
				t.Fatalf("unsupported project returned a partial report: %+v", report)
			}
		})
	}
}

func TestModuleSelectionRejectsExplicitPackageOwnedByNestedModule(t *testing.T) {
	proxy := t.TempDir()
	root := module.Version{Path: "example.test/root", Version: "v1.0.0"}
	nested := module.Version{Path: "example.test/root/nested", Version: "v0.2.0"}
	rootGoMod := "module " + root.Path + "\n\ngo 1.23.0\n\nrequire " + nested.Path + " " + nested.Version + "\n"
	rootFiles := map[string]string{
		"go.mod":  rootGoMod,
		"root.go": "package root\nimport _ \"example.test/root/nested/pkg\"\n",
	}
	aggregateProxyModule(t, proxy, nested, map[string]string{
		"go.mod":     "module " + nested.Path + "\n\ngo 1.23.0\n",
		"pkg/pkg.go": "package pkg\n",
	})
	rootFiles["go.sum"] = moduleSelectionFixtureGoSum(t, proxy, []module.Version{nested})
	aggregateProxyModule(t, proxy, root, rootFiles)
	aggregateProxyEnv(t, proxy)
	request, err := parseModuleSelectionRequest(root.Path + "@" + root.Version)
	if err != nil {
		t.Fatal(err)
	}
	work := moduleSelectionWork(t)
	report, err := moduleSelectionReportFor(context.Background(), work, request, []string{root.Path, nested.Path + "/pkg"})
	if err == nil || !strings.Contains(err.Error(), "not the pinned root Module") {
		t.Fatalf("mixed root and nested Module selectors were accepted: %v", err)
	}
	if report.Schema != 0 || len(report.Candidates) != 0 {
		t.Fatalf("invalid mixed selector request returned a partial report: %+v", report)
	}
}

func TestDecodeModuleSelectionPackageErrorsIncludePositionAndRedactURLs(t *testing.T) {
	input := `{"ImportPath":"example.test/project/pkg","Error":{"Pos":"pkg.go:17:2","Err":"missing package at https://alice:secret@proxy.example.invalid/mod?token=topsecret","ImportStack":["example.test/project/pkg"]}}`
	_, err := decodeModuleSelectionPackages([]byte(input))
	if err == nil || !strings.Contains(err.Error(), "example.test/project/pkg") || !strings.Contains(err.Error(), "pkg.go:17:2") {
		t.Fatalf("package diagnostic lost package or source position: %v", err)
	}
	input = `{"ImportPath":"https://alice:secret@proxy.example.invalid/pkg?token=topsecret","Error":{"Pos":"https://alice:secret@proxy.example.invalid/pkg.go:17:2","Err":"missing package"}}`
	_, err = decodeModuleSelectionPackages([]byte(input))
	if err == nil {
		t.Fatal("malformed package identity was accepted")
	}
	for _, secret := range []string{"alice", "secret", "proxy.example.invalid", "topsecret"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("package identity leaked %q: %v", secret, err)
		}
	}
	input = `{"ImportPath":"example.test/project/pkg","Incomplete":true,"DepsErrors":[{"Pos":"pkg.go:23:4","Err":"could not load example.test/missing"}]}`
	_, err = decodeModuleSelectionPackages([]byte(input))
	if err == nil || !strings.Contains(err.Error(), "pkg.go:23:4") || !strings.Contains(err.Error(), "example.test/missing") {
		t.Fatalf("dependency diagnostic was not useful: %v", err)
	}
}

func TestRunModuleSelectionGoIncludesSanitizedStderr(t *testing.T) {
	work := moduleSelectionWork(t)
	bin := t.TempDir()
	capture := filepath.Join(work, "args")
	flagCapture := filepath.Join(work, "goflags")
	fakeGo := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$MODULE_SELECT_ARGS\"\nprintf '%s' \"$GOFLAGS\" > \"$MODULE_SELECT_GOFLAGS\"\nprintf '%s\\n' '{\"ImportPath\":\"example.test/project/pkg\",\"Error\":{\"Pos\":\"pkg.go:17:2\",\"Err\":\"missing package example.test/missing\"}}'\nprintf '%s\\n' 'Get \"https://alice:secret@proxy.example.invalid/mod?sig=topsecret\": failed' >&2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MODULE_SELECT_ARGS", capture)
	t.Setenv("MODULE_SELECT_GOFLAGS", flagCapture)
	err := func() error {
		_, err := runModuleSelectionGo(context.Background(), work, moduleSelectionGoEnv(work, "amd64"), 1<<20, "list", "-deps", "./...")
		return err
	}()
	if err == nil || !strings.Contains(err.Error(), "example.test/project/pkg") || !strings.Contains(err.Error(), "pkg.go:17:2") || !strings.Contains(err.Error(), "example.test/missing") {
		t.Fatalf("Go command error omitted useful package diagnostics: %v", err)
	}
	for _, secret := range []string{"alice", "secret", "proxy.example.invalid", "topsecret"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("Go command error leaked %q: %v", secret, err)
		}
	}
	args, readErr := os.ReadFile(capture)
	if readErr != nil || string(args) != "list\n-deps\n./...\n" {
		t.Fatalf("unexpected fake Go arguments: %q, %v", args, readErr)
	}
	goFlags, readErr := os.ReadFile(flagCapture)
	if readErr != nil || string(goFlags) != "-mod=readonly" {
		t.Fatalf("package analysis did not use read-only module mode: %q, %v", goFlags, readErr)
	}
}

func TestModuleSelectionGraphRequestsRetractionMetadata(t *testing.T) {
	work := moduleSelectionWork(t)
	sourceDir := filepath.Join(work, "project")
	if err := os.Mkdir(sourceDir, 0700); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	capture := filepath.Join(work, "graph-args")
	result := "{\"Path\":\"example.test/project\",\"Main\":true,\"GoVersion\":\"1.22.0\"}\n" +
		"{\"Path\":\"example.test/dependency\",\"Version\":\"v1.2.3\",\"GoVersion\":\"1.23.0\",\"Retracted\":[\"security issue\"]}\n"
	fakeGo := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$MODULE_SELECT_ARGS\"\nprintf '%s' \"$MODULE_SELECT_RESULT\"\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("MODULE_SELECT_ARGS", capture)
	t.Setenv("MODULE_SELECT_RESULT", result)
	graph, err := moduleSelectionGraph(context.Background(), sourceDir)
	if err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "-retracted\n") {
		t.Fatalf("module graph command did not request retraction data: %q", args)
	}
	if len(graph) != 2 || graph[1].GoVersion != "1.23.0" || !reflect.DeepEqual(graph[1].Retracted, []string{"security issue"}) {
		t.Fatalf("Go module metadata was not decoded: %+v", graph)
	}
	candidates, err := moduleSelectionCandidates("example.test/project", "1.22.0", graph, nil, map[string][]moduleSelectionGoPackage{
		"amd64": {{ImportPath: "example.test/project", Module: &moduleSelectionGraphModule{Path: "example.test/project", Main: true}, Imports: []string{"example.test/dependency/pkg"}}, {ImportPath: "example.test/dependency/pkg", Module: &graph[1]}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || candidates[0].GoVersion != "1.23.0" || !candidates[0].RequiresNewerGo || !reflect.DeepEqual(candidates[0].Retracted, []string{"security issue"}) {
		t.Fatalf("Go toolchain/retraction signals missing from candidate: %+v", candidates)
	}
	jsonReport, err := moduleSelectionReportJSON(moduleSelectionReport{Candidates: candidates})
	if err != nil || !strings.Contains(string(jsonReport), `"retracted": [`) || !strings.Contains(string(jsonReport), `"requires_newer_go": true`) {
		t.Fatalf("candidate JSON omitted warning metadata: %s, %v", jsonReport, err)
	}
	text := renderModuleSelectionReport(moduleSelectionReport{ProjectGoVersion: "1.22.0", Candidates: candidates})
	if !strings.Contains(text, "requires Go >= 1.23.0") || !strings.Contains(text, "newer than project's effective go 1.22.0 baseline") || !strings.Contains(text, "RETRACTED: security issue") {
		t.Fatalf("text report omitted Go/retraction warnings: %s", text)
	}
}

func TestModuleSelectionReadOnlyRejectsUndeclaredImportWithoutChangingGoMod(t *testing.T) {
	proxy := t.TempDir()
	root := module.Version{Path: "example.test/readonly-project", Version: "v1.0.0"}
	missing := module.Version{Path: "example.test/undeclared", Version: "v1.2.3"}
	rootGoMod := "module " + root.Path + "\n\ngo 1.23.0\n"
	aggregateProxyModule(t, proxy, root, map[string]string{
		"go.mod":  rootGoMod,
		"main.go": "package project\nimport _ \"example.test/undeclared/pkg\"\n",
	})
	aggregateProxyModule(t, proxy, missing, map[string]string{
		"go.mod":     "module " + missing.Path + "\n\ngo 1.23.0\n",
		"pkg/pkg.go": "package pkg\n",
	})
	aggregateProxyEnv(t, proxy)
	request, err := parseModuleSelectionRequest(root.Path + "@" + root.Version)
	if err != nil {
		t.Fatal(err)
	}
	work := moduleSelectionWork(t)
	_, err = moduleSelectionReportFor(context.Background(), work, request, nil)
	if err == nil || !strings.Contains(err.Error(), missing.Path+"/pkg") {
		t.Fatalf("undeclared import did not fail with a useful diagnostic: %v", err)
	}
	got, readErr := os.ReadFile(filepath.Join(work, "project", "go.mod"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != rootGoMod {
		t.Fatalf("read-only package analysis changed the pinned go.mod:\n%s", got)
	}
}

func TestModuleSelectionMissingGoDirectiveUsesGo116Baseline(t *testing.T) {
	proxy := t.TempDir()
	root := module.Version{Path: "example.test/legacy-project", Version: "v1.0.0"}
	dependency := module.Version{Path: "example.test/go117", Version: "v1.0.0"}
	rootGoMod := "module " + root.Path + "\n\nrequire " + dependency.Path + " " + dependency.Version + "\n"
	rootFiles := map[string]string{
		"go.mod":  rootGoMod,
		"main.go": "package project\nimport _ \"example.test/go117/pkg\"\n",
	}
	aggregateProxyModule(t, proxy, root, rootFiles)
	aggregateProxyModule(t, proxy, dependency, map[string]string{
		"go.mod":     "module " + dependency.Path + "\n\ngo 1.17\n",
		"pkg/pkg.go": "package pkg\n",
	})
	rootFiles["go.sum"] = moduleSelectionFixtureGoSum(t, proxy, []module.Version{dependency})
	aggregateProxyModule(t, proxy, root, rootFiles)
	aggregateProxyEnv(t, proxy)
	request, err := parseModuleSelectionRequest(root.Path + "@" + root.Version)
	if err != nil {
		t.Fatal(err)
	}
	work := moduleSelectionWork(t)
	report, err := moduleSelectionReportFor(context.Background(), work, request, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.ProjectGoVersion != "1.16" || !report.ProjectGoVersionDefaulted {
		t.Fatalf("missing go directive did not use the default baseline: %+v", report)
	}
	var found *moduleSelectionCandidate
	for i := range report.Candidates {
		if report.Candidates[i].Path == dependency.Path {
			found = &report.Candidates[i]
			break
		}
	}
	if found == nil || found.GoVersion != "1.17" || !found.RequiresNewerGo {
		t.Fatalf("dependency Go requirement did not exceed the default baseline: %+v", found)
	}
	jsonReport, err := moduleSelectionReportJSON(report)
	if err != nil || !strings.Contains(string(jsonReport), `"project_go_version_defaulted": true`) {
		t.Fatalf("JSON report did not distinguish the default baseline: %s, %v", jsonReport, err)
	}
	text := renderModuleSelectionReport(report)
	if !strings.Contains(text, "effective Go baseline: 1.16 (default") || !strings.Contains(text, "newer than project's effective go 1.16 baseline") {
		t.Fatalf("text report did not explain the default baseline warning: %s", text)
	}
	got, err := os.ReadFile(filepath.Join(work, "project", "go.mod"))
	if err != nil || string(got) != rootGoMod {
		t.Fatalf("read-only analysis changed legacy project's go.mod: %q, %v", got, err)
	}
}
