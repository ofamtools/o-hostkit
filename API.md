# ofam.dev/o-hostkit — API Reference

Generated stripped-down Go API summary for agents (`apidoc`).

## `ofam.dev/o-hostkit/rpcpipe` (`package rpcpipe`)

### Types
#### `type Pipe`
Pipe manages one serialized Unix-socket JSON-line RPC connection with per-call deadlines and cooldown-guarded reconnect so a stalled or dead daemon never freezes callers repeate...
```go
type Pipe struct {
	// contains filtered or unexported fields
}
```
- `func (p *Pipe) Attach(conn net.Conn)` — Attach installs an already-dialed connection on the pipe.
- `func (p *Pipe) Call( sockPath string, closed *atomic.Bool, firstAnswer time.Duration, errNoAnswer error, id uint64, method string, rawParams json.RawMessage, timeout time.Duration, out any, onRefuse func(text string, askPeerVersion func() string) error, ) error` — Call executes one RPC on the pipe with per-call timeout and transparent reconnect on EOF.
- `func (p *Pipe) Close()` — Close tears down the underlying connection, if any.
- `func (p *Pipe) Greet(sockPath string, timeout time.Duration, errNoAnswer error) error` — Greet verifies the connection responds to daemon.ping within timeout.


## `ofam.dev/o-hostkit/shortcuts` (`package shortcuts`)

Package shortcuts makes missing shortcuts (symlinks) in a folder from plain links: a path in that folder and the place it points to. It never deletes or replaces anything on disk.

### Constants
```go
const (
	InPlace	= "in place"
	Missing	= "missing"	// only Look says it: Make would create it
	Created	= "created"
	Kept	= "kept"	// something else is at that path
	Skipped	= "skipped"	// no shortcut can be made
)
```

### Types
#### `type Item`
Item is what became of one shortcut.
```go
type Item struct {
	Path	string	`json:"path"`
	Target	string	`json:"target,omitempty"`
	State	string	`json:"state"`
	Note	string	`json:"note,omitempty"`
}
```

#### `type Link`
Link is one wanted shortcut: Title is its path inside the folder, URL what it points to.
```go
type Link struct {
	Title, URL string
}
```

#### `type Plan`
Plan is what to look at. Without a Folder there is nothing to do.
```go
type Plan struct {
	Home	string
	Folder	string
	Links	[]Link
}
```

#### `type Report`
Report is what Look or Make found. Note says why nothing was looked at.
```go
type Report struct {
	Folder	string	`json:"folder,omitempty"`
	Note	string	`json:"note,omitempty"`
	Items	[]Item	`json:"items,omitempty"`
}
```
- `func Look(p Plan) Report` — Look only reports.
- `func Make(p Plan) Report` — Make creates the shortcuts that are missing, with their parent folders.
- `func (r Report) Created() bool` — Created says if a shortcut was created.
- `func (r Report) Lines() []string` — Lines is the report in plain words. Shortcuts that are in place are only counted.


## `ofam.dev/o-hostkit/sysstats` (`package sysstats`)

Package sysstats samples host and Bright-process-tree CPU, RAM, and disk statistics in a lightweight, encapsulated background sampler.

### Constants
```go
const DefaultInterval = 3 * time.Second
```

### Functions
- `func ClampPct(v float64) float64` — ClampPct bounds a percentage to [0, 100], converting NaN/-Inf to 0 and +Inf to 100.
- `func DiskPaths() []string` — DiskPaths returns candidate filesystem paths in preference order ($HOME, macOS Data volume, root).
- `func FormatBytesCompact(b uint64) string` — FormatBytesCompact formats a byte count into a compact label such as "512M", "36G", "926G", "1T", or "1.5T".
- `func ReadDisk(paths []string) (path string, free, total uint64, err error)` — ReadDisk returns free (user-available) and total bytes for the first readable path in paths.

### Types
#### `type CPUTicks`
CPUTicks represents one reading of cumulative host CPU time counters.
```go
type CPUTicks struct {
	Busy	uint64
	Total	uint64
}
```
- `func (t CPUTicks) BusyPercentSince(prior CPUTicks) float64` — BusyPercentSince returns the busy share (0..100) of ticks elapsed since prior.

