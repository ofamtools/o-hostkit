# o-hostkit — Agent Instructions

Module: `ofam.dev/o-hostkit` (Go 1.26+)

## 1. What This Package Owns (vs `mabuchii` & Sibling `o-*` Libraries)

`o-hostkit` owns cross-platform host telemetry, process-tree/disk monitoring, zero-CGO OS audio & dictation, Unix-socket RPC pipes, content deduplication, non-destructive symlink helpers, and terminal reserved-key detection across its 8 packages:
- `ofam.dev/o-hostkit/sysstats` & `ofam.dev/o-hostkit/sysstats/meters` — Lock-free macOS/Linux CPU/RAM/disk `Sampler` and width-aware bottom-bar `Meter` formatters
- `ofam.dev/o-hostkit/sysmon` — Process-tree, leftover-process, disk-source, consent, and safe stop/free/trim `Monitor`
- `ofam.dev/o-hostkit/audio` — Zero-CGO OS audio devices, volume/mute, Now Playing media control, mic `Recorder`, and speech-to-text `Service`
- `ofam.dev/o-hostkit/rpcpipe` — Serialized Unix-socket JSON-line RPC `Pipe` with deadlines and cooldown-guarded reconnect
- `ofam.dev/o-hostkit/dedup` — Content SHA-256 hashing, double-star glob matching, and compiled `IgnoreMatcher`
- `ofam.dev/o-hostkit/shortcuts` — Non-destructive symlink planner and creator (`Look`, `Make`)
- `ofam.dev/o-hostkit/termkeys` — Data-driven + dynamically-probing terminal/OS reserved `super+` keybinding catalog, parsers (`ghostty`, `rex`, `kitty`), and non-blocking warning helpers

**Dependency & ownership boundaries:**
- Keep dependencies minimal (`github.com/mattn/go-runewidth` for meter widths, `ofam.dev/o-archtest` for architecture tests; zero CGO).
- **Zero circular dependencies back to `mabuchii`:** never import `mabuchii`, `o-tui`, `o-term`, or `o-agentkit`.
- **Keep domain work in its owner:** TUI rendering/chrome belongs in `o-tui`; PTY/VT belongs in `o-term`; git/worktrees belong in `o-gitkit`; Mabuchii daemon routes, store, and UI belong in `mabuchii`. Reusable OS/host telemetry, audio, IPC, dedup, and symlink work belongs HERE first, then gets bumped in `mabuchii`.

## 2. Constitutional Laws & Architectural Principles (Zero Exceptions)

Every change in `o-hostkit` MUST uphold the o-family foundations:
1. **Complete Transparency:** Zero hidden concepts, hidden fields, or hidden behavior. Never add hiding/omission props (`FormHidden`, `Hidden`, `OmitFrom*`, `HideIn*`, `SkipIn*`, `InternalOnly`).
2. **The Enabling Principle:** Expose host inspection and safe control primitives; never impose arbitrary restrictions or opaque hard-coded blocks.
3. **The Only Exception Is No Exceptions (Instances Are Data, Code Is Only the System):** Drive monitor sources, ignore patterns, meter thresholds, and symlink pairs as pure data inputs rather than hardcoded app-specific lists.
4. **Stop Looking for Limitations:** Never invent limitations or workarounds out of assumptions. If you hit an apparent limitation, stop and document it for the owner before writing code.
- **Data-From-Behavior:** Separate OS probing/I/O from pure snapshot formatting, planning (`Look`), and threshold evaluation.
- **3-Bucket Rule:** Never hardcode magic policy numbers (sampling intervals, warn/error thresholds, reconnect cooldowns, RPC deadlines) without caller-configurable options/fields; never embed hardcoded UI key hints or app copy.
- **Strict Encapsulation:** Zero exported mutable state fields on stateful structs, zero cross-receiver private field access, method-only boundaries (enforced by `archtest_test.go`), and full race safety (`-race`).

## 3. Reviewer Mandate

Reviewers (human or agent) MUST actively audit every diff for:
- Constitutional Law violations (hidden fields/behavior, artificial restrictions, hardcoded app-specific lists instead of data, unapproved limitations)
- Principle regressions (CGO introductions, magic policy numbers without configuration, unsafe destructive actions without consent/plan separation, data races)
- Encapsulation leaks or dependency-boundary violations (importing `mabuchii`, `o-tui`, or `o-term`)
- Misplaced ownership (Mabuchii app/store logic pushed into `o-hostkit`, or reusable telemetry/sysmon/audio/rpcpipe/dedup/shortcuts logic duplicated in `mabuchii/internal/`)

Flag any violation as **`REVISE`** with file, line, violated rule, and required fix.

## 4. Build, Test & Release Convention

```bash
gofmt -l .   # must print nothing
GOWORK=off GOFLAGS=-trimpath ~/bin/heavy bash -c 'go vet ./... && go test -race -count=1 ./...'
```

- Regenerate `API.md` when exported APIs change: `go run ofam.dev/o-archtest/cmd/apidoc@latest -root . -out API.md`.
- Commit cleanly on `main`, tag semver (`vX.Y.Z`), push `main` and the tag, then bump `ofam.dev/o-hostkit` in `~/proj/mabuchii`.
