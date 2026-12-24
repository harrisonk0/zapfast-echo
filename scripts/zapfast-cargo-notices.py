#!/usr/bin/env python3
"""Collect Cargo notices and exact MPL source; stop on unreviewed license expressions."""
import argparse
import json
from pathlib import Path
import re
import shutil
import sys

# A permissive branch can be selected when offered as an alternative. MPL files
# still travel as source. Do not silently bless an unreviewed GPL combination.
PERMISSIVE = {'0BSD', 'Apache-2.0', 'Apache-2.0 WITH LLVM-exception', 'BSD-2-Clause',
              'BSD-3-Clause', 'BSL-1.0', 'CC0-1.0', 'ISC', 'MIT', 'MIT-0', 'OpenSSL',
              'Unlicense', 'Unicode-3.0', 'Unicode-DFS-2016', 'Zlib'}


def obligations(expr):
    stack = re.findall(r'[\w.-]+(?: WITH [\w.-]+)?|[()]', expr.replace('/', ' OR '))
    if re.sub(r'\s+', '', ''.join(stack)) != re.sub(r'\s+', '', expr.replace('/', ' OR ')):
        raise ValueError(f'unrecognized license expression {expr!r}')
    i = 0

    def atom():
        nonlocal i
        x = stack[i]
        i += 1
        if x == '(':
            x = either()
            if stack[i] != ')':
                raise ValueError('unbalanced license expression')
            i += 1
            return x
        return 0 if x in PERMISSIVE else 1 if x == 'MPL-2.0' else 2

    def both():
        nonlocal i
        x = atom()
        while i < len(stack) and stack[i] == 'AND':
            i += 1
            x = max(x, atom())
        return x

    def either():
        nonlocal i
        x = both()
        while i < len(stack) and stack[i] == 'OR':
            i += 1
            x = min(x, both())
        return x

    x = either()
    if i != len(stack):
        raise ValueError('unparsed license expression')
    return x


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('out', type=Path)
    p.add_argument('--supplements', type=Path, required=True)
    args = p.parse_args()
    reviewed = json.loads((args.supplements/'index.json').read_text())
    data = json.load(sys.stdin)
    nodes = {x['id']: x for x in data['resolve']['nodes']}
    pending = [data['resolve']['root']]
    seen = set()
    while pending:
        i = pending.pop()
        if i not in seen:
            seen.add(i)
            pending += [x['pkg'] for x in nodes[i]['deps'] if any(k['kind'] != 'dev' for k in x['dep_kinds'])]
    texts, unresolved = {}, []
    for pkg in sorted(data['packages'], key=lambda x: (x['name'],x['version'])):
        if pkg['id'] not in seen:
            continue
        name, vers = pkg['name'], pkg['version']
        source = pkg['source'] or 'ZapFast Echo client source'
        expr = pkg['license']
        label = f'{name} {vers}: {expr} ({source})'
        supplement = reviewed.get(f'{name} {vers}', {})
        if supplement and supplement['expression'] != expr:
            raise SystemExit(f'Licence expression changed for {name} {vers}')
        requirement = obligations(expr) if expr else 2
        if requirement == 2 and not supplement.get('reviewed_license_expression', False):
            unresolved.append(label)
            continue
        home = Path(pkg['manifest_path']).parent
        files = {}
        if given := pkg['license_file']:
            f = home/given
            files[f] = given
        for folder in (home,*home.parents):
            for f in folder.iterdir():
                if f.is_file() and re.match(r'^(licen[cs]e|copying|notice|unlicense)(?:[._-]|$)',f.name,re.I):
                    files.setdefault(f, f.name)
            if any((folder/marker).exists() for marker in ('.cargo-ok','.cargo-checksum.json','.git')) or folder == Path.cwd() or folder == Path.home():
                break
        for f in supplement.get('crate_paths', []):
            files[home/f] = f
        for f in supplement.get('files', []):
            files[args.supplements/f] = f
        if not files or any(not f.is_file() for f in files):
            unresolved.append(label+' (required licence text not located)')
            continue
        text = supplement.get('provenance', '')
        texts[label] = text + '\n' + '\n'.join(
            f'--- {rel} ---\n{f.read_text(encoding="utf-8-sig")}\n'
            for f, rel in sorted(files.items(), key=lambda item: (item[1],item[0])))
        if requirement == 1:
            if not (pkg['source'] or '').startswith('registry+'):
                unresolved.append(label+' (MPL git workspace needs full source review)')
                continue
            tree = args.out/'cargo-mpl-source'/f'{name}-{vers}'
            shutil.copytree(home,tree,symlinks=True,ignore=shutil.ignore_patterns('.cargo-ok'))
            (tree/'DISTRIBUTION-NOTICES.txt').write_text(label+'\n'+texts[label], encoding='utf-8')
    if unresolved:
        raise SystemExit('Unreviewed Cargo licenses:\n'+'\n'.join(unresolved))
    with (args.out/'CARGO-LICENSES.txt').open('w', encoding='utf-8') as out:
        for label, notice in texts.items():
            out.write(f'{label}\n{notice}\n')


if __name__ == '__main__':
    main()
