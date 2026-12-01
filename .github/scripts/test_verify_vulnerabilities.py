"""Security regressions for the owner-authorized, exact-scope vulnerability gate."""

import datetime as dt
from contextlib import redirect_stderr, redirect_stdout
import importlib.util
import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest import mock


SPEC = importlib.util.spec_from_file_location(
    "vulnerability_gate", Path(__file__).with_name("verify-vulnerabilities.py"))
gate = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(gate)
TODAY = dt.date(2026, 12, 1)
MODULE = "go.opentelemetry.io/sdk/log"
VERSION = "v0.20.0"
ADVISORY = "GO-2026-6974"


def policy(*rows):
    return ("# Exceptions\n<!-- govulncheck-exceptions:start -->\n```json\n"
            + json.dumps({"schema_version": 1, "exceptions": list(rows)})
            + "\n```\n<!-- govulncheck-exceptions:end -->\n")


def exception(**changes):
    return {"id": ADVISORY, "module": MODULE, "version": VERSION,
            "reason": "The pinned framework uses APIs removed by the fixed dependency.",
            "expires": "2026-12-15", "evidence": ["#framework-compile-proof"],
            **changes}


def finding(advisory=ADVISORY, module=MODULE, version=VERSION, called=True):
    frame = {"module": module, "version": version}
    if called:
        frame.update(package=module, function="Export")
    return {"finding": {"osv": advisory, "trace": [frame]}}


def messages(*findings):
    return [{"config": {"protocol_version": "v1.0.0", "scanner_name": "govulncheck",
                        "scanner_version": "v1.10.0", "scan_mode": "source",
                        "scan_level": "symbol", "go_version": "go1.26.11"}},
            {"SBOM": {"go_version": "go1.26.11",
                      "roots": ["github.com/gorazana/core/module"],
                      "modules": [{"path": MODULE, "version": VERSION}]}},
            *findings]


def stream(items):
    return "\n".join(json.dumps(item) for item in items)


