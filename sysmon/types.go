package sysmon

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The three parts of the computer that a system monitor tracks.
const (
	PartCPU    = "cpu"
	PartMemory = "memory"
	PartDisk   = "disk"
)

// How safe it is to stop a program or to free a place on the disk.
const (
	SafetySafe    = "safe"    // it is made again by itself, or nobody uses it
	SafetyCareful = "careful" // something is lost or slower, or not sure
	SafetyKeep    = "keep"    // never offered
)

// Actions that can be offered on a row. Kill is only offered after Stop did not work.
const (
	VerbStop   = "stop"
	VerbKill   = "kill"
	VerbFree   = "free"
	VerbTrim   = "trim"
	VerbAllow  = "allow"
	VerbRevoke = "revoke"
)

// OwnSource is the source ID for places known directly by the host application.
const OwnSource = "mabuchii"

// ToolRowPrefix starts the ID of a row describing a source tool itself.
const ToolRowPrefix = "source:"

// Row is a running program with its children, or a place on disk.
type Row struct {
	ID       string    `json:"id"`
	Source   string    `json:"source,omitempty"` // a source ID or OwnSource; empty for programs
	Part     string    `json:"part,omitempty"`   // of a row that belongs to one part only
	Name     string    `json:"name"`
	Purpose  string    `json:"purpose,omitempty"`
	Group    string    `json:"group,omitempty"` // pane, mabuchii, leftover, app, system, tool or other
	Belongs  string    `json:"belongs,omitempty"`
	PaneID   string    `json:"paneId,omitempty"`
	TaskID   string    `json:"taskId,omitempty"`
	PID      int       `json:"pid,omitempty"`
	Started  time.Time `json:"started,omitzero"`
	CPU      float64   `json:"cpuPercent"` // of the whole computer, with the children
	Bytes    uint64    `json:"bytes"`      // of memory or of disk, with the children
	OwnBytes uint64    `json:"ownBytes,omitempty"`
	Paths    []string  `json:"paths,omitempty"`
	Used     time.Time `json:"lastUsed,omitzero"`
	Measured time.Time `json:"measuredAt,omitzero"`

	Safety string   `json:"safety"`
	Reason string   `json:"reason"`
	Loses  string   `json:"loses,omitempty"`
	Verbs  []string `json:"verbs,omitempty"`

	Children []Row `json:"children,omitempty"`
}

// Offers reports whether a verb is offered for the row.
func (r Row) Offers(verb string) bool { return slices.Contains(r.Verbs, verb) }

// In reports whether the row belongs in the list of a part. A program is in two of them.
func (r Row) In(part string) bool {
	if r.Part != "" {
		return r.Part == part
	}
	return part == PartCPU || part == PartMemory
}

// Count is the number of rows below r.
func (r Row) Count() int {
	n := 0
	for _, c := range r.Children {
		n += 1 + c.Count()
	}
	return n
}

// FindRow looks for a row and in the rows below it.
func FindRow(rows []Row, match func(Row) bool) (Row, bool) {
	for _, r := range rows {
		if match(r) {
			return r, true
		}
		if found, ok := FindRow(r.Children, match); ok {
			return found, true
		}
	}
	return Row{}, false
}

