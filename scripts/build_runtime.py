#!/usr/bin/env python3
"""Assemble the two ARM64 extra-file archives from authenticated build inputs."""
import argparse
import gzip
import hashlib
import json
import re
import shutil
import subprocess
import tarfile
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CLIENT = 'zapfast-v0.22.2-aarch64-unknown-linux-gnu'
CLIENT_SHA = 'e16cb4d2263a9bbfe9b6e3d3b1396e233d80d814a70b9c65b3568044dbed4347'
ARM_LIB = Path('usr/lib/aarch64-linux-gnu')
EXTRA_LIMIT = 128 * 1024**2


def sha(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda: f.read(1 << 20), b''):
            h.update(block)
    return h.hexdigest()


def archive(folder, destination):
    """Only regular files/directories; normalize ownership and timestamps."""
    pending = destination.with_name(destination.name + '.partial')
    count = total = 0
    try:
        with pending.open('wb') as raw, gzip.GzipFile(fileobj=raw, filename='', mode='wb', mtime=0, compresslevel=6) as gz, tarfile.open(fileobj=gz, mode='w|') as out:
            for path in sorted(folder.rglob('*')):
                item = out.gettarinfo(str(path), path.relative_to(folder).as_posix())
                item.uid = item.gid = item.mtime = 0
                item.uname = item.gname = 'root'
                item.mode = 0o755 if item.isdir() or item.mode & 0o111 else 0o644
                total += item.size
                count += 1
                if count > 12000 or total > 550 * 1024**2:
                    raise ValueError('archive exceeds the controller extraction bounds')
                if item.isfile():
                    with path.open('rb') as contents:
                        out.addfile(item, contents)
                elif item.isdir():
                    out.addfile(item)
                else:
                    raise ValueError(f'unsupported archive member: {item.name}')
        if pending.stat().st_size > EXTRA_LIMIT:
            raise ValueError(f'{destination.name} is too large for stock Setup')
        pending.replace(destination)
    finally:
        pending.unlink(missing_ok=True)


def extract_debs(debs, output):
    out = []
    seen = set()
    for deb in sorted(debs.glob('*.deb')):
        fields = subprocess.check_output(['dpkg-deb', '-f', deb, 'Package', 'Version', 'Architecture', 'Source'], text=True)
        info = dict(line.split(': ', 1) for line in fields.splitlines() if ': ' in line)
        if info['Architecture'] not in ('arm64', 'all'):
            raise ValueError(f'unexpected architecture: {deb.name}')
        if info['Package'] in seen:
            raise ValueError(f'multiple cached versions of {info["Package"]}; refresh the input cache')
        seen.add(info['Package'])
        info.update(filename=deb.name, sha256=sha(deb))
        out.append(info)
        subprocess.run(['dpkg-deb', '-x', deb, output], check=True)
    if not out:
        raise ValueError('no packages; run scripts/fetch-runtime-inputs.sh first')
    return out


