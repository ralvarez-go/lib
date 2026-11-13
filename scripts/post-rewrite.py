"""post-rewrite.py <repo>... — fixes the consumer rewrite cannot infer.

Four things the import rewrite gets wrong on its own:

1. The `corekit` split moved `SatInt32`/`SatUint32` to `conv`, so a call renamed to
   `errkind.SatInt32` is undefined.
2. That move leaves `errkind` imported and unused.
3. An import that already carried an alias can end up with two (`a b "path"`).
4. `pgkit` and `pgkit/pgerr` fold into one package, so a file that imported both ends up importing
   it twice.
"""
import pathlib, re, sys

SAT = ('SatInt32', 'SatUint32')
for root in [pathlib.Path(p) for p in sys.argv[1:]]:
    for p in root.rglob('*.go'):
        if '.git/' in str(p):
            continue
        s = p.read_text(); o = s
        # 1. the corekit root's saturating helpers moved to conv
        for name in SAT:
            s = s.replace(f'errkind.{name}', f'conv.{name}')
        if any(f'conv.{n}' in s for n in SAT) and '"go.ralva.dev/lib/conv"' not in s:
            s = s.replace('import (', 'import (\n\t"go.ralva.dev/lib/conv"', 1)
        # 2. an errkind import left unused by that move
        if '"go.ralva.dev/lib/errkind"' in s and not re.search(r'\berrkind\.', s.replace('"go.ralva.dev/lib/errkind"', '')):
            s = re.sub(r'\n\t(?:\w+ )?"go\.ralva\.dev/lib/errkind"', '', s)
        # 3. a double alias: `a b "path"` -> `a "path"`
        s = re.sub(r'^(\s*)([A-Za-z_]\w*) [A-Za-z_]\w* "(go\.ralva\.dev/lib/[^"]+)"$', r'\1\2 "\3"', s, flags=re.M)
        # 4. duplicate import lines inside one block
        lines = s.split('\n'); out = []; seen = set(); in_imports = False
        for line in lines:
            if line.startswith('import ('): in_imports = True
            elif in_imports and line.strip() == ')': in_imports = False
            if in_imports and re.match(r'^\t(?:\w+ )?"[^"]+"$', line):
                if line in seen: continue
                seen.add(line)
            out.append(line)
        s = '\n'.join(out)
        if s != o: p.write_text(s)
