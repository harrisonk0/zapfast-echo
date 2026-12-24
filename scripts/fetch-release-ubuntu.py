#!/usr/bin/env python3
"""Fetch release binaries and their complete Ubuntu source package inputs from signed indexes."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import io
import json
import lzma
import re
import shutil
import subprocess
from pathlib import Path
import tempfile
from urllib.parse import urlsplit

from build_runtime import sha

ROOT = Path(__file__).resolve().parent.parent


def paragraphs(stream):
    item, last = {}, None
    for line in stream:
        line = line.rstrip('\n')
        if not line:
            if item:
                yield item
            item, last = {}, None
        elif line.startswith((' ', '\t')):
            if last is None:
                raise ValueError('bad index continuation')
            item[last] += '\n' + line.strip()
        else:
            last, value = line.split(':', 1)
            if last in item:
                raise ValueError('duplicate index field')
            item[last] = value.lstrip()
    if item:
        yield item


def fetch(url, target, digest=None, size=None):
    if urlsplit(url).hostname != 'snapshot.ubuntu.com':
        raise ValueError('unexpected archive host')
    if target.is_file() and digest and target.stat().st_size == size and sha(target) == digest:
        return
    target.parent.mkdir(parents=True, exist_ok=True)
    tmp = target.with_name(target.name + '.part')
    subprocess.run(['curl', '--proto', '=https', '--proto-redir', '=https', '--fail', '--silent',
                    '--show-error', '--location', '--retry', '4', '--retry-max-time', '90', '--max-time', '900',
                    '--output', tmp, url], check=True)
    if digest and (tmp.stat().st_size != size or sha(tmp) != digest):
        raise ValueError(f'download does not match signed index: {target.name}')
    tmp.replace(target)


def triplets(value):
    for line in value.splitlines():
        if not line:
            continue
        digest, size, path = line.split()
        if not re.fullmatch('[a-f0-9]{64}', digest) or not size.isdecimal() or not re.fullmatch(r'[a-zA-Z0-9._+~:@/=-]+', path) or path.startswith('/') or any(p in ('', '.', '..') for p in path.split('/')):
            raise ValueError('invalid checksum index entry')
        yield path, digest, int(size)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--out', type=Path, default=ROOT/'build')
    p.add_argument('--binaries-only', action='store_true', help='test use only: skip source downloads')
    p.add_argument('--keyring', type=Path, default=Path('/usr/share/keyrings/ubuntu-archive-keyring.gpg'))
    args = p.parse_args()
    lock = json.loads((ROOT/'packaging/release-ubuntu-lock.json').read_text())
    if not re.fullmatch(r'\d{8}T\d{6}Z', lock['snapshot']):
        raise ValueError('invalid snapshot ID')
    origin = 'https://snapshot.ubuntu.com/ubuntu/' + lock['snapshot']
    out = args.out.absolute()
    cache = out/'indexes'
    want = {(x['Package'],x['Version'],x['Architecture']):x for x in lock['ubuntu_debs']}
    binaries, sources = {}, {}
    for pocket in ('noble', 'noble-updates', 'noble-security'):
        url = f'{origin}/dists/{pocket}'
        here = cache/pocket
        fetch(url+'/InRelease', here/'InRelease')
        with tempfile.TemporaryDirectory() as tmp:
            release = Path(tmp)/'Release'
            subprocess.run(['gpgv', '--keyring', args.keyring, '--output', release, here/'InRelease'], check=True)
            data, = paragraphs(io.StringIO(release.read_text()))
        if (data.get('Origin'), data.get('Codename'), data.get('Suite')) != ('Ubuntu', 'noble', pocket):
            raise ValueError('signed index is for the wrong release')
        indexes = {name:(digest, size) for name,digest,size in triplets(data['SHA256'])}
        for component in ('main','universe'):
            kinds = ('binary-arm64/Packages',) if args.binaries_only else ('binary-arm64/Packages','source/Sources')
            for kind in kinds:
                path = component+'/'+kind+'.xz'
                digest, size = indexes[path]
                f = here/path
                if data.get('Acquire-By-Hash', '').casefold() == 'yes':
                    by_hash = path.rsplit('/', 1)[0]+'/by-hash/SHA256/'+digest
                    try:
                        fetch(url+'/'+by_hash, f, digest, size)
                    except subprocess.CalledProcessError:
                        fetch(url+'/'+path, f, digest, size)
                else:
                    fetch(url+'/'+path, f, digest, size)
                with lzma.open(f, 'rt', encoding='utf-8') as text:
                    for x in paragraphs(text):
                        key = (x['Package'], x['Version'])
                        if kind.startswith('binary'):
                            k = (*key, x['Architecture'])
                            if k in want and want[k]['sha256'] == x['SHA256']:
                                binaries[k] = x
                        else:
                            sources[key] = (x['Directory'], list(triplets(x['Checksums-Sha256'])))
    if missing := want.keys() - binaries.keys():
        raise ValueError(f'locked binaries missing from authenticated snapshot: {sorted(missing)}')
    hashes, jobs, seen = [], [], set()
    for k, x in sorted(binaries.items()):
        lock = want[k]
        expect = lock.get('Source', x['Package'])
        match = re.fullmatch(r'([a-z0-9.+-]+)(?: \(([0-9A-Za-z.+:~-]+)\))?', x.get('Source', x['Package']))
        if match is None or expect != x.get('Source', x['Package']):
            raise ValueError(f'source metadata changed: {k}')
        source = (match[1], match[2] or x['Version'])
        if not re.fullmatch(r'pool/(?:main|universe)/[a-zA-Z0-9._+~/\-]+\.deb', x['Filename']):
            raise ValueError('invalid binary path')
        jobs.append((origin+'/'+x['Filename'],out/'apt/archives'/lock['filename'],x['SHA256'],int(x['Size'])))
        hashes.append({'binary':k[0], 'version':k[1], 'arch':k[2], 'binary_sha256':x['SHA256'], 'source':source[0], 'source_version':source[1]})
        if args.binaries_only or source in seen:
            continue
        seen.add(source)
        directory, parts = sources[source]
        if not re.fullmatch(r'pool/(?:main|universe)/[a-zA-Z0-9._+~/\-]+', directory) or not any(n.endswith('.dsc') for n,_,_ in parts):
            raise ValueError(f'incomplete source record: {source}')
        for name, digest, size in parts:
            if '/' in name:
                raise ValueError('unexpected source file path')
            rel = Path('packages')/source[0]/name
            jobs.append((origin+'/'+directory+'/'+name,out/'ubuntu-source'/rel,digest,size))
    with ThreadPoolExecutor(max_workers=8) as pool:
        list(pool.map(lambda x: fetch(*x),jobs))
    if args.binaries_only:
        print(f'Authenticated {len(binaries)} binary packages.')
        return
    src = out/'ubuntu-source'
    (src/'BINARY-TO-SOURCE.json').write_text(json.dumps(hashes, indent=2)+'\n')
    shutil.copyfile(ROOT/'packaging/release-ubuntu-lock.json',src/'release-ubuntu-lock.json')
    (src/'SHA256SUMS').write_text(''.join(f'{sha(x)}  {x.relative_to(src)}\n' for x in sorted((src/'packages').rglob('*')) if x.is_file()), encoding='ascii')
    print(f'Authenticated {len(binaries)} binary packages and {len(seen)} exact complete source packages.')


if __name__ == '__main__':
    main()
