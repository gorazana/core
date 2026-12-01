#!/usr/bin/env python3
"""Exercise the released, anonymous consumer path with isolated public caches.

The checkout supplies only this runner and the browser assertion fixture.
Every application dependency and the CLI itself come from public releases.
"""

import argparse
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import secrets
import shlex
import shutil
import signal
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request


CORE = "github.com/gorazana/core"
DEFENDER = "github.com/gorazana/defender"
TENANCY = "github.com/gorazana/tenancy"
GO_VERSION = "go1.26.11"
GORAVEL_VERSION = "v1.18.0"


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def utc_now():
    return datetime.now(timezone.utc).isoformat()


def clean_environment(work):
    # Preserve transport configuration for local diagnosis, not package or
    # Git credentials. HOME keeps its real meaning and is never reassigned.
    allowed = {"HOME", "PATH", "TMPDIR", "SSL_CERT_FILE", "SSL_CERT_DIR",
               "NODE_EXTRA_CA_CERTS", "GITHUB_ACTIONS"}
    proxies = {"http_proxy", "https_proxy", "no_proxy", "all_proxy"}
    env = {key: value for key, value in os.environ.items()
           if key in allowed or key.lower() in proxies}
    for name in ("bin", "gh", "gomodcache", "gocache", "gopath", "npm-cache", "browsers"):
        (work / name).mkdir()
    for name in ("npmrc", "npmrc-global"):
        (work / name).write_text("", encoding="utf-8")
    env.update({
        "PATH": str(work / "bin") + os.pathsep + env.get("PATH", os.defpath),
        "CI": "true", "NO_COLOR": "1", "APP_ENV": "local",
        "GOENV": "off", "GOWORK": "off", "GOTOOLCHAIN": "local",
        "GOPROXY": "https://proxy.golang.org,direct", "GOSUMDB": "sum.golang.org",
        "GOMAXPROCS": "2", "GOFLAGS": "-p=2",
        "GOPATH": str(work / "gopath"), "GOMODCACHE": str(work / "gomodcache"),
        "GOCACHE": str(work / "gocache"), "GOBIN": str(work / "bin"),
        "GH_CONFIG_DIR": str(work / "gh"), "GIT_CONFIG_GLOBAL": "/dev/null",
        "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_COUNT": "1",
        "GIT_CONFIG_KEY_0": "credential.helper", "GIT_CONFIG_VALUE_0": "",
        "GIT_TERMINAL_PROMPT": "0", "GCM_INTERACTIVE": "never",
        "npm_config_userconfig": str(work / "npmrc"),
        "npm_config_globalconfig": str(work / "npmrc-global"),
        "npm_config_cache": str(work / "npm-cache"),
        "npm_config_registry": "https://registry.npmjs.org/",
        "PLAYWRIGHT_BROWSERS_PATH": str(work / "browsers"),
        "DEBIAN_FRONTEND": "noninteractive",
    })
    return env


