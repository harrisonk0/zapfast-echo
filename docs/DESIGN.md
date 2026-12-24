# Runtime design and limits

The small Linux ARMv7 controller speaks TECHO5's stock add-on protocol. On an explicit panel grant, it starts an ARM64 Xvfb server and the official Linux ARM64 ZapFast client. The X session uses a local cookie, not TCP, and the X framebuffer is rotated into the `cronos` fbdev panel. The controller takes touch contacts and consumes toolbar and keyboard gestures before forwarding appropriate input via XTEST. The panel is released on preemption, and children are stopped with the session.

The session stores its D-Bus socket and user lookup in private scratch space. The upstream app and the keyring keep their state in the add-on's local persistent directory. It does not create a system account or change the firmware. Automatic local unlock lets the linked client reopen without a separate passphrase prompt; it is not independent device authentication. If you need the device inaccessible to other people, do not leave the Echo linked where they can use it.

The QR view changes viewport geometry, not the pixels of the code. The pairing detection is an offline screen pattern check. Fit/Normal is available as a manual fallback. Network traffic needed for linking and messaging belongs to ZapFast, not to Echo Tap. There is no telemetry, cloud suggestions, or typed-word learning in Echo Tap.

The keyboard consumes its own touches and leaves the app's X focus in place. It uses an offline SCOWL-derived en-GB dictionary plus a small explicit typo list, rather than guessing arbitrary replacements. Its prediction model sees a short suffix of its own input only in a freshly confirmed ordinary field. It does not query field contents. It verifies AT-SPI field role, current focus, unselected caret position, and length before changing an existing suffix. Password, unknown and unverified fields are plain typing. Cursor movement inside existing text clears prediction state. The toolbar still works if accessibility support is unavailable. Backspace sends one press immediately and repeats while held; it stops on lift, drag away, cancel, focus change or panel exit.

## Known limits

- Only 960×480 on the 2nd-generation Show 5 with a TECHO5 fbdev panel lease is tested here. DRM-only leases are not supported.
- This does not extend WhatsApp permissions or modify the upstream messaging protocol. ZapFast is an independent client; future WhatsApp changes can break pairing or sync.
- Echo Tap is an English keyboard; the application can still display Unicode messages. The keyboard does not implement swipe typing, voice dictation, emoji pickers or broad multilingual correction. Tap **Keep spelling** if a one-off correction isn't wanted.
- This project has not claimed calls, media/audio routing, notifications or broad performance coverage.

See [dependency notices](../LICENSES/README.md) before redistributing a built binary bundle.
