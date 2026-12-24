# ZapFast Echo release source and notices

ZapFast Echo is independent of ZapFast, X.Org, Ubuntu and Canonical. The Echo
launcher is MIT-licensed. The programs, libraries and data bundled alongside it
keep their own licenses. Their original notices are in each archive, in
`usr/share/doc/*/copyright`, `LICENSES/`, or `app/`. The all-in-one source
availability is via downloads beside the binaries on the same GitHub release,
without charge or a request to the maintainer.

- `ubuntu-corresponding-source.tar.gz` contains the exact source package `.dsc`,
  upstream archives, and packaging/debian patches for the redistributed Ubuntu
  binaries and data. `BINARY-TO-SOURCE.json` maps every package/version and
  binary SHA-256 to its source name/version. `SHA256SUMS` authenticates the source
  files recorded from Ubuntu's signed release indexes. Unpack each source with
  `dpkg-source -x PATH.dsc`. The original build recipes are in each package's
  `debian/rules` and accompanying files. The independent bundle assembly and
  source collection scripts are in `zapfast-echo-build-source.tar.gz`.
- The modified Xvfb comes from `xorg-server`. The files under `usr/share/doc`
  retain its upstream and packaging notices. `LICENSES/Xvfb-MODIFIED.txt` in
  the runtime names the change and records the two exact executable hashes.
  Reproduce the one path substitution with `scripts/build_runtime.py` from
  the launcher source. Its unchanged companion programs and libraries use the
  original packages and licenses. No project branding or logos are used.
- The Mozilla certificate preferred form and conversion scripts are in the
  exact `ca-certificates` source package in the source bundle. The build also
  places the verified preferred-form `certdata.txt` next to the source
  provenance in that bundle. The runtime's `ssl/certs.pem` concatenates the
  shipped Mozilla `.crt` files in filename order with an extra newline after
  each and compares those files to the exact source package before packaging.
- `zapfast-client-source.tar.gz` is the modified ZapFast v0.22.2 client. The two
  Pidgin WAVs are absent; this build uses original MIT PCM tones instead. The
  source bundle includes the tone generator and the original Cargo lockfile.
  The built-in GitHub executable updater is disabled; install code updates
  only through TECHO5 with pinned versioned assets.
  `zapfast-client-mpl-source.tar.gz` contains the exact preferred-form MPL Cargo
  packages and their notices. `app/CARGO-LICENSES.txt` includes the notices for
  the locked dependency tree. Where a crate archive omitted a notice, the
  build-source bundle keeps the reviewed replacement and its provenance in
  `packaging/cargo-notices/`. The runtime includes the unmodified fonts and
  their original notices. The Rust client's separate compiled-in root index is
  licensed under CDLA-Permissive-2.0, not the Ubuntu `ca-certificates` licence.
- Users can substitute their own compatible libraries for the bundled shared
  libraries. For development, build the add-on from the sources and pass a
  locally built bundle to stock Setup using an own add-on entry with new pins.
  The official release pins verify downloads and do not deny such local use.

The versioned launcher release is separate from the local development helper,
which can build a private copy using the unchanged official upstream client.
Do not rehost that development runtime without a new redistribution review.
