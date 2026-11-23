# Signed openRuyi repository snapshot validation

Validation date: 2026-11-03

This record documents `repo-query` behavior on the maintainer's branch at that time. The queries used an already trusted openRuyi OBS keyring and required signature verification. They did not read the development host's rpmdb. This is historical evidence, not a claim about the current repository snapshot or an official release.

## Results

| Repository / architecture | repomd revision | repomd SHA256 | Signature | `go(aead.dev/mem)>=0:0.2.0` | `go(example.test/missing)` |
|---|---:|---|---|---|---|
| openruyi / x86_64 | `1793671566` | `75d3a28364e1e132388cdad10f0347ed71247c773a7885295df5abb482594f60` | verified | satisfied | missing |
| openruyi / riscv64 | `1793673044` | `535da625f8289c06b34374ec2c228f4f971aa84ddb10fdb0e9511eceac032f5f` | verified | satisfied | missing |

Both signatures were verified with fingerprint `51101B1408F35F75BE9C12807447DA4C8D2E5D3A`. The `go(aead.dev/mem)` EQ Provide declared version `0.2.0` without an RPM Release, so the query intentionally omitted a Release. The x86_64 provider was `go-aead-dev-mem.noarch`, package EVR `0:0.2.0-3.28.or`; the riscv64 provider had EVR `0:0.2.0-3.19.or`. No exact provider for `go(example.test/missing)` was found in either selected snapshot.

The complete primary metadata checksum/size, package count, signature state and dependency/provider results are preserved in the [x86_64 JSON](repo-query-openruyi-2026-11-03-x86_64.json) and [riscv64 JSON](repo-query-openruyi-2026-11-03-riscv64.json) reports. Their SHA256 digests are:

- x86_64: `f47547654107d954c5a5c8a78c8615f2d7a221a20c9924a37056d9914e50667c`
- riscv64: `ec50602280135a4d52b821b0ff93e6afb5e1de0d618edf5aa04fe31ea8aa766b`

These results establish only the exact Provides and RPM EVR diagnostics in those dated metadata snapshots. They do not establish Go API compatibility or solve the complete dependency closure. For a current result, rerun the documented query against the intended repository snapshot.