class Proof:
    def __init__(self, evidence):
        self.evidence = evidence
        self.secrets = []
        self.result = {"status": "running", "started": utc_now(), "commands": []}
        self.save()

    def redact(self, text):
        for secret in self.secrets:
            text = text.replace(secret, "<redacted>")
        return text

    def save(self):
        path = self.evidence / "public-install.json"
        temporary = path.with_suffix(".tmp")
        temporary.write_text(json.dumps(self.result, indent=2) + "\n", encoding="utf-8")
        temporary.replace(path)

    def run(self, label, *args, cwd, env, show=True, timeout=1800):
        args = list(map(str, args))
        print("+ " + shlex.join(args), flush=True)
        log = f"{len(self.result['commands']) + 1:02d}-{label}.log"
        record = {"command": args, "cwd": str(cwd), "started": utc_now(), "log": log}
        self.result["commands"].append(record)
        self.save()
        stdout = []
        started = time.monotonic()
        with (self.evidence / log).open("w", encoding="utf-8") as output:
            process = subprocess.Popen(args, cwd=cwd, env=env, stdin=subprocess.DEVNULL,
                                       stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                       text=True, start_new_session=True)
            lock = threading.Lock()

            def consume(stream, capture):
                for line in stream:
                    if capture:
                        stdout.append(line)
                    safe = self.redact(line)
                    with lock:
                        output.write(safe)
                        output.flush()
                        if show:
                            print(safe, end="", flush=True)
                stream.close()

            readers = [threading.Thread(target=consume, args=(process.stdout, True)),
                       threading.Thread(target=consume, args=(process.stderr, False))]
            for reader in readers:
                reader.start()
            try:
                process.wait(timeout=timeout)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
                record["timeout_seconds"] = timeout
            finally:
                for reader in readers:
                    reader.join()
        record.update({"returncode": process.returncode, "finished": utc_now(),
                       "seconds": round(time.monotonic() - started, 3)})
        self.save()
        check(process.returncode == 0,
              f"{label} failed with exit {process.returncode}; see {log}")
        return "".join(stdout)

    def modules(self, app, env, label):
        text = self.run(label, "go", "list", "-m", "-json", "all", cwd=app, env=env, show=False)
        decoder = json.JSONDecoder()
        modules = {}
        while text.strip():
            item, end = decoder.raw_decode(text.lstrip())
            text = text.lstrip()[end:]
            check(not item.get("Replace"), f"replacement selected for {item['Path']}")
            modules[item["Path"]] = item
        mod = json.loads(self.run(label + "-manifest", "go", "mod", "edit", "-json",
                                  cwd=app, env=env, show=False))
        check(not mod.get("Replace"), "application go.mod contains replacements")
        check(mod.get("Go") == "1.26.11", "application must declare Go 1.26.11")
        check(modules.get("github.com/goravel/framework", {}).get("Version") == GORAVEL_VERSION,
              "application did not resolve Goravel v1.18.0")
        for path, item in modules.items():
            if path.startswith("github.com/goravel/"):
                check(item.get("Version") == GORAVEL_VERSION, f"unexpected Goravel dependency: {path}")
        check(TENANCY not in modules, "Defender-only app selected Tenancy")
        return modules

    def release(self, module, version, cwd, env):
        check(re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", version), "expected a stable public release")
        name = module.rsplit("/", 1)[1]
        download = json.loads(self.run(name + "-download", "go", "mod", "download", "-json",
                                       module + "@" + version, cwd=cwd, env=env, show=False))
        check(download.get("Path") == module and download.get("Version") == version,
              "download metadata differs from the selected release")
        check(download.get("Sum") and download.get("GoModSum"), "missing Go module checksums")
        tag = "refs/tags/" + version
        lines = self.run(name + "-tag", "git", "ls-remote", "--tags", "https://" + module + ".git",
                         tag, tag + "^{}", cwd=cwd, env=env, show=False).splitlines()
        refs = {ref: sha for sha, ref in map(str.split, lines)}
        sha = refs.get(tag + "^{}", refs.get(tag, ""))
        check(re.fullmatch(r"[0-9a-f]{40}", sha), "public release tag has no complete commit SHA")
        origin = download.get("Origin", {}).get("Hash")
        check(not origin or origin == sha, "public tag and Go module origin disagree")
        return {"module": module, "version": version, "sha": sha,
                "sum": download["Sum"], "go_mod_sum": download["GoModSum"]}

    def signin(self, checkout, app, work, env):
        email, password = "public-consumer@example.test", secrets.token_urlsafe(32)
        self.secrets.append(password)
        if env.get("GITHUB_ACTIONS") == "true":
            print("::add-mask::" + password, flush=True)
        self.run("seed", "go", "run", ".", "artisan", "db:seed", cwd=app,
                 env={**env, "AUTH_SEED_EMAIL": email, "AUTH_SEED_PASSWORD": password,
                      "AUTH_SEED_NAME": "Public consumer proof"})
        self.run("browser-install", "npx", "--no-install", "playwright", "install", "--with-deps",
                 "chromium", cwd=app, env=env)
        binary = work / "public-consumer-server"
        self.run("server-build", "go", "build", "-o", binary, ".", cwd=app, env=env)
        with socket.socket() as reservation:
            reservation.bind(("127.0.0.1", 0))
            port = reservation.getsockname()[1]
        base = f"http://127.0.0.1:{port}"
        log = self.evidence / "server.log"
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with log.open("wb") as output:
            server = subprocess.Popen([str(binary)], cwd=app, stdout=output, stderr=subprocess.STDOUT,
                                      env={**env, "APP_HOST": "127.0.0.1", "APP_PORT": str(port),
                                           "APP_URL": base}, start_new_session=True)
            try:
                deadline = time.monotonic() + 120
                while time.monotonic() < deadline:
                    check(server.poll() is None, "application exited before serving /login")
                    try:
                        with opener.open(base + "/login", timeout=3) as response:
                            if response.status == 200:
                                break
                    except (urllib.error.URLError, TimeoutError, ConnectionError):
                        pass
                    time.sleep(0.25)
                else:
                    raise RuntimeError("application did not serve /login within 120 seconds")
                browser = self.run("browser-signin", "node", checkout / "testbench/login-smoke.mjs",
                                   cwd=app, env={**env, "TESTBENCH_APP": str(app), "TESTBENCH_URL": base,
                                                "TESTBENCH_EMAIL": email, "TESTBENCH_PASSWORD": password})
                self.result["browser"] = json.loads(browser)
                self.result["browser"]["verified_identity"] = email
            finally:
                if server.poll() is None:
                    os.killpg(server.pid, signal.SIGTERM)
                    try:
                        server.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        os.killpg(server.pid, signal.SIGKILL)
                        server.wait()
                output.flush()
                log.write_text(self.redact(log.read_text(encoding="utf-8", errors="replace")), encoding="utf-8")

    def verify(self, checkout, work):
        env = clean_environment(work)
        forbidden = ("GOPRIVATE", "GONOPROXY", "GONOSUMDB", "GH_TOKEN", "GITHUB_TOKEN",
                     "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN", "GORAZANA_TESTBENCH", "FAKEAUTH_TEST_ONLY")
        check(not any(key in env for key in forbidden), "proof environment contains private access or fixture overrides")
        go_executable = shutil.which("go", path=env["PATH"])
        check(go_executable, "Go is not available on the child process PATH")
        go_version = self.run("go-version", "go", "version", cwd=work, env=env).strip()
        check(go_version.startswith("go version " + GO_VERSION + " "), "child process PATH does not select Go 1.26.11")
        go_env = json.loads(self.run("go-environment", "go", "env", "-json", "GOVERSION", "GOENV", "GOWORK",
                                    "GOTOOLCHAIN", "GOPRIVATE", "GONOPROXY", "GONOSUMDB", "GOPROXY", "GOSUMDB",
                                    cwd=work, env=env, show=False))
        check(go_env["GOVERSION"] == GO_VERSION, "public proof requires Go 1.26.11")
        # With GOENV=off, Go reports no configuration-file path, not "off".
        check(env["GOENV"] == "off" and go_env["GOENV"] == "" and go_env["GOWORK"] == "off",
              "Go configuration is not isolated")
        check(all(go_env[key] == "" for key in ("GOPRIVATE", "GONOPROXY", "GONOSUMDB")), "private module overrides remain")
        node = self.run("node-version", "node", "--version", cwd=work, env=env).strip()
        check(node.startswith("v22."), "public proof requires Node 22")
        helpers = self.run("git-credentials", "git", "config", "--get-all", "credential.helper",
                           cwd=work, env=env, show=False)
        check(not helpers.strip(), "a Git credential helper is active")
        self.result["environment"] = {**go_env, "GOENV_environment": env["GOENV"], "go_executable": go_executable,
                                      "go_version_output": go_version, "node": node, "credential_helpers": [],
                                      "tokens_present": False, "private_variables_set": False}

        # tygo is a documented prerequisite, installed with separate caches so
        # the consumer command starts with empty module and build caches.
        tool_env = {**env, "GOPATH": str(work / "tools-gopath"),
                    "GOMODCACHE": str(work / "tools-modules"), "GOCACHE": str(work / "tools-build")}
        self.run("type-generator", "go", "install", "github.com/gzuidhof/tygo@v0.2.21", cwd=work, env=tool_env)
        check(not any((work / "gomodcache").iterdir()) and not any((work / "gocache").iterdir()),
              "consumer Go caches were populated before the install command")
        self.result["environment"]["consumer_caches_initially_empty"] = True
        self.save()

        try:
            self.run("create-app", "go", "run", CORE + "/cmd/gorazana@latest", "new", "myapp", cwd=work, env=env)
        except Exception:
            # A failed initializer may remove its app. Its cold-cache download
            # line still identifies the exact released CLI that was exercised.
            log = (self.evidence / self.result["commands"][-1]["log"]).read_text(encoding="utf-8")
            versions = set(re.findall(r"^go: downloading github\.com/gorazana/core (v\S+)$", log, re.MULTILINE))
            if len(versions) == 1:
                try:
                    self.result["core"] = self.release(CORE, versions.pop(), work, env)
                except Exception as error:
                    self.result["release_metadata_error"] = self.redact(str(error))
            raise
        app = work / "myapp"
        for line in (app / ".env").read_text(encoding="utf-8").splitlines():
            if line.startswith("APP_KEY="):
                key = line.split("=", 1)[1].strip().strip("\"'")
                if key:
                    self.secrets.append(key)
        modules = self.modules(app, env, "bare-modules")
        core_version = modules[CORE]["Version"]
        self.result["core"] = self.release(CORE, core_version, app, env)
        self.save()
        self.run("install-cli", "go", "install", CORE + "/cmd/gorazana@" + core_version, cwd=work, env=env)
        cli = work / "bin/gorazana"
        check(shutil.which("gorazana", path=env["PATH"]) == str(cli), "the released CLI is not first on PATH")
        self.result["cli_build"] = self.run("cli-build", "go", "version", "-m", cli, cwd=work, env=env, show=False)
        check("\tmod\t" + CORE + "\t" + core_version + "\t" in self.result["cli_build"],
              "installed CLI differs from the release that created the application")
        self.run("add-defender", "gorazana", "add", "defender", cwd=app, env=env)
        modules = self.modules(app, env, "defender-modules")
        check(modules[CORE]["Version"] == core_version, "adding Defender changed the selected Core release")
        check(DEFENDER in modules, "Defender was not installed")
        self.result["defender"] = self.release(DEFENDER, modules[DEFENDER]["Version"], app, env)
        lock = json.loads((app / "modules.lock.json").read_text(encoding="utf-8"))
        check(set(lock.get("modules", {})) == {"access"}, "application must contain Defender alone")
        imports = self.run("application-imports", "go", "list", "-deps", ".", cwd=app, env=env, show=False).splitlines()
        check(not any(path == TENANCY or path.startswith(TENANCY + "/") for path in imports), "application imports Tenancy")
        check("core/testbench/standins" not in (app / "bootstrap/modules.go").read_text(encoding="utf-8"),
              "application contains testbench stand-ins")
        check(not (app / ".gorazana-testbench").exists(), "consumer app is marked as a testbench")
        self.run("module-verification", "go", "mod", "verify", cwd=app, env=env)
        self.result.update({"replacements": [], "tenancy_selected": False, "tenancy_imported": False,
                            "module_keys": sorted(lock["modules"]), "goravel": GORAVEL_VERSION})
        for source, destination in (("go.mod", "app-go.mod"), ("go.sum", "app-go.sum"),
                                    ("modules.lock.json", "modules.lock.json")):
            shutil.copyfile(app / source, self.evidence / destination)
        self.save()
        self.signin(checkout, app, work, env)
        self.result.update({"status": "passed", "finished": utc_now()})
        self.save()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--evidence-dir", type=Path, required=True)
    args = parser.parse_args()
    evidence = args.evidence_dir.resolve()
    evidence.mkdir(parents=True, exist_ok=False)
    proof = Proof(evidence)
    checkout = Path(__file__).resolve().parents[2]
    try:
        with tempfile.TemporaryDirectory(prefix="gorazana-public-install-") as directory:
            proof.verify(checkout, Path(directory))
    except Exception as error:
        proof.result.update({"status": "failed", "finished": utc_now(), "error": proof.redact(str(error))})
        proof.save()
        print("FAIL anonymous public installation: " + proof.redact(str(error)), file=sys.stderr)
        print("Evidence: " + str(evidence), file=sys.stderr)
        return 1
    print("PASS anonymous public installation, Defender sign-in and authenticated /api/me without Tenancy")
    print("Evidence: " + str(evidence))
    return 0


if __name__ == "__main__":
    sys.exit(main())