// SortRows puts the biggest user of a part first, at every depth. It returns new slices.
func SortRows(rows []Row, part string) []Row {
	out := slices.Clone(rows)
	for i := range out {
		if len(out[i].Children) > 0 {
			out[i].Children = SortRows(out[i].Children, part)
		}
	}
	slices.SortStableFunc(out, func(a, b Row) int {
		if part == PartCPU {
			return cmp.Or(cmp.Compare(b.CPU, a.CPU), cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(a.ID, b.ID))
		}
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(b.CPU, a.CPU), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Meter is one part of the computer as a percentage and summary note.
type Meter struct {
	Part    string  `json:"part"`
	Name    string  `json:"name"`
	Percent float64 `json:"percent"`
	Note    string  `json:"note"`
	Known   bool    `json:"known"`
	Level   string  `json:"level,omitempty"` // warn or error
}

// View is a point-in-time snapshot of meters, rows, and measurement problems.
type View struct {
	Meters   []Meter   `json:"meters,omitempty"`
	Rows     []Row     `json:"rows"`
	Problems []string  `json:"problems,omitempty"` // a tool that is missing, slow or not understood
	Sizing   bool      `json:"sizing,omitempty"`   // sizes are measured right now
	At       time.Time `json:"at,omitzero"`
}

// Of lists the rows of a part, the biggest first.
func (v View) Of(part string) []Row {
	var out []Row
	for _, r := range v.Rows {
		if r.In(part) {
			out = append(out, r)
		}
	}
	return SortRows(out, part)
}

// Table shows the three meters as text.
func (v View) Table() string {
	var b strings.Builder
	for _, m := range v.Meters {
		if m.Known {
			fmt.Fprintf(&b, "%-7s %4.0f%%  %s\n", m.Name, m.Percent, m.Note)
		} else {
			fmt.Fprintf(&b, "%-7s not known\n", m.Name)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// Ask names what to stop, free, trim, allow, or revoke, by the facts that the caller saw.
type Ask struct {
	Verb    string    `json:"verb"`
	Row     string    `json:"row,omitempty"` // for free, trim, allow, and revoke
	PID     int       `json:"pid,omitempty"` // for stop and kill
	Started time.Time `json:"started,omitzero"`
}

// Plan is one planned action with everything that its confirmation prompt has to say.
type Plan struct {
	Ask     Ask      `json:"ask"`
	Row     Row      `json:"row"`
	Paths   []string `json:"paths,omitempty"` // what goes away
	Real    []string `json:"-"`               // where those paths lead to
	Bytes   uint64   `json:"bytes"`
	Exe     string   `json:"-"`                 // the file that runs
	Command string   `json:"command,omitempty"` // the tool's own command that does it
	Head    string   `json:"head"`              // which one, in one line
	Text    string   `json:"text"`
	Title   string   `json:"title,omitempty"` // the question, when it is not the usual one of the verb
}

// Done reports the outcome of carrying out an agreed Plan.
type Done struct {
	Text   string `json:"text"`
	Freed  uint64 `json:"freed"`
	Again  *Ask   `json:"again,omitempty"` // the second question: end it by force
	Failed bool   `json:"failed,omitempty"`
}

// Source is an external command-backed tool that adds rows to a part of the system view.
// A command is a list of words; {id} in a word is replaced with the row's ID.
type Source struct {
	ID, Title, Part string
	Enabled         bool
	Every, Timeout  time.Duration

	List   []string // answers JSON with every row
	One    []string // answers JSON with one row, measured now
	Rows   string   // where the rows are in the answer of List
	Fields map[string]string

	Free       []string
	Plan       []string // says what Trim would remove, and removes nothing
	PlanFields map[string]string
	Trim       []string

	Busy   map[string][]string // by row: while one of these programs runs, the row is in use
	CareIf string              // a note with this word asks for something first
}

// ParseSource builds a Source from a generic property map.
func ParseSource(id, title string, enabled bool, props map[string]any) Source {
	minutes, seconds := intProp(props, "everyMinutes"), intProp(props, "timeoutSeconds")
	src := Source{
		ID:      id,
		Title:   cmp.Or(title, strings.TrimSpace(formatValue(props["title"])), id),
		Part:    cmp.Or(strings.TrimSpace(formatValue(props["part"])), PartDisk),
		Enabled: enabled,
		Every:   time.Duration(max(1, cmp.Or(minutes, 10))) * time.Minute,
		Timeout: time.Duration(max(1, cmp.Or(seconds, 120))) * time.Second,
		Rows:    strings.TrimSpace(formatValue(props["rowsAt"])),
		CareIf:  strings.TrimSpace(formatValue(props["careIf"])),
	}
	for name, into := range map[string]*[]string{"list": &src.List, "one": &src.One, "free": &src.Free, "plan": &src.Plan, "trim": &src.Trim} {
		*into = words(props[name])
	}
	src.Fields, src.PlanFields = stringMap(props["fields"]), stringMap(props["planFields"])
	src.Busy = map[string][]string{}
	for rowID, names := range stringMap(props["busy"]) {
		src.Busy[rowID] = splitNames(names)
	}
	return src
}

// Fingerprint changes with everything that decides what runs and how its answer is read.
func (s Source) Fingerprint() string {
	raw, _ := json.Marshal([]any{s.List, s.One, s.Rows, s.Fields, s.Free, s.Plan, s.PlanFields, s.Trim, s.Busy, s.CareIf, s.Part})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// List is the CLI and agent listing of the biggest rows per part.
type List struct {
	View
	Parts map[string][]Row `json:"parts"`
}

// Table formats the rows of each part as lines of text.
func (l List) Table() string {
	var b strings.Builder
	for _, part := range []string{PartCPU, PartMemory, PartDisk} {
		rows, ok := l.Parts[part]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "%s\n", strings.ToUpper(part))
		for _, r := range rows {
			id := r.ID
			if r.PID > 0 {
				id = fmt.Sprint(r.PID)
			}
			fmt.Fprintf(&b, "  %-28s %6s %6s  %-8s %s (%s): %s\n", id, FormatPercent(r.CPU), FormatSize(r.Bytes), r.Safety, r.Name, r.Belongs, r.Reason)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// FormatSize formats a byte count in three or four characters: 512M, 36G, 1.5T.
func FormatSize(b uint64) string {
	val, unit := float64(b), "B"
	for _, u := range []string{"K", "M", "G", "T", "P"} {
		if val < 1000 {
			break
		}
		val, unit = val/1024, u
	}
	if val < 9.95 && unit != "B" {
		return fmt.Sprintf("%.1f%s", val, unit)
	}
	return fmt.Sprintf("%.0f%s", val, unit)
}

// FormatPercent formats a percentage with one decimal place below 10%.
func FormatPercent(v float64) string {
	if v < 9.95 {
		return fmt.Sprintf("%.1f%%", v)
	}
	return fmt.Sprintf("%.0f%%", v)
}

func shortPath(dir string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return dir
	}
	if rest, ok := strings.CutPrefix(dir, home); ok && (rest == "" || rest[0] == '/') {
		return "~" + rest
	}
	return dir
}

func formatValue(v any) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case bool:
		return strconv.FormatBool(t)
	case int:
		return strconv.Itoa(t)
	case int64:
		return strconv.FormatInt(t, 10)
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	default:
		return fmt.Sprint(t)
	}
}

func intProp(props map[string]any, key string) int {
	switch v := props[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

func stringsProp(raw any) []string {
	switch t := raw.(type) {
	case []string:
		return append([]string(nil), t...)
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			s := strings.TrimSpace(formatValue(item))
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(t) == "" {
			return nil
		}
		parts := strings.Split(t, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return nil
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		l := strings.ToLower(strings.TrimSpace(t))
		return l == "true" || l == "1" || l == "yes" || l == "on"
	case int:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0
	}
	return false
}

func splitNames(s string) []string {
	var out []string
	for name := range strings.SplitSeq(s, ",") {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func words(raw any) []string {
	switch t := raw.(type) {
	case []string:
		return slices.Clone(t)
	case []any:
		out := make([]string, 0, len(t))
		for _, w := range t {
			out = append(out, formatValue(w))
		}
		return out
	case string:
		var list []string
		if json.Unmarshal([]byte(t), &list) == nil {
			return list
		}
		return strings.Fields(t)
	}
	return nil
}

func stringMap(raw any) map[string]string {
	if text, ok := raw.(string); ok {
		var parsed map[string]any
		_ = json.Unmarshal([]byte(text), &parsed)
		raw = parsed
	}
	out := map[string]string{}
	switch t := raw.(type) {
	case map[string]any:
		for k, v := range t {
			out[k] = formatValue(v)
		}
	case map[string]string:
		for k, v := range t {
			out[k] = v
		}
	}
	return out
}
