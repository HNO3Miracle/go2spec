# Module 筛选辅助

[![English](https://img.shields.io/badge/docs-English-blue)](../en/module-select.en.md)

在 openRuyi 目前的 go rpm 包打包体系中，采取的策略是**各个 module 使用自己选定的正式版本和对应源码，最后组合到一个 RPM。**在打包多 module 包过程中，需要进行大量的 module 选择。

`module-select` 用于**根据指定 Go 项目辅助选择 Module**，报告**候选依赖 Module**、版本和依据。

## 用法

```bash
go2spec module-select [--package import/path]... [--format text|json] module@canonical-version-or-full-commit-sha
```

示例：

```bash
# 默认分析固定 Module 中的 ./...
go2spec module-select --format text github.com/Azure/azure-sdk-for-go/sdk/azidentity@v1.8.1

# 限定为固定 Module 中的精确 package import path
go2spec module-select \
  --package github.com/Azure/azure-sdk-for-go/sdk/azidentity \
  --format json \
  github.com/Azure/azure-sdk-for-go/sdk/azidentity@v1.8.1
```

项目 pin 必须是 canonical Go Module 版本或完整的 40 位 commit SHA。拒绝 `latest`、branch、未固定 tag、短 hash 和非 canonical 版本。

`--package` 可重复指定，每项必须是项目 Module 内的精确 import path；拒绝 pattern、仓库目录和 Module 外部路径。不传时，分析固定 Module 中的 `./...`。

## 结果含义

每个候选报告包括：

- 根 `go.mod` 中声明的最低版本，以及 `direct`、`indirect` 或未在根文件声明的状态；
- Go Module graph 中 MVS 选定的版本。若高于根 `go.mod` 中的最低版本，会同时显示两者；
- 实际 package import path，按目标架构分别列出；
- 用途标签：`production-import`、`test-import`、`transitive`、`declared-unused` 或 `graph-only`；
- 依赖 Module 声明的最低 Go 版本（如果有 `go` 指令）；
- Go 报告的所选 Module 版本撤回原因（如果有）。

命令保留请求中固定的项目版本，不会自行选择其他版本。依赖图查询会要求 Go 返回撤回信息（`go list -m -json -retracted all`）。package 分析使用 `-mod=readonly`：不会向解压的 `go.mod` 自动补入缺失依赖；若代码导入的 Module 不在固定依赖图中，命令会报错。固定项目还必须包含所需的 `go.sum` 条目；即使 `go.mod` 已声明依赖，缺失 checksum 也可能导致分析失败。

特别是，`graph-only` 只说明 Module 出现在解析图里，没有观察到实际 package import；`declared-unused` 表示根 `go.mod` 有声明但扫描中没有实际 import 证据。

| 标签                                       | 含义                                           |
| ------------------------------------------ | ---------------------------------------------- |
| `production-import`                        | 生产代码直接导入                               |
| `test-import`                              | 测试代码直接导入                               |
| `transitive`                               | 被其他依赖间接导入                             |
| `graph-only`                               | 出现在 Go module graph，但没有被扫描到实际导入 |
| `declared-unused`                          | 在 go.mod 声明了，但没有发现实际使用           |
| `production-import,test-import`            | 生产和测试代码都使用                           |
| `production-import,test-import,transitive` | 同时具有多种关系                               |

`module-select` 只列出候选和理由。维护者审阅报告后，仍需显式选择 `module@version` 作为 combine 输入。

若根 `go.mod` 含 `replace` 或 `exclude`，该模式明确拒绝，不猜测被替换源码或排除规则的效果。Go package 分析不完整、metadata 不合法、来源验证失败或架构分析失败时，命令以非零状态退出。

## 示例

固定 Azure SDK `azidentity` Module 版本并分析：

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





JSON 校验结果中，根项目 pin 与 Go 解析版本均为 `v1.8.1`，共报告 **36 个 module graph 候选**。与打包目标同属 `github.com/Azure/azure-sdk-for-go/sdk` 的实际候选包括：

| 候选 Module | Go 选定版本 | 根 `go.mod` 要求 | 使用证据 |
|---|---:|---|---|
| `.../sdk/azcore` | `v1.17.0` | direct `v1.17.0` | amd64、riscv64 上均有生产和测试 imports |
| `.../sdk/internal` | `v1.10.0` | direct `v1.10.0` | amd64、riscv64 上均有生产和测试 imports |
| `.../sdk/azidentity/cache` | `v0.3.1` | direct `v0.3.1` | amd64、riscv64 上均为测试 import |

项目根 Module 是明确指定的 `.../sdk/azidentity@v1.8.1`。示例中由维护者选择根 Module 和上面三个同 root 候选；Microsoft Authentication Library、`golang.org/x/*` 等其他 graph 项未加入 Sources，而作为外部 RPM 依赖候选保留。



现有显式 Source 工作流见 [pack 文档](pack.zh.md#多个-module-分别选版本-合成一个-rpm)。
