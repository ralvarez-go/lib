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
from datetime import datetime, timedelta, timezone
import pathlib
import re
import sys

from dulwich.objects import Commit
from dulwich.repo import Repo

ENCODING = 'utf-8'
MERGE_PARENT_COUNT = 2

# grafted directory -> source repository under the source root
SOURCE = {
    'config': 'viperkit', 'conv': 'corekit', 'db/postgres': 'pgkit', 'db/sqlite': 'sqlitekit',
    'email': 'email', 'errkind': 'corekit', 'http/gin': 'ginkit', 'http/nethttp': 'restkit',
    'http/rest': 'restkit', 'lifecycle': 'svckit', 'mcpserver': 'mcpkit', 'nats': 'natskit',
    'outbox': 'outbox', 'protobuf': 'protokit', 'ratelimit': 'ratelimit',
    'resilience': 'resilience', 'rpc/connectrpc': 'connectrpckit', 'rpc/grpc': 'grpckit',
    'term': 'termkit', 'tick': 'tick', 'wails': 'wailskit', 'webpush': 'webpush',
}


def iso_ts(epoch: int, tz_offset: int) -> str:
    return datetime.fromtimestamp(epoch, tz=timezone(timedelta(seconds=tz_offset))).isoformat()


def subject_of(commit: Commit) -> str:
    return commit.message.decode(ENCODING, errors='replace').split('\n', 1)[0].rstrip('\r')


def log(repo_path: str, rev: bytes | None = None) -> set[str]:
    """author date | committer date | subject for every commit reachable from rev."""
    with Repo(repo_path) as repo:
        start = rev if rev is not None else repo.head()
        entries: set[str] = set()
        for entry in repo.get_walker(include=[start]):
            commit = entry.commit
            if not isinstance(commit, Commit):
                continue
            ad = iso_ts(commit.author_time, commit.author_timezone)
            cd = iso_ts(commit.commit_time, commit.commit_timezone)
            entries.add(f'{ad}|{cd}|{subject_of(commit)}')
        return entries


def merge_commits(repo_path: str) -> list[tuple[list[bytes], str]]:
    with Repo(repo_path) as repo:
        merges: list[tuple[list[bytes], str]] = []
        for entry in repo.get_walker(include=[repo.head()]):
            commit = entry.commit
            if isinstance(commit, Commit) and len(commit.parents) >= MERGE_PARENT_COUNT:
                merges.append((list(commit.parents), subject_of(commit)))
        return merges


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--source-root',
                    default=str(pathlib.Path.home() / 'Dev/archived/libraries/ralvarez-go'))
    args = ap.parse_args()
    root = pathlib.Path(args.source_root)

    rows, problems = [], 0
    for parents, msg in merge_commits('.'):
        found = re.search(r"graft-(\S+?)/(main|master)", msg)
        if not found:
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
