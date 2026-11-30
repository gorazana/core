# Native source and headless evidence

This branch preserves the complete tested Native Git repository and evidence
while publication to `gorazana/native` is awaiting repository access. It is
separate from [Core PR #1](https://github.com/gorazana/core/pull/1).

| Source | SHA |
| --- | --- |
| Native local `main` | `d60f73e1e29128600e76290373712e1657dac91d` |
| Native tree | `acae4612cad704f6f4495284851b7ebb868ace60` |
| Core Native PR head | `047249fc6ca24a48a99f93f7ca71b93f7a5bc933` |

The Native bundle contains the entire Git history and `main` reference, with
no prerequisites. It includes the implementation, pinned dependencies, CI,
sync design, reproducible fixtures, and `docs/verification` reports/logs.
Its SHA-256 is `dea8515f5c947c07a26c17c6874ab3aa795e0dbf9bcf945789f8f384ed8d66bf`.

## Restore the exact source

From this directory in a checkout of the evidence branch:

```sh
git bundle verify native-source.bundle
git clone native-source.bundle native
git -C native rev-parse HEAD
```

The resulting SHA must equal `d60f73e1e29128600e76290373712e1657dac91d`. Once the requested private repository
exists and the publisher has write access, the prepared source can be pushed:

```sh
git -C native remote set-url origin git@github.com:gorazana/native.git
git -C native push -u origin main
```

## Publication status

The authorized creation attempt using `GORAZANA_CI_TOKEN` received GitHub
HTTP 403. The token was present. The connected owner browser was unavailable.
This archive is not a claim that `gorazana/native` main was pushed.

Local gates are the owner's release gate. No hosted CI success is claimed.
The owner's deferred native-window tests are listed in Native's
`docs/headless-verification.md` and the evidence report alongside this file.
