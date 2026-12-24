# Flash writes and scratch space

Version 0.22.2-6 asks TECHO5 for 64 MiB of dedicated `tmp1` scratch space and
keeps its 440 MiB application memory request. The launcher checks that the
scratch mount is tmpfs and will stop opening the panel instead of using flash
for cache as a fallback. ZapFast's XDG cache (media, avatars, stickers), fonts
and Mesa shader cache are in that mount; Mesa is capped at 8 MiB. The mount
is cleared when the add-on stops. A previous build's already-stored cache
isn't reused or updated; this release leaves it alone rather than deleting
anything from an existing profile. Cache writes to flash: **0 MB/day** by
path design, excluding operating system or filesystem behavior. The stock
TECHO5 configuration uses RAM-only swap.

Persistent settings and the keyring are written on changes. The WhatsApp
session and message archive are SQLite databases on flash; message delivery,
reading, edits and history sync update them. Output goes to standard error
and TECHO5's capped logs. Runtime, dictionary and focus archive extraction
are one-time writes on installation or upgrade, not part of daily use. A
major resync or an explicit media save/export is likewise outside the daily
estimate.

**Paper estimate, not an Echo flash counter measurement:** about **5 MB/day**
for a text-heavy light-use scenario of 50 messages/day after initial sync.
The budget models 10 changed 4 KiB pages per message across archive, session
and receipt updates, written once to WAL and once to the main files
(50 × 10 × 4096 × 2 = 4,096,000 bytes), plus about 0.9 MB for settings,
keyring/maintenance, logs and filesystem overhead. Ten pages per message is
an assumption, not a measurement or a maximum. Busy group backfill, media,
log rotation rates and eMMC write amplification vary. Do not use the
estimate as a guarantee or describe it as measured. For a hardware result,
measure a 24-hour same-device TECHO5 baseline and a matched linked-account
workload using `/sys/block/mmcblk0/stat` sectors-written × 512 bytes. Use
normal light traffic and report the workload, extra writes and repeat ranges.
