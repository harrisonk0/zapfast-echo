#!/usr/bin/env python3
"""Replace the sounds and turn off ZapFast binary self-updates for TECHO5."""
import argparse
import hashlib
from pathlib import Path
import struct
import wave


def edit(path, old, new, count=1):
    text = path.read_text()
    if text.count(old) != count:
        raise ValueError(f'expected {count} matching strings in {path}')
    path.write_text(text.replace(old, new))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('source', type=Path)
    args = p.parse_args()
    src = args.source
    old = []
    for name, notes in [('receive', (660,)), ('alert', (660, 880))]:
        path = src/'assets/sounds'/f'{name}.wav'
        old.append(hashlib.sha256(path.read_bytes()).hexdigest())
        with wave.open(str(path), 'wb') as w:
            rate, frames = 22050, 1984
            w.setparams((1, 2, rate, 0, 'NONE', 'raw PCM'))
            for f in notes:
                for i in range(frames):
                    phase = i*f % rate
                    triangle = rate - 4*abs(phase-rate//2)
                    volume = min(i, 160, (frames-i)//4)
                    w.writeframesraw(struct.pack('<h', triangle*volume*23//rate))
    note = src/'THIRD-PARTY-NOTICES.md'
    text = note.read_text()
    begin, end = text.index('## Pidgin notification sounds'), text.index('## Unicode CLDR emoji keywords')
    note.write_text(text[:begin]+'## ZapFast Echo notification sounds\n\n'
                    'The receive and alert sounds in this variant are newly generated PCM tones,\n'
                    'licensed under MIT (see LICENSE). The original Pidgin recordings are absent.\n\n'+text[end:])
    (src/'assets/sounds/README.md').write_text('These original PCM tones replace the upstream recordings in ZapFast Echo.\nThey are distributed under MIT; see the root LICENSE.\n')
    edit(src/'src/notify.rs', "/// Pidgin's message and alert sounds (GPL-2.0, see `assets/sounds/README.md`).", '/// Original ZapFast Echo tones (MIT).')
    edit(src/'src/notify.rs', "so Pidgin's\n/// sounds go with it", 'so these\n/// sounds go with it')
    for path in (src/'src/ui/settings.rs',src/'src/ui/chats.rs'):
        edit(path,'"Pidgin".into()', '"ZapFast Echo".into()')
        old_label = 'gettext(locale, "Pidgin alert")' if path.name == "settings.rs" else '"Pidgin alert".into()'
        edit(path, old_label, '"ZapFast Echo alert".into()')
    # Catalog versions are the only executable update path. Refuse update
    # service calls internally as well as removing the CLI helper and UI switches.
    entry = src/'src/main.rs'
    code = entry.read_text()
    begin = code.index('    // First, before parsing the command line')
    end = code.index('    let discovered = ', begin)
    code = code[:begin]+'    let cli = Cli::parse();\n'+code[end:]
    begin = code.index('    if let Some(error) = launch.error')
    end = code.index('    if let Some(guard) = &instance', begin)
    code = code[:begin]+code[end:]
    entry.write_text(code)
    edit(entry, 'let mut update_receipt = launch.receipt;', 'let mut update_receipt: Option<fastframe_update::Receipt> = None;')
    update = src/'src/updates.rs'
    code = update.read_text()
    begin = code.index('/// An updater on the proxy-aware')
    end = code.index('#[cfg(test)]', begin)
    code = code[:begin]+('/// Echo installations are managed exclusively by stock TECHO5.\n'
                         'pub fn updater() -> anyhow::Result<Updater> {\n'
                         '    anyhow::bail!("Updates are managed by TECHO5")\n}\n\n')+code[end:]
    update.write_text(code)
    edit(update, 'MacConfig, ReqwestTransport, UpdateConfig', 'MacConfig, UpdateConfig')
    edit(update, 'assert!(updater().unwrap().source().is_github());', 'assert!(updater().is_err());')
    settings = src/'src/ui/settings.rs'
    code = settings.read_text()
    begin = code.index('    system.toggle(\n        translated(locale, "Check for updates"),')
    end = code.index('    let environment = app',begin)
    settings.write_text(code[:begin]+code[end:])
    app = src/'src/app.rs'
    edit(app, 'if self.settings.check_for_updates\n', 'if false && self.settings.check_for_updates\n')
    for digest in old:
        print(digest)


if __name__ == '__main__':
    main()
