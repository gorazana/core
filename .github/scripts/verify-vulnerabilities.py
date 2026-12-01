"""Run the full source scanner and enforce exact, expiring owner exceptions.

govulncheck JSON mode does not itself fail on vulnerability findings. This gate
therefore inspects every finding, including module-only findings, and fails on
scanner errors, malformed output, unlisted scopes, and expired or stale waivers.
"""

import datetime as dt
import json
from pathlib import Path
import re
import subprocess
import sys


START = "<!-- govulncheck-exceptions:start -->"
END = "<!-- govulncheck-exceptions:end -->"
FIELDS = {"id", "module", "version", "reason", "expires", "evidence"}
EXPECTED_CONFIG = {"protocol_version": "v1.0.0", "scanner_name": "govulncheck",
                   "scanner_version": "v1.10.0", "scan_mode": "source",
                   "scan_level": "symbol", "go_version": "go1.26.11"}


class GateError(Exception):
    pass


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise GateError(f"Duplicate JSON key: {key}")
        result[key] = value
    return result


def invalid_constant(value):
    raise GateError(f"Invalid JSON constant: {value}")


DECODER = json.JSONDecoder(object_pairs_hook=unique_object, parse_constant=invalid_constant)


def scope(advisory, module, version):
    if not isinstance(advisory, str) or not re.fullmatch(r"GO-[0-9]{4}-[0-9]{4,}", advisory):
        raise GateError("Expected an exact Go advisory ID")
    if not isinstance(module, str) or not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._~!+/-]*", module):
        raise GateError(f"Expected an exact module path for {advisory}")
    if not isinstance(version, str) or not re.fullmatch(
            r"(?:v|go)[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?", version):
        raise GateError(f"Expected an exact resolved version for {advisory} in {module}")
    return advisory, module, version


def read_policy(markdown, today):
    if markdown.count(START) != 1 or markdown.count(END) != 1:
        raise GateError("Expected exactly one vulnerability exception block")
    block = markdown.split(START, 1)[1].split(END, 1)[0]
    match = re.fullmatch(r"\s*```json\s*\n(.*?)\n```\s*", block, re.DOTALL)
    if match is None:
        raise GateError("Expected one JSON fence inside the exception markers")
    try:
        document = DECODER.decode(match[1])
    except ValueError as error:
        raise GateError("Invalid vulnerability exception JSON") from error
    if (not isinstance(document, dict) or set(document) != {"schema_version", "exceptions"}
            or type(document["schema_version"]) is not int or document["schema_version"] != 1
            or not isinstance(document["exceptions"], list)):
        raise GateError("Unsupported vulnerability exception schema")
    result = {}
    for row in document["exceptions"]:
        if not isinstance(row, dict) or set(row) != FIELDS:
            raise GateError("Every exception needs only id, module, version, reason, expires and evidence")
        key = scope(row["id"], row["module"], row["version"])
        if key in result:
            raise GateError(f"Duplicate exception scope: {key}")
        if (not isinstance(row["reason"], str) or not row["reason"].strip()
                or not isinstance(row["evidence"], list) or not row["evidence"]
                or not all(isinstance(item, str) and item.strip() for item in row["evidence"])):
            raise GateError(f"Exception lacks reason or evidence: {key}")
        expiry = row["expires"]
        if not isinstance(expiry, str) or not re.fullmatch(r"[0-9]{4}-[0-9]{2}-[0-9]{2}", expiry):
            raise GateError(f"Invalid exception expiry: {key}")
        try:
            expires = dt.date.fromisoformat(expiry)
        except ValueError as error:
            raise GateError(f"Invalid exception expiry: {key}") from error
        if today >= expires:
            raise GateError(f"Exception expired at 00:00 UTC on {expiry}: {key}")
        result[key] = row
    return result


