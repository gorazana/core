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


def generated_manifest(package, key, storage, core_version):
    manifest = json.loads((package / "module.json").read_text())
    check(type(manifest.get("schema")) is int and manifest["schema"] == 2 and manifest.get("key") == key
          and manifest.get("package") == "github.com/gorazana/" + key
          and manifest.get("core") == "^" + core_version,
          "generated package has the wrong schema or identity")
    check(not {"tables", "migrations", "permissions", "defaultGroup"} & manifest.keys(),
          "generated package retained schema-1 or runtime metadata")
    expected = {"security.identity", "security.permissions",
                "workspace.registry", "workspace.actors"}
    if storage == "tenant":
        expected.update({"tenancy.stores", "tenancy.tenants"})
    requirements = manifest.get("requires")
    check(isinstance(requirements, list)
          and all(isinstance(item, dict) and isinstance(item.get("capability"), str)
                  and item.get("range") == "^1" and item.get("optional", False) is False
                  for item in requirements), "generated package needs required versioned capabilities")
    capabilities = [item["capability"] for item in requirements]
    check(len(capabilities) == len(expected) and set(capabilities) == expected,
          "generated package hard-wires a provider or changed its neutral requirements")
    scope = "scoped" if storage == "tenant" else "installation"
    check(manifest.get("storage") == {scope: [key + "_items"]}, "wrong storage realm")
    check(manifest.get("ui") == {"pages": True}, "generated package lost its page declaration")
    return manifest


def standin_expectations(core_manifest, manifests):
    supplied = {item["capability"] for declaration in [core_manifest, *manifests]
                for item in declaration.get("provides", [])}
    missing = {item["capability"] for declaration in manifests
               for item in declaration["requires"]
               if not item.get("optional", False) and item["capability"] not in supplied}
    return {
        "Capabilities": sorted(missing),
        "Packages": sorted(declaration["key"] for declaration in manifests),
    }


def require_test_pass(events, package, name):
    selected = [event for event in map(json.loads, events.splitlines())
                if event.get("Package") == package and event.get("Test") == name]
    check(any(event["Action"] == "pass" for event in selected)
          and not any(event["Action"] in {"fail", "skip"} for event in selected),
          name + " did not pass in " + package)


def verify_standins(core, app, core_manifest, manifests, env):
    check(not (app / ".gorazana-testbench-standins.json").exists(),
          "bench recreated the removed JSON configuration")
    identity = json.loads(run("go", "mod", "edit", "-json", cwd=app, env=env, capture=True))
    app_module = identity["Module"]["Path"]
    source = (core / ".github/scripts/independent-bench_test.go.tmpl").read_text()
    source = source.replace('"independent-probe/bootstrap"', json.dumps(app_module + "/bootstrap"))
    directory = app / "tests/independent"
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "composition_test.go").write_text(source)
    name = "TestIndependentBenchComposition"
    expected = {"Root": str(app), "Config": standin_expectations(core_manifest, manifests)}
    events = run("go", "test", "-json", "-count=1", "-run", "^" + name + "$",
                 "./tests/independent", cwd=app,
                 env={**env, "GORAZANA_TESTBENCH": "1", "APP_ENV": "testing",
                      "GORAZANA_INDEPENDENT_EXPECTATIONS": json.dumps(expected)}, capture=True)
    require_test_pass(events, app_module + "/tests/independent", name)


