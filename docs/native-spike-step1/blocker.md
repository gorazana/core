# Native display readiness blocker

Observed during post-tag provisioning on 2026-11-30 for core `v0.2.0` at `43ef75145bcf198e9592e9b4ecafb1871d5600bf`.

## Direct host capability probe

Creating and closing sockets, without binding or sending data:

```python
socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
```

Result outside Bubblewrap:

```text
HOST socket AF_UNIX FAIL [Errno 1] Operation not permitted
HOST socket AF_INET PASS
HOST socket AF_INET6 PASS
NoNewPrivs: 1
Seccomp: 2
```

The same AF_UNIX error was observed inside the isolated Bubblewrap environment. The restriction is therefore not caused by a missing package or the `/usr` overlay. These observations identify the restricted capability; they do not identify the specific supervisor/filter implementation.

## Xvfb failure

Xvfb ran with `-nolisten tcp`, authentication enabled, a writable task-owned `/tmp`, and all required shared libraries present. It exited 1:

```text
_XSERVTransSocketOpenCOTSServer: Unable to open socket for local
_XSERVTransMakeAllCOTSServerListeners: failed to open listener for local
_XSERVTransSocketOpenCOTSServer: Unable to open socket for unix
_XSERVTransMakeAllCOTSServerListeners: failed to open listener for unix
Fatal server error:
Cannot establish any listening sockets
```

Ptrace diagnostics were also prohibited (`PTRACE_TRACEME: Operation not permitted`). No attempt was made to change or bypass the environment's restrictions. WebKit sandboxing was not disabled.

## Independent device-mount correction

The read-only root bind initially made `/dev/null` and `/dev/urandom` inaccessible. The launcher now supplies Bubblewrap's private minimal `/dev`. Both device opens pass, and the exact Go compiler reports `go1.26.11 linux/amd64` with empty stderr. This correction does not remove the independently observed AF_UNIX restriction.

## Current result

- Dependency verification and extraction: PASS, all 488 archives.
- Exact SDK read-only mount, Go version, GTK4/WebKit6 metadata, shared libraries, C headers/linking, nested user namespace, PostgreSQL binary and schema compilation: PASS.
- Native display startup: BLOCKED by AF_UNIX denial.
- XTEST input/capture and actual Wails application: NOT RUN after the display failure.

See `preflight-results.json`, `xvfb-preflight.log`, `private-device-results.json`, and `provisioned.json` for the retained local evidence.
