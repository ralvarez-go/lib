#!/usr/bin/env python3
"""list-untagged.py: show every module whose own code moved since its latest tag.

`verify-release.py` reads the first numbered CHANGELOG heading, so an
`## [Unreleased]` block is invisible: a module can gain code, keep its old tag
and still pass `task check`. That is normal between releases, so this is a
status report, not a gate.

    python3 scripts/list-untagged.py            # modules with unreleased changes
    python3 scripts/list-untagged.py --all      # every module, changed or not
    python3 scripts/list-untagged.py --strict   # exit 1 when anything is untagged

A module's own files exclude nested modules (`config` does not inherit
`config/viper`), `<module>/tests/<name>` is never listed but is excluded from
its parent, and the tag is the exact `<dir>/v<digits>` prefix compared
numerically.
"""
import argparse
import pathlib
import re
import sys

from dulwich.objects import Commit, Tag
from dulwich.refs import Ref
from dulwich.repo import Repo

TAG_VERSION_RE = re.compile(r'/v(\d+)\.(\d+)\.(\d+)$')
UNRELEASED_RE = re.compile(r'^##\s*\[?unreleased\]?\s*$', re.IGNORECASE)
HEADING_RE = re.compile(r'^##\s')
TAGS_PREFIX = b'refs/tags/'
ENCODING = 'utf-8'


def is_test_module(module: str) -> bool:
    """A `<module>/tests/<name>` module holds container-backed tests: never released, never tagged."""
    return '/tests/' in f'/{module}/'


def modules(repo_root: pathlib.Path, with_tests: bool = False) -> list[str]:
    found = (str(p.parent.relative_to(repo_root)) for p in repo_root.rglob('go.mod') if '.git' not in p.parts)
    return sorted(m for m in found if with_tests or not is_test_module(m))


def latest_tag(repo: Repo, module: str) -> str | None:
    prefix = f'{module}/v'
    tags: list[str] = []
    for ref in repo.refs.keys(base=TAGS_PREFIX):
        name = ref.removeprefix(TAGS_PREFIX).decode(ENCODING, errors='replace')
        if name.startswith(prefix) and TAG_VERSION_RE.search(name):
            tags.append(name)
    if not tags:
        return None
    return max(
        tags,
        key=lambda t: tuple(int(x) for x in TAG_VERSION_RE.search(t).groups()),  # type: ignore[union-attr]
    ).rsplit('/v', 1)[1]


def tag_commit(repo: Repo, tag: str) -> Commit | None:
    ref = Ref(TAGS_PREFIX + tag.encode(ENCODING))
    if ref not in repo.refs:
        return None
    obj = repo[repo.refs[ref]]
    while isinstance(obj, Tag):
        obj = repo[obj.object[1]]
    return obj if isinstance(obj, Commit) else None


def changed_files(repo: Repo, tag: str, module: str, nested: list[str]) -> list[str]:
    start = tag_commit(repo, f'{module}/v{tag}')
    head = repo[repo.head()]
    if start is None or not isinstance(head, Commit):
        return []
    mod_prefix = f'{module}/'
    nested_prefixes = tuple(f'{n}/' for n in nested)
    paths_changed: set[str] = set()
    for paths, _, _ in repo.object_store.tree_changes(start.tree, head.tree):
        for raw_path in paths:
            if raw_path is None:
                continue
            p = raw_path.decode(ENCODING, errors='replace')
            if (p == module or p.startswith(mod_prefix)) and not (
                p in nested or p.startswith(nested_prefixes)
            ):
                paths_changed.add(p)
    return sorted(paths_changed)


def unreleased_notes(repo_root: pathlib.Path, module: str) -> bool:
    p = repo_root / module / 'CHANGELOG.md'
    if not p.exists():
        return False
    lines = p.read_text(encoding=ENCODING, errors='ignore').splitlines()
    for i, line in enumerate(lines):
        if not UNRELEASED_RE.match(line):
            continue
        for body in lines[i + 1:]:
            if HEADING_RE.match(body):
                return False
            if body.strip():
                return True
        return False
    return False


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--root', default='.', help='workspace root (default: cwd)')
    ap.add_argument('--all', action='store_true', help='list every module, changed or not')
    ap.add_argument('--strict', action='store_true', help='exit 1 when anything is untagged')
    args = ap.parse_args()
    repo_root = pathlib.Path(args.root).resolve()

    rows = []
    all_modules = modules(repo_root)
    every_module = modules(repo_root, with_tests=True)
    with Repo(str(repo_root)) as repo:
        for module in all_modules:
            tag = latest_tag(repo, module)
            if tag is None:
                rows.append((module, '-', 0, 'no tag'))
                continue
            nested = [m for m in every_module if m.startswith(module + '/')]
            files = changed_files(repo, tag, module, nested)
            notes = unreleased_notes(repo_root, module)
            if files or notes or args.all:
                rows.append((module, tag, len(files), 'unreleased' if notes else ''))

    untagged = [r for r in rows if r[2] or r[3] or r[1] == '-']
    shown = rows if args.all else untagged
    if shown:
        print(f'{"module":24s} {"tag":10s} {"files":>5s}  changelog')
        for module, tag, count, notes in shown:
            print(f'{module:24s} v{tag:<9s} {count:5d}  {notes}')
    if untagged:
        print(f'\n{len(untagged)} module(s) changed since their latest tag (advisory unless --strict).')

    return 1 if args.strict and untagged else 0


if __name__ == '__main__':
    sys.exit(main())
