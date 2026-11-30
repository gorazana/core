"""Validate inventory coverage; optionally compare the pinned Git source tree."""
import argparse
import collections
import json
from pathlib import Path
import subprocess

parser = argparse.ArgumentParser()
parser.add_argument('--source', help='Read-only enterprise-starter checkout with the pinned commit')
args = parser.parse_args()
root = Path(__file__).parent
document = json.loads((root / 'pages.json').read_text())
rows = document['files']
paths = [row['path'] for row in rows]
expected = (root / 'source-files.txt').read_text().splitlines()
assert len(paths) == len(set(paths)) == 257
assert paths == expected
for row in rows:
    assert row['classification'] in ('standard', 'special')
    assert row['surfaceRole'] in ('page', 'component', 'alias')
    assert row['kind'] in ('list', 'form', 'detail', 'settings', 'dashboard', 'wizard', 'special', 'fragment', 'alias')
    assert row['rationale'] and row['kitNeeds'] and row['sourceEvidence']
if args.source:
    files = subprocess.check_output(['git', '-C', args.source, 'ls-tree', '-r', '--name-only', document['sourceCommit']], text=True).splitlines()
    actual = [name for name in files if '/pages/' in name and name.endswith('.tsx') and '.test.' not in name and '.spec.' not in name]
    assert actual == paths
print(json.dumps({'pass': True, 'files': len(paths), 'classification': dict(collections.Counter(row['classification'] for row in rows)), 'roles': dict(collections.Counter(row['surfaceRole'] for row in rows)), 'checkedGitSource': bool(args.source)}))
