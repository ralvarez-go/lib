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
import pathlib
import re
import subprocess
import sys

# The day `task tag` began refusing a tag that does not name its module's code.
FREEZE = '2026-11-20'
VERSION_RE = re.compile(r'^## \[?(\d+\.\d+\.\d+)\]?', re.MULTILINE)


def git(repo: pathlib.Path, *args: str) -> subprocess.CompletedProcess:
    return subprocess.run(['git', '-C', str(repo), *args], capture_output=True, text=True)


def semver_key(v: str) -> tuple[int, ...]:
    return tuple(int(x) for x in v.split('.'))


def latest_tag(repo: pathlib.Path, module: str) -> str | None:
    out = git(repo, 'tag', '--list', f'{module}/v*').stdout.split()
    if not out:
        return None
    return max(out, key=lambda t: semver_key(t.rsplit('/v', 1)[1])).rsplit('/v', 1)[1]


def tag_commit(repo: pathlib.Path, tag: str) -> str | None:
    return git(repo, 'rev-parse', '-q', '--verify', f'{tag}^{{commit}}').stdout.strip() or None


def commit_date(repo: pathlib.Path, commit: str) -> str:
    return git(repo, 'show', '-s', '--format=%cs', commit).stdout.strip()


def touches_module(repo: pathlib.Path, commit: str, module: str) -> bool | None:
    if not git(repo, 'rev-parse', '-q', '--verify', f'{commit}^').stdout.strip():
        return None  # root commit: nothing to compare against
    return git(repo, 'diff', '--quiet', f'{commit}^', commit, '--', module).returncode == 0


def is_test_module(module: str) -> bool:
    """A `<module>/tests/<name>` module holds container-backed tests: never released, never tagged."""
    return '/tests/' in f'/{module}/'


def modules(repo: pathlib.Path) -> list[str]:
    return sorted(
        m for m in (str(p.parent.relative_to(repo)) for p in repo.rglob('go.mod') if '.git' not in p.parts)
        if not is_test_module(m)
    )


def changelog_version(repo: pathlib.Path, module: str) -> str | None:
    p = repo / module / 'CHANGELOG.md'
    if not p.exists():
        return 'missing'
    m = VERSION_RE.search(p.read_text(encoding='utf-8', errors='ignore'))
    return m.group(1) if m else None


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument('--root', default='.', help='workspace root (default: cwd)')
    ap.add_argument('--strict', action='store_true',
                    help='tag placement fatal for every tag, not only those cut after FREEZE')
    ap.add_argument('--quiet', action='store_true', help='only print problems')
    args = ap.parse_args()
    repo = pathlib.Path(args.root).resolve()

    failed, warned = [], []
    for module in modules(repo):
        tag = latest_tag(repo, module)
        notes = changelog_version(repo, module)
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
                if args.strict or commit_date(repo, commit) >= FREEZE:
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
