# AGENTS.md：用 go2spec 打 Go 包

这份文件写给要用 go2spec 实际打包的 agent。目标是：给定一个 Go 项目，生成 spec，把仓库里缺的依赖一层层补齐，最后在 OBS 上两个架构都构建通过。特别地，这份 AGENTS.md 为给 openRuyi 仓库贡献设计。

涉及两个仓库：

- **go2spec**（本仓库）：只用来生成 spec，不放 spec。
- **openRuyi spec 仓库**（`openRuyi-Project/openRuyi` 的 checkout）：spec 放在 `SPECS/<Name>/<Name>.spec`。先读它的 `AGENTS.md`，那里的规则优先。

不知道 spec 仓库 checkout 在哪、用哪个 OBS 项目时，先问用户。

## 0. 准备

```bash
cd <go2spec>
go build -o /tmp/go2spec .     # 每次从当前源码构建，不要用 PATH 里的旧版本
G=/tmp/go2spec
KEY=<openRuyi OBS 公钥，例如 RPM-GPG-KEY-openruyi-obs.gpg>
```

`module-select` 和 `repo-query` 的结果在 stdout，版本横幅和日志在 stderr，重定向 JSON 时不要加 `2>&1`。

## 1. 从头打包一个项目

### 1.1 先看仓库里有没有

```bash
grep -rl 'go_import_path  <module path>$' <spec 仓库>/SPECS/
$G repo-query --distro openruyi --repository https://repo.build.openruyi.cn/openruyi/x86_64/ \
  --arch x86_64 --gpg-keyring "$KEY" --require-signature 'go(<module path>)'
```

已经有了就是更新，不是新建。版本只能升不能降；消费者 pin 了更低的版本也不降级已有包。

### 1.2 单 Module 还是多 Module

- 普通项目（一个 `go.mod`）：`$G pack <module path>`，默认取最新 tag，`-git_revision vX.Y.Z` 指定版本。
- 一个仓库里有多个独立发版的 Module（Azure SDK、AWS SDK、OpenTelemetry、Kubernetes 这类），并且要一起交付：先 `module-select`，再 `pack -combine`。

### 1.3 多 Module：选 Module

```bash
$G module-select --format json <module>@<version> > ms.json
jq -r '.candidates[] | [.path, .selected_version, (.usage|join(","))] | @tsv' ms.json
```

- 根项目自己不在候选里，要手动加上。
- 只选和根项目同一个 import root 的 Module（`-combine` 也只接受这些）。别的候选是外部依赖，由别的包提供。
- `graph-only`、`declared-unused` 一般不选。`test-import` 的同仓库 Module 选不选都行，但选了它，它自己的依赖也会进 spec。
- 分析失败（缺 `go.sum`、有 `replace`/`exclude`）就停下告诉用户，不要改被分析项目的 `go.mod`/`go.sum`。

```bash
$G pack -combine <共同 import root> -url <项目主页> \
  -package_name <Name> -package_version <YYYYMMDD> \
  <module@version> <module@version> ...
```

### 1.4 生成后必须手改的地方

`pack` 只是初稿，放进 spec 仓库前逐项检查：

- `Summary`、`License`、`%description` 是否是 `TODO`。description 常常是 README 原文，带徽章链接和图片，要改成一两句正常的话。
- `#!RemoteAsset` 后面有没有 `sha256:`。下载失败时只有一个空的 `#!RemoteAsset`，在 spec 仓库里用 `scripts/remoteassetify.py SPECS/<Name>/<Name>.spec | git apply` 补上。hash 和以前不一样时先查原因，不要直接换。
- `Requires` 里不应该有只在测试里用到的包（`testify`、`ginkgo`、`gomega` 这类通常只在 `BuildRequires`）。
- 多 Module spec：`#!RemoteAsset` 在对应 `SourceN` 的上一行；`go_submodules` 里每个 Module 的版本对得上；`Version` 是日期，不是某个 Module 的版本。
- openRuyi 的 Go 规则：`BuildSystem: golangmodules` 要有 `BuildRequires: go` 和 `go-rpm-macros`；要跳过测试用 `%define go_test_exclude`，上面写注释说明原因；`%files` 里 `%doc` 在 `%license` 前。

放进 `SPECS/<Name>/<Name>.spec`，目录里只放 spec 和需要的 patch。`pack` 生成的 `.orig.tar.*` 不要提交。

## 2. 递归补 missing

```bash
for arch in x86_64 riscv64; do
  $G repo-query --distro openruyi --repository https://repo.build.openruyi.cn/openruyi/$arch/ \
    --arch $arch --gpg-keyring "$KEY" --require-signature \
    --spec SPECS/<Name>/<Name>.spec --format json > rq-$arch.json
done
jq -r '.dependencies[] | select(.status != "satisfied" and .status != "present-no-version-requirement") | [.status, .scope, .capability] | @tsv' rq-*.json | sort -u
```

退出码 0 不代表依赖都齐，要看每一条的 `status`。

对每条 `missing` 的 `go(X)`：

1. **找出 X 属于哪个 Module。** 在 `module-select` 的结果里找 path 是 X 前缀的最长候选；没有现成结果就对上一层项目跑一次 `module-select`。
2. **查这个 Module 在不在仓库里**：grep spec 仓库的 `go_import_path`，并 `repo-query 'go(<module path>)'`。
3. **按下表处理：**

