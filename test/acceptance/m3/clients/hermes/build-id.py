"""Harness only (#384, fact H1 of test/acceptance/m3/spikes.md).

The proof of the Hermes build of one run, as one line. The runner keeps the line as
client_version of the record. `hermes --version` names no revision for a build from a
git archive, so this script compares the files: for each .py file of the commit, the
blob id that git has must equal the blob id of the file in the folder that this Python
imports hermes_cli from. Other files are not read: git archive changes the line ends
of the .ps1 files (seen in the work on step R2, part 1, of #384; spikes.md has no
block for it), and Hermes runs none of them here. The script reads the checkout with
--no-lazy-fetch and writes nothing.

usage: <venv>/bin/python -I build-id.py <checkout> <commit>
"""

import hashlib
import importlib.util
import os
import subprocess
import sys

NOT_PROVEN = "Hermes build not proven: "


def git(checkout, *args):
    """Runs one read-only git command in the checkout, and returns its stdout or None."""
    try:
        done = subprocess.run(["git", "--no-lazy-fetch", "-C", checkout, *args], capture_output=True)
    except OSError:
        return None
    return done.stdout if done.returncode == 0 else None


def main(checkout, asked):
    spec = importlib.util.find_spec("hermes_cli")
    if spec is None or not spec.origin:
        return NOT_PROVEN + "this Python finds no hermes_cli"
    folder = os.path.dirname(os.path.dirname(spec.origin))
    found = git(checkout, "rev-parse", "--verify", "--quiet", asked + "^{commit}")
    if found is None:
        return NOT_PROVEN + f"{checkout} has no commit {asked}"
    commit = found.decode().strip()
    tree = git(checkout, "ls-tree", "-r", "-z", commit)
    if tree is None:
        return NOT_PROVEN + f"git ls-tree of {commit} failed in {checkout}"
    total = same = 0
    for entry in tree.split(b"\0"):
        head, _, path = entry.partition(b"\t")
        if not path.endswith(b".py"):
            continue
        total += 1
        try:
            with open(os.path.join(os.fsencode(folder), path), "rb") as f:
                data = f.read()
        except OSError:
            continue
        if hashlib.sha1(b"blob %d\0" % len(data) + data).hexdigest() == head.split()[2].decode():
            same += 1
    if total == 0 or same != total:
        return NOT_PROVEN + f"{same} of {total} .py files of {commit} are the files of {folder}"
    return f"Hermes {commit}: {total} of {total} .py files of the commit are the files of {folder}"


if __name__ == "__main__":
    if len(sys.argv) != 3:
        print(NOT_PROVEN + "usage: build-id.py <checkout> <commit>")
    else:
        print(main(sys.argv[1], sys.argv[2]))