#### `type ProcessTreeStats`
ProcessTreeStats aggregates Bright process + descendant usage from a ps snapshot.
```go
type ProcessTreeStats struct {
	AppCPUPct	float64
	AppRAMBytes	uint64
	SysCPUPct	float64
	HasApp		bool
	HasSys		bool
}
```
- `func ParsePSProcesses(out string, selfPID, numCPU int) (ProcessTreeStats, bool)` — ParsePSProcesses parses `ps -A -o pid=,ppid=,%cpu=,rss=,comm=` output in one pass into whole-system CPU % and Bright (client + daemon + all spawned pane descendants) CPU % and R...

#### `type Sampler`
Sampler polls system and Bright-tree statistics on a single background goroutine and exposes lock-free snapshots.
```go
type Sampler struct {
	// contains filtered or unexported fields
}
```
- `func New(interval time.Duration) *Sampler` — New constructs a Sampler that polls every interval (defaulting to DefaultInterval). No goroutines or syscalls run until Start or SampleOnce is invoked.
- `func WithDeterministic(snap Snapshot) *Sampler` — WithDeterministic constructs a Sampler preloaded with snap whose Start is a no-op, enabling fast deterministic tests without goroutines or subprocesses.
- `func (s *Sampler) SampleOnce(ctx context.Context) Snapshot` — SampleOnce collects a single synchronous Snapshot and updates the sampler's stored snapshot.
- `func (s *Sampler) SetOnUpdate(fn func())` — SetOnUpdate registers a callback invoked whenever background sampling stores a new snapshot.
- `func (s *Sampler) SetSnapshot(snap Snapshot)` — SetSnapshot directly replaces the current snapshot (primarily for tests).
- `func (s *Sampler) Snapshot() Snapshot` — Snapshot returns the most recent Snapshot without blocking or locking.
- `func (s *Sampler) Start()` — Start begins background sampling in a single goroutine. It is idempotent and skips background work when deterministic or when BRIGHT_NO_EXEC=1.
- `func (s *Sampler) Stop()` — Stop halts background sampling and waits for the sampler goroutine to exit. Safe to call multiple times or when Start was never called.

#### `type Snapshot`
Snapshot is an immutable point-in-time reading of Bright's resource footprint alongside whole-machine CPU, memory, and disk utilization.
```go
type Snapshot struct {
	HasCPU		bool
	AppCPUPct	float64
	SysCPUPct	float64
	CPUCores	int

	HasRAM		bool
	AppRAMPct	float64
	SysRAMPct	float64
	RAMTotalBytes	uint64
	AppRAMBytes	uint64
	SysRAMBytes	uint64

	HasDisk		bool
	DiskUsedPct	float64
	DiskUsedBytes	uint64
	DiskTotalBytes	uint64
	DiskFreeBytes	uint64
	DiskPath	string

	SampledAt	time.Time
}
```


## `ofam.dev/o-hostkit/sysstats/meters` (`package meters`)

Package meters words what sysstats measured for the bottom bar: which meters there are, what each says, how many fit, and from where on a value is a warning. It draws nothing.

### Constants
```go
const (
	DefaultWarnPct	= 80
	DefaultErrorPct	= 92

	Separator	= " · "
	End		= " │ "
)
```

### Functions
- `func Thresholds(warnPct, errPct int) (int, int)` — Thresholds are the percentages for a warning and an error, set right when they make no sense.

### Types
#### `type Meter`
Meter is one formatted bottom-bar telemetry chunk (CPU, RAM, or Disk).
```go
type Meter struct {
	// contains filtered or unexported fields
}
```
- `func Fit(segs []Meter, maxW int) []Meter` — Fit drops trailing segments (Disk first, then RAM, then CPU) until the rendered segments plus trailing divider fit strictly within maxW.
- `func Of(snap sysstats.Snapshot, diskFree bool) []Meter` — Of is the meters for what was measured, the most important first.
- `func (m Meter) Label() string` — Label is the name before the value.
- `func (m Meter) Part() int` — Part is the part of the System page that shows more.
- `func (m Meter) Severity() float64` — Severity is the percentage that decides on the color.
- `func (m Meter) Value() string` — Value is what was measured, in words.

