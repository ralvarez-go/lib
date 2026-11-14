#!/usr/bin/env python3
"""verify-history.py — prove the grafted modules kept their commits and dates.

Each module in this workspace was grafted from a source repository with
`git filter-repo --to-subdirectory-filter`, which rewrites hashes but keeps the author and committer
dates and the message. This script checks exactly that, per graft merge: every commit in the grafted
history must exist in the source repository with the same author date, committer date and subject.

    python3 scripts/verify-history.py [--source-root DIR]

Exits 1 when a grafted commit is not found in its source. The source repositories have to be present;
an archived clone still works, a deleted one makes the script skip that graft and say so.
"""
import argparse
import pathlib
import re
import subprocess
import sys

# grafted directory -> source repository under the source root
SOURCE = {
    'config': 'viperkit', 'conv': 'corekit', 'db/postgres': 'pgkit', 'db/sqlite': 'sqlitekit',
    'email': 'email', 'errkind': 'corekit', 'http/gin': 'ginkit', 'http/nethttp': 'restkit',
    'http/rest': 'restkit', 'lifecycle': 'svckit', 'mcpserver': 'mcpkit', 'nats': 'natskit',
    'outbox': 'outbox', 'protobuf': 'protokit', 'ratelimit': 'ratelimit',
    'resilience': 'resilience', 'rpc/connectrpc': 'connectrpckit', 'rpc/grpc': 'grpckit',
    'term': 'termkit', 'tick': 'tick', 'wails': 'wailskit', 'webpush': 'webpush',
}


def git(repo: str, *args: str) -> list[str]:
    out = subprocess.run(['git', '-C', repo, *args], capture_output=True, text=True)
    return [line for line in out.stdout.split('\n') if line]


def log(repo: str, rev: str | None = None) -> set[str]:
    """author date | committer date | subject for every commit reachable from rev."""
    rev = [rev] if rev else []
    return set(git(repo, 'log', '--format=%ad|%cd|%s', '--date=iso-strict', *rev))


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--source-root',
                    default=str(pathlib.Path.home() / 'Dev/active/libraries/ralvarez-go/archived'))
    args = ap.parse_args()
    root = pathlib.Path(args.source_root)

    rows, problems = [], 0
    for line in git('.', 'log', '--merges', '--format=%H|%P|%s'):
        found = re.search(r"graft-(\S+?)/(main|master)", line)
        if not found:
            continue
        parents = line.split('|')[1].split()
        if len(parents) < 2:
            continue
        dest = found.group(1).replace('-', '/')
        source = SOURCE.get(dest)
        if source is None or not (root / source).is_dir():
            rows.append((dest, source or '?', 0, '-', '-', 'source missing'))
            problems += 1
            continue
        grafted = log('.', parents[1])
        missing = grafted - log(str(root / source))
        dates = sorted(commit.split('|')[0] for commit in grafted)
        rows.append((dest, source, len(grafted), dates[0][:10] if dates else '-',
                     dates[-1][:10] if dates else '-', str(len(missing)) if missing else 'ok'))
        problems += bool(missing)

    print(f"{'module':16}{'source':16}{'commits':>8}{'oldest':>13}{'newest':>13}{'check':>10}")
    for dest, source, n, oldest, newest, status in sorted(rows):
        print(f'{dest:16}{source:16}{n:>8}{oldest:>13}{newest:>13}{status:>10}')
    total = sum(row[2] for row in rows)
    print(f'\n{len(rows)} grafts, {total} commits, {problems} with a problem')
    return 1 if problems else 0


if __name__ == '__main__':
    sys.exit(main())
