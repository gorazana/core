#!/usr/bin/env python3
"""Verify independent app/package compositions against explicitly selected sources.

Run one scenario per CI job. All applications, binaries and databases belong
to this process's temporary directory; companion sources remain read-only.
"""
import argparse
import json
import os
from pathlib import Path
import secrets
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


def run(*args, cwd, env, capture=False):
    print("+", " ".join(map(str, args)), flush=True)
    result = subprocess.run(list(map(str, args)), cwd=cwd, env=env, text=True,
                            stdout=subprocess.PIPE if capture else None)
    if result.returncode and capture:
        print(result.stdout, file=sys.stderr)
    result.check_returncode()
    return result.stdout


def check(test, message):
    if not test:
        raise RuntimeError(message)


def module_graph(app, env):
    return set(run("go", "list", "-m", "-f", "{{.Path}}", "all", cwd=app, env=env, capture=True).splitlines())


def prohibit_module(app, env, module):
    check(module not in module_graph(app, env), f"unexpected selected module {module}")
    imports = run("go", "list", "-deps", ".", cwd=app, env=env, capture=True).splitlines()
    check(not any(path == module or path.startswith(module + "/") for path in imports),
          f"unexpected imported package from {module}")


def fixture(app):
    return json.loads((app / ".gorazana-testbench-standins.json").read_text())


def generated(core, companions, work, cli, env):
    packages = {}
    for name, storage in (("invoices", "plain"), ("projects", "tenant")):
        options = [] if storage == "plain" else ["--storage", storage]
        run(cli, "new-package", name, "--group", "records", *options, cwd=work, env=env)
        package = packages[storage] = work / name
        manifest = json.loads((package / "module.json").read_text())
        check(manifest["requires"]["modules"] == [], "generated package hard-wires a provider")
        check(bool(manifest["tables"]["tenant"]) == (storage == "tenant"), "wrong storage realm")
        # Use the author's normal nested bench. This also exercises test
        # discovery when the application is inside the linked checkout.
        run(cli, "testbench", "init", "--core", core, cwd=package, env=env)
        run(cli, "testbench", "add", ".", cwd=package, env=env)
        app = package / ".testbench/app"
        cfg = fixture(app)
        check("security.current_identity" in cfg["bindings"], "missing standalone identity")
        check(("tenancy.database" in cfg["bindings"]) == (storage == "tenant"), "unexpected tenant provider")
        check(set(cfg["permissions"]) == set(manifest["permissions"]), "fixture grants differ from package")
        graph = module_graph(app, env)
        check(not {"github.com/gorazana/defender", "github.com/gorazana/tenancy"} & graph,
              "standalone package selected a concrete provider")
        run(cli, "testbench", "test", ".", cwd=package, env=env)

    plain, tenant = packages["plain"], packages["tenant"]
    app = tenant / ".testbench/app"
    run(cli, "testbench", "add", plain, cwd=tenant, env=env)
    check(fixture(app)["tenantRoutes"] == ["/projects"], "plain page entered the tenant realm")
    # Both real HTTP feature tests must boot the *same* mixed composition.
    for package in (plain, tenant):
        run(cli, "testbench", "test", package, cwd=tenant, env=env)
    run(cli, "testbench", "add", companions["defender"], companions["tenancy"], cwd=tenant, env=env)
    check(not (app / ".gorazana-testbench-standins.json").exists(), "real providers left a fixture configuration")
    bootstrap = (app / "bootstrap/modules.go").read_text()
    check("core/testbench/standins" not in bootstrap, "real providers left the fixture active")
    for name in ("defender", "tenancy"):
        check("github.com/gorazana/" + name in bootstrap, f"{name} was not composed")
    run(cli, "testbench", "test", plain, cwd=tenant, env=env)
    print("Verified plain and tenant packages independently, both HTTP pages on one mixed bench, and complete real-provider replacement.")


def defender_signin(core, companions, work, cli, env):
    app = work / "landlord"
    run(cli, "new", app, "--core", core, cwd=work, env=env)
    run("go", "mod", "edit", "-replace=github.com/gorazana/defender=" + str(companions["defender"]), cwd=app, env=env)
    run(cli, "add", "defender@v0.0.0", cwd=app, env=env)
    lock = json.loads((app / "modules.lock.json").read_text())
    check(set(lock["modules"]) == {"access"}, "landlord app must contain Defender alone")
    prohibit_module(app, env, "github.com/gorazana/tenancy")
    check("core/testbench/standins" not in (app / "bootstrap/modules.go").read_text(), "app includes bench fixtures")
    email, password = "landlord@example.test", secrets.token_urlsafe(32)
    if env.get("GITHUB_ACTIONS") == "true":
        print("::add-mask::" + password, flush=True)
    run("go", "run", ".", "artisan", "db:seed", cwd=app,
        env={**env, "AUTH_SEED_EMAIL": email, "AUTH_SEED_PASSWORD": password})
    if env.get("TESTBENCH_CHROMIUM_EXECUTABLE"):
        browser = Path(env["TESTBENCH_CHROMIUM_EXECUTABLE"])
        check(browser.is_absolute() and browser.is_file() and os.access(browser, os.X_OK),
              "TESTBENCH_CHROMIUM_EXECUTABLE must name an installed browser")
    else:
        run("npx", "--no-install", "playwright", "install", "--with-deps", "chromium", cwd=app, env=env)
    binary = work / "landlord-server"
    run("go", "build", "-o", binary, ".", cwd=app, env=env)
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        port = reservation.getsockname()[1]
    base = f"http://127.0.0.1:{port}"
    server = subprocess.Popen([str(binary)], cwd=app, env={**env, "APP_HOST": "127.0.0.1", "APP_PORT": str(port)})
    try:
        deadline = time.monotonic() + 90
        while time.monotonic() < deadline and server.poll() is None:
            try:
                with urllib.request.urlopen(base + "/login", timeout=2) as response:
                    if response.status == 200:
                        break
            except (urllib.error.URLError, TimeoutError):
                pass
            time.sleep(0.25)
        else:
            raise RuntimeError("Defender-only app did not serve /login")
        run("node", core / "testbench/login-smoke.mjs", cwd=app,
            env={**env, "TESTBENCH_APP": str(app), "TESTBENCH_URL": base,
                 "TESTBENCH_EMAIL": email, "TESTBENCH_PASSWORD": password})
    finally:
        server.terminate()
        try:
            server.wait(timeout=5)
        except subprocess.TimeoutExpired:
            server.kill()
            server.wait()


