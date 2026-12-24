# ZapFast Echo

An independent TECHO5 add-on that brings the Linux [ZapFast](https://github.com/crmne/zapfast) WhatsApp client to the 2nd-generation Echo Show 5. It runs through the stock add-on system, not as a firmware patch or an Amazon Alexa skill.

## Install

On a Linux computer on the same LAN as your **Echo Show 5 (2nd gen) running TECHO5 v1.6.84+**, install the [build prerequisites](docs/BUILD.md#prerequisites) once, then run:

```sh
git clone https://github.com/harrisonk0/zapfast-echo.git && python3 zapfast-echo/scripts/install-local.py
```

Enter your Echo's local IPv4 address when asked. The script builds from verified upstream downloads, then prints a temporary `entry.json` URL. Paste it in **TECHO5 Setup → System → Add-ons → Install your own add-on**. Select **Look at it**, review the permissions and approve **Install**. Leave the terminal open until Setup finishes; press **Ctrl+C** to close the server. Open ZapFast on the Echo and link it from your phone.

Already cloned it? Run `python3 scripts/install-local.py` from the clone. For a manual build, a different network, or setup help, see [Build](docs/BUILD.md) and [Install](docs/INSTALL.md).

![Echo Tap offering “the” for “teh” on a synthetic 960 by 480 test form](docs/media/echo-tap-correction.png)

*Echo Tap in the 960×480 lab fixture, using synthetic input. The screenshot contains no live chat, account or pairing code.*

## What it does

- Fits the pairing QR on the Echo's 960×480 screen without shrinking the code. **Fit QR** and **Normal view** are in the top bar.
- Opens Echo Tap when you tap a supported text field. The **Keyboard** button works without automatic focus detection.
- Gives you an extra-wide Backspace, hold-to-repeat, a symbols page with Left and Right, and an offline British English suggestion strip. Space accepts an obvious typo correction; **Keep spelling** keeps what you typed. There is no typed-word learning.
- Runs the unmodified ZapFast ARM64 client inside an isolated local X11 session. The wrapper asks for `screen` and `panel`, opens no listening TCP ports, and runs without root.

![The official ZapFast ARM64 client with Echo Tap open in the network-isolated test](docs/media/zapfast-offline-echo-tap.png)

*The unmodified ARM64 client on an offline test display. An offline first launch cannot fetch a WhatsApp pairing code.*

## Requirements

| | Supported |
| --- | --- |
| Hardware | Amazon Echo Show 5, **2nd generation** (`cronos`), 960×480, with a TECHO5 fbdev panel lease. |
| Firmware | Already running TECHO5 **v1.6.84 or later**. Other Echo models, DRM-only panels and stock Amazon firmware are not supported. |
| Resources | The entry requests 750 MB of disk allowance and 440 MB of RAM. These are add-on limits, not measured use. |
| Account | You link your own existing WhatsApp account by scanning the QR from your phone. The upstream client needs network access to link and sync. |

## About the build

This is a source repository: it does not contain the client binary, Ubuntu packages, a hosted install entry, or any private device data. The build pulls the official ZapFast 0.22.2 Linux ARM64 release and checks its published SHA-256. Each build writes fresh pins for your chosen host. No claim of official TECHO5 catalog approval, Amazon endorsement or WhatsApp affiliation is made. Messaging and typing are the focus; calls, audio, notifications, and models besides `cronos` are not part of the supported configuration.

## Security and privacy

Echo Tap uses a short suffix typed on its keys to suggest words locally. It checks the field role and caret position before suggesting or correcting; it never reads the message or password field contents. Password and unknown fields get plain typing. Mid-message edits and selections are left alone. Your ZapFast account data and its local keyring are kept in the add-on state on your device. This is not a separate screen lock: someone with access to the unlocked Echo can use an already linked ZapFast session. [More about the design and limits](docs/DESIGN.md).

## Credits

- [ZapFast](https://github.com/crmne/zapfast), by Carmine Paolino and contributors, for the Linux client. The build pulls the upstream release and retains its MIT licence and third-party notices.
- [TECHO5](https://github.com/HuskerMinion/techo5), by its contributors, for the add-on API, panel access and Setup validator.
- [SCOWL](https://wordlist.aspell.net/scowl_v1-readme/) and the Debian/Ubuntu word-list maintainers for the British dictionary. [SCOWL copyright and licence](keyboard/SCOWL-LICENSE.txt).
- [Matchbox Keyboard](https://git.yoctoproject.org/matchbox-keyboard/) was used in early private builds. Echo Tap is a separate implementation; this build does not ship Matchbox.

Disclosure: I built it with AI coding agents, and I test on my own devices.

## Licence

The original code is [MIT licensed](LICENSE). See [third-party notices](LICENSES/README.md) for the dictionary and dependencies.