def read_scan(output):
    messages, offset = [], 0
    try:
        while offset < len(output):
            if output[offset].isspace():
                offset += 1
                continue
            message, offset = DECODER.raw_decode(output, offset)
            if not isinstance(message, dict) or len(message) != 1:
                raise GateError("Scanner message must contain exactly one JSON object field")
            messages.append(message)
    except ValueError as error:
        raise GateError("Malformed or truncated govulncheck JSON stream") from error
    if not messages or set(messages[0]) != {"config"}:
        raise GateError("Scanner output must start with its configuration")
    config = messages[0]["config"]
    if not isinstance(config, dict) or any(config.get(k) != v for k, v in EXPECTED_CONFIG.items()):
        raise GateError("Expected pinned govulncheck v1.10.0, Go 1.26.11, full source/symbol analysis")
    if sum("config" in item for item in messages) != 1:
        raise GateError("Scanner output contains multiple configurations")
    sboms = [item["SBOM"] for item in messages if "SBOM" in item]
    if len(sboms) != 1:
        raise GateError("Scanner output must include exactly one source inventory")
    sbom = sboms[0]
    if (not isinstance(sbom, dict) or sbom.get("go_version") != "go1.26.11"
            or not isinstance(sbom.get("roots"), list) or not sbom["roots"]
            or not all(isinstance(root, str) and root for root in sbom["roots"])
            or not isinstance(sbom.get("modules"), list) or not sbom["modules"]):
        raise GateError("Incomplete scanner source inventory")
    findings = set()
    for message in messages:
        kind, value = next(iter(message.items()))
        if kind not in {"config", "progress", "SBOM", "osv", "finding"} or not isinstance(value, dict):
            raise GateError(f"Unknown or malformed scanner message: {kind}")
        if kind != "finding":
            continue
        trace = value.get("trace")
        if not isinstance(trace, list) or not trace or not isinstance(trace[0], dict):
            raise GateError("Vulnerability finding has no affected module frame")
        affected = trace[0]
        findings.add(scope(value.get("osv"), affected.get("module"), affected.get("version")))
    return findings


def evaluate(output, markdown, *, today, scanner_exit):
    if scanner_exit != 0:
        raise GateError(f"govulncheck did not complete successfully (exit {scanner_exit})")
    exceptions = read_policy(markdown, today)
    findings = read_scan(output)
    unlisted = findings - exceptions.keys()
    if unlisted:
        raise GateError("Unlisted vulnerabilities:\n" + "\n".join(
            f"  {advisory} {module}@{version}" for advisory, module, version in sorted(unlisted)))
    stale = exceptions.keys() - findings
    if stale:
        raise GateError("Remove unused vulnerability exceptions:\n" + "\n".join(
            f"  {advisory} {module}@{version}" for advisory, module, version in sorted(stale)))
    return findings


def main():
    root = Path(__file__).resolve().parents[2]
    today = dt.datetime.now(dt.timezone.utc).date()
    try:
        markdown = (root / "docs/security/vuln-exceptions.md").read_text(encoding="utf-8")
        exceptions = read_policy(markdown, today)
        result = subprocess.run(["govulncheck", "-json", "-scan=symbol", "-mode=source", "./..."],
                                cwd=root, text=True, capture_output=True, check=False)
        (root / "govulncheck.json").write_text(result.stdout, encoding="utf-8")
        if result.stderr:
            print(result.stderr, file=sys.stderr, end="")
        # The protocol has no end marker: keep the complete captured output coupled
        # to this subprocess's actual exit status, and recheck expiry at completion.
        allowed = evaluate(result.stdout, markdown,
                           today=dt.datetime.now(dt.timezone.utc).date(),
                           scanner_exit=result.returncode)
        for key in sorted(allowed):
            row = exceptions[key]
            print(f"ALLOWED until {row['expires']} (UTC): {key[0]} {key[1]}@{key[2]}")
            print(f"  {row['reason']}")
        print(f"PASS: complete source scan; {len(allowed)} exact exception scopes; no unlisted findings")
        return 0
    except (GateError, OSError, UnicodeError) as error:
        print(f"Vulnerability gate failed: {error}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