def fakeauth_tenancy(core, companions, work, cli, env):
    # The fixture itself enforces both guards. Neither is exported to any
    # landlord or generated-package scenario.
    env = {**env, "APP_ENV": "testing", "FAKEAUTH_TEST_ONLY": "1"}
    run(cli, "testbench", "init", "--core", core, cwd=work, env=env)
    run(cli, "testbench", "add", core / "testing/fixtures/fakeauth", companions["tenancy"], cwd=work, env=env)
    app = work / ".testbench/app"
    check(not (app / ".gorazana-testbench-standins.json").exists(), "fakeauth/tenancy needed automatic fixtures")
    prohibit_module(app, env, "github.com/gorazana/defender")
    run(cli, "testbench", "test", companions["tenancy"], cwd=work, env=env)
    # A package-wide pass can hide a conditional skip. Require the retained
    # alternative-provider membership and realm isolation scenario to pass.
    name = "TestAlternativeProviderTenantMembershipAndRealmIsolation"
    events = run("go", "test", "-json", "-count=1", "-run", "^" + name + "$",
                 "./tests/packages/tenancy/feature/identity", cwd=app,
                 env={**env, "GORAZANA_TESTBENCH": "1"}, capture=True)
    check(any(e.get("Test") == name and e["Action"] == "pass"
              for e in map(json.loads, events.splitlines())), name + " did not pass")
    with sqlite3.connect((app / "storage/database.sqlite").as_uri() + "?mode=ro", uri=True) as db:
        tables = {row[0] for row in db.execute("select name from sqlite_master where type='table'")}
        forbidden = {"users", "roles", "permissions", "member_users", "member_roles", "member_permissions"}
        check(not forbidden & tables, "fakeauth composition created authentication tables")
        for table in ("workspace_pins", "workspace_visits", "workspace_settings"):
            check(table in tables, "missing migrated workspace table " + table)
            rows = db.execute(f"pragma foreign_key_list({table})")
            check(not any(row[3] == "user_id" for row in rows), "workspace still owns a user foreign key")
    print(f"{name} passed. No Defender dependency, authentication tables or workspace user foreign keys.")


SCENARIOS = {"generated": generated, "defender-signin": defender_signin, "fakeauth-tenancy": fakeauth_tenancy}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("scenario", choices=SCENARIOS)
    parser.add_argument("--core", type=Path, required=True)
    for name in ("defender", "tenancy"):
        parser.add_argument("--" + name, type=Path)
    args = parser.parse_args()
    core = args.core.resolve(strict=True)
    env = {**os.environ, "GOWORK": "off", "GOTOOLCHAIN": "local", "APP_ENV": "local"}
    for key in ("GORAZANA_TESTBENCH", "FAKEAUTH_TEST_ONLY", "AUTH_SEED_EMAIL", "AUTH_SEED_PASSWORD"):
        env.pop(key, None)
    check(run("go", "env", "GOVERSION", cwd=core, env=env, capture=True).strip() == "go1.26.11",
          "independent package gates require Go 1.26.11")
    check(run("node", "--version", cwd=core, env=env, capture=True).startswith("v22."),
          "independent package gates require Node 22")
    companions = {}
    required = {"generated": ("defender", "tenancy"), "defender-signin": ("defender",),
                "fakeauth-tenancy": ("tenancy",)}
    for name in required[args.scenario]:
        source = getattr(args, name)
        if source is None:
            parser.error("--" + name + " checkout is required for " + args.scenario)
        source = companions[name] = source.resolve(strict=True)
        mod = json.loads(run("go", "mod", "edit", "-json", cwd=source, env=env, capture=True))
        check(mod["Module"]["Path"] == "github.com/gorazana/" + name, "unexpected companion module path")
    with tempfile.TemporaryDirectory(prefix="gorazana-" + args.scenario + "-") as directory:
        work = Path(directory)
        cli = work / "gorazana"
        run("go", "build", "-o", cli, "./cmd/gorazana", cwd=core, env=env)
        SCENARIOS[args.scenario](core, companions, work, cli, env)
    print("PASS", args.scenario)


if __name__ == "__main__":
    main()
