# Root help terminal captures

These screenshots show the compiled CLI executing `gorazana --help` in a real
Xfce Terminal window on Linux, captured on 2026-11-30. Both include the full root
help, including Options, the ordered command groups, and Examples.

| Screenshot | Actual shell | Capture size |
| --- | --- | --- |
| `root-help-bash.png` | GNU Bash 5.2.37(1)-release, Linux x86-64 | 829 × 883 pixels |
| `root-help-powershell.png` | PowerShell 7.5.13, Linux x86-64 | 829 × 883 pixels |

The native terminal window used 116 columns and 61 rows. A short shell/version
header and prompt identify each shell. ANSI styling remained enabled. The native
computer-use screenshot API returned JPEG bytes; the saved PNG files preserve
the decoded screenshot pixels exactly, with no resizing, cropping, redrawing, or
replacement of terminal text. These are screenshots, not rendered transcripts.

The PowerShell capture demonstrates PowerShell on Linux. It is not a Windows
Terminal or Windows PowerShell capture.

## Build identity

The binary was built from the current integration working tree using Go 1.26.11:

```sh
/workspace/scratch/e7240456825b/toolchain/go/bin/go build \
  -o /workspace/scratch/e7240456825b/gorazana ./cmd/gorazana
```

The binary reports Gorazana CLI v0.6.0, core v0.6.0, and Goravel 1.18.0. Its build
metadata records base revision `71744cf46b1c51e19d4a65151375ab8c2dadda21` with
`vcs.modified=true`; the captures include the integration edits in that working
tree, including the `ui` command, `Test bench` section heading, and corrected package-upgrade description. The working tree contains the CLI integration through the screenshots commit; the local review-snapshot revision is not a remote release identity.

| Input | SHA-256 at capture |
| --- | --- |
| Compiled CLI binary | `55ced4bad0f37db4350f42a1b3c7be28adcb4589a95f12d2a0093c04171b43a3` |
| `cmd/gorazana/main.go` | `06201b7b7646406c8e7a09805c38aae12a2f59cab11e9d3290a10f0f558b69e0` |
| `cmd/gorazana/testdata/root-help.golden` | `1306941f68b4f88835ac24672b87e39dd87ca7c1a94cd8e5e081980770a5171a` |

The binary's plain root-help output matched the golden file byte for byte after
normalizing CRLF in the expected file. Both native shell executions visibly
returned to their prompts after displaying the help.

## PowerShell provenance

PowerShell was extracted into an isolated workspace directory from the official
[PowerShell 7.5.13 release](https://github.com/PowerShell/PowerShell/releases/tag/v7.5.13).
The `powershell-7.5.13-linux-x64.tar.gz` archive was verified before execution
against the release's SHA-256 digest:

```text
e9256bfc6ac98fcbec97270e8a986577a7346a587837cc80d30595eef3c2546b
```

No system-wide PowerShell installation was performed. The shell was started with
`pwsh -NoLogo -NoProfile`, then invoked the same `gorazana --help` binary as Bash.
