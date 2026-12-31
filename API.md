# ofam.dev/o-hostkit — API Reference

Generated stripped-down Go API summary for agents (`apidoc`).

## `ofam.dev/o-hostkit/audio` (`package audio`)

Package audio provides cross-platform OS audio device, media playback, and Phase-1 speech dictation backends with zero CGO dependencies.

### Constants
```go
const (
	DeviceOutput	= "output"
	DeviceInput	= "input"
)
const (
	MediaStatePlaying	= "playing"
	MediaStatePaused	= "paused"
	MediaStateStopped	= "stopped"
	MediaStateRunning	= "running"

	MediaOpPlayPause	= "play_pause"
	MediaOpPlay		= "play"
	MediaOpPause		= "pause"
	MediaOpNext		= "next"
	MediaOpPrev		= "prev"
	MediaOpStop		= "stop"
)
```

### Functions
- `func SpeechFile(ctx context.Context, source string) (heard string, remove func(), err error)` — SpeechFile is the file to transcribe for source: source itself, or its sound as a temporary mono 16 kHz WAV. Without ffmpeg audio goes to the backend as it is. remove is never nil.

### Types
#### `type AudioDevice`
AudioDevice represents one output or input audio hardware/virtual device.
```go
type AudioDevice struct {
	ID		string	`json:"id"`
	Name		string	`json:"name"`
	Kind		string	`json:"kind"`
	Default		bool	`json:"default"`
	Manufacturer	string	`json:"manufacturer,omitempty"`
	Transport	string	`json:"transport,omitempty"`
	SampleRate	int	`json:"sampleRate,omitempty"`
	Channels	int	`json:"channels,omitempty"`
	AVIndex		int	`json:"avIndex"`
}
```

#### `type AudioView`
AudioView is a live snapshot of Now Playing apps, audio devices, volumes, and dictation status.
```go
type AudioView struct {
	Platform	string			`json:"platform"`
	Media		[]MediaApp		`json:"media"`
	Outputs		[]AudioDevice		`json:"outputs"`
	Inputs		[]AudioDevice		`json:"inputs"`
	Volume		AudioVolume		`json:"volume"`
	Dictation	DictationCapability	`json:"dictation"`
	Problems	[]string		`json:"problems,omitempty"`
	At		time.Time		`json:"at,omitzero"`
}
```
- `func (v AudioView) DefaultInput() (AudioDevice, bool)` — DefaultInput returns the active input device, if known.
- `func (v AudioView) DefaultOutput() (AudioDevice, bool)` — DefaultOutput returns the active output device, if known.

#### `type AudioVolume`
AudioVolume holds current system output and input levels and mute states.
```go
type AudioVolume struct {
	OutputVolume	int	`json:"outputVolume"`
	OutputMuted	bool	`json:"outputMuted"`
	InputVolume	int	`json:"inputVolume"`
	InputMuted	bool	`json:"inputMuted"`
	AlertVolume	int	`json:"alertVolume,omitempty"`
	Known		bool	`json:"known"`
}
```

#### `type Backend`
Backend abstracts OS-specific audio devices, volume/mute, Now Playing media apps, and microphone capture so macOS works natively while Linux/tests stay clean.
```go
type Backend interface {
	Snapshot(ctx context.Context, cfg DictationConfig) (AudioView, error)
	MediaControl(ctx context.Context, app, op string) (string, error)
	SetDefaultDevice(ctx context.Context, kind, name string) error
	SetVolume(ctx context.Context, kind string, level int) (AudioVolume, error)
	SetMute(ctx context.Context, kind string, muted bool) (AudioVolume, error)
	ToggleMute(ctx context.Context, kind string) (AudioVolume, error)
	DetectDictation(cfg DictationConfig) DictationCapability
	StartRecording(ctx context.Context, device, wavPath string) (*Recorder, error)
	Transcribe(ctx context.Context, cfg DictationConfig, wavPath string) (transcript, backend string, err error)
}
```

#### `type DictationCapability`
DictationCapability describes detected local/API audio recording and speech-to-text tools.
```go
type DictationCapability struct {
	Platform	string	`json:"platform"`
	Recorder	string	`json:"recorder,omitempty"`
	RecorderPath	string	`json:"recorderPath,omitempty"`
	STTBackend	string	`json:"sttBackend,omitempty"`
	STTPath		string	`json:"sttPath,omitempty"`
	Model		string	`json:"model,omitempty"`
	Available	bool	`json:"available"`
	SetupHint	string	`json:"setupHint,omitempty"`
}
```
- `func (c DictationCapability) Table() string` — Table formats DictationCapability cleanly for CLI output.

