<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="o-hostkit" src="assets/banner-light.svg" width="760">
  </picture>
  <br>
  <a href="https://github.com/ofamtools/o-hostkit/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/ofamtools/o-hostkit"></a>
  <a href="https://pkg.go.dev/ofam.dev/o-hostkit"><img alt="Go Reference" src="https://pkg.go.dev/badge/ofam.dev/o-hostkit.svg"></a>
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/ofamtools/o-hostkit"></a>
  <a href="https://ofam.dev/o-hostkit/"><img alt="ofam.dev" src="https://img.shields.io/badge/ofam.dev-o--hostkit-ffb43a?labelColor=2a1a12"></a>
</p>

<p align="center">
  Cross-platform host telemetry, process-tree monitoring, zero-CGO OS audio and dictation, Unix-socket RPC pipes, content deduplication, non-destructive symlink shortcuts, and terminal reserved-key detection for Go.
</p>

Module `ofam.dev/o-hostkit` · requires Go 1.26 or newer · see [API.md](API.md) for the complete agent-readable API reference.

## Install

```sh
go get ofam.dev/o-hostkit@latest
```

## Package Map

| Package | Import Path | Responsibility |
| --- | --- | --- |
| `sysstats` | `ofam.dev/o-hostkit/sysstats` | Lock-free macOS/Linux background `Sampler` for host and app process-tree CPU, RAM, and disk usage |
| `meters` | `ofam.dev/o-hostkit/sysstats/meters` | Compact width-aware bottom-bar `Meter` formatters (`Of`, `Fit`) and warn/error `Thresholds` |
| `sysmon` | `ofam.dev/o-hostkit/sysmon` | Process-tree, leftover-process, disk-source, consent, and safe stop/free/trim `Monitor` |
| `audio` | `ofam.dev/o-hostkit/audio` | Zero-CGO OS audio devices, volume/mute, Now Playing media control, mic `Recorder`, and speech-to-text `Service` |
| `rpcpipe` | `ofam.dev/o-hostkit/rpcpipe` | Serialized Unix-socket JSON-line RPC `Pipe` with per-call deadlines and cooldown-guarded reconnect |
| `dedup` | `ofam.dev/o-hostkit/dedup` | Content SHA-256 hashing (`ComputeContentHash`), double-star `MatchGlob`, and compiled `IgnoreMatcher` rules |
| `shortcuts` | `ofam.dev/o-hostkit/shortcuts` | Non-destructive symlink planner and creator (`Look`, `Make`) from plain `Link` path pairs |
| `termkeys` | `ofam.dev/o-hostkit/termkeys` | Data-driven + dynamically-probing terminal/OS reserved `super+` keybinding catalog, parsers (`ghostty`, `rex`, `kitty`), and non-blocking warning helpers |

## Architecture

```mermaid
flowchart LR
  HostApp["Host Application"] --> SysStats["sysstats (Background Sampler)"]
  HostApp --> SysMon["sysmon (Process & Disk Monitor)"]
  HostApp --> Meters["sysstats/meters (Bar Formatters)"]
  HostApp --> Audio["audio (Devices, Media & STT)"]
  HostApp --> RPCPipe["rpcpipe (Unix JSON-Line IPC)"]
  HostApp --> Dedup["dedup (SHA-256 & IgnoreMatcher)"]
  HostApp --> Shortcuts["shortcuts (Non-Destructive Symlinks)"]
  HostApp --> TermKeys["termkeys (Reserved Terminal Keys)"]

  SysMon --> SysStats
  Meters --> SysStats
```

## Quick Start

Sample host and process-tree telemetry once and format width-bounded terminal meters:

```go
package main

import (
	"context"
	"fmt"
	"time"

	"ofam.dev/o-hostkit/sysstats"
	"ofam.dev/o-hostkit/sysstats/meters"
)

func main() {
	sampler := sysstats.New(3 * time.Second)
	sampler.SetRootNames("myapp")

	snap := sampler.SampleOnce(context.Background())
	for _, m := range meters.Fit(meters.Of(snap, false), 60) {
		fmt.Printf("%s %s (%.0f%%)\n", m.Label(), m.Value(), m.Severity())
	}
}
```

## Design Principles & Testing

- **Strictly encapsulated state:** Stateful handles (`sysstats.Sampler`, `sysmon.Monitor`, `audio.Recorder`, `rpcpipe.Pipe`, `dedup.IgnoreMatcher`) expose zero exported fields and are verified by `ofam.dev/o-archtest` in `archtest_test.go`.
- **Zero-CGO host access:** Native macOS and Linux sampling, audio control, and Unix-socket IPC work without C toolchains; test doubles (`sysstats.WithDeterministic`, `sysmon.Machine`, `audio.NewServiceWithBackend`) keep tests fast and deterministic.
- **Explicit safety boundaries:** `shortcuts` never deletes or overwrites existing files on disk, and `sysmon.Monitor` re-verifies plans and owner `Consent` fingerprints before carrying out any stop, free, or trim action.

```sh
go test -race ./...
```

## In the o-family

Part of the [ofam.dev](https://ofam.dev/) stack of modular Go libraries powering [mabuchii](https://ofam.dev/mabuchii/).