class VulnerabilityGateTests(unittest.TestCase):
    def evaluate(self, items, markdown=None, status=0):
        return gate.evaluate(stream(items), policy() if markdown is None else markdown,
                             today=TODAY, scanner_exit=status)

    def test_exact_scoped_exception_deduplicates_module_and_symbol_findings(self):
        allowed = self.evaluate(messages(finding(called=False), finding(), finding()),
                                policy(exception()))
        self.assertEqual(allowed, {(ADVISORY, MODULE, VERSION)})

    def test_new_advisory_module_or_version_is_never_covered(self):
        candidates = [finding(advisory="GO-2026-9999"), finding(module="example.org/other"),
                      finding(version="v0.20.1")]
        for item in candidates:
            with self.subTest(finding=item), self.assertRaises(gate.GateError):
                self.evaluate(messages(finding(), item), policy(exception()))

    def test_uncalled_module_findings_also_require_explicit_exceptions(self):
        with self.assertRaises(gate.GateError):
            self.evaluate(messages(finding(called=False)))

    def test_clean_scan_passes_without_exceptions(self):
        self.assertEqual(self.evaluate(messages()), set())

    def test_advisory_metadata_without_a_finding_is_not_a_vulnerability(self):
        self.assertEqual(self.evaluate(messages({"osv": {"id": ADVISORY}})), set())

    def test_expiry_is_enforced_on_its_utc_date(self):
        for expiry in ["2026-11-30", "2026-12-01"]:
            with self.subTest(expiry=expiry), self.assertRaises(gate.GateError):
                self.evaluate(messages(finding()), policy(exception(expires=expiry)))

    def test_exception_expiring_during_scan_fails_at_completion(self):
        before = dt.datetime(2026, 12, 14, 23, 59, 59, tzinfo=dt.timezone.utc)
        after = dt.datetime(2026, 12, 15, 0, 1, tzinfo=dt.timezone.utc)
        finished = False
        report = stream(messages(finding()))

        class Clock:
            @classmethod
            def now(cls, tz):
                return after if finished else before

        def complete_scan(*args, **kwargs):
            nonlocal finished
            finished = True
            return gate.subprocess.CompletedProcess(args[0], 0, report, "")

        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            (root / "docs/security").mkdir(parents=True)
            (root / "docs/security/vuln-exceptions.md").write_text(
                policy(exception()), encoding="utf-8")
            stdout, stderr = io.StringIO(), io.StringIO()
            with mock.patch.object(gate, "__file__", str(root / ".github/scripts/verify-vulnerabilities.py")), \
                    mock.patch.object(gate.dt, "datetime", Clock), \
                    mock.patch.object(gate.subprocess, "run", side_effect=complete_scan), \
                    redirect_stdout(stdout), redirect_stderr(stderr):
                status = gate.main()
            self.assertEqual(status, 1)
            self.assertIn("expired at 00:00 UTC on 2026-12-15", stderr.getvalue())
            self.assertNotIn("PASS:", stdout.getvalue())
            self.assertEqual((root / "govulncheck.json").read_text(encoding="utf-8"), report)

    def test_invalid_or_ambiguous_exception_records_fail(self):
        rows = [exception(id="*"), exception(module="go.opentelemetry.io/*"),
                exception(version="*"), exception(reason=""), exception(evidence=[]),
                exception(expires="2026-13-01"), exception(expires="2026-12-1"),
                exception(unreviewed_field=True)]
        for row in rows:
            with self.subTest(row=row), self.assertRaises(gate.GateError):
                self.evaluate(messages(finding()), policy(row))
        with self.assertRaises(gate.GateError):
            self.evaluate(messages(finding()), policy(exception(), exception()))

    def test_stale_exception_must_be_removed_after_dependency_is_fixed(self):
        with self.assertRaises(gate.GateError):
            self.evaluate(messages(), policy(exception()))

    def test_scanner_failure_cannot_be_hidden_by_a_matching_exception(self):
        for status in [1, 3, -9]:
            with self.subTest(status=status), self.assertRaises(gate.GateError):
                self.evaluate(messages(finding()), policy(exception()), status=status)

    def test_incomplete_or_wrong_scan_configuration_fails(self):
        for field, value in [("protocol_version", "v2"), ("scanner_version", "v1.9.0"),
                             ("scanner_name", "other"), ("scan_mode", "binary"),
                             ("scan_level", "module"), ("go_version", "go1.26.10")]:
            items = messages()
            items[0]["config"][field] = value
            with self.subTest(field=field), self.assertRaises(gate.GateError):
                self.evaluate(items)
        for items in [[], messages()[:1], messages()[1:], messages() + messages(),
                      [{"progress": {"message": "starting"}}, *messages()]]:
            with self.subTest(items=items), self.assertRaises(gate.GateError):
                self.evaluate(items)

    def test_empty_or_incomplete_sbom_fails(self):
        for key in ["roots", "modules", "go_version"]:
            items = messages()
            del items[1]["SBOM"][key]
            with self.subTest(key=key), self.assertRaises(gate.GateError):
                self.evaluate(items)

    def test_malformed_finding_or_unknown_message_fails(self):
        bad = [{"finding": {"osv": ADVISORY, "trace": []}},
               {"finding": {"osv": ADVISORY, "trace": [{"module": MODULE}]}},
               {"finding": {"osv": "", "trace": [{"module": MODULE, "version": VERSION}]}},
               {"error": "analysis incomplete"}, {"finding": None}]
        for item in bad:
            with self.subTest(item=item), self.assertRaises(gate.GateError):
                self.evaluate(messages(item), policy(exception()))

    def test_truncated_json_and_duplicate_keys_fail(self):
        valid = stream(messages(finding()))
        for content in [valid[:-2], valid + "not-json", valid.replace(
                '"osv": "GO-2026-6974"',
                '"osv": "GO-2026-9999", "osv": "GO-2026-6974"')]:
            with self.subTest(content=content[-100:]), self.assertRaises(gate.GateError):
                gate.evaluate(content, policy(exception()), today=TODAY, scanner_exit=0)

    def test_missing_duplicate_or_malformed_policy_blocks_fail(self):
        for markdown in ["", policy() + policy(), policy().replace('"schema_version": 1',
                          '"schema_version": 1, "schema_version": 1'),
                         policy().replace('"schema_version": 1', '"schema_version": 2')]:
            with self.subTest(markdown=markdown), self.assertRaises(gate.GateError):
                self.evaluate(messages(), markdown)


if __name__ == "__main__":
    unittest.main()
