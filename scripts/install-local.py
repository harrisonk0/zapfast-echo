#!/usr/bin/env python3
"""Build from official upstreams and serve a one-off entry to one Echo."""
import argparse
import functools
import ipaddress
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer

ROOT = Path(__file__).resolve().parent.parent
REPO = 'https://github.com/harrisonk0/zapfast-echo'
LOCAL_NETWORKS = tuple(ipaddress.ip_network(net) for net in (
    '10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '169.254.0.0/16',
))
INSTALL_PATHS = frozenset('/' + name for name in (
    'entry.json', 'addon.json', 'zapfast-echo-arm', 'runtime.tar.gz',
    'focus.tar.gz', 'keyboard.tar.gz',
))


def local_ipv4(value):
    try:
        address = ipaddress.IPv4Address(value.strip())
    except ipaddress.AddressValueError as e:
        raise ValueError('enter the Echo’s IPv4 address, not a URL or hostname') from e
    if not any(address in net for net in LOCAL_NETWORKS):
        raise ValueError('use an IPv4 address on your local LAN; this helper does not use a VPN or the internet to serve files')
    return str(address)


def source_ipv4(echo):
    route = json.loads(subprocess.check_output(['ip', '-j', '-4', 'route', 'get', echo], text=True))[0]
    src = route.get('prefsrc') or route.get('src')
    if not src or src == echo or 'gateway' in route or route.get('dev') == 'lo':
        raise ValueError('the Echo must be on the same directly reachable LAN as this computer')
    return local_ipv4(src)


def handler_for(directory, allowed):
    class InstallHandler(SimpleHTTPRequestHandler):
        def setup(self):
            self.request.settimeout(30)
            super().setup()

        def send_head(self):
            if self.client_address[0] not in allowed or self.path not in INSTALL_PATHS:
                self.send_error(404)
                return None
            return super().send_head()

    return functools.partial(InstallHandler, directory=directory)


def invoke(command, **kwargs):
    subprocess.run(command, cwd=ROOT, check=True, **kwargs)


def build_and_serve(echo, port):
    if sys.platform != 'linux' or os.geteuid() == 0:
        raise ValueError('run this on Linux as a regular user, not with sudo')
    deps = {'bash': 'bash', 'go': 'golang-go', 'apt-get': 'apt', 'dpkg-deb': 'dpkg',
            'curl': 'curl', 'readelf': 'binutils', 'mkfontdir': 'xfonts-utils',
            'sha256sum': 'coreutils', 'ip': 'iproute2'}
    missing = [pkg for cmd, pkg in deps.items() if not shutil.which(cmd)]
    keyring = os.environ.get('UBUNTU_KEYRING') or '/usr/share/keyrings/ubuntu-archive-keyring.gpg'
    if not os.access(keyring, os.R_OK):
        missing.append('ubuntu-keyring')
    if missing:
        raise ValueError('missing build dependencies: ' + ' '.join(missing)
                         + '. See docs/BUILD.md for the Ubuntu setup command.')
    source = source_ipv4(echo)
    with tempfile.TemporaryDirectory(prefix='zapfast-echo-') as tmp:
        work = Path(tmp)
        out = work / 'dist'
        handler = handler_for(out, {source, echo})
        # Bind before starting the build to catch address/port conflicts early.
        with ThreadingHTTPServer((source, port), handler) as server:
            base = f'http://{source}:{server.server_port}'
            print('Building from the official ZapFast release and signed Ubuntu package indexes…', flush=True)
            invoke(['bash', 'scripts/fetch-runtime-inputs.sh'], env={**os.environ, 'ZAPFAST_BUILD_DIR': tmp})
            invoke([sys.executable, 'scripts/build_runtime.py', '--debs', str(work/'apt'/'archives'),
                    '--client', str(work/'inputs'/'zapfast-v0.22.2-aarch64-unknown-linux-gnu.tar.gz'),
                    '--out', str(out)])
            invoke([sys.executable, 'scripts/build-release.py', '--base-url', base, '--repo', REPO,
                    '--out', str(out)])
            subprocess.run(['sha256sum', '--check', 'SHA256SUMS'], cwd=out, check=True)
            print('\nIn TECHO5 Setup, open System → Add-ons → Install your own add-on.', flush=True)
            print(f'Paste this URL, select Look at it, and review and approve Install:\n\n  {base}/entry.json\n', flush=True)
            print('Leave this terminal open until Setup finishes, then press Ctrl+C to close the server.', flush=True)
            print('If Setup cannot connect, check that both devices are on the same LAN and your firewall allows this port from the Echo.', flush=True)
            server.serve_forever()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('echo_ip', nargs='?', help='IPv4 address shown by TECHO5 Setup (prompted if omitted)')
    parser.add_argument('--port', type=int, default=8765, help='local port (default 8765, use 0 to choose one automatically)')
    opts = parser.parse_args()
    if opts.port != 0 and not 1024 <= opts.port <= 65535:
        parser.error('--port must be 0 or 1024–65535')
    try:
        echo = local_ipv4(opts.echo_ip or input('Echo’s local IPv4 address (the address of its Setup page): '))
        build_and_serve(echo, opts.port)
    except KeyboardInterrupt:
        print('\nStopped. The local server and its temporary files are gone.', file=sys.stderr)
    except (ValueError, OSError, EOFError, IndexError, subprocess.CalledProcessError) as e:
        parser.exit(1, f'Install helper stopped: {e}\n')


if __name__ == '__main__':
    main()
