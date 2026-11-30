"""Create one immutable minor tag for an explicitly approved, verified main commit."""

import json
import os
import re
from pathlib import Path
import sys
import urllib.error
import urllib.request


SHA = re.compile(r"[0-9a-f]{40}")
STABLE_TAG = re.compile(r"refs/tags/v0\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)")
MARKER = "[release:next-minor]"


class ReleaseError(Exception):
    pass


class APIError(ReleaseError):
    def __init__(self, status, message):
        super().__init__(message)
        self.status = status


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


class GitHubAPI:
    def __init__(self, token, opener=None):
        if not token:
            raise ReleaseError("The job's GitHub token is required")
        self.opener = opener or urllib.request.build_opener(NoRedirect)
        self.headers = {
            "Authorization": "Bearer " + token,
            "Accept": "application/vnd.github+json",
            "Content-Type": "application/json",
            "X-GitHub-Api-Version": "2026-03-10",
        }

    def __call__(self, path, payload=None):
        method = "GET" if payload is None else "POST"
        request = urllib.request.Request(
            "https://api.github.com/repos/gorazana/core" + path,
            data=None if payload is None else json.dumps(payload).encode(),
            headers=self.headers,
            method=method,
        )
        try:
            with self.opener.open(request, timeout=30) as response:
                if response.status != (200 if payload is None else 201):
                    raise ReleaseError("Unexpected GitHub API response status")
                # matching-refs is not paginated; never silently accept a partial list.
                if 'rel="next"' in response.headers.get("Link", ""):
                    raise ReleaseError("Unexpected paginated GitHub API response")
                return json.load(response)
        except urllib.error.HTTPError as error:
            raise APIError(error.code, f"GitHub API {method} {path}: HTTP {error.code}") from None
        except (urllib.error.URLError, TimeoutError, ValueError) as error:
            raise ReleaseError("GitHub API transport or JSON response failed") from error


def git_object(value):
    if not isinstance(value, dict) or value.get("type") not in ("commit", "tag"):
        raise ReleaseError("Expected a Git commit or annotated tag object")
    sha = value.get("sha")
    if not isinstance(sha, str) or not SHA.fullmatch(sha):
        raise ReleaseError("Unexpected Git object SHA")
    return value["type"], sha


def reference(value, expected=None):
    if not isinstance(value, dict) or not isinstance(value.get("ref"), str):
        raise ReleaseError("Unexpected Git reference response")
    name = value["ref"]
    if (expected is not None and name != expected) or (expected is None and not name.startswith("refs/tags/")):
        raise ReleaseError("GitHub returned an unexpected reference")
    git_object(value.get("object"))
    return value


def target_commit(api, value):
    kind, sha = git_object(value["object"])
    seen = set()
    while kind == "tag":
        if sha in seen or len(seen) >= 8:
            raise ReleaseError("Annotated tag chain is cyclic or exceeds eight objects")
        seen.add(sha)
        annotated = api("/git/tags/" + sha)
        if not isinstance(annotated, dict) or annotated.get("sha") != sha:
            raise ReleaseError("Unexpected annotated tag response")
        kind, sha = git_object(annotated.get("object"))
    return sha


def declared_release(source):
    # Read the CLI's canonical, gofmt-formatted constant from the checked-out commit.
    values = re.findall(r'^const DevelopmentVersion = "(v0\.(?:0|[1-9][0-9]*)\.0)"$', source, re.MULTILINE)
    if len(values) != 1:
        raise ReleaseError("Expected one literal v0.N.0 DevelopmentVersion in internal/corecompat/range.go")
    return values[0]


