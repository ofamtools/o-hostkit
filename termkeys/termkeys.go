// Package termkeys identifies terminal- and OS-reserved super+ keybindings
// through an embedded data catalog and optional live terminal probes so
// applications can warn users without blocking bindings.
package termkeys

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// DefaultProbeTimeout bounds live terminal subprocess probes when Options.ProbeTimeout is unset.
const DefaultProbeTimeout = 2 * time.Second

//go:embed reserved.json
var reservedCatalogJSON []byte

// Reservation describes a terminal or OS keybinding that may intercept a key
// chord before it reaches a terminal application.
type Reservation struct {
	Key      string `json:"key"`
	Terminal string `json:"terminal"`
	Action   string `json:"action"`
	Dynamic  bool   `json:"dynamic,omitempty"`
}

// Options configures terminal detection, config probing, and live terminal keybind queries.
type Options struct {
	// Terminal overrides automatic terminal detection when non-empty (e.g. "rex", "ghostty").
	Terminal string
	// Getenv looks up environment variables; defaults to os.Getenv when nil.
	Getenv func(string) string
	// Home overrides the home directory used for terminal config lookups.
	Home string
	// RunGhostty overrides live `ghostty +list-keybinds` execution.
	RunGhostty func(ctx context.Context) (string, error)
	// RunRex overrides live `rex keymap --json` execution.
	RunRex func(ctx context.Context) (string, error)
	// DisableDynamic disables live binary and config probing, using only the embedded catalog.
	DisableDynamic bool
	// ProbeTimeout bounds live subprocess probes; defaults to DefaultProbeTimeout when <= 0.
	ProbeTimeout time.Duration
	// OS overrides runtime.GOOS for macOS baseline merging; defaults to runtime.GOOS when empty.
	OS string
}

type catalogFile struct {
	MacOSBaselineTerminals []string                  `json:"macosBaselineTerminals"`
	Detect                 []detectRule              `json:"detect"`
	Terminals              map[string][]catalogEntry `json:"terminals"`
}

type detectRule struct {
	Terminal   string        `json:"terminal"`
	EnvPresent []string      `json:"envPresent"`
	EnvEquals  []envMatchRow `json:"envEquals"`
}

type envMatchRow struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type catalogEntry struct {
	Key    string `json:"key"`
	Action string `json:"action"`
}

var (
	catalogOnce sync.Once
	catalogData catalogFile
	catalogErr  error
)

func loadCatalog() catalogFile {
	catalogOnce.Do(func() {
		catalogErr = json.Unmarshal(reservedCatalogJSON, &catalogData)
		if catalogErr != nil {
			panic("termkeys: invalid embedded reserved.json: " + catalogErr.Error())
		}
	})
	return catalogData
}

// NormalizeKey canonicalizes a key chord to o-tui/key syntax with modifiers in
// ctrl+alt+super+shift+ order, translating cmd+/command+/meta+ to super+ and
// normalizing common terminal key aliases. Single letters are lowercased unless
// bare and shifted (uppercase with no modifiers).
func NormalizeKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var hasCtrl, hasAlt, hasSuper, hasShift bool
	rem := s
	for {
		idx := strings.IndexByte(rem, '+')
		if idx <= 0 {
			break
		}
		cand := strings.ToLower(strings.TrimSpace(rem[:idx]))
		rest := strings.TrimSpace(rem[idx+1:])
		if !isModifierAlias(cand) {
			break
		}
		if rest == "" {
			return ""
		}
		switch cand {
		case "ctrl", "control", "ctl":
			hasCtrl = true
		case "alt", "opt", "option":
			hasAlt = true
		case "super", "cmd", "command", "meta", "win", "gui":
			hasSuper = true
		case "shift":
			hasShift = true
		}
		rem = rest
	}

	keyPart := strings.TrimSpace(rem)
	if keyPart == "" {
		return ""
	}
	if lower := strings.ToLower(keyPart); strings.HasPrefix(lower, "physical:") {
		keyPart = strings.TrimSpace(keyPart[len("physical:"):])
		if keyPart == "" {
			return ""
		}
	}

	hasAnyMod := hasCtrl || hasAlt || hasSuper || hasShift
	keyPart = normalizeKeyName(keyPart, hasAnyMod)
	if keyPart == "" {
		return ""
	}

	var parts []string
	if hasCtrl {
		parts = append(parts, "ctrl")
	}
	if hasAlt {
		parts = append(parts, "alt")
	}
	if hasSuper {
		parts = append(parts, "super")
	}
	if hasShift {
		parts = append(parts, "shift")
	}
	parts = append(parts, keyPart)
	return strings.Join(parts, "+")
}

func isModifierAlias(tok string) bool {
	switch tok {
	case "ctrl", "control", "ctl",
		"alt", "opt", "option",
		"super", "cmd", "command", "meta", "win", "gui",
		"shift":
		return true
	default:
		return false
	}
}

