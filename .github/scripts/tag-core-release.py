"""Create one immutable minor tag for an explicitly approved, verified main push."""

import json
import os
import re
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


def create_release(api, environ, event):
    if (environ.get("GITHUB_REPOSITORY") != "gorazana/core"
            or environ.get("GITHUB_REF") != "refs/heads/main"
            or environ.get("GITHUB_EVENT_NAME") != "push"):
        raise ReleaseError("Release tagging is restricted to pushes on gorazana/core main")
    sha = environ.get("GITHUB_SHA", "")
    if not SHA.fullmatch(sha):
        raise ReleaseError("The verified commit must be a complete lowercase Git SHA")
    if not isinstance(event, dict):
        raise ReleaseError("Expected a GitHub push event")
    head = event.get("head_commit")
    repository = event.get("repository")
    if (not isinstance(head, dict) or not isinstance(repository, dict)
            or repository.get("full_name") != "gorazana/core"
            or event.get("ref") != "refs/heads/main" or event.get("after") != sha
            or event.get("deleted") is not False or head.get("id") != sha
            or not isinstance(head.get("message"), str) or MARKER not in head["message"]):
        raise ReleaseError("Push payload does not approve a release of this exact main commit")

    def require_current_main():
        current = reference(api("/git/ref/heads/main"), "refs/heads/main")
        if git_object(current["object"]) != ("commit", sha):
            raise ReleaseError("main moved after verification; no further tag will be created")

    for _ in range(3):
        require_current_main()
        tags = api("/git/matching-refs/tags/")
        if not isinstance(tags, list):
            raise ReleaseError("Expected the complete Git tag reference list")
        names = set()
        stable = []
        for item in tags:
            name = reference(item)["ref"]
            if name in names:
                raise ReleaseError("Duplicate tag reference in GitHub response")
            names.add(name)
            match = STABLE_TAG.fullmatch(name)
            if match:
                stable.append((int(match[1]), int(match[2]), item))
        # A rerun must not allocate another version for an already released commit.
        for minor, patch, item in sorted(stable, key=lambda entry: entry[:2], reverse=True):
            if minor >= 3 and patch == 0 and target_commit(api, item) == sha:
                require_current_main()
                return item["ref"].removeprefix("refs/tags/"), False
        minor = max([2] + [entry[0] for entry in stable]) + 1
        tag = f"v0.{minor}.0"
        tag_ref = "refs/tags/" + tag
        require_current_main()
        try:
            created = api("/git/refs", {"ref": tag_ref, "sha": sha})
        except APIError as error:
            if error.status != 422:
                raise
            # 422 also means invalid data or spam. Retry only a confirmed collision.
            try:
                collision = reference(api("/git/ref/tags/" + tag), tag_ref)
            except APIError as lookup_error:
                if lookup_error.status == 404:
                    raise error from None
                raise
            if target_commit(api, collision) == sha:
                require_current_main()
                return tag, False
            continue
        created = reference(created, tag_ref)
        if git_object(created["object"]) != ("commit", sha):
            raise ReleaseError("Tag creation returned an unexpected target; inspect GitHub before retrying")
        return tag, True
    raise ReleaseError("Release tag collisions exceeded three attempts; no ref was overwritten")


def main():
    try:
        with open(os.environ["GITHUB_EVENT_PATH"], encoding="utf-8") as source:
            event = json.load(source)
        tag, created = create_release(GitHubAPI(os.environ.get("GH_TOKEN")), os.environ, event)
        action = "Created" if created else "Already released as"
        print(f"{action} {tag} at verified commit {os.environ['GITHUB_SHA']}")
    except (ReleaseError, OSError, ValueError, KeyError) as error:
        print(f"Release gate failed: {error}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
