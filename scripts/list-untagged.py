#!/usr/bin/env python3
"""list-untagged.py — show every module whose own code moved since its latest tag.

`verify-release.py` reads the first numbered CHANGELOG heading, so an
`## [Unreleased]` block is invisible to the gate: a module can gain code, keep
its old tag, and still pass `task check`. That is the normal state between
releases, so this is a status report, not a gate — run it before a release
window and stop when it prints nothing.

    python3 scripts/list-untagged.py            # modules with unreleased changes
    python3 scripts/list-untagged.py --all      # every module, changed or not
    python3 scripts/list-untagged.py --strict   # exit 1 when anything is untagged

A module's own files exclude nested modules: `config` does not inherit
`config/viper`'s changes, `db/postgres` does not inherit `db/postgres/pgtest`'s. A `<module>/tests/<name>` module is
never listed (it is not released) but is still excluded from its parent's own files.
The tag is the exact `<dir>/v<digits>` prefix, compared numerically, so
`ratelimit/valkeytest/v0.1.0` never stands in for `ratelimit/v0.10.0`.
"""
import argparse
import pathlib
import re
import subprocess
import sys

TAG_VERSION_RE = re.compile(r'/v(\d+)\.(\d+)\.(\d+)$')
UNRELEASED_RE = re.compile(r'^##\s*\[?unreleased\]?\s*$', re.IGNORECASE)
HEADING_RE = re.compile(r'^##\s')


def git(repo: pathlib.Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(['git', '-C', str(repo), *args], capture_output=True, text=True)


def is_test_module(module: str) -> bool:
    """A `<module>/tests/<name>` module holds container-backed tests: never released, never tagged."""
    return '/tests/' in f'/{module}/'


def modules(repo: pathlib.Path, with_tests: bool = False) -> list[str]:
    found = (str(p.parent.relative_to(repo)) for p in repo.rglob('go.mod') if '.git' not in p.parts)
    return sorted(m for m in found if with_tests or not is_test_module(m))


def latest_tag(repo: pathlib.Path, module: str) -> str | None:
    out = [t for t in git(repo, 'tag', '--list', f'{module}/v[0-9]*').stdout.split() if TAG_VERSION_RE.search(t)]
    if not out:
        return None
    return max(out, key=lambda t: tuple(int(x) for x in TAG_VERSION_RE.search(t).groups())).rsplit('/v', 1)[1]


def changed_files(repo: pathlib.Path, tag: str, module: str, nested: list[str]) -> list[str]:
    pathspecs = [module] + [f':(exclude){n}' for n in nested]
    out = git(repo, 'diff', '--name-only', '-z', f'{module}/v{tag}', 'HEAD', '--', *pathspecs)
    return [p for p in out.stdout.split('\0') if p]


def unreleased_notes(repo: pathlib.Path, module: str) -> bool:
    p = repo / module / 'CHANGELOG.md'
    if not p.exists():
        return False
    lines = p.read_text(encoding='utf-8', errors='ignore').splitlines()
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
    repo = pathlib.Path(args.root).resolve()

    rows = []
    all_modules = modules(repo)
    every_module = modules(repo, with_tests=True)
    for module in all_modules:
        tag = latest_tag(repo, module)
        if tag is None:
            rows.append((module, '-', 0, 'no tag'))
            continue
        nested = [m for m in every_module if m.startswith(module + '/')]
        files = changed_files(repo, tag, module, nested)
        notes = unreleased_notes(repo, module)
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
