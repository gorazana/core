"""Run all Go tests, preserve JSONL evidence, and print failures on either OS."""
import argparse
import collections
import json
from pathlib import Path
import subprocess
import sys


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--race", action="store_true", help="enable Go race detection")
    args = parser.parse_args()
    command = ["go", "test", "-json", "-count=1"]
    if args.race:
        command.append("-race")
    command.append("./...")
    result = Path("go-tests.jsonl")
    with result.open("wb") as output:
        run = subprocess.run(command, stdout=output)

    counts = collections.Counter()
    output = collections.defaultdict(list)
    for line in result.read_text(encoding="utf-8").splitlines():
        event = json.loads(line)
        test = event.get("Test", "")
        key = (event.get("Package", ""), test)
        action = event["Action"]
        if event.get("Output"):
            if action == "build-output":
                print(event["Output"], end="")
            else:
                output[key].append(event["Output"])
        if action in ("pass", "fail", "skip"):
            counts[action] += bool(test)
            lines = output.pop(key, [])
            if action == "fail" or not test:
                print("".join(lines), end="")
    print("GO_TEST_SUMMARY=" + json.dumps(dict(counts), sort_keys=True))
    return run.returncode


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8")
    sys.exit(main())