func normalizeKeyName(raw string, hasMods bool) string {
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "digit_") && len(lower) == len("digit_")+1 && lower[6] >= '0' && lower[6] <= '9' {
		return lower[6:]
	}
	switch lower {
	case "plus":
		return "+"
	case "minus":
		return "-"
	case "equal", "equals":
		return "="
	case "comma":
		return ","
	case "period", "dot":
		return "."
	case "slash":
		return "/"
	case "semicolon":
		return ";"
	case "apostrophe", "quote":
		return "'"
	case "grave_accent", "grave", "backtick":
		return "`"
	case "left_bracket", "bracketleft":
		return "["
	case "right_bracket", "bracketright":
		return "]"
	case "backslash":
		return `\`
	case "arrow_up", "up_arrow":
		return "up"
	case "arrow_down", "down_arrow":
		return "down"
	case "arrow_left", "left_arrow":
		return "left"
	case "arrow_right", "right_arrow":
		return "right"
	case "page_up", "pageup", "pgup":
		return "pgup"
	case "page_down", "pagedown", "pgdn":
		return "pgdn"
	case "enter", "return", "cr":
		return "enter"
	case "esc", "escape":
		return "esc"
	case "space", "spc":
		return "space"
	case "backspace", "bs", "bspace":
		return "backspace"
	case "delete", "del":
		return "delete"
	case "insert", "ins":
		return "insert"
	case "tab", "home", "end":
		return lower
	}

	r, sz := utf8.DecodeRuneInString(raw)
	if r != utf8.RuneError && sz == len(raw) {
		if unicode.IsLetter(r) {
			if !hasMods && unicode.IsUpper(r) {
				return raw
			}
			return string(unicode.ToLower(r))
		}
		return raw
	}
	return lower
}

func hasSuperMod(normKey string) bool {
	return strings.HasPrefix(normKey, "super+") || strings.Contains(normKey, "+super+")
}

// DetectTerminal identifies the active terminal emulator from environment
// variables using the detection rules in reserved.json. Returns "" if unknown.
func DetectTerminal(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	cat := loadCatalog()
	for _, rule := range cat.Detect {
		for _, envName := range rule.EnvPresent {
			if strings.TrimSpace(getenv(envName)) != "" {
				return rule.Terminal
			}
		}
		for _, eq := range rule.EnvEquals {
			if strings.EqualFold(strings.TrimSpace(getenv(eq.Name)), eq.Value) {
				return rule.Terminal
			}
		}
	}
	return ""
}

// KnownTerminals returns the sorted list of terminal profiles in the embedded catalog.
func KnownTerminals() []string {
	cat := loadCatalog()
	names := make([]string, 0, len(cat.Terminals))
	for name := range cat.Terminals {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// CatalogFor returns a copy of the embedded static reservations for terminal.
func CatalogFor(terminal string) []Reservation {
	term := normalizeTerminal(terminal)
	if term == "" {
		return nil
	}
	cat := loadCatalog()
	entries, ok := cat.Terminals[term]
	if !ok {
		return nil
	}
	out := make([]Reservation, 0, len(entries))
	for _, e := range entries {
		norm := NormalizeKey(e.Key)
		if norm == "" {
			continue
		}
		out = append(out, Reservation{
			Key:      norm,
			Terminal: term,
			Action:   e.Action,
		})
	}
	return out
}

// ReservedForAll returns a catalog-only map of reserved super+ keys for terminal
// without executing subprocesses or reading local files. For macOS terminal
// profiles it merges the macOS baseline with the terminal's static catalog.
// Passing "" or "all" returns the union across all known terminals.
func ReservedForAll(terminal string) map[string]Reservation {
	out := make(map[string]Reservation)
	term := normalizeTerminal(terminal)
	cat := loadCatalog()

	if term == "" || term == "all" {
		mergeReservations(out, CatalogFor("macos"))
		for _, name := range KnownTerminals() {
			if name == "macos" {
				continue
			}
			mergeReservations(out, CatalogFor(name))
		}
		return out
	}

	if _, ok := cat.Terminals[term]; !ok {
		return out
	}
	if term != "macos" && slices.Contains(cat.MacOSBaselineTerminals, term) {
		mergeReservations(out, CatalogFor("macos"))
	}
	mergeReservations(out, CatalogFor(term))
	return out
}

// Reserved returns the active terminal's reserved super+ keys merged with the
// macOS baseline when running on darwin or inspecting a macOS terminal profile.
// Unless Options.DisableDynamic is true, live probes override static fallback
// entries for the detected terminal.
func Reserved(ctx context.Context, opts Options) map[string]Reservation {
	if ctx == nil {
		ctx = context.Background()
	}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	osName := strings.ToLower(strings.TrimSpace(opts.OS))
	if osName == "" {
		osName = runtime.GOOS
	}

	term := normalizeTerminal(opts.Terminal)
	if term == "" {
		term = DetectTerminal(getenv)
	}

	cat := loadCatalog()
	out := make(map[string]Reservation)
	if osName == "darwin" || (term != "" && slices.Contains(cat.MacOSBaselineTerminals, term) && (term == "macos" || term == "iterm2")) {
		mergeReservations(out, CatalogFor("macos"))
	}

	if term == "" || term == "macos" {
		return out
	}

	if opts.DisableDynamic {
		mergeReservations(out, CatalogFor(term))
		return out
	}

	switch term {
	case "ghostty":
		timeout := opts.ProbeTimeout
		if timeout <= 0 {
			timeout = DefaultProbeTimeout
		}
		runner := opts.RunGhostty
		if runner == nil {
			runner = defaultRunGhostty
		}
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		raw, err := runner(probeCtx)
		cancel()
		if err == nil {
			mergeReservations(out, ParseGhosttyKeybinds(raw))
		} else {
			mergeReservations(out, CatalogFor("ghostty"))
		}
	case "kitty":
		mergeReservations(out, CatalogFor("kitty"))
		if path := configPath(opts, getenv, "kitty", "kitty.conf"); path != "" {
			if data, err := os.ReadFile(path); err == nil {
				bound, unbound := parseKittyConfig(string(data))
				for _, k := range unbound {
					delete(out, k)
				}
				mergeReservations(out, bound)
			}
		}
	case "rex":
		mergeReservations(out, CatalogFor("rex"))
		if path := configPath(opts, getenv, "rex", "init.lua"); path != "" {
			if data, err := os.ReadFile(path); err == nil {
				mergeReservations(out, ParseRexConfig(string(data)))
			}
		}
		timeout := opts.ProbeTimeout
		if timeout <= 0 {
			timeout = DefaultProbeTimeout
		}
		runner := opts.RunRex
		if runner == nil {
			runner = defaultRunRex
		}
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		raw, err := runner(probeCtx)
		cancel()
		if err == nil {
			mergeReservations(out, ParseRexKeymapJSON(raw))
		}
	default:
		mergeReservations(out, CatalogFor(term))
	}

	return out
}

// Check reports whether key matches an entry in reserved after key normalization.
func Check(key string, reserved map[string]Reservation) (Reservation, bool) {
	norm := NormalizeKey(key)
	if norm == "" || len(reserved) == 0 {
		return Reservation{}, false
	}
	if r, ok := reserved[norm]; ok {
		return r, true
	}
	for k, r := range reserved {
		if NormalizeKey(k) == norm {
			return r, true
		}
	}
	return Reservation{}, false
}

// WarningMessage formats a non-blocking human-readable warning explaining that
// a terminal or OS reserves key and may intercept it.
func WarningMessage(key string, r Reservation) string {
	displayKey := NormalizeKey(key)
	if displayKey == "" {
		displayKey = NormalizeKey(r.Key)
	}
	if displayKey == "" {
		displayKey = strings.TrimSpace(key)
	}
	term := strings.TrimSpace(r.Terminal)
	if term == "" {
		term = "terminal"
	}
	action := strings.TrimSpace(r.Action)
	if action != "" {
		return fmt.Sprintf("Warning: %s reserves %s (%s) — terminal may intercept it", term, displayKey, action)
	}
	return fmt.Sprintf("Warning: %s reserves %s — terminal may intercept it", term, displayKey)
}

func mergeReservations(dst map[string]Reservation, items []Reservation) {
	for _, r := range items {
		norm := NormalizeKey(r.Key)
		if norm == "" {
			continue
		}
		r.Key = norm
		dst[norm] = r
	}
}

func normalizeTerminal(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "iterm", "iterm.app":
		return "iterm2"
	default:
		return s
	}
}

func configPath(opts Options, getenv func(string) string, rel ...string) string {
	if opts.Home != "" {
		return filepath.Join(append([]string{opts.Home, ".config"}, rel...)...)
	}
	if xdg := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); xdg != "" {
		return filepath.Join(append([]string{xdg}, rel...)...)
	}
	if h := strings.TrimSpace(getenv("HOME")); h != "" {
		return filepath.Join(append([]string{h, ".config"}, rel...)...)
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		return filepath.Join(append([]string{h, ".config"}, rel...)...)
	}
	return ""
}

func defaultRunGhostty(ctx context.Context) (string, error) {
	bin, err := findGhosttyBinary()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, "+list-keybinds", "--plain")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func findGhosttyBinary() (string, error) {
	if path, err := exec.LookPath("ghostty"); err == nil {
		return path, nil
	}
	if runtime.GOOS == "darwin" {
		const appBin = "/Applications/Ghostty.app/Contents/MacOS/ghostty"
		if st, err := os.Stat(appBin); err == nil && !st.IsDir() {
			return appBin, nil
		}
	}
	return "", errors.New("ghostty binary not found")
}

func defaultRunRex(ctx context.Context) (string, error) {
	bin, err := findRexBinary()
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, "keymap", "--json")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func findRexBinary() (string, error) {
	if path, err := exec.LookPath("rex"); err == nil {
		return path, nil
	}
	if runtime.GOOS == "darwin" {
		const appBin = "/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS/rex"
		if st, err := os.Stat(appBin); err == nil && !st.IsDir() {
			return appBin, nil
		}
	}
	return "", errors.New("rex binary not found")
}
