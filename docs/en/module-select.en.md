# Module selection assistance

[![English](https://img.shields.io/badge/docs-English-blue)](../en/module-select.en.md)

In openRuyi's current Go RPM packaging system, the strategy is **for each Module to use its selected release and corresponding source, and finally combine them into one RPM.** Packaging a multi-Module package therefore requires substantial Module selection.

`module-select` helps select Modules for a specified Go project and reports **candidate dependency Modules**, their versions and the evidence for them.

## Usage

```bash
go2spec module-select [--package import/path]... [--format text|json] module@canonical-version-or-full-commit-sha
```

Example:

```bash
# Analyze ./... in the pinned Module by default
go2spec module-select --format text github.com/Azure/azure-sdk-for-go/sdk/azidentity@v1.8.1

# Restrict the analysis to an exact package import path within the pinned Module
go2spec module-select \
  --package github.com/Azure/azure-sdk-for-go/sdk/azidentity \
  --format json \
  github.com/Azure/azure-sdk-for-go/sdk/azidentity@v1.8.1
```

The project pin must be a canonical Go Module version or a full 40-character commit SHA. `latest`, branches, unpinned tags, short hashes and non-canonical versions are rejected.

`--package` can be repeated. Each value must be an exact package import path within the project Module; patterns, repository directories and paths outside the Module are rejected. Without this flag, the command analyzes `./...` in the pinned Module.

## Meaning of the results

Each candidate report includes:

- the minimum version declared in the root `go.mod`, and whether it is direct, indirect, or not declared in that file;
- the version selected by Go's Module graph using Minimal Version Selection (MVS). If it is higher than the root `go.mod` minimum, both versions are shown;
- actual package import paths, listed by target architecture;
- a usage label: `production-import`, `test-import`, `transitive`, `declared-unused`, or `graph-only`;
- the minimum Go version required by the dependency Module, if it declares a `go` directive;
- any retraction reason Go reports for the selected Module version.

The command preserves the requested pin; it does not choose another project version. The dependency graph command asks Go to include retraction metadata (`go list -m -json -retracted all`). Package analysis runs with `-mod=readonly`: it does not add missing requirements to the extracted `go.mod`, and an imported Module missing from the pinned graph is reported as an error. A pinned project must also include the required `go.sum` entries; missing checksums can make analysis fail even when `go.mod` declares the dependency.

In particular, `graph-only` means only that a Module appears in the graph; no actual package import was observed. `declared-unused` means the root `go.mod` declares the Module but no actual package import evidence was found.

| Label | Meaning |
|---|---|
| `production-import` | Imported directly by production code. |
| `test-import` | Imported directly by test code. |
| `transitive` | Imported indirectly by another dependency. |
| `graph-only` | Present in Go's Module graph, but no actual import was found. |
| `declared-unused` | Declared in `go.mod`, but no actual use was found. |
| `production-import,test-import` | Used by both production and test code. |
| `production-import,test-import,transitive` | Has multiple usage relationships. |

`module-select` only lists candidates and reasons. Maintainers must still explicitly choose `module@version` values as the combine input.

If the root `go.mod` contains `replace` or `exclude`, this mode explicitly refuses to guess the effect of replaced sources or exclusion rules. If Go package analysis is incomplete, metadata is invalid, source verification fails or architecture analysis fails, the command exits with a nonzero status.

## Example

Pin and analyze the Azure SDK `azidentity` Module:

```bash
go2spec module-select --format json \
  github.com/Azure/azure-sdk-for-go/sdk/azidentity@v1.8.1
```

```json
Version: 2026-11-23 9ccbdd1
{
  "schema": 1,
  "project": {
    "path": "github.com/Azure/azure-sdk-for-go/sdk/azidentity",
    "requested_pin": "v1.8.1",
    "resolved_version": "v1.8.1"
  },
  "project_go_version": "1.18",
  "package_scope": [
    "./..."
  ],
  "architectures": [
    "amd64",
    "riscv64"
  ],
  "candidates": [
    {
      "path": "github.com/Azure/azure-sdk-for-go/sdk/azcore",
      "declared_requirement": "v1.17.0",
      "requirement_directness": "direct",
      "selected_version": "v1.17.0",
      "go_version": "1.18",
      "usage": [
        "production-import",
        "test-import"
      ],
      "architectures": [
        {
          "architecture": "amd64",
          "production_imports": [
            "github.com/Azure/azure-sdk-for-go/sdk/azcore",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/arm/runtime",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/policy",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/streaming"
          ],
          "test_imports": [
            "github.com/Azure/azure-sdk-for-go/sdk/azcore",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/log",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/policy",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
          ]
        },
        {
          "architecture": "riscv64",
          "production_imports": [
            "github.com/Azure/azure-sdk-for-go/sdk/azcore",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/arm/runtime",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/policy",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/streaming"
          ],
          "test_imports": [
            "github.com/Azure/azure-sdk-for-go/sdk/azcore",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/log",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/policy",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime",
            "github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
          ]
        }
      ]
    },

 ...
```

The JSON validation result showed that the project pin and the Go-resolved version were both `v1.8.1`, and reported **36 Module graph candidates**. The actual candidates belonging to the same `github.com/Azure/azure-sdk-for-go/sdk` import root include:

| Candidate Module | Go-selected version | Root `go.mod` requirement | Usage evidence |
|---|---:|---|---|
| `.../sdk/azcore` | `v1.17.0` | direct `v1.17.0` | Production and test imports on amd64 and riscv64 |
| `.../sdk/internal` | `v1.10.0` | direct `v1.10.0` | Production and test imports on amd64 and riscv64 |
| `.../sdk/azidentity/cache` | `v0.3.1` | direct `v0.3.1` | Test imports on amd64 and riscv64 |

The project root Module is the explicitly specified `.../sdk/azidentity@v1.8.1`. In this example, the maintainer selected the root Module and the three candidates above; other graph entries such as Microsoft Authentication Library and `golang.org/x/*` were not added as Sources and remain external RPM dependency candidates.

The existing explicit-Source workflow is described in the [pack guide](pack.en.md#select-separate-releases-for-multiple-modules-and-combine-them-into-one-rpm).
