#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
: "${ZAPFAST_SOURCE_DIR:=$PWD/build/zapfast-src}"
: "${ZAPFAST_CLIENT_OUT:=$PWD/build/client}"
here=$PWD
pin=a9992c0363156f2b07de5bf7ff0e125dd617f9b5
mkdir -p -- "$(dirname "$ZAPFAST_SOURCE_DIR")" "$ZAPFAST_CLIENT_OUT"
git clone --depth 1 --branch v0.22.2 https://github.com/crmne/zapfast.git "$ZAPFAST_SOURCE_DIR"
[[ $(git -C "$ZAPFAST_SOURCE_DIR" rev-parse HEAD) == "$pin" ]]
# This GitHub tag is unsigned. Authenticate the immutable content independently
# of the tag name with a reviewed SHA-256 of the canonical Git tar stream.
archive_hash=$(git -C "$ZAPFAST_SOURCE_DIR" -c tar.umask=0022 archive --format=tar HEAD | sha256sum | cut -d' ' -f1)
if [[ $archive_hash != '87ed67ab4f91461720deb666ec2933a30a1993ffdfce24748d7f06996d092a32' ]]; then
  printf 'Unexpected source archive SHA-256: %s\n' "$archive_hash" >&2
  exit 1
fi
python3 scripts/patch-zapfast.py "$ZAPFAST_SOURCE_DIR" > "$ZAPFAST_CLIENT_OUT/replaced-wav-sha256.txt"
cp scripts/patch-zapfast.py "$ZAPFAST_SOURCE_DIR/patch-zapfast-echo.py"
cd -- "$ZAPFAST_SOURCE_DIR"
export SOURCE_DATE_EPOCH
SOURCE_DATE_EPOCH=$(git show -s --format=%ct HEAD)
export CARGO_INCREMENTAL=0
export CARGO_HOME="${CARGO_HOME:-$HOME/.cargo}"
export RUSTFLAGS="--remap-path-prefix=$PWD=/usr/src/zapfast --remap-path-prefix=$CARGO_HOME=/usr/src/cargo"
export CFLAGS="-ffile-prefix-map=$PWD=/usr/src/zapfast -ffile-prefix-map=$CARGO_HOME=/usr/src/cargo"
export CXXFLAGS="$CFLAGS"
rustup target add --toolchain 1.100.1 aarch64-unknown-linux-gnu
cargo +1.100.1 fetch --locked
cargo +1.100.1 metadata --locked --offline --filter-platform aarch64-unknown-linux-gnu --format-version 1 | python3 "$here/scripts/zapfast-cargo-notices.py" "$ZAPFAST_CLIENT_OUT" --supplements "$here/packaging/cargo-notices"
cargo +1.100.1 build --locked --offline --release --target aarch64-unknown-linux-gnu
cp target/aarch64-unknown-linux-gnu/release/zapfast LICENSE THIRD-PARTY-NOTICES.md "$ZAPFAST_CLIENT_OUT/"
# Check the original PCM sequences against both the released ELF and patched source.
python3 - "$ZAPFAST_CLIENT_OUT/zapfast" <<'PY'
import subprocess,sys,hashlib
from pathlib import Path
binary=Path(sys.argv[1]).read_bytes()
for name in ('receive','alert'):
    path=f'assets/sounds/{name}.wav'
    old=subprocess.check_output(['git','show',f'HEAD:{path}'])
    new=Path(path).read_bytes()
    if old in binary or old[44:] in binary or new not in binary:
        raise SystemExit(f'{name} WAV replacement was not verified')
PY
# Include the patched preferred form, generated tones and their generator. A
# synthetic local index excludes target, .git, and any untracked caches.
index=$(mktemp)
rm "$index"
trap 'rm -f "$index"' EXIT
GIT_INDEX_FILE="$index" git read-tree HEAD
GIT_INDEX_FILE="$index" git add -u -- .
GIT_INDEX_FILE="$index" git add -- patch-zapfast-echo.py
GIT_INDEX_FILE="$index" git diff --cached --quiet -- Cargo.lock
GIT_INDEX_FILE="$index" git ls-files --error-unmatch Cargo.toml Cargo.lock LICENSE src/main.rs assets/sounds/receive.wav assets/sounds/alert.wav patch-zapfast-echo.py
[[ $(GIT_INDEX_FILE="$index" git ls-files | wc -l) -ge $(git ls-files | wc -l) ]]
tree=$(GIT_INDEX_FILE="$index" git write-tree)
export GIT_AUTHOR_NAME='ZapFast Echo build' GIT_COMMITTER_NAME='ZapFast Echo build'
export GIT_AUTHOR_EMAIL=build@example.invalid GIT_COMMITTER_EMAIL=build@example.invalid
export GIT_AUTHOR_DATE="@$SOURCE_DATE_EPOCH +0000" GIT_COMMITTER_DATE="@$SOURCE_DATE_EPOCH +0000"
commit=$(git commit-tree "$tree" -m 'ZapFast Echo v0.22.2 notification tone variant')
git -c tar.umask=0022 archive --format=tar --prefix=zapfast-echo-client/ "$commit" | gzip -n -6 > "$ZAPFAST_CLIENT_OUT/zapfast-client-source.tar.gz"
# Pack before artifact transport so it preserves dotfiles, symlinks and modes.
test -d "$ZAPFAST_CLIENT_OUT/cargo-mpl-source"
LC_ALL=C TZ=UTC tar --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 --numeric-owner \
  -C "$ZAPFAST_CLIENT_OUT/cargo-mpl-source" -cf - . | gzip -n -6 > "$ZAPFAST_CLIENT_OUT/zapfast-client-mpl-source.tar.gz"
rm -rf -- "$ZAPFAST_CLIENT_OUT/cargo-mpl-source"
(
  printf '%s\n' 'Upstream ZapFast v0.22.2' "Upstream commit: $pin" 'Modifications: original MIT PCM tones and notices; disable built-in executable updates in favor of TECHO5.'
  rustc +1.100.1 --version
  cc --version | sed -n '1p'
) > "$ZAPFAST_CLIENT_OUT/BUILD-PROVENANCE.txt"
