# Dependency notices

The original ZapFast Echo wrapper, Echo Tap code and build scripts are under the [MIT License](../LICENSE). Third-party material retains its own licence and notices, listed below.

| Material | Notice |
| --- | --- |
| SCOWL-derived British English word list | [`keyboard/SCOWL-LICENSE.txt`](../keyboard/SCOWL-LICENSE.txt) is the notice from the Ubuntu word packages. `en-GB.txt` is a filtered, sorted derivative. |
| Official ZapFast client | [`ZapFast-MIT.txt`](ZapFast-MIT.txt). The client is not shipped with this source checkout. Your locally built runtime preserves the full upstream distribution's client licence and supplied third-party notices. |
| Go toolchain library and Go regular/medium fonts | [`Go-BSD.txt`](Go-BSD.txt) and [`Go-fonts.txt`](Go-fonts.txt). The fonts are bundled by `golang.org/x/image/font/gofont`. |
| Go modules | [`godbus.txt`](godbus.txt), [`xgb.txt`](xgb.txt), [`Go-image-BSD.txt`](Go-image-BSD.txt), [`Go-sys-BSD.txt`](Go-sys-BSD.txt), [`Go-text-BSD.txt`](Go-text-BSD.txt). Use `src/go.mod` and `src/go.sum` for exact versions. |
| Ubuntu ARM64 packages and AT-SPI | Their individual notices are added by the builder to `runtime.tar.gz` and `focus.tar.gz`. Package and source-package names, versions and hashes are recorded in the build inventory. |

The source checkout does not redistribute Ubuntu or ZapFast binaries. Before publishing any generated runtime bundle, review the corresponding source/redistribution requirements of its components, including the Ubuntu bases and Xvfb modification. Keeping notices alone does not satisfy every licence. The precise Xvfb helper-path modification is in [`scripts/build_runtime.py`](../scripts/build_runtime.py).
