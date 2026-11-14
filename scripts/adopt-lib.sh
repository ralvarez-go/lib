#!/usr/bin/env bash
# adopt-lib.sh <repo> — move one consumer onto go.ralva.dev/lib, end to end.
#
#   rewrite the imports   scripts/rewrite-consumers.sh --apply --allow-dirty
#   pin the versions      every internal require -> the published tag
#   drop dead requires    a path that is a package inside a module, not a module
#   post-rewrite fixes    symbols that moved packages, double aliases, duplicate imports
#   verify                go mod tidy && go build ./...
#
# It refuses nothing: it is meant to be run on a repository the operator has already looked at.
set -euo pipefail

LIB=${LIB:-$HOME/Dev/active/libraries/ralvarez-go/lib}
repo=${1:?usage: adopt-lib.sh <repo>}
cd "$repo"

"$LIB/scripts/rewrite-consumers.sh" --apply --allow-dirty .

python3 - "$LIB" <<'PY'
import pathlib, re, subprocess, sys

lib = pathlib.Path(sys.argv[1])
# published module path -> version, from the tags
vers = {}
for tag in subprocess.run(['git', '-C', str(lib), 'tag'], capture_output=True, text=True).stdout.split():
    mod, version = tag.rsplit('/v', 1)
    vers['go.ralva.dev/lib/' + mod] = 'v' + version
# Modules outside this workspace that a consumer now requires at a version the rewrite cannot infer:
# the rewrite changes the path but carries the old version over, and the old version does not exist
# under the new path.
NONLIB = {
    'go.ralva.dev/identity/v3': 'v3.5.1',
    'go.ralva.dev/identity/gin': 'v0.11.0',
    'go.ralva.dev/identity/otel': 'v0.3.0',
    'go.ralva.dev/ralvapass/client': 'v0.21.0',
    'go.ralva.dev/ralvapass/flows': 'v0.1.0',
    'go.ralva.dev/ralvasend/client': 'v0.1.0',
}
# module paths (relative to lib), for the requires that must survive
mods = {p.parent.relative_to(lib).as_posix() for p in lib.rglob('go.mod') if '.git/' not in str(p)}

gomod = pathlib.Path('go.mod')
lines = []
for line in gomod.read_text().split('\n'):
    m = re.match(r'\s*(go\.ralva\.dev/\S+) (v\S+)', line)
    if m:
        path = m.group(1)
        if path.startswith('go.ralva.dev/lib/'):
            if path.removeprefix('go.ralva.dev/lib/') not in mods:
                continue                  # a package inside a module, not a module: no require
            if path in vers:
                line = line.replace(m.group(2), vers[path])
        elif path in NONLIB:
            line = line.replace(m.group(2), NONLIB[path])
    lines.append(line)
gomod.write_text('\n'.join(lines))
PY

python3 "$LIB/scripts/post-rewrite.py" .

# go.sum entries for the old paths (and for the pre-correction tags) are dead weight: drop them and
# let tidy re-resolve against what is published now.
grep -v '^go.ralva.dev/lib/' go.sum > go.sum.tmp 2>/dev/null || true
mv go.sum.tmp go.sum 2>/dev/null || true

go mod tidy

# pgx 5.12 added BatchResults.Tx and the published identity/v3 does not implement it; hold the whole
# estate at 5.11 until identity catches up (backlog 4tw613).
if grep -q 'github.com/jackc/pgx/v5' go.mod 2>/dev/null; then
  go get github.com/jackc/pgx/v5@v5.11.0 >/dev/null
  go mod tidy
fi

go build ./...
