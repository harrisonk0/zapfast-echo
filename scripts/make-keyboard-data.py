import pathlib, re, sys

# Take the wider SCOWL list, with its small-list subset used as a rank hint.
small, regular, dest = map(pathlib.Path, sys.argv[1:])
valid = re.compile(r"[a-z]{2,30}(?:'[a-z]{1,8})?\Z")
def words(path):
    with path.open(encoding='utf-8') as f:
        return {w for ln in f if valid.fullmatch(w := ln.strip())}
primary = words(small)
wide = words(regular) | primary
with dest.open('w', encoding='ascii') as f:
    for w in sorted(wide):
        f.write(('1' if w in primary else '2') + w + '\n')
print(f'{len(wide)} entries, of which {len(primary)} are in the small list')