#### `type DictationConfig`
DictationConfig carries user settings for speech-to-text transcription.
```go
type DictationConfig struct {
	Backend		string
	Model		string
	Language	string
	Prompt		string

	Endpoint	string
	MaxSeconds	int
}
```

#### `type MediaApp`
MediaApp represents a running media player or Now Playing source.
```go
type MediaApp struct {
	ID		string	`json:"id"`
	App		string	`json:"app"`
	State		string	`json:"state"`
	Title		string	`json:"title,omitempty"`
	Artist		string	`json:"artist,omitempty"`
	Album		string	`json:"album,omitempty"`
	PositionSec	float64	`json:"positionSec,omitempty"`
	DurationSec	float64	`json:"durationSec,omitempty"`
	Controllable	bool	`json:"controllable"`
	Source		string	`json:"source,omitempty"`
}
```
- `func (m MediaApp) TrackLabel() string` — TrackLabel formats the media item's track and artist concisely.

#### `type Recorder`
Recorder manages a single active microphone capture subprocess. Strictly encapsulated: zero exported fields.
```go
type Recorder struct {
	// contains filtered or unexported fields
}
```
- `func (r *Recorder) Cancel()` — Cancel aborts recording immediately and removes the temporary audio file.
- `func (r *Recorder) Device() string` — Device returns the input device label used for this recording.
- `func (r *Recorder) StartedAt() time.Time` — StartedAt returns when recording began.
- `func (r *Recorder) Stop() (string, int, error)` — Stop gracefully finalizes the recording so the WAV header is flushed cleanly.
- `func (r *Recorder) WAVPath() string` — WAVPath returns the destination WAV file path.

#### `type Service`
Service coordinates the audio backend and active dictation recording lifecycle. Strictly encapsulated: zero exported fields.
```go
type Service struct {
	// contains filtered or unexported fields
}
```
- `func NewService(audioDir string) *Service` — NewService creates a Service backed by the platform-native Backend.
- `func NewServiceWithBackend(b Backend, audioDir string) *Service` — NewServiceWithBackend creates a Service using an explicit Backend (e.g. for tests).
- `func (s *Service) CancelRecording()` — CancelRecording aborts any active recording cleanly.
- `func (s *Service) DetectDictation(cfg DictationConfig) DictationCapability`
- `func (s *Service) IsRecording() (bool, time.Time, string)` — IsRecording reports whether a dictation capture is currently active.
- `func (s *Service) MediaControl(ctx context.Context, app, op string) (string, error)`
- `func (s *Service) SetBackend(b Backend)` — SetBackend swaps the underlying audio backend.
- `func (s *Service) SetDefaultDevice(ctx context.Context, kind, name string) error`
- `func (s *Service) SetMute(ctx context.Context, kind string, muted bool) (AudioVolume, error)`
- `func (s *Service) SetVolume(ctx context.Context, kind string, level int) (AudioVolume, error)`
- `func (s *Service) Snapshot(ctx context.Context, cfg DictationConfig) (AudioView, error)`
- `func (s *Service) StartRecording(ctx context.Context, device string) (wavPath string, startedAt time.Time, err error)` — StartRecording begins capturing audio into a timestamped WAV file under audioDir.
- `func (s *Service) TakeRecording() *Recorder` — TakeRecording hands over the active recording, to be stopped by the caller: finalizing takes a moment, and a new recording can start meanwhile. It is nil when nothing records.
- `func (s *Service) ToggleMute(ctx context.Context, kind string) (AudioVolume, error)`
- `func (s *Service) Transcribe(ctx context.Context, cfg DictationConfig, wavPath string) (string, string, error)` — Transcribe runs STT over an existing WAV/audio file.


## `ofam.dev/o-hostkit/dedup` (`package dedup`)

Package dedup computes content SHA-256 hashes and matches items against compiled hash, regex, and double-star glob ignore rules.