| 情况 | 例子 | 做法 |
|---|---|---|
| Module 没有包 | `go(github.com/redis/go-redis/v9)` | 回到第 1 步给它打包，加入待办队列 |
| 包存在，但只 Provides 根路径 | 要 `go(golang.org/x/crypto/pkcs12)`，仓库只有 `go(golang.org/x/crypto) = 0.57.0` | 不新建包。这是旧宏的问题，依赖包用 `go-rpm-macros >= 0.3` 重新构建后会有子路径。在用 0.3 宏的 OBS 项目里重建这个包来验证 |
| 包存在但版本不够（显式 `--require` 时出现 `version-insufficient`） | | 更新已有的 spec，不要新建同名包 |
| `multiple-providers` / `unknown` | | 看 `reason`，搞清楚再继续，不要随便挑一个 |

4. **新打的包也要跑 repo-query**，它的 missing 继续进队列。用一个文件记下已经处理过的 Module，避免重复和死循环。
5. 依赖成环时，通常是测试依赖引起的（A 的测试要 B，B 又要 A）。停下来告诉用户，常见做法是先用 `go_test_exclude` 去掉相关测试打一个包，等另一边进仓库后再恢复。不要自己用 `--nocheck` 绕过。

全部处理完后，按依赖顺序（叶子在前）列出所有新包和要更新的包，交给用户确认。

## 3. 验证

### 3.1 本地

在 spec 仓库里：

```bash
pre-commit run --files SPECS/<Name>/<Name>.spec
git diff --check
```

每个新包都跑一遍 1.4 的检查和第 2 步的 repo-query。

### 3.2 OBS 构建

**往 OBS 上传之前先问用户。**用户的个人项目，不要动 `openruyi` 主项目。

项目 meta 照着这个写（两个架构都要，`rebuild`/`block` 用 `local`）：

```xml
<project name="home:<user>:<subproject>">
  <title/><description/>
  <person userid="<user>" role="maintainer"/>
  <repository name="riscv64" rebuild="local" block="local">
    <path project="openruyi" repository="riscv64"/>
    <arch>riscv64</arch>
  </repository>
  <repository name="amd64" rebuild="local" block="local">
    <path project="openruyi" repository="x86_64"/>
    <arch>x86_64</arch>
  </repository>
</project>
```

多 Module 的 spec 要求 `go-rpm-macros >= 0.3`。官方仓库没有时，项目要能拿到 0.3 的宏（例如 path 指向已有 0.3 宏的项目），问用户用哪个。

每个包上传 spec 和一个 `_service`：

```bash
P=home:<user>:<subproject>; N=<Name>
osc meta pkg -F - $P $N <<EOF
<package name="$N" project="$P"><title/><description/></package>
EOF
osc co -o obs/$N $P $N
cp SPECS/$N/$N.spec obs/$N/
cat > obs/$N/_service <<'EOF'
<services>
  <service name="download_assets" mode="trylocal"></service>
</services>
EOF
(cd obs/$N && osc add $N.spec _service && osc ci -m "Add $N")
```

叶子包先传。等结果：

```bash
osc results $P $N          # 等到两个架构都不是 scheduled/building
osc buildlog $P $N amd64 x86_64 | tail -50
osc buildlog $P $N riscv64 riscv64 | tail -50
```

- `succeeded`：继续 3.3。
- `unresolvable`：`osc results` 会写缺什么，回到第 2 步。
- `failed`：看 buildlog 找原因，修 spec 后重新上传。不要用 `--nocheck`、`--nodeps` 或删测试来凑成功；要跳过的测试必须用 `go_test_exclude` 加注释说明。
- source service 报 hash 不对：查清楚来源再改。

不要用 `--lastsucceeded` 的旧日志当这次的结果。

### 3.3 检查产物

```bash
mkdir -p rpms/x86_64 rpms/riscv64
osc getbinaries -d rpms/x86_64 $P $N amd64 x86_64
osc getbinaries -d rpms/riscv64 $P $N riscv64 riscv64
rpm -qp --provides rpms/x86_64/$N-*.noarch.rpm | grep '^go('
rpm -qp --requires rpms/x86_64/$N-*.noarch.rpm | grep '^go('
```

- `go(...)` Provides 的版本是 Module 版本（多 Module 包里每个 Module 各自的版本），不是日期。
- 没有出现只给测试、命令、example 用的 capability。
- buildlog 里 `%check` 真的跑了，测试是 PASS。

## 4. 交给用户

- 在 spec 仓库里从 `upstream/main` 开新分支，一个包一个 commit，标题照仓库习惯写 `SPECS: Add <Name>.` 或 `SPECS: <Name>: Update to <version>`。
- commit 只在用户要求时做；`Signed-off-by` 由用户自己加。不要 push 到 openRuyi 主仓库，也不要开 PR。
- 最后汇报：新包列表（依赖顺序）、每个包两个架构的 OBS 结果和链接、还没解决的 missing、用 `go_test_exclude` 跳过的测试和原因。没做的步骤写"没做"，不要写成通过。
