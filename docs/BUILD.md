# Build from source

Use a Linux workstation with Go 1.26.6 or newer, Python 3.10 or newer, Bash, APT with the official Ubuntu archive keyring, `dpkg-deb`, `curl`, `binutils`, `xfonts-utils` (`mkfontdir`), `make` and coreutils. An Ubuntu build workstation or container is simplest. Prepare these prerequisites separately; the scripts run as a regular user, do not add system package sources and do not install Ubuntu ARM64 packages onto the workstation. Allow room for downloads, unpacking and archives; 2 GB of free scratch space is a practical starting point.

```sh
make test
make assets
```

`make assets` downloads the official ZapFast Linux ARM64 tarball and verifies its SHA-256. It downloads Ubuntu Noble ARM64 packages through APT's signed indexes, extracts them in a scratch directory, and assembles only the necessary files. The client is unchanged. The builder changes Ubuntu Xvfb's compiled XKB helper directory from `/usr/bin` to the same-length `./helper`, so the process uses the private helper in its working directory. If the expected Xvfb path is not found exactly once, the build fails rather than guessing. The separate `focus.tar.gz` carries the AT-SPI registry and library. The dependencies and notices can be reviewed before serving any files.

Generate an entry for the URL from which **your Echo** can fetch the version's assets. The following are reserved examples, not live links. Both values must be replaced for use. `REPO_URL` is an HTTPS link to the source checkout's repository and is required by the stock entry format.

```sh
make release \
  BASE_URL=https://downloads.example.invalid/zapfast/0.22.2-5 \
  REPO_URL=https://example.invalid/zapfast-echo
```

Outputs in `build/dist/`:

| File | Purpose |
| --- | --- |
| `entry.json` | The single entry URL you give to Setup; pins every downloaded file by size and SHA-256. |
| `addon.json` | Non-root manifest requesting `screen` and `panel`. |
| `zapfast-echo-arm` | Static Linux ARMv7 controller. It launches the separate ARM64 user-space components. |
| `runtime.tar.gz` | ZapFast 0.22.2 and curated Ubuntu ARM64 userspace, including private X11 and D-Bus helpers. |
| `focus.tar.gz` | Private AT-SPI support. |
| `keyboard.tar.gz` | British dictionary and SCOWL notices. Echo Tap code/layout is compiled into the controller. |
| `SHA256SUMS` | Local checksum list including the entry. |

```sh
(cd build/dist && sha256sum -c SHA256SUMS)
```

To check the catalog schema, run TECHO5's `mkcatalog` from its `echod` directory:

```sh
go run ./cmd/mkcatalog -entry /path/to/build/dist/entry.json \
  -manifest /path/to/build/dist/addon.json
```

## Inputs, reproducing a build, and updates

- [Official ZapFast 0.22.2 release](https://github.com/crmne/zapfast/releases/tag/v0.22.2). The builder uses `zapfast-v0.22.2-aarch64-unknown-linux-gnu.tar.gz` and expects SHA-256 `e16cb4d2263a9bbfe9b6e3d3b1396e233d80d814a70b9c65b3568044dbed4347`.
- [Ubuntu Noble ARM64 archive](https://ports.ubuntu.com/ubuntu-ports/dists/noble/). Its package revisions can change. `build/runtime-build-inputs.json` records versions and SHA-256s, and [the tested build's inventory](../packaging/ubuntu-noble-arm64-tested.json) is checked into this repository. For a build from the very same inputs, retain the authenticated `.deb` files and run `python3 scripts/build_runtime.py --expect-inputs packaging/ubuntu-noble-arm64-tested.json`. This checks byte identity of the inputs; toolchain/compressor versions can still affect archive bytes. Build on current authenticated dependencies for local use, and check and test every generated asset before releasing it. If the build sees multiple revisions in its local `build/apt/archives` cache, clear that generated cache and fetch inputs again.
- The keyboard dictionary is built from Ubuntu's `wbritish` and `wbritish-small` (SCOWL 2020.12.07-2). Regeneration is `python3 scripts/make-keyboard-data.py PATH_TO_BRITISH_ENGLISH_SMALL PATH_TO_BRITISH_ENGLISH keyboard/en-GB.txt`. Retain the `SCOWL-LICENSE.txt` beside it. The source layout is in `src/echotap.go`, and typo rules/ranking are in `src/tapmodel.go`.
- Stock Setup caps extra files at 128 MiB per architecture. The release script uses a stricter sum that includes the manifest and controller too. Never drop a runtime library or a notice to force a build under the cap. If a dependency update crosses the limit, revise and retest the package before installing it.
- The tested path was an offline synthetic keyboard test and a network-isolated ARM64 ZapFast smoke test, not a new on-device test of every freshly generated Ubuntu build. Keep the controller's cache names aligned with stable runtime/focus asset versions. If you update the contents that a cache name refers to, bump that cache key in the controller; don't replace a versioned asset at an old URL.

## Optional tests

`make test` runs the model and framebuffer unit tests. The full set of lab tests is in [Testing](TESTING.md). To check the keyboard in isolation (no WhatsApp connection), use the GTK/Xvfb synthetic-input test there.