### Constants
```go
const (
	MaxHashFileBytes	= 1 << 20

	ReviewUnreviewed	= "unreviewed"
	ReviewAdded		= "added"
	ReviewContext		= "context"
	ReviewDismissed		= "dismissed"
	ReviewIgnored		= "ignored"

	MatchKindHash	= "hash"
	MatchKindRegex	= "regex"
	MatchKindGlob	= "glob"

	IgnoreRuleKind	= "ignore_rule"
)
```

### Functions
- `func ComputeContentHash(kind string, props map[string]any, readFile func(string) ([]byte, error)) (string, int)` — ComputeContentHash extracts the primary content payload (value/body/code/url or file bytes at path, falling back to cleaned path) and returns its lowercase SHA-256 hex digest an...
- `func IsReviewableKind(kind string) bool` — IsReviewableKind reports whether kind participates in content-hash dedup and project review.
- `func MatchGlob(pattern, target string) bool` — MatchGlob matches target against a glob pattern supporting ** across path segments as well as *, ?, and [...].
- `func ValidMatchKind(matchKind string) bool` — ValidMatchKind reports whether matchKind is a supported ignore_rule matcher kind.
- `func ValidReviewStatus(status string) bool` — ValidReviewStatus reports whether status is a known reviewStatus enum value.

### Types
#### `type IgnoreMatcher`
IgnoreMatcher compiles enabled ignore rules and tests captured items by hash, regex, or glob. Strictly encapsulated: zero exported fields.
```go
type IgnoreMatcher struct {
	// contains filtered or unexported fields
}
```
- `func NewIgnoreMatcher(rules []Rule) *IgnoreMatcher` — NewIgnoreMatcher compiles all enabled rules into an immutable IgnoreMatcher.
- `func (m *IgnoreMatcher) Len() int` — Len returns the number of active compiled rules.
- `func (m *IgnoreMatcher) Match(kind, contentHash string, props map[string]any, projectIDs ...string) (Rule, bool)` — Match reports whether an item matches any active ignore rule, respecting optional targetKind and projectId.

#### `type Rule`
Rule is a plain value representation of one ignore_rule record.
```go
type Rule struct {
	ID		string
	Title		string
	MatchKind	string
	Pattern		string
	TargetKind	string
	ProjectID	string
	Enabled		bool
	Reason		string
}
```
- `func RulesFrom(n int, at func(i int) (string, map[string]any)) []Rule` — RulesFrom builds a slice of Rule values from an indexed source of record IDs and props maps.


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


## `ofam.dev/o-hostkit/sysmon` (`package sysmon`)

Package sysmon says what uses the processor, the memory and the disk, and how safe it is to stop a program or to free a place.

### Constants
```go
const (
	PartCPU		= "cpu"
	PartMemory	= "memory"
	PartDisk	= "disk"
)
const (
	SafetySafe	= "safe"	// it is made again by itself, or nobody uses it
	SafetyCareful	= "careful"	// something is lost or slower, or not sure
	SafetyKeep	= "keep"	// never offered
)
const (
	VerbStop	= "stop"
	VerbKill	= "kill"
	VerbFree	= "free"
	VerbTrim	= "trim"
	VerbAllow	= "allow"
	VerbRevoke	= "revoke"
)
const AlwaysKept = "/Volumes/yaba"
const OwnSource = "mabuchii"
const ToolRowPrefix = "source:"
```

### Functions
- `func Folders(text string) []string` — Folders reads a setting with one folder after the other, separated by commas. It knows ~ and $TMPDIR, and adds where a link leads to: /tmp is /private/tmp on macOS.
- `func FormatPercent(v float64) string` — FormatPercent formats a percentage with one decimal place below 10%.
- `func FormatSize(b uint64) string` — FormatSize formats a byte count in three or four characters: 512M, 36G, 1.5T.
- `func KeptFolders(text string) ([]string, error)` — KeptFolders reads the setting with the folders to keep. One that cannot be understood is an error: it may be the one that matters.

### Types
#### `type Ask`
Ask names what to stop, free, trim, allow, or revoke, by the facts that the caller saw.
```go
type Ask struct {
	Verb	string		`json:"verb"`
	Row	string		`json:"row,omitempty"`
	PID	int		`json:"pid,omitempty"`
	Started	time.Time	`json:"started,omitzero"`
}
```

#### `type Command`
Command is one command of a source, as the owner reads it.
```go
type Command struct {
	When	string	`json:"when"`
	Text	string	`json:"text"`
	File	string	`json:"file,omitempty"`
}
```

