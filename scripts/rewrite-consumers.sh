#!/usr/bin/env bash
# rewrite-consumers.sh — one-time: move a consumer repository onto the go.ralva.dev/lib paths.
#
#   scripts/rewrite-consumers.sh <repo>...            # dry run: print what would change
#   scripts/rewrite-consumers.sh --apply <repo>...    # write the changes
#
# It rewrites import paths in *.go and go.mod, and renames the package qualifiers the old names used
# (`corekit.X` -> `errkind.X`). When the new name is already taken in a file — `gin` for the SDK,
# `mcpserver` for an app's own package — ours is imported as `<name>lib` (`ginlib`, `grpckitlib`),
# which is the convention in the workspace README.
#
# It rewrites paths only: the versions in go.mod still name the old tags, so run this AFTER the
# modules are published, then per repository:
#
#   go get <the paths printed at the end>@latest && go mod tidy && task lint test
#
# It refuses to write on a dirty tree. `--allow-dirty` overrides that, for a tree where the modified
# files cannot be touched by the rewrite (check with `git diff --name-only | xargs grep -l go.ralva.dev`).
set -euo pipefail

apply=0
allow_dirty=0
while [ $# -gt 0 ]; do
  case "$1" in
    --apply) apply=1; shift ;;
    --allow-dirty) allow_dirty=1; shift ;;
    *) break ;;
  esac
