"""Run the profile verifier against real SQLite history and selected-source fixtures."""

import json
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).with_name("verify-profiles.sh")
PROGRAM = SCRIPT.read_text(encoding="utf-8").split("<<'PY'\n", 1)[1].split("\nPY\n", 1)[0]


class ProfileVerificationTests(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        self.app, self.core = self.root / "app", self.root / "core"
        self.app.mkdir()
        self.core.mkdir()
        self.profile = self.root / "education.json"
        self.profile.write_text(json.dumps({
            "core": "v0.8.0",
            "packages": ["example.test/alpha@v1.0.0", "example.test/bravo@v1.0.0"],
        }), encoding="utf-8")
        self.lock = {"publication": {"version": "v0.8.0"}, "modules": {}}
        self.state = {"packages": {}}
        self.selection = {
            "github.com/gorazana/core": {"Version": "v0.8.0", "Replace": {"Dir": str(self.core)}},
            "github.com/goravel/framework": {"Version": "v1.18.0"},
        }
        for key in ("alpha", "bravo"):
            path = "example.test/" + key
            self.state["packages"][key] = {"modulePath": path, "version": "v1.0.0", "group": ""}
            # Empty placement is omitted in the lock's current JSON contract.
            self.lock["modules"][key] = {
                "version": "1.0.0", "source": {"ref": "v1.0.0"},
                "observed": {"names": [], "migrations": {"landlord": [key + "_registered"], "tenant": []}},
            }
            self.selection[path] = {"Version": "v1.0.0"}
            self.write_json("modules/" + key + "/module.json", {
                "schema": 2, "key": key, "package": path, "version": "1.0.0",
                "core": "^0.8.0", "title": key, "summary": "Profile fixture",
                # Physical names deliberately differ from migration signatures.
                "storage": {"installation": [key + "_rows"]},
            })
        self.write_json("public/build/.vite/manifest.json", {"entry": {"file": "entry.js"}})
        (self.app / "storage").mkdir()
        with sqlite3.connect(self.app / "storage/database.sqlite") as db:
            db.execute("CREATE TABLE migrations (migration TEXT NOT NULL)")
            db.executemany("INSERT INTO migrations VALUES (?)", [("core_registered",), ("alpha_registered",), ("bravo_registered",)])
        self.bin = self.root / "bin"
        self.bin.mkdir()
        go = self.bin / "go"
        go.write_text("#!/usr/bin/env python3\n"
                      "import json, os, sys\n"
                      "assert sys.argv[1:4] == ['list', '-m', '-json'] and len(sys.argv) == 5\n"
                      "with open(os.environ['PROFILE_TEST_SELECTION']) as source:\n"
                      "    print(json.dumps(json.load(source)[sys.argv[4]]))\n", encoding="utf-8")
        go.chmod(0o755)

    def write_json(self, relative, value):
        name = self.app / relative
        name.parent.mkdir(parents=True, exist_ok=True)
        name.write_text(json.dumps(value), encoding="utf-8")

    def verify(self):
        self.write_json("modules.lock.json", self.lock)
        self.write_json(".gorazana/packages.json", self.state)
        self.write_json("selection.json", self.selection)
        env = {**os.environ, "PATH": str(self.bin) + os.pathsep + os.environ["PATH"],
               "PROFILE_TEST_SELECTION": str(self.app / "selection.json")}
        return subprocess.run([sys.executable, "-c", PROGRAM, str(self.profile), str(self.core)],
                              cwd=self.app, env=env, text=True, capture_output=True)

    def assert_passes(self):
        result = self.verify()
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("2 exact published packages", result.stdout)

    def assert_refuses(self, message):
        result = self.verify()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn(message, result.stderr)

    def test_schema2_flat_profile_uses_observed_signatures(self):
        self.assert_passes()

    def test_known_empty_installation_capture_is_valid(self):
        self.lock["modules"]["bravo"]["observed"]["migrations"]["landlord"] = []
        with sqlite3.connect(self.app / "storage/database.sqlite") as db:
            db.execute("DELETE FROM migrations WHERE migration = ?", ("bravo_registered",))
        self.assert_passes()

    def test_missing_owner_capture_cannot_borrow_another_owner(self):
        alpha = self.lock["modules"]["alpha"]
        self.lock["modules"]["bravo"]["observed"]["migrations"]["landlord"].append("alpha_registered")
        for missing in (True, False):
            with self.subTest(omitted=missing):
                if missing:
                    alpha.pop("observed", None)
                else:
                    alpha["observed"] = None
                self.assert_refuses("alpha has no captured runtime observation")

    def test_unknown_or_malformed_signature_lists_fail_closed(self):
        captured = self.lock["modules"]["alpha"]["observed"]["migrations"]
        for signatures in (None, "alpha_registered", [None], [""], ["alpha_registered", "alpha_registered"]):
            with self.subTest(signatures=signatures):
                captured["landlord"] = signatures
                self.assert_refuses("alpha has invalid captured installation migration signatures")
        captured.pop("landlord")
        self.assert_refuses("alpha has invalid captured installation migration signatures")

    def test_missing_applied_migration_is_not_hidden_by_tables_or_other_owners(self):
        with sqlite3.connect(self.app / "storage/database.sqlite") as db:
            db.execute("DELETE FROM migrations WHERE migration = ?", ("alpha_registered",))
            db.execute("INSERT INTO migrations VALUES (?)", ("alpha_rows",))
        self.assert_refuses("alpha has unapplied landlord migrations: ['alpha_registered']")

    def test_manifest_identity_and_schema_must_match_the_selected_package(self):
        name = self.app / "modules/alpha/module.json"
        original = json.loads(name.read_text(encoding="utf-8"))
        for field, value in (("schema", 1), ("package", "example.test/bravo"), ("key", "bravo"), ("version", "9.0.0")):
            with self.subTest(field=field):
                name.write_text(json.dumps({**original, field: value}), encoding="utf-8")
                self.assert_refuses("Published schema-2 manifest differs from lock or selected source for alpha")

    def test_published_pin_and_replacement_checks_remain_strict(self):
        for selected in ({"Version": "v9.0.0"}, {"Version": "v1.0.0", "Replace": {"Dir": str(self.core)}}):
            with self.subTest(selected=selected):
                self.selection["example.test/alpha"] = selected
                self.assert_refuses("example.test/alpha did not resolve its published pin v1.0.0")

    def test_recorded_group_is_checked_and_used(self):
        grouped = self.app / "modules/records"
        grouped.mkdir()
        (self.app / "modules/alpha").rename(grouped / "alpha")
        self.lock["modules"]["alpha"]["group"] = "records"
        self.assert_refuses("Incorrect lock for example.test/alpha")
        self.state["packages"]["alpha"]["group"] = "records"
        self.assert_passes()


if __name__ == "__main__":
    unittest.main()
