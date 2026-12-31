package sysmon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Place is a folder or file on the disk that the host app knows by itself.
type Place struct {
	ID, Name, Purpose string
	Paths             []string
	Keep              string // why it is never offered
	Rebuild           string // how it comes back
	Careful           string // why it is not simply safe
	Loses             string
	// Clear removes the place. Nil for a place that is kept.
	Clear func(context.Context) error
}

// fact is what a tool says about one of its rows, as it was measured. It is what the file with
// the sizes holds: the word for how safe it is comes later, from what is true at that moment.
type fact struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Purpose     string    `json:"purpose,omitempty"`
	Paths       []string  `json:"paths,omitempty"`
	Bytes       uint64    `json:"bytes"`
	CPU         float64   `json:"cpu,omitempty"`
	Used        time.Time `json:"used,omitzero"`
	Rebuildable string    `json:"rebuildable,omitempty"` // true, false, or empty when not said
	Advice      string    `json:"advice,omitempty"`
	Rebuild     string    `json:"rebuild,omitempty"`
	Note        string    `json:"note,omitempty"`
	Trims       bool      `json:"trims,omitempty"`
}

// readFacts reads the rows in the answer of a tool.
func readFacts(answer []byte, rowsAt string, fields map[string]string) ([]fact, error) {
	var parsed any
	if err := json.Unmarshal(answer, &parsed); err != nil {
		return nil, fmt.Errorf("its answer is not JSON: %w", err)
	}
	items, ok := at(parsed, rowsAt).([]any)
	if !ok {
		if items, ok = parsed.([]any); !ok || rowsAt != "" {
			if _, one := parsed.(map[string]any); !one || rowsAt != "" {
				return nil, fmt.Errorf("its answer has no rows at %q", rowsAt)
			}
			items = []any{parsed}
		}
	}
	var out []fact
	for _, item := range items {
		get := func(field string) any { return declared(item, fields[field]) }
		text := func(field string) string { return strings.TrimSpace(formatValue(get(field))) }
		f := fact{
			ID: text("id"), Name: cmp.Or(text("name"), text("id")), Purpose: text("purpose"), Paths: stringsProp(get("paths")),
			Rebuildable: text("rebuildable"), Advice: text("advice"), Rebuild: text("rebuild"), Note: text("note"), Trims: truthy(get("trims")),
		}
		if one, ok := get("paths").(string); ok {
			f.Paths = []string{one} // a name can hold a comma
		}
		if n, ok := get("bytes").(float64); ok && n > 0 {
			f.Bytes = uint64(n)
		}
		f.CPU, _ = get("cpu").(float64)
		f.Used, _ = time.Parse(time.RFC3339, text("used"))
		if f.ID == "" || strings.HasPrefix(f.ID, "-") { // it would be read as an option of the tool
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// declared reads one fact. Without a path nothing is known, and that must not look like an answer.
func declared(value any, path string) any {
	if path == "" {
		return nil
	}
	return at(value, path)
}

// at follows a path through a JSON value: names with dots between them. [] goes through a list,
// [state=present] only through the items that say so, and a|b takes the first that is there.
func at(value any, path string) any {
	for option := range strings.SplitSeq(path, "|") {
		if found := follow(value, strings.TrimSpace(option)); found != nil && found != "" {
			return found
		}
	}
	return nil
}

func follow(value any, path string) any {
	if path == "" {
		return value
	}
	step, rest, _ := strings.Cut(path, ".")
	name, filter, isList := strings.Cut(step, "[")
	if name != "" {
		m, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = m[name]
	}
	if !isList {
		return follow(value, rest)
	}
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	key, want, only := strings.Cut(strings.TrimSuffix(filter, "]"), "=")
	out := []any{}
	for _, item := range list {
		if only && formatValue(follow(item, key)) != want {
			continue
		}
		if v := follow(item, rest); v != nil {
			out = append(out, v)
		}
	}
	return out
}

// guard knows what is true right now about places on the disk.
type guard struct {
	look    Look
	where   *whereabouts
	running map[string]bool // the names of all programs
	uses    []workplace     // nil when it is not known where programs work
	data    []string        // host app's own data
}

// keepsPath is why a path is never offered, or "".
func (g guard) keepsPath(path string) string {
	if g.look.KeepProblem != "" {
		return g.look.KeepProblem
	}
	if !filepath.IsAbs(path) {
		return "Mabuchii cannot tell where it is"
	}
	for _, p := range g.where.names(path) {
		for _, keep := range g.look.KeepPaths {
			if insideFold(p, []string{keep}) || insideFold(keep, []string{p}) {
				return shortPath(keep) + " is always kept"
			}
		}
		for _, data := range g.data {
			for _, own := range g.where.names(data) {
				if insideFold(p, []string{own}) || insideFold(own, []string{p}) {
					return "Mabuchii's own data is in it"
				}
			}
		}
	}
	return ""
}

// usedBy is why a place is in use right now, or "".
func (g guard) usedBy(paths []string) string {
	if g.uses == nil {
		return "Mabuchii cannot see if something uses it now"
	}
	var all []string
	for _, path := range paths {
		all = append(all, g.where.names(path)...)
	}
	for _, w := range g.uses {
		if slices.ContainsFunc(w.paths, func(path string) bool { return inside(path, all) != "" }) {
			return "In use now: " + w.name + " runs from it or works in it"
		}
	}
	return ""
}

// busy names a program that runs now and that the source says uses the row, or gives "".
func (g guard) busy(src Source, id string) string {
	for _, name := range src.Busy[id] {
		if g.running[strings.ToLower(name)] {
			return "In use now: " + name + " is running"
		}
	}
	return ""
}

func (g guard) judge(src Source, f fact) Row {
	r := Row{
		ID: src.ID + ":" + f.ID, Source: src.ID, Part: src.Part, Name: f.Name, Purpose: f.Purpose, Group: "tool", Belongs: src.Title,
		CPU: f.CPU, Bytes: f.Bytes, OwnBytes: f.Bytes, Paths: f.Paths, Used: f.Used,
	}
	if r.Purpose == "" && f.Rebuildable == "true" && f.Rebuild != "" {
		r.Purpose = "Comes back with: " + f.Rebuild
	}
	r.Purpose = cmp.Or(r.Purpose, f.Note)
	for _, path := range f.Paths {
		if why := g.keepsPath(path); why != "" {
			r.Safety, r.Reason = SafetyKeep, why
			return r
		}
	}
	trims := f.Trims && len(src.Plan) > 0 && len(src.Trim) > 0
	if f.Rebuildable == "false" {
		if !trims {
			r.Safety, r.Reason = SafetyKeep, "It cannot be made again"
			return r
		}
		r.Safety, r.Reason, r.Verbs = SafetyCareful, "Only what is too old for its own rule goes; the rest is kept", []string{VerbTrim}
		r.Loses = "What goes cannot be made again."
		return r
	}
	if f.Bytes > 0 && len(src.Free) > 0 && len(src.One) > 0 && len(f.Paths) > 0 {
		r.Verbs = append(r.Verbs, VerbFree)
	}
	if trims {
		r.Verbs = append(r.Verbs, VerbTrim)
	}
	if f.Rebuild != "" {
		r.Loses = "It comes back with: " + f.Rebuild + "."
	}
	if f.Note != "" {
		r.Loses = strings.TrimSpace(r.Loses + " Note: " + f.Note + ".")
	}
	r.Safety, r.Reason = SafetyCareful, g.doubt(src, f)
	if r.Reason == "" {
		r.Safety, r.Reason = SafetySafe, "It is made again when it is needed, and nothing uses it now"
	}
	return r
}

// doubt is why a row that can be made again is not simply safe, or "".
func (g guard) doubt(src Source, f fact) string {
	if used := cmp.Or(g.usedBy(f.Paths), g.busy(src, f.ID)); used != "" {
		return used
	}
	switch {
	case f.Rebuildable != "true":
		return src.Title + " does not say if it can be made again"
	case f.Advice != "delete":
		return src.Title + " says to keep it"
	case f.Rebuild == "":
		return src.Title + " does not say how it comes back"
	case len(f.Paths) == 0:
		return src.Title + " does not say where it is"
	case src.CareIf != "" && slices.Contains(strings.Fields(strings.ToLower(f.Note)), strings.ToLower(src.CareIf)):
		return strings.ToUpper(f.Note[:1]) + f.Note[1:]
	case f.Used.IsZero() && f.Bytes > 0:
		return src.Title + " does not say when it was last used"
	case g.look.Now.Sub(f.Used) < g.look.Quiet:
		return "Used " + ago(max(0, g.look.Now.Sub(f.Used))) + " before it was measured or since, so something may use it"
	}
	return ""
}

// also puts two reasons together. Either can be empty.
func also(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + ". " + b
}

func (g guard) judgePlace(p Place, u Usage) Row {
	r := Row{
		ID: OwnSource + ":" + p.ID, Source: OwnSource, Part: PartDisk, Name: p.Name, Purpose: p.Purpose, Group: "mabuchii", Belongs: "Mabuchii",
		Bytes: u.Bytes, OwnBytes: u.Bytes, Paths: p.Paths, Used: u.Changed, Loses: p.Loses,
	}
	why := p.Keep
	if why == "" && p.Clear == nil {
		why = "Mabuchii does not remove it"
	}
	for _, path := range p.Paths {
		why = cmp.Or(why, g.keepsPath(path))
	}
	if why != "" {
		r.Safety, r.Reason, r.Loses = SafetyKeep, why, ""
		return r
	}
	r.Verbs = []string{VerbFree}
	r.Safety, r.Reason = SafetySafe, p.Rebuild
	if doubt := also(g.usedBy(p.Paths), p.Careful); doubt != "" {
		r.Safety, r.Reason = SafetyCareful, doubt
	} else if g.look.Now.Sub(u.Changed) < g.look.Quiet {
		r.Safety, r.Reason = SafetyCareful, "Something in it changed "+ago(max(0, g.look.Now.Sub(u.Changed)))+" ago"
	}
	return r
}