def generated(core, companions, work, cli, env):
    packages = {}
    manifests = {}
    core_manifest = json.loads((core / "providers/module.json").read_text())
    # ADR-23 R64.1: the default is the tenant realm; --installation the only other shape.
    for name, storage in (("invoices", "installation"), ("projects", "tenant")):
        options = ["--installation"] if storage == "installation" else []
        run(cli, "new-package", name, *options, cwd=work, env=env)
        package = packages[storage] = work / name
        manifest = manifests[storage] = generated_manifest(package, name, storage, core_manifest["version"])
        # Use the author's normal nested bench. This also exercises test
        # discovery when the application is inside the linked checkout.
        run(cli, "testbench", "init", "--core", core, cwd=package, env=env)
        run(cli, "testbench", "add", ".", cwd=package, env=env)
        app = package / ".testbench/app"
        verify_standins(core, app, core_manifest, [manifest], env)
        graph = module_graph(app, env)
        check(not {"github.com/gorazana/defender", "github.com/gorazana/tenancy"} & graph,
              "standalone package selected a concrete provider")
        run(cli, "testbench", "test", ".", cwd=package, env=env)

    installation, tenant = packages["installation"], packages["tenant"]
    app = tenant / ".testbench/app"
    run(cli, "testbench", "add", installation, cwd=tenant, env=env)
    verify_standins(core, app, core_manifest, [manifests["installation"], manifests["tenant"]], env)
    # Both real HTTP feature tests must boot the *same* mixed composition.
    for package in (installation, tenant):
        run(cli, "testbench", "test", package, cwd=tenant, env=env)
    run(cli, "testbench", "add", companions["defender"], companions["tenancy"], cwd=tenant, env=env)
    check(not (app / ".gorazana-testbench-standins.json").exists(), "real providers left a fixture configuration")
    bootstrap = (app / "bootstrap/modules.go").read_text()
    check("core/testbench/standins" not in bootstrap, "real providers left the fixture active")
    for name in ("defender", "tenancy"):
        check("github.com/gorazana/" + name in bootstrap, f"{name} was not composed")
    run(cli, "testbench", "test", installation, cwd=tenant, env=env)
    print("Verified installation and tenant packages independently, both HTTP pages on one mixed bench, and complete real-provider replacement.")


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
    # Read the real isolated generated database, rather than assuming a
    # successful seed command installed or granted the permission. Without a
    # tenancy provider the application serves no installation realm: the
    # seeded account is the owner of core's one tenant, in defender's member
    # tables, and nothing is written to the installation tables (ADR-23 R63.1).
    ungranted_email = "ungranted@example.test"
    with sqlite3.connect(app / "storage/database.sqlite") as db:
        owners = db.execute("SELECT tenant_id, id FROM member_users WHERE email = ? AND status = 'active'",
                            (email,)).fetchall()
        check(len(owners) == 1, "seeded account is not one active account of the one tenant")
        tenant, owner = owners[0]
        installation_accounts = db.execute("SELECT count(*) FROM users WHERE email = ?", (email,)).fetchone()[0]
        check(installation_accounts == 0, "seeding created an installation operator without a tenancy provider")
        row = db.execute("SELECT id FROM member_permissions WHERE tenant_id = ? AND name = ? AND module = ?",
                         (tenant, "core.home.view", "core")).fetchall()
        check(len(row) == 1, "Core Home tenant catalogue row missing or duplicated")
        permission = row[0][0]
        owner_role_grants = db.execute("""SELECT count(*) FROM member_permission_role pr
            JOIN member_roles r ON r.tenant_id = pr.tenant_id AND r.id = pr.role_id
            WHERE pr.tenant_id = ? AND pr.permission_id = ? AND r.name = 'owner'""", (tenant, permission)).fetchone()[0]
        seeded_grants = db.execute("""SELECT count(*) FROM member_permission_role pr
            JOIN member_role_user ru ON ru.tenant_id = pr.tenant_id AND ru.role_id = pr.role_id
            WHERE pr.tenant_id = ? AND pr.permission_id = ? AND ru.user_id = ?""", (tenant, permission, owner)).fetchone()[0]
        print(json.dumps({"tenant": tenant, "homeCatalogueRows": len(row), "ownerRoleGrants": owner_role_grants,
                          "seededUserRoleGrants": seeded_grants}), flush=True)
        check(owner_role_grants == seeded_grants == 1, "seeded tenant owner lacks the explicit Home role grant")
        # The probe lives only in this generated test application. Give the
        # second account of the same tenant valid credentials but no roles or
        # direct grants.
        db.execute("""INSERT INTO member_users(tenant_id,id,name,email,password,status,created_at,updated_at)
            SELECT tenant_id, (SELECT max(id) + 1 FROM member_users WHERE tenant_id = ?), 'Ungranted', ?,
                password, 'active', created_at, updated_at
            FROM member_users WHERE tenant_id = ? AND id = ?""", (tenant, ungranted_email, tenant, owner))
        check(db.execute("SELECT count(*) FROM member_users WHERE tenant_id = ? AND email = ?",
                         (tenant, ungranted_email)).fetchone()[0] == 1,
              "could not create the ungranted test account")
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
                 "TESTBENCH_EMAIL": email, "TESTBENCH_PASSWORD": password,
                 "TESTBENCH_HOME_UNGRANTED_EMAIL": ungranted_email})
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
    app_module = json.loads(run("go", "mod", "edit", "-json", cwd=app, env=env, capture=True))["Module"]["Path"]
    require_test_pass(events, app_module + "/tests/packages/tenancy/feature/identity", name)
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
    run(sys.executable, "-B", "-m", "unittest", "discover", "-s", core / ".github/scripts",
        "-p", "test_verify_independent_packages.py", "-v", cwd=core, env=env)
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
