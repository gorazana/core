"""Exercise the real gate's embedded assertions without invoking Go or npm."""

import contextlib
import copy
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock


SCRIPT = Path(__file__).with_name("verify-real-packages.sh").read_text(encoding="utf-8")


def program(invocation):
    return SCRIPT.split(invocation + " <<'PY'\n", 1)[1].split("\nPY\n", 1)[0]


MANIFEST = program('python3 - "$inventory_dir" "$verification_root/inventory-source.json"')
SELECTION = program('  python3 - "$app_dir" "$core_dir" "$inventory_dir" "$inventory_module" "$verification_root/go-directives.json" "$companion_root"')
RETIRED = program('python3 - "$app_dir" "$inventory_module"')
SIGNATURE = "00000000000000_create_inventory_items"
INVENTORY = "github.com/gorazana-ci/inventory"


class RealPackageGateTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.app, self.core, self.source, self.cache = (
            self.root / name for name in ("app", "core", "inventory", "cache"))
        for path in (self.app, self.core, self.source, self.cache):
            path.mkdir()
        self.manifest = {
            "schema": 2, "key": "inventory", "package": INVENTORY,
            "version": "0.1.0", "core": "^0.8.0", "title": "Inventory",
            "summary": "Tenant-owned items.",
            "provides": [{"capability": "inventory.controller", "version": "1.0"}],
            "requires": [{"capability": name, "range": "^1"} for name in (
                "security.current_identity", "security.permission_checker",
                "security.tenant_permissions", "tenancy.database",
                "tenancy.operations", "workspace.actors", "workspace.registry")],
            "storage": {"scoped": ["inventory_items"]}, "ui": {"pages": True},
        }
        self.lock = {
            "modules": {
                "access": {}, "tenancy": {},
                "inventory": {"group": "records", "observed": {
                    "names": [], "migrations": {"landlord": [], "tenant": [SIGNATURE]},
                }},
            },
            "retired": {},
        }
        self.baseline = self.root / "go-directives.json"
        self.baseline.write_text(json.dumps({"Go": "1.26.11", "Toolchain": None}), encoding="utf-8")
        self.selected = {
            "github.com/goravel/framework": {"Version": "v1.18.0"},
            "github.com/gorazana/core": {"Replace": {"Dir": str(self.core)}},
            INVENTORY: {"Replace": {"Dir": str(self.source)}},
        }
        pins = []
        for name in ("defender", "tenancy"):
            module = "github.com/gorazana/" + name
            directory = self.cache / name
            directory.mkdir()
            self.selected[module] = {"Version": "v0.4.0", "Dir": str(directory)}
            pins.append(module + "@v0.4.0")
        self.write_json(self.core / "profiles/education.json", {"packages": pins})
        self.publication = self.app / "modules/records/inventory"
        self.write_json(self.publication / "module.json", self.manifest)
        generated = self.publication / "resources/js/types/generated.ts"
        generated.parent.mkdir(parents=True)
        generated.write_text("export type Item = { name: string };\n", encoding="utf-8")

    def write_json(self, path, value):
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(value), encoding="utf-8")

    def execute(self, source, *args):
        # The subprocess boundary supplies only selected Go-module metadata.
        # All manifest, lock, placement, publication and snapshot assertions
        # execute directly from the real script against temporary files.
        def metadata(command, **kwargs):
            if command == ["go", "mod", "edit", "-json"]:
                return json.dumps({"Go": "1.26.11", "Toolchain": None}).encode()
            if command == ["go", "env", "GOMODCACHE"]:
                return str(self.cache)
            if command[:4] == ["go", "list", "-m", "-json"] and len(command) == 5:
                return json.dumps(self.selected[command[4]]).encode()
            raise AssertionError("unexpected process: " + repr(command))

        def removed(command, **kwargs):
            self.assertEqual(command, ["go", "list", "-m", INVENTORY])
            return subprocess.CompletedProcess(command, 1, "", "module not selected")

        with mock.patch.object(sys, "argv", ["gate", *map(str, args)]), \
                mock.patch("subprocess.check_output", side_effect=metadata), \
                mock.patch("subprocess.run", side_effect=removed), \
                contextlib.redirect_stdout(io.StringIO()):
            exec(compile(source, "verify-real-packages.sh embedded Python", "exec"), {})

    def check_manifest(self):
        self.write_json(self.source / "module.json", self.manifest)
        snapshot = self.root / "inventory-source.json"
        self.execute(MANIFEST, self.source, snapshot)
        self.assertIn("module.json", json.loads(snapshot.read_text(encoding="utf-8")))

    def check_selection(self):
        self.write_json(self.app / "modules.lock.json", self.lock)
        self.execute(SELECTION, self.app, self.core, self.source, INVENTORY, self.baseline, "")

    def test_schema2_neutral_capabilities_and_scoped_storage_pass(self):
        self.check_manifest()

    def test_manifest_refuses_removed_or_changed_contracts(self):
        original = copy.deepcopy(self.manifest)
        changes = {
            "schema1": lambda m: m.update(schema=1),
            "missing identity": lambda m: m["requires"].pop(0),
            "duplicate capability": lambda m: m["requires"].append(m["requires"][0]),
            "access dependency": lambda m: m["requires"][0].update(capability="access.session"),
            "optional permission": lambda m: m["requires"][1].update(optional=True),
            "wrong API range": lambda m: m["requires"][1].update(range="^2"),
            "old react UI": lambda m: m.update(ui={"react": []}),
            "wrong storage realm": lambda m: m.update(storage={"installation": ["inventory_items"]}),
            "declared migration": lambda m: m.update(migrations={"tenant": [SIGNATURE]}),
            "scaffold default group": lambda m: m.update(defaultGroup="records"),
        }
        for name, change in changes.items():
            with self.subTest(name=name):
                self.manifest = copy.deepcopy(original)
                change(self.manifest)
                with self.assertRaises(AssertionError):
                    self.check_manifest()

    def test_selection_uses_captured_migration_and_explicit_group(self):
        self.check_selection()

    def test_selection_refuses_missing_or_wrong_runtime_capture(self):
        original = copy.deepcopy(self.lock)
        changes = {
            "no observation": lambda entry: entry.pop("observed"),
            "no tenant signature": lambda entry: entry["observed"]["migrations"].update(tenant=[]),
            "unrelated signature": lambda entry: entry["observed"]["migrations"].update(tenant=["other"]),
            "wrong realm": lambda entry: entry["observed"].update(migrations={"landlord": [SIGNATURE], "tenant": []}),
            "flat placement": lambda entry: entry.pop("group"),
        }
        for name, change in changes.items():
            with self.subTest(name=name):
                self.lock = copy.deepcopy(original)
                change(self.lock["modules"]["inventory"])
                with self.assertRaises((AssertionError, KeyError)):
                    self.check_selection()

    def test_retired_lock_keeps_tenant_wire_names(self):
        self.lock["modules"].pop("inventory")
        self.lock["retired"]["inventory"] = {
            "tables": {"landlord": [], "tenant": ["inventory_items"]},
            "migrations": {"landlord": [], "tenant": [SIGNATURE]},
        }
        self.publication.rename(self.root / "removed-publication")
        self.write_json(self.app / "modules.lock.json", self.lock)
        self.execute(RETIRED, self.app, INVENTORY)
        self.lock["retired"]["inventory"]["migrations"]["tenant"] = []
        self.write_json(self.app / "modules.lock.json", self.lock)
        with self.assertRaises(AssertionError):
            self.execute(RETIRED, self.app, INVENTORY)


if __name__ == "__main__":
    unittest.main()
