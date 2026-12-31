package termkeys

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ParseGhosttyKeybinds parses `ghostty +list-keybinds` (plain or keybind= lines)
// into normalized super+ Reservations marked Dynamic: true.
func ParseGhosttyKeybinds(output string) []Reservation {
	order := make([]string, 0)
	byKey := make(map[string]Reservation)

	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		expr := stripGhosttyKeybindPrefix(line)
		trigger, action, ok := splitGhosttyBinding(expr)
		if !ok {
			continue
		}
		trigger = stripGhosttyTriggerPrefixes(trigger)
		// For chained keybinds like super+a>b, the first chord is intercepted as a leader.
		if chainIdx := findGhosttyChainSep(trigger); chainIdx > 0 {
			trigger = strings.TrimSpace(trigger[:chainIdx])
		}
		norm := NormalizeKey(trigger)
		if norm == "" || !hasSuperMod(norm) {
			continue
		}
		if strings.EqualFold(action, "unbind") {
			delete(byKey, norm)
			continue
		}
		if _, exists := byKey[norm]; !exists {
			order = append(order, norm)
		}
		byKey[norm] = Reservation{
			Key:      norm,
			Terminal: "ghostty",
			Action:   action,
			Dynamic:  true,
		}
	}

	out := make([]Reservation, 0, len(order))
	for _, k := range order {
		if r, ok := byKey[k]; ok {
			out = append(out, r)
		}
	}
	return out
}

func stripGhosttyKeybindPrefix(line string) string {
	lower := strings.ToLower(line)
	if !strings.HasPrefix(lower, "keybind") {
		return line
	}
	rest := strings.TrimSpace(line[len("keybind"):])
	if !strings.HasPrefix(rest, "=") {
		return line
	}
	return strings.TrimSpace(rest[1:])
}

func splitGhosttyBinding(expr string) (trigger, action string, ok bool) {
	eq := strings.IndexByte(expr, '=')
	if eq <= 0 {
		return "", "", false
	}
	// Handle `super+==increase_font_size:1` where `=` is the key itself and the
	// following `=` is the delimiter before the action.
	if expr[eq-1] == '+' && eq+1 < len(expr) && expr[eq+1] == '=' {
		eq++
	}
	trigger = strings.TrimSpace(expr[:eq])
	action = strings.TrimSpace(expr[eq+1:])
	if trigger == "" || action == "" {
		return "", "", false
	}
	return trigger, action, true
}

func stripGhosttyTriggerPrefixes(trigger string) string {
	for {
		lower := strings.ToLower(trigger)
		var matched bool
		for _, prefix := range []string{"global:", "local:", "unconsumed:", "all:", "performable:"} {
			if strings.HasPrefix(lower, prefix) {
				trigger = strings.TrimSpace(trigger[len(prefix):])
				matched = true
				break
			}
		}
		if !matched {
			return trigger
		}
	}
}

func findGhosttyChainSep(trigger string) int {
	for i := 0; i < len(trigger); i++ {
		if trigger[i] == '>' && i > 0 && trigger[i-1] != '+' {
			return i
		}
	}
	return -1
}

// ParseKittyConfig parses kitty.conf `map cmd+<key>` / `map super+<key>` lines
// into normalized super+ Reservations marked Dynamic: true. Comments and
// `no_op` / `discard_event` unbinds are respected, removing earlier bindings
// for unbound keys.
func ParseKittyConfig(content string) []Reservation {
	bound, _ := parseKittyConfig(content)
	return bound
}

func parseKittyConfig(content string) (bound []Reservation, unbound []string) {
	order := make([]string, 0)
	byKey := make(map[string]Reservation)
	unboundSet := make(map[string]struct{})

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || !strings.EqualFold(fields[0], "map") {
			continue
		}
		idx := skipKittyMapFlags(fields, 1)
		if idx >= len(fields) {
			continue
		}
		norm := NormalizeKey(fields[idx])
		if norm == "" || !hasSuperMod(norm) {
			continue
		}
		action := strings.TrimSpace(strings.Join(fields[idx+1:], " "))
		actionLower := strings.ToLower(action)
		if action == "" || actionLower == "no_op" || actionLower == "discard_event" {
			delete(byKey, norm)
			unboundSet[norm] = struct{}{}
			continue
		}
		delete(unboundSet, norm)
		if _, exists := byKey[norm]; !exists {
			order = append(order, norm)
		}
		byKey[norm] = Reservation{
			Key:      norm,
			Terminal: "kitty",
			Action:   action,
			Dynamic:  true,
		}
	}

	bound = make([]Reservation, 0, len(order))
	for _, k := range order {
		if r, ok := byKey[k]; ok {
			bound = append(bound, r)
		}
	}
	unbound = make([]string, 0, len(unboundSet))
	for k := range unboundSet {
		unbound = append(unbound, k)
	}
	return bound, unbound
}

func skipKittyMapFlags(fields []string, idx int) int {
	for idx < len(fields) && strings.HasPrefix(fields[idx], "--") {
		flag := fields[idx]
		idx++
		// Flags like `--mode foo` take a separate argument unless written `--mode=foo`.
		if !strings.Contains(flag, "=") && idx < len(fields) {
			idx++
		}
	}
	return idx
}

