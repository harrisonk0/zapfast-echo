# Testing

Quick tests from the repository root:

```sh
make test
(cd src && go vet ./...)
```

## Native keyboard lab (no WhatsApp)

On a Linux host with Xvfb, dbus-daemon and dbus-bin, gnome-keyring, fontconfig and X11 fonts, AT-SPI (`/usr/libexec/at-spi2-registryd`), and Python 3 GTK bindings, run:

```sh
repo="$PWD"
mkdir -p "$repo/build"
(cd src && ZAP_ECHO_TEST_DICTIONARY="$repo/keyboard/en-GB.txt" \
  ZAP_ECHO_TEST_SCREENSHOT="$repo/build/echo-tap-lab.png" go test -race -v ./...)
```

Create `build/` first if you request the optional screenshot. The fixture uses synthetic text in real GTK entry widgets, exposed through adapters for the same AT-SPI calls the controller makes. The stock panel event path, X11 drawing and XTEST key delivery run normally. This test checks automatic keyboard opening, typing without pointer leaks, UK completion, correction, caret navigation in existing text, Backspace repeat and cancel, password plain typing, toolbar consumption and preemption. It never links a WhatsApp account.

## Rebuilt official ARM64-client smoke test

After `make assets`, save an unpacked runtime in a new directory using `python3 scripts/build_runtime.py --test-root build/runtime-test`. Run `make release` as described in [Build](BUILD.md) to generate the keyboard asset and controller. With QEMU user emulation and working Linux user/network namespaces, run the official client smoke test without device/account access:

```sh
repo="$PWD"
mkdir -p "$repo/build/offline-proof"
(cd src && env \
  ZAP_TEST_RUNTIME="$repo/build/runtime-test" \
  ZAP_TEST_QEMU="$(command -v qemu-aarch64-static)" \
  ZAP_TEST_OUT="$repo/build/offline-proof" \
  ZAP_TEST_FOCUS="$repo/build/dist/focus.tar.gz" \
  ZAP_TEST_KEYBOARD="$repo/build/dist/keyboard.tar.gz" \
  unshare --user --map-root-user --net go test -v -run TestPackagedOfflinePanelSession)
```

If isolated networking is unavailable, do not use a real account as a substitute. The isolated client cannot fetch a pairing code; disconnect warnings in this test are expected. The test checks two clean launches, registration of the ARM64 application's AccessKit root, keyboard toggle and panel preemption. It does not log into WhatsApp or claim to type in a live chat.

Tests without stock TECHO5 create a private tmpfs cache under `/dev/shm`.
The release workflow also runs TECHO5's `mkcatalog` from the pinned firmware
release and checks a static ELF with ARMv7 attributes and no interpreter.

Test the exact compiled ARMv7 binary's stock protocol handling separately (no framebuffer is required):

```sh
python3 scripts/stock-wire-v5.py "$(command -v qemu-arm-static)" \
  build/dist build/dist/focus.tar.gz
```

For a real Echo, use the [stock install and unsent draft check](INSTALL.md). Do not include anything from a real account in issues or screenshots. The built controller may also be checked with TECHO5's `mkcatalog` using test-only HTTPS URLs on `example.invalid` as described in [Build](BUILD.md); it validates the pins and entry shape, not a live staging host.