#### `type Consent`
Consent is the owner's yes to the commands of a source. It keeps them as they were shown.
```go
type Consent struct {
	Title		string		`json:"title"`
	Part		string		`json:"part"`
	Print		string		`json:"print"`
	Commands	[]Command	`json:"commands"`
	Since		time.Time	`json:"since"`
}
```
- `func NewConsent(src Source, now time.Time) Consent` — NewConsent is what a yes to the source would say now.
- `func (c Consent) Same(o Consent) bool` — Same reports whether both are a yes to the same commands and the same program files.

#### `type Disk`
Disk is what adds rows about places: the tools, and what the host app knows by itself.
```go
type Disk struct {
	Sources	[]Source
	Tools	[]Tool
	Places	[]Place
	Data	[]string
}
```

#### `type Done`
Done reports the outcome of carrying out an agreed Plan.
```go
type Done struct {
	Text	string	`json:"text"`
	Freed	uint64	`json:"freed"`
	Again	*Ask	`json:"again,omitempty"`
	Failed	bool	`json:"failed,omitempty"`
}
```

#### `type Host`
Host is the local computer.
```go
type Host struct {
}
```
- `func (Host) Dirs(ctx context.Context) (map[int]string, error)`
- `func (Host) Opened(ctx context.Context, pids []int) (map[int]Opened, error)` — Opened asks lsof, which macOS has and Linux often has. Without it nothing is known.
- `func (Host) Programs(ctx context.Context) ([]Program, error)`
- `func (Host) Real(path string) (string, error)`
- `func (Host) Run(ctx context.Context, command []string) ([]byte, error)`
- `func (Host) Signal(pid int, force bool) error`
- `func (Host) Size(ctx context.Context, path string) (Usage, error)` — Size adds up the blocks on the disk, as du does. It follows no link and stays on one disk.

#### `type List`
List is the CLI and agent listing of the biggest rows per part.
```go
type List struct {
	View
	Parts	map[string][]Row	`json:"parts"`
}
```
- `func (l List) Table() string` — Table formats the rows of each part as lines of text.

#### `type Look`
Look is what the host application knows and what its settings say, at one moment.
```go
type Look struct {
	Now		time.Time
	Self		int
	Daemon		int
	UID		int
	Panes		[]Pane
	Services	[]Service
	Agents		[]string

	KeepPaths	[]string
	KeepProblem	string
	Waits		[]string
	SystemPaths	[]string
	TempPaths	[]string
	Quiet		time.Duration
	LeftoverAge	time.Duration
	StopWait	time.Duration

	HideSecrets	func(string) string
}
```

#### `type Machine`
Machine is the computer. Tests use one that is made up.
```go
type Machine interface {
	Programs(ctx context.Context) ([]Program, error)
	// Opened looks at a few programs. One that it could not look at is missing in the answer.
	Opened(ctx context.Context, pids []int) (map[int]Opened, error)
	// Dirs is the folder that each program works in.
	Dirs(ctx context.Context) (map[int]string, error)
	Signal(pid int, force bool) error
	// Run runs a command without a shell and without input, and returns what it printed.
	Run(ctx context.Context, command []string) ([]byte, error)
	Size(ctx context.Context, path string) (Usage, error)
	// Real is where a path leads to when every link in it is followed.
	Real(path string) (string, error)
}
```

#### `type Meter`
Meter is one part of the computer as a percentage and summary note.
```go
type Meter struct {
	Part	string	`json:"part"`
	Name	string	`json:"name"`
	Percent	float64	`json:"percent"`
	Note	string	`json:"note"`
	Known	bool	`json:"known"`
	Level	string	`json:"level,omitempty"`
}
```
- `func Meters(s sysstats.Snapshot, warn, high int) []Meter` — Meters turns a sysstats snapshot into the three CPU, Memory, and Disk meters using the default application label ("Mabuchii").
- `func MetersFor(s sysstats.Snapshot, appName string, warn, high int) []Meter` — MetersFor turns a sysstats snapshot into the three CPU, Memory, and Disk meters with a custom application label for the CPU note.