// ParseRexConfig scans a Rex init.lua configuration for explicit super+/cmd+
// keybinding references and returns normalized Reservations marked Dynamic: true.
func ParseRexConfig(content string) []Reservation {
	order := make([]string, 0)
	byKey := make(map[string]Reservation)

	inBlockComment := false
	for _, rawLine := range strings.Split(content, "\n") {
		line, nextBlock := stripLuaComments(rawLine, inBlockComment)
		inBlockComment = nextBlock
		if strings.TrimSpace(line) == "" {
			continue
		}
		lits := extractLuaStrings(line)
		for i, lit := range lits {
			norm := NormalizeKey(lit)
			if norm == "" || !hasSuperMod(norm) || !isValidChordKey(norm) {
				continue
			}
			action := "custom rex binding"
			if i+1 < len(lits) {
				nextLit := strings.TrimSpace(lits[i+1])
				if nextLit != "" && !hasSuperMod(NormalizeKey(nextLit)) {
					action = nextLit
				}
			}
			if _, exists := byKey[norm]; !exists {
				order = append(order, norm)
			}
			byKey[norm] = Reservation{
				Key:      norm,
				Terminal: "rex",
				Action:   action,
				Dynamic:  true,
			}
		}
	}

	out := make([]Reservation, 0, len(order))
	for _, k := range order {
		if r, ok := byKey[k]; ok {
			out = append(out, r)
		}
	}
	return out
}

type rexKeymapDoc struct {
	Bindings []rexKeymapBinding `json:"bindings"`
}

type rexKeymapBinding struct {
	Keys   []string `json:"keys"`
	Action string   `json:"action"`
	Source string   `json:"source"`
}

// ParseRexKeymapJSON parses the JSON output of `rex keymap --json` and returns
// normalized super+ Reservations marked Dynamic: true. Returns nil on empty or
// invalid JSON.
func ParseRexKeymapJSON(raw string) []Reservation {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var doc rexKeymapDoc
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return nil
	}

	order := make([]string, 0)
	byKey := make(map[string]Reservation)
	for _, b := range doc.Bindings {
		action := strings.TrimSpace(b.Action)
		if action == "" {
			action = strings.TrimSpace(b.Source)
		}
		if action == "" {
			action = "rex keymap binding"
		}
		for _, rawKey := range b.Keys {
			norm := NormalizeKey(rawKey)
			if norm == "" || !hasSuperMod(norm) {
				continue
			}
			if _, exists := byKey[norm]; !exists {
				order = append(order, norm)
			}
			byKey[norm] = Reservation{
				Key:      norm,
				Terminal: "rex",
				Action:   action,
				Dynamic:  true,
			}
		}
	}

	if len(order) == 0 {
		return nil
	}
	out := make([]Reservation, 0, len(order))
	for _, k := range order {
		if r, ok := byKey[k]; ok {
			out = append(out, r)
		}
	}
	return out
}

func stripLuaComments(line string, inBlock bool) (string, bool) {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(line); i++ {
		if inBlock {
			if line[i] == ']' && i+1 < len(line) && line[i+1] == ']' {
				inBlock = false
				i++
			}
			continue
		}
		c := line[i]
		if quote != 0 {
			b.WriteByte(c)
			if c == '\\' && i+1 < len(line) {
				i++
				b.WriteByte(line[i])
			} else if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			b.WriteByte(c)
			continue
		}
		if c == '-' && i+1 < len(line) && line[i+1] == '-' {
			if i+3 < len(line) && line[i+2] == '[' && line[i+3] == '[' {
				inBlock = true
				i += 3
				continue
			}
			break
		}
		b.WriteByte(c)
	}
	return b.String(), inBlock
}

func extractLuaStrings(line string) []string {
	var out []string
	for i := 0; i < len(line); i++ {
		q := line[i]
		if q != '"' && q != '\'' {
			continue
		}
		var b strings.Builder
		closed := false
		for j := i + 1; j < len(line); j++ {
			c := line[j]
			if c == '\\' && j+1 < len(line) {
				j++
				b.WriteByte(line[j])
				continue
			}
			if c == q {
				i = j
				closed = true
				break
			}
			b.WriteByte(c)
		}
		if closed {
			out = append(out, b.String())
		}
	}
	return out
}

func isValidChordKey(norm string) bool {
	keyPart := norm
	for _, pref := range []string{"ctrl+", "alt+", "super+", "shift+"} {
		keyPart = strings.TrimPrefix(keyPart, pref)
	}
	if keyPart == "" {
		return false
	}
	r, sz := utf8.DecodeRuneInString(keyPart)
	if r != utf8.RuneError && sz == len(keyPart) && !unicode.IsSpace(r) && unicode.IsPrint(r) {
		return true
	}
	switch keyPart {
	case "enter", "tab", "esc", "space", "backspace", "delete", "insert",
		"up", "down", "left", "right", "home", "end", "pgup", "pgdn":
		return true
	}
	if strings.HasPrefix(keyPart, "f") && len(keyPart) >= 2 && len(keyPart) <= 3 {
		for _, ch := range keyPart[1:] {
			if ch < '0' || ch > '9' {
				return false
			}
		}
		return true
	}
	return false
}
