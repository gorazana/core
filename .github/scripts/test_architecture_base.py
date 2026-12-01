"""Exercise architecture comparison selection against real temporary Git history."""

import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


SCRIPT = Path(__file__).with_name("architecture-base.py").resolve()


class ArchitectureBaseTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.name", "Architecture Test")
        self.git("config", "user.email", "archtest@example.test")
        self.commit_number = 0

    def git(self, *args):
        result = subprocess.run(["git", *args], cwd=self.root, text=True,
                                capture_output=True, check=True)
        return result.stdout.strip()

    def commit(self):
        self.commit_number += 1
        (self.root / "value.txt").write_text(str(self.commit_number), encoding="utf-8")
        self.git("add", "value.txt")
        self.git("commit", "-qm", "fixture " + str(self.commit_number))
        return self.git("rev-parse", "HEAD")

    def select(self, event_name, ref, event, **extra_env):
        event_path = self.root / "event.json"
        event_path.write_text(json.dumps(event), encoding="utf-8")
        output = self.root / "github-env"
        output.write_text("EXISTING=value\n", encoding="utf-8")
        env = {**os.environ, "GITHUB_EVENT_NAME": event_name, "GITHUB_REF": ref,
               "GITHUB_SHA": self.git("rev-parse", "HEAD"),
               "GITHUB_EVENT_PATH": str(event_path), "GITHUB_ENV": str(output),
               **extra_env}
        result = subprocess.run([sys.executable, str(SCRIPT)], cwd=self.root,
                                env=env, text=True, capture_output=True)
        return result, output.read_text(encoding="utf-8")

    def assert_selected(self, expected, event_name, ref, event, **extra_env):
        result, output = self.select(event_name, ref, event, **extra_env)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(output, "EXISTING=value\nGORAZANA_ARCHTEST_BASE=" + expected + "\n")

    def assert_rejected(self, event_name, ref, event, **extra_env):
        result, output = self.select(event_name, ref, event, **extra_env)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertEqual(output, "EXISTING=value\n")

    def test_pull_request_keeps_its_exact_base_sha(self):
        self.commit()
        self.git("tag", "v0.6.2")
        base = self.commit()
        self.commit()
        self.assert_selected(base, "pull_request", "refs/pull/4/merge",
                             {"pull_request": {"base": {"sha": base}}})

    def test_branch_push_keeps_before_instead_of_a_release_tag(self):
        self.commit()
        self.git("tag", "v0.6.2")
        before = self.commit()
        self.commit()
        self.assert_selected(before, "push", "refs/heads/main", {"before": before})

    def test_branch_creation_uses_a_prior_release(self):
        previous = self.commit()
        self.git("tag", "v0.6.2")
        self.commit()
        self.assert_selected(previous, "push", "refs/heads/new", {"before": "0" * 40})

    def test_manual_excludes_every_tag_on_candidate_including_annotated(self):
        previous = self.commit()
        self.git("tag", "v0.6.2")
        candidate = self.commit()
        self.git("tag", "v0.7.0")
        self.git("tag", "-a", "v0.8.0", "-m", "candidate alias")
        self.assert_selected(previous, "workflow_dispatch", "refs/heads/main", {},
                             GORAZANA_ARCHTEST_BASE=candidate)

    def test_tag_push_ignores_before_and_candidate_release_aliases(self):
        previous = self.commit()
        self.git("tag", "-a", "v0.6.2", "-m", "previous release")
        candidate = self.commit()
        self.git("tag", "v0.7.0")
        self.git("tag", "-a", "v0.9.0", "-m", "candidate alias")
        self.assert_selected(previous, "push", "refs/tags/v0.7.0", {"before": candidate})

    def test_release_order_is_numeric_and_only_reachable_stable_zero_major_counts(self):
        first = self.commit()
        self.git("tag", "v0.9.9")
        latest = self.commit()
        self.git("tag", "v0.10.0")
        self.commit()
        self.git("tag", "v1.0.0")
        self.git("tag", "v0.99.0-rc.1")
        self.git("tag", "v0.010.1")
        self.git("tag", "v0.11")
        self.git("checkout", "-qb", "unrelated", first)
        self.commit()
        self.git("tag", "v0.99.0")
        self.git("checkout", "-q", "main")
        self.assert_selected(latest, "workflow_dispatch", "refs/heads/main", {})

    def test_manual_and_tag_fail_closed_without_any_prior_release(self):
        self.commit()
        self.git("tag", "v0.7.0")
        self.git("tag", "-a", "v0.8.0", "-m", "same candidate")
        for event_name, ref in (("workflow_dispatch", "refs/heads/main"),
                                ("push", "refs/tags/v0.7.0")):
            with self.subTest(event=event_name):
                self.assert_rejected(event_name, ref, {})

    def test_unreachable_release_does_not_create_a_fallback(self):
        first = self.commit()
        self.commit()
        self.git("checkout", "-qb", "unrelated", first)
        self.commit()
        self.git("tag", "v0.6.2")
        self.git("checkout", "-q", "main")
        self.assert_rejected("workflow_dispatch", "refs/heads/main", {})

    def test_missing_explicit_base_fails_instead_of_falling_back_to_a_release(self):
        self.commit()
        self.git("tag", "v0.6.2")
        self.commit()
        self.assert_rejected("push", "refs/heads/main", {"before": "a" * 40})
        self.assert_rejected("pull_request", "refs/pull/4/merge", {})

    def test_explicit_comparison_with_candidate_is_rejected(self):
        candidate = self.commit()
        self.assert_rejected("push", "refs/heads/main", {"before": candidate})
        self.assert_rejected("pull_request", "refs/pull/4/merge",
                             {"pull_request": {"base": {"sha": candidate}}})

    def test_candidate_must_be_the_checked_out_commit(self):
        previous = self.commit()
        self.git("tag", "v0.6.2")
        self.commit()
        self.assert_rejected("workflow_dispatch", "refs/heads/main", {}, GITHUB_SHA=previous)


if __name__ == "__main__":
    unittest.main()
