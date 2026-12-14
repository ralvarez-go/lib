#!/usr/bin/env python3
"""verify-release.py — prove each module's tag describes the code it names.

A tag is the only release signal a consumer has. Two ways it goes wrong here:
the CHANGELOG stops short of the tag (so the consumer cannot read what changed),
or the tag names a commit that does not touch the module (so the version
describes some other change).

The first is always fatal. The second is grandfathered for tags cut before
FREEZE, when `task tag` started refusing them: those tags are published, and
moving a published tag breaks every consumer's checksum, so the honest record is
that they are historical. Tags cut after FREEZE must name their module's code.

    python3 scripts/verify-release.py            # the gate: CHANGELOG fatal, old tags warned
    python3 scripts/verify-release.py --strict   # pre-release audit: both fatal
"""
import argparse
from datetime import datetime, timedelta, timezone
import pathlib
import re
import sys

from dulwich.objects import Commit, Tag
from dulwich.refs import Ref
from dulwich.repo import Repo

# The day `task tag` began refusing a tag that does not name its module's code.
FREEZE = '2026-11-20'
VERSION_RE = re.compile(r'^## \[?(\d+\.\d+\.\d+)\]?', re.MULTILINE)
TAGS_PREFIX = b'refs/tags/'
ENCODING = 'utf-8'


def semver_key(v: str) -> tuple[int, ...]:
    return tuple(int(x) for x in v.split('.'))


def latest_tag(repo: Repo, module: str) -> str | None:
    prefix = f'{module}/v'
    tags: list[str] = []
    for ref in repo.refs.keys(base=TAGS_PREFIX):
        name = ref.removeprefix(TAGS_PREFIX).decode(ENCODING, errors='replace')
        if name.startswith(prefix):
            tags.append(name)
    if not tags:
        return None
    return max(tags, key=lambda t: semver_key(t.rsplit('/v', 1)[1])).rsplit('/v', 1)[1]


def tag_commit(repo: Repo, tag: str) -> Commit | None:
    ref = Ref(TAGS_PREFIX + tag.encode(ENCODING))
    if ref not in repo.refs:
        return None
    obj = repo[repo.refs[ref]]
    while isinstance(obj, Tag):
        obj = repo[obj.object[1]]
    return obj if isinstance(obj, Commit) else None


def commit_date(commit: Commit) -> str:
    tz = timezone(timedelta(seconds=commit.commit_timezone))
    return datetime.fromtimestamp(commit.commit_time, tz=tz).strftime('%Y-%m-%d')


def touches_module(repo: Repo, commit: Commit, module: str) -> bool | None:
    if not commit.parents:
        return None  # root commit: nothing to compare against
    parent = repo[commit.parents[0]]
    if not isinstance(parent, Commit):
        return None
    mod_bytes = module.encode(ENCODING)
    mod_prefix = mod_bytes + b'/'
    for paths, _, _ in repo.object_store.tree_changes(parent.tree, commit.tree):
        for path in paths:
            if path is not None and (path == mod_bytes or path.startswith(mod_prefix)):
                return False
    return True


def is_test_module(module: str) -> bool:
    """A `<module>/tests/<name>` module holds container-backed tests: never released, never tagged."""
    return '/tests/' in f'/{module}/'


def modules(repo_root: pathlib.Path) -> list[str]:
    return sorted(
        m for m in (str(p.parent.relative_to(repo_root)) for p in repo_root.rglob('go.mod') if '.git' not in p.parts)
        if not is_test_module(m)
    )


def changelog_version(repo_root: pathlib.Path, module: str) -> str | None:
    p = repo_root / module / 'CHANGELOG.md'
    if not p.exists():
        return 'missing'
    m = VERSION_RE.search(p.read_text(encoding=ENCODING, errors='ignore'))
    return m.group(1) if m else None


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--root', default='.', help='workspace root (default: cwd)')
    ap.add_argument('--strict', action='store_true',
                    help='tag placement fatal for every tag, not only those cut after FREEZE')
    ap.add_argument('--quiet', action='store_true', help='only print problems')
    args = ap.parse_args()
    repo_root = pathlib.Path(args.root).resolve()

    failed, warned = [], []
    with Repo(str(repo_root)) as repo:
        for module in modules(repo_root):
            tag = latest_tag(repo, module)
            notes = changelog_version(repo_root, module)
            fatal, warn = [], []

            if tag is None:
                fatal.append('no tag')
            elif notes == 'missing':
                fatal.append('no CHANGELOG.md')
            elif notes is None:
                fatal.append('CHANGELOG.md has no version heading')
            elif notes != tag:
                fatal.append(f'CHANGELOG at {notes}, tag at {tag}')

            if tag is not None:
                commit = tag_commit(repo, f'{module}/v{tag}')
                if commit is None:
                    fatal.append(f'v{tag} does not resolve')
                elif touches_module(repo, commit, module) is True:
                    msg = f'v{tag} names a commit that does not touch {module}'
                    if args.strict or commit_date(commit) >= FREEZE:
                        fatal.append(msg)
                    else:
                        warn.append(msg + ' (grandfathered)')

            if fatal:
                failed.append((module, tag, notes, fatal))
            elif warn:
                warned.append((module, tag, warn))
            elif not args.quiet:
                print(f'ok    {module:20s} v{tag}')

    for module, tag, warn in warned:
        print(f'warn  {module:20s} ' + '; '.join(warn))
    for module, tag, notes, fatal in failed:
        print(f'FAIL  {module:20s} tag {tag or "-"} notes {notes or "-"}')
        for f in fatal:
            print(f'        {f}')

    if failed:
        print(f'\n{len(failed)} module(s) failing; {len(warned)} grandfathered.', file=sys.stderr)
        return 1
    print(f'\nrelease: {len(warned)} grandfathered tag(s); everything else matches its module.')
    return 0


if __name__ == '__main__':
    sys.exit(main())
