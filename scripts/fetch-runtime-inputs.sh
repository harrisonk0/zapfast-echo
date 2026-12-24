#!/usr/bin/env bash
# Resolve and fetch Ubuntu user-space dependencies, without installing them.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${UBUNTU_KEYRING:=/usr/share/keyrings/ubuntu-archive-keyring.gpg}"
[[ -r "$UBUNTU_KEYRING" ]] || { echo 'Install the ubuntu-keyring build dependency first.' >&2; exit 1; }
build_dir="${ZAPFAST_BUILD_DIR:-build}"
build="$(mkdir -p -- "$build_dir" && cd -- "$build_dir" && pwd)"
aptroot="$build/apt"
mkdir -p "$aptroot/lists/partial" "$aptroot/archives/partial" "$build/inputs"
touch "$aptroot/status"
for pocket in noble noble-updates noble-security; do
  printf 'deb [arch=arm64 signed-by=%s] https://ports.ubuntu.com/ubuntu-ports %s main universe\n' "$UBUNTU_KEYRING" "$pocket"
done > "$aptroot/sources.list"
aptopts=(
  -o "Dir::Etc::sourcelist=$aptroot/sources.list"
  -o 'Dir::Etc::sourceparts=-'
  -o "Dir::State::lists=$aptroot/lists"
  -o "Dir::State::status=$aptroot/status"
  -o "Dir::Cache::archives=$aptroot/archives"
  -o 'APT::Architecture=arm64'
  -o 'APT::Architectures::=arm64'
  -o 'Acquire::Languages=none'
  -o 'Acquire::Retries=2'
  -o "APT::Sandbox::User=$(id -un)"
  -o 'Debug::NoLocking=true'
)
apt-get "${aptopts[@]}" update
apt-get "${aptopts[@]}" --yes --no-install-recommends --download-only --reinstall install \
  libc6 libnss-wrapper xvfb x11-xkb-utils libxtst6 libxcursor1 libxinerama1 libxss1 \
  libxi6 libxrandr2 libxfixes3 libxcomposite1 libxdamage1 libxcb-render0 libxcb-glx0 \
  libxcb-shape0 libxcb-xfixes0 libxkbcommon-x11-0 libegl1 libgl1 libegl-mesa0 \
  libglx-mesa0 libgl1-mesa-dri libasound2t64 libpipewire-0.3-0t64 libpulse0 \
  gnome-keyring dbus-daemon dbus-bin fontconfig libfontconfig1 xkb-data \
  fonts-dejavu-core xfonts-base ca-certificates at-spi2-core libatspi2.0-0t64

# Pin the unchanged official client using the SHA-256 shown on its GitHub release.
name=zapfast-v0.22.2-aarch64-unknown-linux-gnu.tar.gz
hash=e16cb4d2263a9bbfe9b6e3d3b1396e233d80d814a70b9c65b3568044dbed4347
verify_client() { printf '%s  %s\n' "$hash" "$1" | sha256sum --check --status; }
client="$build/inputs/$name"
if [[ ! -f "$client" ]] || ! verify_client "$client"; then
  curl --proto '=https' --proto-redir '=https' -fSL --retry 2 \
    "https://github.com/crmne/zapfast/releases/download/v0.22.2/$name" -o "$client.part"
  verify_client "$client.part" || { echo 'Official ZapFast release checksum mismatch.' >&2; exit 1; }
  mv "$client.part" "$client"
fi
printf 'Verified official ZapFast ARM64 release: %s\n' "$client"