#### `type Monitor`
Monitor measures the computer. The sizes on the disk are kept in one small file, because measuring them takes long; everything else is measured again each time.
```go
type Monitor struct {
	// contains filtered or unexported fields
}
```
- `func New(machine Machine, file string) *Monitor` — New is a monitor that keeps the measured sizes in file, or nowhere when it is empty.
- `func (m *Monitor) Do(ctx context.Context, look Look, disk Disk, agreed Plan) (Done, error)` — Do carries out a plan that the person agreed to. It makes the plan again first, and does nothing when that is not the same.
- `func (m *Monitor) Due(disk Disk, now time.Time) bool` — Due reports whether some sizes are old enough to measure them again.
- `func (m *Monitor) Measure(ctx context.Context, disk Disk, now time.Time, force bool)` — Measure asks every tool for its rows and sizes. It takes as long as the tools do, so it belongs in the background. Without force it asks only for what is old.
- `func (m *Monitor) Plan(ctx context.Context, look Look, disk Disk, ask Ask) (Plan, error)` — Plan measures one thing again and says exactly what an action would do. It changes nothing.
- `func (m *Monitor) View(ctx context.Context, look Look, disk Disk) View` — View is everything as it is now, with the last known sizes.

#### `type Opened`
Opened is what a program has open that says if somebody needs it.
```go
type Opened struct {
	Dir	string
	Ports	[]string
}
```

#### `type Pane`
Pane is a running pane. PID is 0 when the daemon is too old to say.
```go
type Pane struct {
	ID, Title, Agent, TaskID, Task	string
	PID				int
	Working				bool
}
```

#### `type Place`
Place is a folder or file on the disk that the host app knows by itself.
```go
type Place struct {
	ID, Name, Purpose	string
	Paths			[]string
	Keep			string
	Rebuild			string
	Careful			string
	Loses			string

	Clear	func(context.Context) error
}
```

#### `type Plan`
Plan is one planned action with everything that its confirmation prompt has to say.
```go
type Plan struct {
	Ask	Ask		`json:"ask"`
	Row	Row		`json:"row"`
	Paths	[]string	`json:"paths,omitempty"`
	Real	[]string	`json:"-"`
	Bytes	uint64		`json:"bytes"`
	Exe	string		`json:"-"`
	Command	string		`json:"command,omitempty"`
	Head	string		`json:"head"`
	Text	string		`json:"text"`
	Title	string		`json:"title,omitempty"`
}
```

#### `type Program`
Program is one running program.
```go
type Program struct {
	PID, PPID, UID	int
	CPU		float64
	RSS		uint64
	Started		time.Time
	Terminal	bool
	Command		string
	Args		string
}
```

#### `type Row`
Row is a running program with its children, or a place on disk.
```go
type Row struct {
	ID		string		`json:"id"`
	Source		string		`json:"source,omitempty"`
	Part		string		`json:"part,omitempty"`
	Name		string		`json:"name"`
	Purpose		string		`json:"purpose,omitempty"`
	Group		string		`json:"group,omitempty"`
	Belongs		string		`json:"belongs,omitempty"`
	PaneID		string		`json:"paneId,omitempty"`
	TaskID		string		`json:"taskId,omitempty"`
	PID		int		`json:"pid,omitempty"`
	Started		time.Time	`json:"started,omitzero"`
	CPU		float64		`json:"cpuPercent"`
	Bytes		uint64		`json:"bytes"`
	OwnBytes	uint64		`json:"ownBytes,omitempty"`
	Paths		[]string	`json:"paths,omitempty"`
	Used		time.Time	`json:"lastUsed,omitzero"`
	Measured	time.Time	`json:"measuredAt,omitzero"`

	Safety	string		`json:"safety"`
	Reason	string		`json:"reason"`
	Loses	string		`json:"loses,omitempty"`
	Verbs	[]string	`json:"verbs,omitempty"`

	Children	[]Row	`json:"children,omitempty"`
}
```
- `func FindRow(rows []Row, match func(Row) bool) (Row, bool)` — FindRow looks for a row and in the rows below it.
- `func SortRows(rows []Row, part string) []Row` — SortRows puts the biggest user of a part first, at every depth. It returns new slices.
- `func (r Row) Count() int` — Count is the number of rows below r.
- `func (r Row) In(part string) bool` — In reports whether the row belongs in the list of a part. A program is in two of them.
- `func (r Row) Offers(verb string) bool` — Offers reports whether a verb is offered for the row.

#### `type Service`
Service is a program that the host application was told about.
```go
type Service struct {
	Title	string
	PID	int
	Port	string
}
```