def assemble(ubuntu, runtime, focus, upstream, rebuilt=None, cert_source=None):
    def copy(relative, dest=None):
        path = (ubuntu / relative).resolve(strict=True)
        if not path.is_relative_to(ubuntu) or not path.is_file():
            raise ValueError(f'nonlocal or non-file input: {relative}')
        dest = runtime / relative if dest is None else dest
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(path, dest)
        return path

    app = runtime / 'app'
    app.mkdir()
    app_files = ('zapfast', 'LICENSE', 'THIRD-PARTY-NOTICES.md')
    if rebuilt:
        for name in (*app_files, 'BUILD-PROVENANCE.txt', 'CARGO-LICENSES.txt'):
            shutil.copyfile(rebuilt/name, app/name)
            (app/name).chmod(0o755 if name == 'zapfast' else 0o644)
    else:
        with tarfile.open(upstream, 'r:gz') as bundle:
            for name in app_files:
                member = bundle.getmember(f'{CLIENT}/{name}')
                if not member.isfile() or member.size > 120 * 1024**2:
                    raise ValueError(f'invalid upstream file: {name}')
                with bundle.extractfile(member) as source, (app / name).open('wb') as out:
                    shutil.copyfileobj(source, out)
                (app / name).chmod(0o755 if name == 'zapfast' else 0o644)

    work = [app / 'zapfast']
    for name in ('Xvfb', 'xkbcomp', 'fc-match', 'dbus-daemon', 'dbus-send', 'gnome-keyring-daemon'):
        work.append(copy(Path('usr/bin') / name))
    registry = copy(Path('usr/libexec/at-spi2-registryd'), focus / 'at-spi2-registryd')
    atspi = copy(ARM_LIB / 'libatspi.so.0', focus / 'libatspi.so.0')
    copy(Path('usr/share/doc/at-spi2-core/copyright'), focus / 'LICENSES/at-spi2-core.txt')
    work.extend((registry, atspi))

    # Include dlopen targets as well as ELF DT_NEEDED dependencies.
    libs = ('ld-linux-aarch64.so.1 libnss_wrapper.so libX11.so.6 libX11-xcb.so.1 '
            'libXcursor.so.1 libXrandr.so.2 libXi.so.6 libXfixes.so.3 libXinerama.so.1 '
            'libXext.so.6 libXrender.so.1 libxcb-glx.so.0 libxcb-render.so.0 libxcb-shape.so.0 '
            'libxcb-xfixes.so.0 libxkbcommon.so.0 libxkbcommon-x11.so.0 libEGL.so.1 '
            'libEGL_mesa.so.0 libGL.so.1 libGLX.so.0 libGLX_mesa.so.0 libasound.so.2 '
            'libpulse.so.0 libwayland-client.so.0').split()
    seen = {'libatspi.so.0'}
    for name in libs:
        work.append(copy(ARM_LIB / name))
        seen.add(name)
    for name in ('swrast_dri.so', 'kms_swrast_dri.so'):
        work.append(copy(ARM_LIB / 'dri' / name))
    while work:
        elf = work.pop()
        dynamic = subprocess.check_output(['readelf', '-d', elf], text=True)
        for name in re.findall(r'\(NEEDED\).*?\[([\w.+-]+)\]', dynamic):
            if name in seen:
                continue
            relative = next((p / name for p in (ARM_LIB, ARM_LIB/'pulseaudio') if (ubuntu/p/name).is_file()), None)
            if relative is None:
                raise ValueError(f'no Ubuntu input for {name} required by {elf.name}')
            work.append(copy(relative))
            seen.add(name)

    for directory in ('usr/share/X11/xkb', 'usr/share/fonts/truetype/dejavu', 'usr/share/glvnd/egl_vendor.d'):
        files = sorted((ubuntu / directory).rglob('*'))
        if not files:
            raise ValueError(f'missing data directory: {directory}')
        for file in files:
            if file.is_file():
                copy(file.relative_to(ubuntu))
    font_path = Path('usr/share/fonts/X11/misc')
    for name in ('10x20-ISO8859-1.pcf.gz', 'cursor.pcf.gz', '6x13-ISO8859-1.pcf.gz'):
        copy(font_path / name)
    subprocess.run(['mkfontdir', runtime / font_path], check=True)
    (runtime / font_path / 'fonts.alias').write_text(
        '10x20 -misc-fixed-medium-r-normal--20-200-75-75-c-100-iso8859-1\n'
        'fixed -misc-fixed-medium-r-semicondensed--13-120-75-75-c-60-iso8859-1\n', encoding='ascii')
    for notice in sorted((ubuntu / 'usr/share/doc').glob('*/copyright')):
        if notice.is_file():
            copy(notice.relative_to(ubuntu))
    ssl = runtime / 'ssl'
    ssl.mkdir()
    crt_paths = sorted((ubuntu / 'usr/share/ca-certificates/mozilla').glob('*.crt'))
    if rebuilt:
        source_paths = {p.name: p for p in (cert_source/'mozilla').glob('*.crt')}
        for crt in crt_paths:
            if crt.read_bytes() != source_paths[crt.name].read_bytes():
                raise ValueError(f'certificate does not match published source: {crt.name}')
        for name in ('GPL-2', 'GPL-3', 'LGPL-2', 'LGPL-2.1', 'LGPL-3', 'GFDL-1.2', 'GFDL-1.3', 'Apache-2.0', 'MPL-2.0'):
            common = Path('/usr/share/common-licenses')/name
            if common.is_file():
                (runtime/'LICENSES').mkdir(exist_ok=True)
                shutil.copyfile(common, runtime/'LICENSES'/name)
        shutil.copyfile(ROOT/'docs/REDISTRIBUTION.md', runtime/'LICENSES/REDISTRIBUTION.md')
        shutil.copyfile(ROOT/'docs/REDISTRIBUTION.md', focus/'LICENSES/REDISTRIBUTION.md')
    certs = b''.join(p.read_bytes() + b'\n' for p in crt_paths)
    if len(certs) < 10000:
        raise ValueError('missing Ubuntu certificates')
    (ssl / 'certs.pem').write_bytes(certs)
    xvfb = runtime / 'usr/bin/Xvfb'
    binary = xvfb.read_bytes()
    if binary.count(b'/usr/bin\0') != 1 or len(b'/usr/bin\0') != len(b'./helper\0'):
        raise ValueError('unexpected Xvfb build; review its XKB helper path before updating the recipe')
    after = binary.replace(b'/usr/bin\0', b'./helper\0')
    xvfb.write_bytes(after)
    if rebuilt:
        (runtime/'LICENSES/Xvfb-MODIFIED.txt').write_text(
            'Xvfb is modified by ZapFast Echo. Its exact Ubuntu source and binary '
            'package provenance are in ubuntu-corresponding-source.tar.gz. '
            'Original X.Org and other notices: usr/share/doc/xvfb/copyright.\n'
            'Patch: change the single NUL-terminated compiled XKB helper path '
            'from /usr/bin to ./helper, an equal-length substitution. No other bytes are changed.\n'
            f'Unmodified Xvfb SHA-256: {hashlib.sha256(binary).hexdigest()}\n'
            f'Modified Xvfb SHA-256: {hashlib.sha256(after).hexdigest()}\n')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--debs', type=Path, default=ROOT/'build/apt/archives')
    parser.add_argument('--client', type=Path, default=ROOT/'build/inputs'/(CLIENT+'.tar.gz'))
    parser.add_argument('--rebuilt-client', type=Path, help='release-mode directory from the CI ARM64 client build')
    parser.add_argument('--cert-source', type=Path, help='exact authenticated ca-certificates source tree, unpacked by dpkg-source')
    parser.add_argument('--out', type=Path, default=ROOT/'build/dist')
    parser.add_argument('--expect-inputs', type=Path, help='verify the Ubuntu inputs against the recorded build inventory')
    parser.add_argument('--test-root', type=Path, help='optional new directory to save unpacked runtime for offline QA')
    args = parser.parse_args()
    if args.rebuilt_client and (not args.expect_inputs or not args.cert_source):
        parser.error('release mode requires the locked Ubuntu inputs and exact certificate sources')
    if not args.rebuilt_client and sha(args.client) != CLIENT_SHA:
        raise ValueError('official ZapFast ARM64 release does not match its published checksum')
    if args.test_root and args.test_root.exists():
        raise ValueError('--test-root must not already exist')
    args.out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix='zapfast-echo-build-') as tmp:
        tmp = Path(tmp).resolve()
        ubuntu, runtime, focus = (tmp/n for n in ('ubuntu', 'runtime', 'focus'))
        for folder in (ubuntu, runtime, focus):
            folder.mkdir()
        inputs = extract_debs(args.debs, ubuntu)
        if args.expect_inputs:
            prior = json.loads(args.expect_inputs.read_text())
            if inputs != prior['ubuntu_debs'] or (not args.rebuilt_client and prior.get('zapfast', {}).get('sha256') != CLIENT_SHA):
                raise ValueError('build inputs differ from the recorded inventory')
        assemble(ubuntu, runtime, focus, args.client, args.rebuilt_client, args.cert_source)
        archive(runtime, args.out/'runtime.tar.gz')
        archive(focus, args.out/'focus.tar.gz')
        if args.test_root:
            shutil.copytree(runtime, args.test_root)
    client = {'kind': 'official', 'sha256': CLIENT_SHA} if not args.rebuilt_client else {'kind': 'rebuilt', 'sha256': sha(args.rebuilt_client/'zapfast')}
    note = {'zapfast': client, 'ubuntu_debs': inputs}
    (args.out.parent/'runtime-build-inputs.json').write_text(json.dumps(note, indent=2)+'\n')
    for name in ('runtime.tar.gz', 'focus.tar.gz'):
        path = args.out/name
        print(f'{sha(path)}  {name} ({path.stat().st_size:,} bytes)')


if __name__ == '__main__':
    main()
