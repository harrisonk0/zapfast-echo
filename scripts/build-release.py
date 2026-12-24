#!/usr/bin/env python3
"""Build a non-root ARMv7 controller and generate its stock Setup entry."""
import argparse
import hashlib
import json
import os
import shutil
import subprocess
from pathlib import Path
from urllib.parse import urlsplit

from build_runtime import archive

ROOT = Path(__file__).resolve().parent.parent
MANIFEST = 'addon.json'
CONTROLLER = 'zapfast-echo-arm'


def clean_url(s):
    u = urlsplit(s)
    if (u.scheme not in ('http', 'https') or not u.hostname or u.username or u.password
            or u.query or u.fragment or any(c.isspace() for c in s)):
        raise argparse.ArgumentTypeError('use an HTTP(S) URL with no credentials, query or fragment')
    return s.rstrip('/')


def pin(out, base, name):
    f = out / name
    h = hashlib.sha256()
    with f.open('rb') as stream:
        for block in iter(lambda: stream.read(1 << 20), b''):
            h.update(block)
    return {'url': base+'/'+name, 'sha256': h.hexdigest(), 'size': f.stat().st_size}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--base-url', type=clean_url, required=True, help='device-reachable URL of the versioned asset directory')
    p.add_argument('--repo', required=True, type=clean_url, help='HTTPS URL for the source repo')
    p.add_argument('--out', type=Path, default=ROOT/'build/dist')
    args = p.parse_args()
    if urlsplit(args.repo).scheme != "https":
        p.error("stock TECHO5 requires an HTTPS source repository URL")
    out = args.out.absolute()
    out.mkdir(parents=True, exist_ok=True)
    for name in ('runtime.tar.gz', 'focus.tar.gz'):
        if not (out/name).is_file():
            p.error(f'missing {name}; run make assets first')
    subprocess.run([os.environ.get('GO', 'go'), 'build', '-mod=readonly', '-trimpath', '-ldflags=-s -w -buildid=',
                    '-o', out/CONTROLLER, '.'], cwd=ROOT/'src', check=True,
                   env={**os.environ, 'GOOS': 'linux', 'GOARCH': 'arm', 'GOARM': '7', 'CGO_ENABLED': '0'})
    archive(ROOT/'keyboard', out/'keyboard.tar.gz')
    shutil.copyfile(ROOT/'packaging'/MANIFEST, out/MANIFEST)
    config = json.loads((out/MANIFEST).read_text())
    extras = [dict(name=name, **pin(out, args.base_url, name)) for name in config['files']]
    controller, manifest = (pin(out,args.base_url,name) for name in (CONTROLLER,MANIFEST))
    total = controller['size'] + manifest['size'] + sum(a['size'] for a in extras)
    if total > 128 * 1024**2:
        p.error(f'{total:,}-byte release exceeds this recipe’s conservative 128 MiB including the controller/manifest')
    version = dict(version=config['version'], requires=['api1','screen1','panel1','files','tmp1'],
                   min_techo5={'show':'v1.6.84'}, boards=['cronos'], binaries={'arm':controller}, manifest=manifest,
                   files={'arm':extras}, ports=config['ports'], root=config['root'], memory_mb=config['memory_mb'],
                   disk_mb=750, tmp_mb=config['tmp_mb'], api=config['api'], capabilities=config['capabilities'])
    entry = dict(id=config['id'], name='ZapFast Echo', author='ZapFast Echo contributors',
                 summary='An independent ZapFast wrapper for TECHO5 on Echo Show 5 (2nd gen).', repo=args.repo, versions=[version])
    (out/'entry.json').write_text(json.dumps(entry, indent=2)+'\n')
    files = [MANIFEST, 'entry.json', CONTROLLER, *config['files']]
    (out/'SHA256SUMS').write_text(''.join(f'{pin(out,args.base_url,n)["sha256"]}  {n}\n' for n in files), encoding='ascii')
    print(f'{total:,} pinned asset bytes. Stock Setup entry: {out/"entry.json"}')


if __name__ == '__main__':
    main()
