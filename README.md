# o-hostkit

Host, IPC, and filesystem utilities for the o-family:

- `sysstats` — cross-platform (macOS/Linux) host and process-tree CPU/RAM/disk background sampler
- `sysstats/meters` — compact terminal meter formatters
- `sysmon` — process-tree, leftover-process, disk-source, consent, and safe stop/free/trim monitor with meter formatting
- `rpcpipe` — serialized Unix-socket JSON-line RPC pipe with deadlines and cooldown reconnect
- `audio` — cross-platform OS audio devices, volume/mute, Now Playing media control, mic capture, and speech-to-text dictation
- `shortcuts` — non-destructive symlink creator from plain path pairs
- `dedup` — content SHA-256 hashing, double-star glob matching, and compiled hash/regex/glob ignore-rule matching

See [API.md](API.md) for the stripped-down agent-readable API reference.