#### `type Source`
Source is an external command-backed tool that adds rows to a part of the system view. A command is a list of words; {id} in a word is replaced with the row's ID.
```go
type Source struct {
	ID, Title, Part	string
	Enabled		bool
	Every, Timeout	time.Duration

	List	[]string
	One	[]string
	Rows	string
	Fields	map[string]string

	Free		[]string
	Plan		[]string
	PlanFields	map[string]string
	Trim		[]string

	Busy	map[string][]string
	CareIf	string
}
```
- `func ParseSource(id, title string, enabled bool, props map[string]any) Source` — ParseSource builds a Source from a generic property map.
- `func (s Source) Fingerprint() string` — Fingerprint changes with everything that decides what runs and how its answer is read.

#### `type Tool`
Tool is a source whose commands need the owner's yes. Every yes has one, also a yes that is not used now, so that the System page shows them all.
```go
type Tool struct {
	ID	string
	Now	Consent
	Yes	Consent
	Said	bool
	Record	bool
	Own	bool
	Off	bool
}
```
- `func (t Tool) Allowed() bool` — Allowed reports whether the yes is for what the record says now.
- `func (t Tool) Plan(verb string) (Plan, error)` — Plan is the question that gives a yes, or takes it back.

#### `type Usage`
Usage is the room that a folder takes, and when something in it last changed.
```go
type Usage struct {
	Bytes	uint64
	Changed	time.Time
}
```

#### `type View`
View is a point-in-time snapshot of meters, rows, and measurement problems.
```go
type View struct {
	Meters		[]Meter		`json:"meters,omitempty"`
	Rows		[]Row		`json:"rows"`
	Problems	[]string	`json:"problems,omitempty"`
	Sizing		bool		`json:"sizing,omitempty"`
	At		time.Time	`json:"at,omitzero"`
}
```
- `func (v View) Of(part string) []Row` — Of lists the rows of a part, the biggest first.
- `func (v View) Table() string` — Table shows the three meters as text.


## `ofam.dev/o-hostkit/sysstats` (`package sysstats`)

Package sysstats samples host and Mabuchii-process-tree CPU, RAM, and disk statistics in a lightweight, encapsulated background sampler.

### Constants
```go
const DefaultInterval = 3 * time.Second
```