def create_release(api, environ, event, tag):
    event_name = environ.get("GITHUB_EVENT_NAME")
    if (environ.get("GITHUB_REPOSITORY") != "gorazana/core"
            or environ.get("GITHUB_REF") != "refs/heads/main"
            or event_name not in ("push", "workflow_dispatch")):
        raise ReleaseError("Release tagging is restricted to approved pushes or manual runs on gorazana/core main")
    sha = environ.get("GITHUB_SHA", "")
    if not isinstance(sha, str) or not SHA.fullmatch(sha):
        raise ReleaseError("The verified commit must be a complete lowercase Git SHA")
    if not isinstance(event, dict):
        raise ReleaseError("Expected a GitHub release approval event")
    repository = event.get("repository")
    if event_name == "push":
        head = event.get("head_commit")
        if (not isinstance(head, dict) or not isinstance(repository, dict)
                or repository.get("full_name") != "gorazana/core"
                or event.get("ref") != "refs/heads/main" or event.get("after") != sha
                or event.get("deleted") is not False or head.get("id") != sha
                or not isinstance(head.get("message"), str) or MARKER not in head["message"]):
            raise ReleaseError("Push payload does not approve a release of this exact main commit")
    else:
        inputs = event.get("inputs")
        approval = inputs.get("release_minor") if isinstance(inputs, dict) else None
        # GitHub's event payload may encode a boolean input as its string value.
        # Accept neither other truthy values nor a tag named "main".
        if (not isinstance(repository, dict) or repository.get("full_name") != "gorazana/core"
                or event.get("ref") not in ("main", "refs/heads/main")
                or (approval is not True and approval != "true")):
            raise ReleaseError("Manual payload does not explicitly approve a release on main")
        # A dispatch has no authoritative push head_commit. Read the immutable
        # Git commit instead of manufacturing or trusting push payload fields.
        commit = api("/git/commits/" + sha)
        if (not isinstance(commit, dict) or commit.get("sha") != sha
                or not isinstance(commit.get("message"), str) or MARKER not in commit["message"]):
            raise ReleaseError("The verified main commit does not approve the next minor release")

    def require_current_main():
        current = reference(api("/git/ref/heads/main"), "refs/heads/main")
        if git_object(current["object"]) != ("commit", sha):
            raise ReleaseError("main moved after verification; no further tag will be created")

    tag_ref = "refs/tags/" + tag
    if not STABLE_TAG.fullmatch(tag_ref) or not tag.endswith(".0"):
        raise ReleaseError("Expected a stable v0 minor release declaration")

    def existing_release(item):
        if target_commit(api, item) != sha:
            raise ReleaseError(f"{tag} already points to another commit; no tag was written")
        require_current_main()
        return tag, False

    require_current_main()
    tags = api("/git/matching-refs/tags/")
    if not isinstance(tags, list):
        raise ReleaseError("Expected the complete Git tag reference list")
    by_ref = {}
    latest_minor = 2
    for item in tags:
        name = reference(item)["ref"]
        if name in by_ref:
            raise ReleaseError("Duplicate tag reference in GitHub response")
        by_ref[name] = item
        match = STABLE_TAG.fullmatch(name)
        if match:
            latest_minor = max(latest_minor, int(match[1]))
    if tag_ref in by_ref:
        return existing_release(by_ref[tag_ref])
    expected = f"v0.{latest_minor + 1}.0"
    if tag != expected:
        raise ReleaseError(f"Candidate declares {tag}, but the next stable minor is {expected}; no tag was written")
    for name, item in by_ref.items():
        match = STABLE_TAG.fullmatch(name)
        if match and int(match[1]) >= 3 and match[2] == "0" and target_commit(api, item) == sha:
            raise ReleaseError(f"This commit is already released as {name}; no tag was written")

    require_current_main()
    try:
        created = api("/git/refs", {"ref": tag_ref, "sha": sha})
    except APIError as error:
        if error.status != 422:
            raise
        # Distinguish an identical concurrent release from unrelated validation errors.
        try:
            collision = reference(api("/git/ref/tags/" + tag), tag_ref)
        except APIError as lookup_error:
            if lookup_error.status == 404:
                raise error from None
            raise
        return existing_release(collision)
    created = reference(created, tag_ref)
    if git_object(created["object"]) != ("commit", sha):
        raise ReleaseError("Tag creation returned an unexpected target; inspect GitHub before retrying")
    return tag, True


def main():
    try:
        with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf-8") as source:
            event = json.load(source)
        source = Path(__file__).resolve().parents[2] / "internal/corecompat/range.go"
        tag, created = create_release(GitHubAPI(os.environ.get("GH_TOKEN")), os.environ, event,
                                      declared_release(source.read_text(encoding="utf-8")))
        action = "Created" if created else "Already released as"
        print(f"{action} {tag} at verified commit {os.environ['GITHUB_SHA']}")
    except (ReleaseError, OSError, ValueError, KeyError) as error:
        print(f"Release gate failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())

