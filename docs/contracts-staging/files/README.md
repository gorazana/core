# files staging

The intended owner is the Gorazana `files` package. These files preserve the original core sources for the move.

## Step 5 registry and contract retirement

The following files are preserved byte for byte from Core source `d3d2ba86c61c22bc68693c14421bac8d8f5b7cd7`. They are design source, not compiled packages or forwarding APIs.

| Original core path | Staged source |
| --- | --- |
| `contracts/files.go` | [contracts/files.go.txt](contracts/files.go.txt) |

The complete original file is kept here to retain the removed registration declaration and its surrounding contract context. Runtime ports that remain in Core are retired only in their scheduled later step.
