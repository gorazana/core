"""Select an earlier architecture baseline without ever comparing a candidate to itself."""

import json
import os
from pathlib import Path
import re
import subprocess
import sys


COMMIT = re.compile(r"(?:[0-9a-f]{40}|[0-9a-f]{64})\Z")
RELEASE = re.compile(r"v0\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\Z")


class BaseSelectionError(Exception):
    pass


def git(root, *args):
    result = subprocess.run(["git", *args], cwd=root, text=True, capture_output=True)
    if result.returncode:
        raise BaseSelectionError("git " + " ".join(args) + ": " + result.stderr.strip())
    return result.stdout.strip()


def commit(root, ref):
    return git(root, "rev-parse", "--verify", "--end-of-options", ref + "^{commit}")


def explicit_base(root, value, candidate):
    if not isinstance(value, str) or not COMMIT.fullmatch(value):
        raise BaseSelectionError("event must supply the complete prior base commit SHA")
    base = commit(root, value)
    if base == candidate:
        raise BaseSelectionError("architecture base must not be the candidate commit")
    return base


def prior_release(root, candidate):
    releases = []
    for tag in git(root, "tag", "--merged", candidate, "--list", "v0.*.*").splitlines():
        version = RELEASE.fullmatch(tag)
        if version is None:
            continue
        base = commit(root, "refs/tags/" + tag)
        # Peeling the tag also excludes annotated tags and every other alias
        # pointing at this candidate, not just the event's current tag name.
        if base != candidate:
            releases.append(((int(version[1]), int(version[2])), base))
    if not releases:
        raise BaseSelectionError("no prior reachable v0.MINOR.PATCH release is available; fetch complete release history")
    return max(releases, key=lambda release: release[0])[1]


def select_base(root, env, event):
    if not isinstance(event, dict):
        raise BaseSelectionError("GitHub event must be an object")
    sha = env.get("GITHUB_SHA", "")
    if not COMMIT.fullmatch(sha):
        raise BaseSelectionError("GITHUB_SHA must identify the complete candidate commit")
    candidate = commit(root, sha)
    if candidate != commit(root, "HEAD"):
        raise BaseSelectionError("GITHUB_SHA does not match the checked-out candidate")
    if git(root, "rev-parse", "--is-shallow-repository") != "false":
        raise BaseSelectionError("architecture comparison requires complete Git history")
    name, ref = env.get("GITHUB_EVENT_NAME"), env.get("GITHUB_REF", "")
    if name == "pull_request":
        pull_request = event.get("pull_request")
        base = pull_request.get("base") if isinstance(pull_request, dict) else None
        return explicit_base(root, base.get("sha") if isinstance(base, dict) else None, candidate)
    if name == "push" and ref.startswith("refs/heads/"):
        before = event.get("before")
        if isinstance(before, str) and COMMIT.fullmatch(before) and set(before) == {"0"}:
            return prior_release(root, candidate)
        return explicit_base(root, before, candidate)
    if name == "workflow_dispatch" or name == "push" and ref.startswith("refs/tags/"):
        return prior_release(root, candidate)
    raise BaseSelectionError("unsupported event for architecture comparison")


def main():
    try:
        event_path, env_path = os.environ.get("GITHUB_EVENT_PATH"), os.environ.get("GITHUB_ENV")
        if not event_path or not env_path:
            raise BaseSelectionError("GITHUB_EVENT_PATH and GITHUB_ENV are required")
        with open(event_path, encoding="utf-8") as source:
            event = json.load(source)
        base = select_base(Path.cwd(), os.environ, event)
        with open(env_path, "a", encoding="utf-8", newline="\n") as output:
            output.write("GORAZANA_ARCHTEST_BASE=" + base + "\n")
        print("Architecture comparison base: " + base)
        return 0
    except (BaseSelectionError, OSError, ValueError) as error:
        print("architecture base: " + str(error), file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
