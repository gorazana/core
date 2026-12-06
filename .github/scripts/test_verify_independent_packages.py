"""Validate gate metadata and exact PASS boundaries without building an application."""

import copy
import importlib.util
import json
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest import mock


SCRIPT = Path(__file__).with_name("verify-independent-packages.py")
spec = importlib.util.spec_from_file_location("independent_gate", SCRIPT)
gate = importlib.util.module_from_spec(spec)
spec.loader.exec_module(gate)


def declaration(key, tenant=False):
    capabilities = ["security.current_identity", "security.permission_checker",
                    "workspace.actors", "workspace.registry"]
    if tenant:
        capabilities += ["security.tenant_permissions", "tenancy.database", "tenancy.operations"]
    return {
        "schema": 2, "key": key, "package": "github.com/gorazana/" + key,
        "version": "0.1.0", "core": "^0.8.0", "title": key, "summary": "Fixture",
        "provides": [{"capability": key + ".controller", "version": "1.0"}],
        "requires": [{"capability": name, "range": "^1"} for name in capabilities],
        "storage": {"scoped" if tenant else "installation": [key + "_items"]},
        "ui": {"pages": True},
    }


class IndependentPackageGateTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.core = {"provides": [{"capability": "workspace.registry", "version": "1.0"}]}

    def read_manifest(self, manifest, tenant=False):
        (self.root / "module.json").write_text(json.dumps(manifest), encoding="utf-8")
        return gate.generated_manifest(self.root, "projects", "tenant" if tenant else "plain", "0.8.0")

    def test_plain_and_tenant_schema2_storage_and_neutral_requirements(self):
        for tenant in (False, True):
            with self.subTest(tenant=tenant):
                manifest = declaration("projects", tenant)
                self.assertEqual(self.read_manifest(manifest, tenant), manifest)

    def test_old_schema_wrong_identity_and_runtime_metadata_fail(self):
        original = declaration("projects", True)
        changes = {
            "schema1": lambda m: m.update(schema=1),
            "fractional schema": lambda m: m.update(schema=2.0),
            "foreign key": lambda m: m.update(key="invoices"),
            "foreign source": lambda m: m.update(package="example.test/projects"),
            "old Core": lambda m: m.update(core="^0.7.0"),
            "old requirements": lambda m: m.update(requires={"modules": [], "bindings": []}),
            "old tables": lambda m: m.update(tables={"tenant": ["projects_items"]}),
            "declared permissions": lambda m: m.update(permissions=["projects.items.view"]),
            "declared migration": lambda m: m.update(migrations={"tenant": ["old"]}),
            "default group": lambda m: m.update(defaultGroup="records"),
            "wrong realm": lambda m: m.update(storage={"installation": ["projects_items"]}),
            "foreign table": lambda m: m.update(storage={"scoped": ["invoices_items"]}),
            "old UI": lambda m: m.update(ui={"react": []}),
        }
        for name, change in changes.items():
            with self.subTest(name=name):
                manifest = copy.deepcopy(original)
                change(manifest)
                with self.assertRaises(RuntimeError):
                    self.read_manifest(manifest, True)

    def test_provider_specific_missing_repeated_or_optional_capabilities_fail(self):
        original = declaration("projects", True)
        changes = {
            "provider identity": lambda r: r[0].update(capability="access.session"),
            "framework binding": lambda r: r.append({"capability": "goravel.route", "range": "^1"}),
            "missing capability": lambda r: r.pop(),
            "duplicate capability": lambda r: r.append(copy.deepcopy(r[0])),
            "optional capability": lambda r: r[0].update(optional=True),
            "null optional": lambda r: r[0].update(optional=None),
            "wrong version": lambda r: r[0].update(range="^2"),
        }
        for name, change in changes.items():
            with self.subTest(name=name):
                manifest = copy.deepcopy(original)
                change(manifest["requires"])
                with self.assertRaises(RuntimeError):
                    self.read_manifest(manifest, True)

    def test_explicit_inputs_use_capabilities_and_package_keys(self):
        plain, tenant = declaration("invoices"), declaration("projects", True)
        expected = gate.standin_expectations(self.core, [tenant, plain])
        self.assertEqual(expected, {
            "Capabilities": ["security.current_identity", "security.permission_checker",
                             "security.tenant_permissions", "tenancy.database", "tenancy.operations", "workspace.actors"],
            "Packages": ["invoices", "projects"], "TenantPackages": ["projects"],
        })
        # A real supplier wins; optional requests never acquire stand-ins.
        plain["provides"].append({"capability": "tenancy.database", "version": "1.0"})
        tenant["requires"] = [r for r in tenant["requires"] if r["capability"] != "tenancy.operations"]
        tenant["requires"].append({"capability": "tenancy.urls", "range": "^1", "optional": True})
        actual = gate.standin_expectations(self.core, [tenant, plain])
        self.assertNotIn("tenancy.database", actual["Capabilities"])
        self.assertNotIn("tenancy.urls", actual["Capabilities"])
        self.assertEqual(actual["TenantPackages"], [])

    def test_pass_receipt_cannot_be_satisfied_by_skip_or_another_test(self):
        name, package = "TestIndependentBenchComposition", "example.test/app/tests/independent"
        passed = {"Package": package, "Test": name, "Action": "pass"}
        gate.require_test_pass(json.dumps(passed), package, name)
        for label, events in {
            "no tests": [],
            "package only": [{"Package": package, "Action": "pass"}],
            "other test": [{**passed, "Test": "TestUnrelated"}],
            "other package": [{**passed, "Package": "example.test/other"}],
            "skipped": [{**passed, "Action": "skip"}],
            "failed": [{**passed, "Action": "fail"}],
            "contradictory": [passed, {**passed, "Action": "skip"}],
        }.items():
            with self.subTest(label=label), self.assertRaises(RuntimeError):
                gate.require_test_pass("\n".join(map(json.dumps, events)), package, name)
        with self.assertRaises(json.JSONDecodeError):
            gate.require_test_pass("truncated result", package, name)

    def test_probe_uses_real_template_and_refuses_deleted_json_configuration(self):
        app = self.root / "app"
        app.mkdir()
        template = SCRIPT.with_name("independent-bench_test.go.tmpl")
        calls = []

        def run(*args, cwd, env, capture):
            calls.append(args)
            self.assertEqual(cwd, app)
            self.assertTrue(capture)
            if args == ("go", "mod", "edit", "-json"):
                return json.dumps({"Module": {"Path": "example.test/generated"}})
            self.assertEqual(args, ("go", "test", "-json", "-count=1", "-run",
                                    "^TestIndependentBenchComposition$", "./tests/independent"))
            self.assertEqual(env["GORAZANA_TESTBENCH"], "1")
            expected = json.loads(env["GORAZANA_INDEPENDENT_EXPECTATIONS"])
            self.assertEqual(expected["Root"], str(app))
            self.assertEqual(expected["Config"]["Packages"], ["projects"])
            emitted = (app / "tests/independent/composition_test.go").read_text()
            self.assertEqual(emitted, template.read_text().replace('"independent-probe/bootstrap"',
                                                                  '"example.test/generated/bootstrap"'))
            return json.dumps({"Package": "example.test/generated/tests/independent",
                               "Test": "TestIndependentBenchComposition", "Action": "pass"})

        with mock.patch.object(gate, "run", side_effect=run):
            gate.verify_standins(SCRIPT.parents[2], app, self.core, [declaration("projects", True)], {})
        self.assertEqual(len(calls), 2)
        (app / ".gorazana-testbench-standins.json").write_text("{}")
        with mock.patch.object(gate, "run") as execute, self.assertRaises(RuntimeError):
            gate.verify_standins(SCRIPT.parents[2], app, self.core, [declaration("projects", True)], {})
        execute.assert_not_called()

    def test_real_provider_failure_is_not_replaced_by_standin_success(self):
        core, work = self.root / "core", self.root / "work"
        (core / "providers").mkdir(parents=True)
        work.mkdir()
        (core / "providers/module.json").write_text(json.dumps({**self.core, "version": "0.8.0"}))
        companions = {name: self.root / name for name in ("defender", "tenancy")}
        cli, calls = self.root / "gorazana", []

        def run(*args, cwd, env, capture=False):
            calls.append((args, cwd))
            if args[:2] == (cli, "new-package"):
                self.assertNotIn("--group", args)
                package = work / args[2]
                package.mkdir()
                (package / "module.json").write_text(json.dumps(declaration(args[2], "tenant" in args)))
            elif args[:3] == (cli, "testbench", "init"):
                (cwd / ".testbench/app").mkdir(parents=True)
            elif args == (cli, "testbench", "add", companions["defender"], companions["tenancy"]):
                raise subprocess.CalledProcessError(1, args, "core.module.dependency_cycle")
            elif args[:3] == ("go", "list", "-m"):
                return "github.com/gorazana/core\n"
            return ""

        with mock.patch.object(gate, "run", side_effect=run), \
                mock.patch.object(gate, "verify_standins") as verify, \
                self.assertRaises(subprocess.CalledProcessError) as failure:
            gate.generated(core, companions, work, cli, {})
        self.assertEqual(failure.exception.output, "core.module.dependency_cycle")
        self.assertEqual([[m["key"] for m in call.args[3]] for call in verify.call_args_list],
                         [["invoices"], ["projects"], ["invoices", "projects"]])
        tests = [(args[3], cwd) for args, cwd in calls if args[:3] == (cli, "testbench", "test")]
        self.assertEqual(tests, [(".", work / "invoices"), (".", work / "projects"),
                                 (work / "invoices", work / "projects"),
                                 (work / "projects", work / "projects")])


if __name__ == "__main__":
    unittest.main()