### Functions
- `func ClampPct(v float64) float64` — ClampPct bounds a percentage to [0, 100], converting NaN/-Inf to 0 and +Inf to 100.
- `func DefaultRootNames() []string` — DefaultRootNames returns a copy of the default app root process names matched when measuring the app process tree.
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
ProcessTreeStats aggregates Mabuchii process + descendant usage from a ps snapshot.
```go
type ProcessTreeStats struct {
	AppCPUPct	float64
	AppRAMBytes	uint64
	SysCPUPct	float64
	HasApp		bool
	HasSys		bool
}
```
- `func ParsePSProcesses(out string, selfPID, numCPU int) (ProcessTreeStats, bool)` — ParsePSProcesses parses `ps -A -o pid=,ppid=,%cpu=,rss=,comm=` output in one pass into whole-system CPU % and app (client + daemon + all spawned pane descendants matching Defaul...
- `func ParsePSProcessesForRoots(out string, selfPID, numCPU int, rootNames []string) (ProcessTreeStats, bool)` — ParsePSProcessesForRoots parses `ps -A -o pid=,ppid=,%cpu=,rss=,comm=` output using rootNames as the executable base names treated as app roots.

#### `type Sampler`
Sampler polls system and Mabuchii-tree statistics on a single background goroutine and exposes lock-free snapshots.
```go
type Sampler struct {
	// contains filtered or unexported fields
}
```
- `func New(interval time.Duration) *Sampler` — New constructs a Sampler that polls every interval (defaulting to DefaultInterval). No goroutines or syscalls run until Start or SampleOnce is invoked.
- `func WithDeterministic(snap Snapshot) *Sampler` — WithDeterministic constructs a Sampler preloaded with snap whose Start is a no-op, enabling fast deterministic tests without goroutines or subprocesses.
- `func (s *Sampler) SampleOnce(ctx context.Context) Snapshot` — SampleOnce collects a single synchronous Snapshot and updates the sampler's stored snapshot.
- `func (s *Sampler) SetOnUpdate(fn func())` — SetOnUpdate registers a callback invoked whenever background sampling stores a new snapshot.
- `func (s *Sampler) SetRootNames(names ...string)` — SetRootNames configures the executable base names treated as roots of the app process tree (for example "mabuchii", "mab", "mabu").
- `func (s *Sampler) SetSnapshot(snap Snapshot)` — SetSnapshot directly replaces the current snapshot (primarily for tests).
- `func (s *Sampler) Snapshot() Snapshot` — Snapshot returns the most recent Snapshot without blocking or locking.
- `func (s *Sampler) Start()` — Start begins background sampling in a single goroutine. It is idempotent and skips background work when deterministic or when MABUCHII_NO_EXEC=1 or MAB_NO_EXEC=1.
- `func (s *Sampler) Stop()` — Stop halts background sampling and waits for the sampler goroutine to exit. Safe to call multiple times or when Start was never called.

#### `type Snapshot`
Snapshot is an immutable point-in-time reading of Mabuchii's resource footprint alongside whole-machine CPU, memory, and disk utilization.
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


## `ofam.dev/o-hostkit/termkeys` (`package termkeys`)

Package termkeys identifies terminal- and OS-reserved super+ keybindings through an embedded data catalog and optional live terminal probes so applications can warn users withou...

### Constants
```go
const DefaultProbeTimeout = 2 * time.Second
```

### Functions
- `func DetectTerminal(getenv func(string) string) string` — DetectTerminal identifies the active terminal emulator from environment variables using the detection rules in reserved.json. Returns "" if unknown.
- `func KnownTerminals() []string` — KnownTerminals returns the sorted list of terminal profiles in the embedded catalog.
- `func NormalizeKey(raw string) string` — NormalizeKey canonicalizes a key chord to o-tui/key syntax with modifiers in ctrl+alt+super+shift+ order, translating cmd+/command+/meta+ to super+ and normalizing common termin...
- `func Reserved(ctx context.Context, opts Options) map[string]Reservation` — Reserved returns the active terminal's reserved super+ keys merged with the macOS baseline when running on darwin or inspecting a macOS terminal profile.
- `func ReservedForAll(terminal string) map[string]Reservation` — ReservedForAll returns a catalog-only map of reserved super+ keys for terminal without executing subprocesses or reading local files.
- `func WarningMessage(key string, r Reservation) string` — WarningMessage formats a non-blocking human-readable warning explaining that a terminal or OS reserves key and may intercept it.

### Types
#### `type Options`
Options configures terminal detection, config probing, and live terminal keybind queries.
```go
type Options struct {
	Terminal	string

	Getenv	func(string) string

	Home	string

	RunGhostty	func(ctx context.Context) (string, error)

	RunRex	func(ctx context.Context) (string, error)

	DisableDynamic	bool

	ProbeTimeout	time.Duration

	OS	string
}
```

#### `type Reservation`
Reservation describes a terminal or OS keybinding that may intercept a key chord before it reaches a terminal application.
```go
type Reservation struct {
	Key		string	`json:"key"`
	Terminal	string	`json:"terminal"`
	Action		string	`json:"action"`
	Dynamic		bool	`json:"dynamic,omitempty"`
}
```
- `func CatalogFor(terminal string) []Reservation` — CatalogFor returns a copy of the embedded static reservations for terminal.
- `func Check(key string, reserved map[string]Reservation) (Reservation, bool)` — Check reports whether key matches an entry in reserved after key normalization.
- `func ParseGhosttyKeybinds(output string) []Reservation` — ParseGhosttyKeybinds parses `ghostty +list-keybinds` (plain or keybind= lines) into normalized super+ Reservations marked Dynamic: true.
- `func ParseKittyConfig(content string) []Reservation` — ParseKittyConfig parses kitty.conf `map cmd+<key>` / `map super+<key>` lines into normalized super+ Reservations marked Dynamic: true.
- `func ParseRexConfig(content string) []Reservation` — ParseRexConfig scans a Rex init.lua configuration for explicit super+/cmd+ keybinding references and returns normalized Reservations marked Dynamic: true.
- `func ParseRexKeymapJSON(raw string) []Reservation` — ParseRexKeymapJSON parses the JSON output of `rex keymap --json` and returns normalized super+ Reservations marked Dynamic: true. Returns nil on empty or invalid JSON.