done
[ $# -gt 0 ] || { echo "usage: $0 [--apply] <repo>..." >&2; exit 2; }

python3 - "$apply" "$allow_dirty" "$@" <<'PY'
import pathlib, re, subprocess, sys

apply = sys.argv[1] == '1'
allow_dirty = sys.argv[2] == '1'
repos = [pathlib.Path(p).expanduser().resolve() for p in sys.argv[3:]]

# old import path -> new import path. Longest first: corekit/xconv before corekit.
MAP = [
    ('go.ralva.dev/corekit/xconv', 'go.ralva.dev/lib/conv'),
    ('go.ralva.dev/restkit/httpx', 'go.ralva.dev/lib/http/nethttp'),
    ('go.ralva.dev/grpckit/grpcretry', 'go.ralva.dev/lib/rpc/grpc/retry'),
    ('go.ralva.dev/ginkit/testkit', 'go.ralva.dev/lib/http/gin/gintest'),
    ('go.ralva.dev/mcpkit/mcphttp', 'go.ralva.dev/lib/mcpserver/http'),
    ('go.ralva.dev/mcpkit/mcpapp', 'go.ralva.dev/lib/mcpserver/ui'),
    ('go.ralva.dev/mcpkit/mcpconfig', 'go.ralva.dev/lib/mcpserver/config'),
    ('go.ralva.dev/mcpkit/mcpserver', 'go.ralva.dev/lib/mcpserver'),
    ('go.ralva.dev/viperkit/viperconfig', 'go.ralva.dev/lib/config/viper'),
    ('go.ralva.dev/viperkit/envconfig', 'go.ralva.dev/lib/config'),
    ('go.ralva.dev/termkit/huhform', 'go.ralva.dev/lib/term/huh'),
    ('go.ralva.dev/termkit/dates', 'go.ralva.dev/lib/term/datepicker'),
    ('go.ralva.dev/termkit/config', 'go.ralva.dev/lib/term/settings'),
    ('go.ralva.dev/pgkit/pgerr', 'go.ralva.dev/lib/db/postgres'),
    ('go.ralva.dev/pgkit/pgmetrics', 'go.ralva.dev/lib/db/postgres/metrics'),
    ('go.ralva.dev/corekit', 'go.ralva.dev/lib/errkind'),
    ('go.ralva.dev/svckit', 'go.ralva.dev/lib/lifecycle'),
    ('go.ralva.dev/restkit', 'go.ralva.dev/lib/http/rest'),
    ('go.ralva.dev/ginkit', 'go.ralva.dev/lib/http/gin'),
    ('go.ralva.dev/grpckit', 'go.ralva.dev/lib/rpc/grpc'),
    ('go.ralva.dev/connectrpckit', 'go.ralva.dev/lib/rpc/connectrpc'),
    ('go.ralva.dev/pgkit', 'go.ralva.dev/lib/db/postgres'),
    ('go.ralva.dev/sqlitekit', 'go.ralva.dev/lib/db/sqlite'),
    ('go.ralva.dev/mcpkit', 'go.ralva.dev/lib/mcpserver'),
    ('go.ralva.dev/viperkit', 'go.ralva.dev/lib/config'),
    ('go.ralva.dev/natskit', 'go.ralva.dev/lib/nats'),
    ('go.ralva.dev/wailskit', 'go.ralva.dev/lib/wails'),
    ('go.ralva.dev/termkit', 'go.ralva.dev/lib/term'),
    ('go.ralva.dev/protokit', 'go.ralva.dev/lib/protobuf'),
    # The identity and notifier surfaces, which moved to the deployments that implement their APIs.
    # Each keeps its old identifier as an alias: the new package leaves are `gin` and `client`, and
    # both collide with a framework import and with local variables.
    ('go.ralva.dev/identitygin', 'go.ralva.dev/identity/gin'),
    ('go.ralva.dev/identityotel', 'go.ralva.dev/identity/otel'),
    ('go.ralva.dev/identityclient', 'go.ralva.dev/ralvapass/client'),
    ('go.ralva.dev/notifierclient', 'go.ralva.dev/ralvasend/client'),
    ('go.ralva.dev/email', 'go.ralva.dev/lib/email'),
    ('go.ralva.dev/outbox', 'go.ralva.dev/lib/outbox'),
    ('go.ralva.dev/webpush', 'go.ralva.dev/lib/webpush'),
    ('go.ralva.dev/ratelimit', 'go.ralva.dev/lib/ratelimit'),
    ('go.ralva.dev/tick', 'go.ralva.dev/lib/tick'),
    ('go.ralva.dev/resilience', 'go.ralva.dev/lib/resilience'),
]
# Old package identifiers, for the qualifier rename. Everything else keeps its name.
OLD_IDENT = {
    'go.ralva.dev/corekit/xconv': 'xconv', 'go.ralva.dev/corekit': 'corekit',
    'go.ralva.dev/svckit': 'svckit', 'go.ralva.dev/restkit/httpx': 'httpx',
    'go.ralva.dev/restkit': 'restkit', 'go.ralva.dev/ginkit/testkit': 'testkit',
    'go.ralva.dev/ginkit': 'ginkit', 'go.ralva.dev/grpckit/grpcretry': 'grpcretry',
    'go.ralva.dev/grpckit': 'grpckit', 'go.ralva.dev/connectrpckit': 'connectrpckit',
    'go.ralva.dev/pgkit/pgerr': 'pgerr', 'go.ralva.dev/pgkit/pgmetrics': 'pgmetrics',
    'go.ralva.dev/pgkit': 'pgkit', 'go.ralva.dev/sqlitekit': 'sqlitekit',
    'go.ralva.dev/mcpkit/mcphttp': 'mcphttp', 'go.ralva.dev/mcpkit/mcpapp': 'mcpapp',
    'go.ralva.dev/mcpkit/mcpconfig': 'mcpconfig', 'go.ralva.dev/mcpkit/mcpserver': 'mcpserver',
    'go.ralva.dev/mcpkit': 'mcpkit', 'go.ralva.dev/viperkit/viperconfig': 'viperconfig',
    'go.ralva.dev/viperkit/envconfig': 'envconfig', 'go.ralva.dev/viperkit': 'viperkit',
    'go.ralva.dev/natskit': 'natskit', 'go.ralva.dev/wailskit': 'wailskit',
    'go.ralva.dev/termkit/huhform': 'huhform', 'go.ralva.dev/termkit/dates': 'dates',
    'go.ralva.dev/termkit/config': 'config', 'go.ralva.dev/termkit': 'termkit',
    'go.ralva.dev/protokit': 'protokit',
}
# Import paths whose new package name would collide, so the old identifier stays as an alias.
FORCED_ALIAS = {
    'go.ralva.dev/identitygin': 'identitygin',
    'go.ralva.dev/identityotel': 'identityotel',
    'go.ralva.dev/identityclient': 'identityclient',
    'go.ralva.dev/notifierclient': 'notifierclient',
}

IMPORT_RE = re.compile(r'^(?P<indent>\s*)(?:(?P<alias>[A-Za-z_][A-Za-z0-9_]*|\.|_)\s+)?"(?P<path>[^"]+)"', re.M)

def pkg_name(path: str) -> str:
    seg = path.rstrip('/').split('/')[-1]
    seg = re.sub(r'^v[0-9]+$', '', seg) or path.split('/')[-2]
    # `x/nats.go` is package nats, `y/foo-go` is package foo: the suffix is part of the path only.
    return re.sub(r'(\.go|-go|\.v[0-9]+)$', '', seg)

KEYS = sorted(MAP, key=lambda kv: len(kv[0]), reverse=True)


def map_path(path: str) -> tuple[str | None, str | None]:
    """The module a path belongs to and its new path. Subpackage imports match by prefix."""
    for old, new in KEYS:
        if path == old or path.startswith(old + '/'):
            return old, new + path[len(old):]
    return None, None


def rewrite_go(path: pathlib.Path) -> tuple[str, int]:
    src = path.read_text()
    imports = [(None if m.group('alias') == 'import' else m.group('alias'), m.group('path'), m.group('indent'))
               for m in IMPORT_RE.finditer(src)]
    moves = []
    for alias, p, _ in imports:
        module, new_path = map_path(p)
        if module:
            moves.append((alias, p, module, new_path))
    if not moves:
        return src, 0

    # Local names the file uses today, so a collision after the rename is visible.
    taken = {}
    for alias, p, _ in imports:
        taken.setdefault(alias or pkg_name(p), p)

    renames = []   # (old local name, new local name, old path, new path, alias to write or None)
    for alias, old_path, module, new_path in moves:
        old_local = alias or (OLD_IDENT.get(module) if old_path == module else pkg_name(old_path)) \
            or pkg_name(old_path)
        forced = FORCED_ALIAS.get(module)
        new_local = forced or alias or pkg_name(new_path)
        if not forced and new_local in taken and taken[new_local] != old_path:
            new_local = new_local + 'lib'
        renames.append((old_local, new_local, old_path, new_path,
                        None if new_local == pkg_name(new_path) and not alias else new_local))

    for old_local, new_local, old_path, new_path, alias in renames:
        src = re.sub(r'(?<![A-Za-z0-9_.])' + re.escape(old_local) + r'\.', new_local + '.', src)
        # An import that already carries an alias keeps it: only the path changes. Without one, an
        # alias is added only when the new package name is not what we want to call it.
        if alias is None:
            src = src.replace(f'"{old_path}"', f'"{new_path}"', 1)
        elif alias == new_local and not re.search(rf'\w+\s+"{re.escape(old_path)}"', src):
            src = src.replace(f'"{old_path}"', f'{new_local} "{new_path}"', 1)
        else:
            src = src.replace(f'"{old_path}"', f'"{new_path}"', 1)
    return src, len(renames)

changed_files = 0
for repo in repos:
    if not repo.is_dir():
        print(f'{repo}: not a directory', file=sys.stderr)
        sys.exit(2)
    dirty = subprocess.run(['git', '-C', str(repo), 'status', '--porcelain'],
                           capture_output=True, text=True).stdout.strip()
    if dirty and apply and not allow_dirty:
        print(f'{repo}: dirty tree, refusing to write. Commit or stash first.', file=sys.stderr)
        sys.exit(1)
    for f in sorted(repo.rglob('*.go')) + sorted(repo.rglob('go.mod')):
        if '.git/' in str(f) or '/node_modules/' in str(f):
            continue
        old = f.read_text()
        if f.name == 'go.mod':
            new = old
            for a, b in MAP:
                new = new.replace(a, b)
        else:
            new, n = rewrite_go(f)
        if new != old:
            changed_files += 1
            print(('wrote ' if apply else 'would change ') + str(f))
            if apply:
                f.write_text(new)
print(f'\n{changed_files} files {"rewritten" if apply else "to rewrite"} in {len(repos)} repositories')
if apply:
    print('next, per repository:')
    print('  go get ' + ' '.join(sorted({b for a, b in MAP})) + '@latest')
    print('  go mod tidy && task lint test')
PY
