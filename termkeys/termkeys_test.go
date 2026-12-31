package termkeys

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestNormalizeKey(t *testing.T) {
	tests := []struct {
		raw  string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"super+", ""},
		{"cmd+", ""},
		{"cmd+d", "super+d"},
		{"Command+Q", "super+q"},
		{"meta+shift+z", "super+shift+z"},
		{"shift+super+ctrl+alt+j", "ctrl+alt+super+shift+j"},
		{"super+ctrl+shift+j", "ctrl+super+shift+j"},
		{"super+alt+shift+w", "alt+super+shift+w"},
		{"super + shift + ,", "super+shift+,"},
		{"super+digit_1", "super+1"},
		{"super+plus", "super++"},
		{"super++", "super++"},
		{"super + +", "super++"},
		{"super+minus", "super+-"},
		{"super+equal", "super+="},
		{"super+=", "super+="},
		{"super+comma", "super+,"},
		{"super+period", "super+."},
		{"super+slash", "super+/"},
		{"super+semicolon", "super+;"},
		{"super+apostrophe", "super+'"},
		{"super+grave_accent", "super+`"},
		{"super+left_bracket", "super+["},
		{"super+right_bracket", "super+]"},
		{"super+backslash", `super+\`},
		{"super+arrow_up", "super+up"},
		{"super+arrow_down", "super+down"},
		{"super+arrow_left", "super+left"},
		{"super+arrow_right", "super+right"},
		{"super+page_up", "super+pgup"},
		{"super+page_down", "super+pgdn"},
		{"super+physical:a", "super+a"},
		{"super+Return", "super+enter"},
		{"G", "G"},
		{"g", "g"},
		{"+", "+"},
	}
	for _, tc := range tests {
		if got := NormalizeKey(tc.raw); got != tc.want {
			t.Errorf("NormalizeKey(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestDetectTerminal(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"empty", nil, ""},
		{"rex session", map[string]string{"REX_SESSION": "main"}, "rex"},
		{"rex pane", map[string]string{"REX_PANE_ID": "p1"}, "rex"},
		{"rex term_program", map[string]string{"TERM_PROGRAM": "rex"}, "rex"},
		{"rex inside ghostty", map[string]string{"REX_SESSION": "s1", "GHOSTTY_RESOURCES_DIR": "/opt"}, "rex"},
		{"ghostty surface", map[string]string{"GHOSTTY_SURFACE_ID": "123"}, "ghostty"},
		{"ghostty resources", map[string]string{"GHOSTTY_RESOURCES_DIR": "/Applications/Ghostty.app"}, "ghostty"},
		{"ghostty term_program", map[string]string{"TERM_PROGRAM": "ghostty"}, "ghostty"},
		{"ghostty bundle id", map[string]string{"__CFBundleIdentifier": "com.mitchellh.ghostty"}, "ghostty"},
		{"kitty window", map[string]string{"KITTY_WINDOW_ID": "4"}, "kitty"},
		{"kitty term_program", map[string]string{"TERM_PROGRAM": "kitty"}, "kitty"},
		{"wezterm exe", map[string]string{"WEZTERM_EXECUTABLE": "/usr/local/bin/wezterm"}, "wezterm"},
		{"wezterm term_program", map[string]string{"TERM_PROGRAM": "WezTerm"}, "wezterm"},
		{"iterm2 session", map[string]string{"ITERM_SESSION_ID": "w0t0p0"}, "iterm2"},
		{"iterm2 term_program", map[string]string{"TERM_PROGRAM": "iTerm.app"}, "iterm2"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := DetectTerminal(func(k string) string { return tc.env[k] })
			if got != tc.want {
				t.Fatalf("DetectTerminal() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestKnownTerminalsAndRexCatalog(t *testing.T) {
	terms := KnownTerminals()
	for _, want := range []string{"ghostty", "iterm2", "kitty", "macos", "rex", "wezterm"} {
		if !slices.Contains(terms, want) {
			t.Errorf("KnownTerminals() = %v, missing %q", terms, want)
		}
	}

	rexMap := ReservedForAll("rex")
	// Owner-specified Rex shortcuts plus standard macOS clipboard/tab keys.
	requiredRex := []string{
		"super+d", "super+f", "super+g", "super+h", "super+k",
		"super+m", "super+n", "super+w", "super+q",
		"super+c", "super+v", "super+x", "super+a", "super+z", "super+t", "super+,",
		"super+tab", "super+space", "super+shift+z",
	}
	for _, k := range requiredRex {
		r, ok := Check(k, rexMap)
		if !ok {
			t.Errorf("rex reserved map missing %q", k)
			continue
		}
		if r.Key != k {
			t.Errorf("rex reservation key = %q, want %q", r.Key, k)
		}
		if r.Action == "" {
			t.Errorf("rex reservation %q has empty action", k)
		}
	}
	if r, ok := Check("cmd+d", rexMap); !ok || r.Terminal != "rex" {
		t.Errorf("Check(cmd+d, rexMap) = (%+v, %v), want terminal=rex", r, ok)
	}
}

func TestParseGhosttyKeybinds(t *testing.T) {
	sample := `
# comment line
keybind = super+shift+,=reload_config
keybind = super+,=open_config:os_open
keybind = copy=copy_to_clipboard:mixed
keybind = super+c=copy_to_clipboard:mixed
keybind = super+==increase_font_size:1
keybind = super++=increase_font_size:1
keybind = super+-=decrease_font_size:1
keybind = super+digit_1=goto_tab:1
keybind = super+1=goto_tab:1
keybind = super+ctrl+shift+j=write_screen_file:copy,plain
keybind = super+alt+arrow_up=goto_split:up
keybind = super+page_down=scroll_page_down
keybind = super+apostrophe=custom_quote
keybind = super+grave_accent=custom_grave
keybind = super+left_bracket=goto_split:previous
keybind = super+right_bracket=goto_split:next
keybind = super+backslash=custom_slash
keybind = super+semicolon=custom_semi
keybind = super+period=custom_dot
keybind = super+slash=custom_fwd
keybind = super+minus=decrease_font_size:1
keybind = global:super+space=toggle_quick_terminal
keybind = super+x=some_action
keybind = super+x=unbind
keybind = ctrl+tab=next_tab
malformed line without equals
`
	got := ParseGhosttyKeybinds(sample)
	byKey := make(map[string]Reservation, len(got))
	for _, r := range got {
		if !r.Dynamic || r.Terminal != "ghostty" {
			t.Errorf("unexpected metadata on %+v", r)
		}
		if _, dup := byKey[r.Key]; dup {
			t.Errorf("duplicate normalized key %q", r.Key)
		}
		byKey[r.Key] = r
	}

	wantKeys := map[string]string{
		"super+shift+,":      "reload_config",
		"super+,":            "open_config:os_open",
		"super+c":            "copy_to_clipboard:mixed",
		"super+=":            "increase_font_size:1",
		"super++":            "increase_font_size:1",
		"super+-":            "decrease_font_size:1",
		"super+1":            "goto_tab:1",
		"ctrl+super+shift+j": "write_screen_file:copy,plain",
		"alt+super+up":       "goto_split:up",
		"super+pgdn":         "scroll_page_down",
		"super+'":            "custom_quote",
		"super+`":            "custom_grave",
		"super+[":            "goto_split:previous",
		"super+]":            "goto_split:next",
		`super+\`:            "custom_slash",
		"super+;":            "custom_semi",
		"super+.":            "custom_dot",
		"super+/":            "custom_fwd",
		"super+space":        "toggle_quick_terminal",
	}
	for k, wantAction := range wantKeys {
		r, ok := byKey[k]
		if !ok {
			t.Errorf("missing parsed key %q", k)
			continue
		}
		if r.Action != wantAction {
			t.Errorf("key %q action = %q, want %q", k, r.Action, wantAction)
		}
	}
	for _, absent := range []string{"ctrl+tab", "copy", "super+x"} {
		if _, ok := byKey[absent]; ok {
			t.Errorf("key %q should not be present", absent)
		}
	}
}

func TestParseKittyConfig(t *testing.T) {
	cfg := `
# Kitty bindings
map cmd+c copy_to_clipboard
map super+shift+d launch --location=hsplit
map cmd+d launch --location=vsplit
map cmd+d no_op
map cmd+t discard_event
map --mode mw cmd+k clear_terminal active
map ctrl+shift+c copy_to_clipboard
# map cmd+z commented_out
`
	got := ParseKittyConfig(cfg)
	byKey := make(map[string]Reservation, len(got))
	for _, r := range got {
		if !r.Dynamic || r.Terminal != "kitty" {
			t.Errorf("unexpected metadata on %+v", r)
		}
		byKey[r.Key] = r
	}

	if r, ok := byKey["super+c"]; !ok || r.Action != "copy_to_clipboard" {
		t.Errorf("super+c = (%+v, %v), want copy_to_clipboard", r, ok)
	}
	if r, ok := byKey["super+shift+d"]; !ok || r.Action != "launch --location=hsplit" {
		t.Errorf("super+shift+d = (%+v, %v)", r, ok)
	}
	if r, ok := byKey["super+k"]; !ok || r.Action != "clear_terminal active" {
		t.Errorf("super+k = (%+v, %v)", r, ok)
	}
	for _, absent := range []string{"super+d", "super+t", "super+z", "ctrl+shift+c"} {
		if _, ok := byKey[absent]; ok {
			t.Errorf("key %q should be absent/unbound", absent)
		}
	}
}

func TestParseRexConfig(t *testing.T) {
	lua := `
-- Commented binding: rex.bind("super+y", "ignored")
--[[
  rex.bind("super+u", "block_ignored")
]]
rex.bind("super+p", "command_palette")
rex.bind('cmd+shift+r', function() reload() end)
local keymap = {
  ["super+1"] = "focus_tab_1",
}
local url = "https://example.com/cmd+not_a_key_name"
`
	got := ParseRexConfig(lua)
	byKey := make(map[string]Reservation, len(got))
	for _, r := range got {
		if !r.Dynamic || r.Terminal != "rex" {
			t.Errorf("unexpected metadata on %+v", r)
		}
		byKey[r.Key] = r
	}

	if r, ok := byKey["super+p"]; !ok || r.Action != "command_palette" {
		t.Errorf("super+p = (%+v, %v), want command_palette", r, ok)
	}
	if r, ok := byKey["super+shift+r"]; !ok || r.Action != "custom rex binding" {
		t.Errorf("super+shift+r = (%+v, %v), want custom rex binding", r, ok)
	}
	if r, ok := byKey["super+1"]; !ok || r.Action != "focus_tab_1" {
		t.Errorf("super+1 = (%+v, %v), want focus_tab_1", r, ok)
	}
	for _, absent := range []string{"super+y", "super+u"} {
		if _, ok := byKey[absent]; ok {
			t.Errorf("commented key %q should not be parsed", absent)
		}
	}
	if len(byKey) != 3 {
		t.Errorf("expected 3 rex bindings, got %d: %+v", len(byKey), byKey)
	}
}

func TestReservedGhosttyDynamicAndFallback(t *testing.T) {
	t.Run("dynamic overrides static fallback", func(t *testing.T) {
		got := Reserved(context.Background(), Options{
			Terminal: "ghostty",
			OS:       "darwin",
			RunGhostty: func(ctx context.Context) (string, error) {
				return "keybind = super+c=copy_to_clipboard:mixed\nkeybind = super+l=custom_live\n", nil
			},
		})
		if r, ok := Check("super+l", got); !ok || !r.Dynamic || r.Terminal != "ghostty" || r.Action != "custom_live" {
			t.Fatalf("super+l = (%+v, %v), want dynamic ghostty custom_live", r, ok)
		}
		if r, ok := Check("super+c", got); !ok || !r.Dynamic || r.Terminal != "ghostty" {
			t.Fatalf("super+c = (%+v, %v), want dynamic ghostty override", r, ok)
		}
		// Static-only ghostty binding not present in live output should not appear.
		if _, ok := Check("super+d", got); ok {
			t.Errorf("super+d should not appear when live Ghostty probe omitted it")
		}
		// macOS baseline remains merged on darwin.
		if r, ok := Check("super+space", got); !ok || r.Terminal != "macos" {
			t.Errorf("super+space = (%+v, %v), want macos baseline", r, ok)
		}
	})

	t.Run("fallback on error", func(t *testing.T) {
		got := Reserved(context.Background(), Options{
			Terminal: "ghostty",
			OS:       "darwin",
			RunGhostty: func(ctx context.Context) (string, error) {
				return "", errors.New("ghostty unavailable")
			},
		})
		if r, ok := Check("super+d", got); !ok || r.Dynamic || r.Terminal != "ghostty" {
			t.Fatalf("super+d = (%+v, %v), want static ghostty fallback", r, ok)
		}
	})

	t.Run("probe timeout honored", func(t *testing.T) {
		got := Reserved(context.Background(), Options{
			Terminal:     "ghostty",
			OS:           "linux",
			ProbeTimeout: 20 * time.Millisecond,
			RunGhostty: func(ctx context.Context) (string, error) {
				<-ctx.Done()
				return "", ctx.Err()
			},
		})
		if r, ok := Check("super+d", got); !ok || r.Dynamic || r.Terminal != "ghostty" {
			t.Fatalf("super+d = (%+v, %v), want static ghostty fallback after timeout", r, ok)
		}
		if _, ok := Check("super+space", got); ok {
			t.Errorf("macos baseline should not merge on linux for ghostty")
		}
	})
}

func TestReservedKittyAndRexDynamicConfigs(t *testing.T) {
	home := t.TempDir()

	kittyDir := filepath.Join(home, ".config", "kitty")
	if err := os.MkdirAll(kittyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	kittyConf := "map cmd+k no_op\nmap cmd+y custom_kitty_action\n"
	if err := os.WriteFile(filepath.Join(kittyDir, "kitty.conf"), []byte(kittyConf), 0o644); err != nil {
		t.Fatal(err)
	}

	kittyRes := Reserved(context.Background(), Options{
		Terminal: "kitty",
		Home:     home,
		OS:       "darwin",
	})
	if _, ok := Check("super+k", kittyRes); ok {
		t.Errorf("super+k should be removed by kitty no_op")
	}
	if r, ok := Check("super+y", kittyRes); !ok || !r.Dynamic || r.Action != "custom_kitty_action" {
		t.Errorf("super+y = (%+v, %v), want dynamic custom_kitty_action", r, ok)
	}

	rexDir := filepath.Join(home, ".config", "rex")
	if err := os.MkdirAll(rexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rexConf := `rex.bind("super+p", "palette")` + "\n"
	if err := os.WriteFile(filepath.Join(rexDir, "init.lua"), []byte(rexConf), 0o644); err != nil {
		t.Fatal(err)
	}
	rexRes := Reserved(context.Background(), Options{
		Terminal: "rex",
		Home:     home,
		OS:       "darwin",
		RunRex: func(ctx context.Context) (string, error) {
			return `{"bindings":[{"keys":["cmd+l"],"action":"live_rex_action","source":"user"},{"keys":["cmd+d"],"action":"rex_live_split","source":"builtin"},{"keys":["ctrl+a"],"action":"prefix","source":"user"}]}`, nil
		},
	})
	if r, ok := Check("super+p", rexRes); !ok || !r.Dynamic || r.Action != "palette" {
		t.Errorf("super+p = (%+v, %v), want dynamic rex palette from init.lua", r, ok)
	}
	if r, ok := Check("super+l", rexRes); !ok || !r.Dynamic || r.Terminal != "rex" || r.Action != "live_rex_action" {
		t.Errorf("super+l = (%+v, %v), want dynamic live_rex_action from rex keymap --json", r, ok)
	}
	if r, ok := Check("super+d", rexRes); !ok || !r.Dynamic || r.Terminal != "rex" || r.Action != "rex_live_split" {
		t.Errorf("super+d = (%+v, %v), want live override rex_live_split", r, ok)
	}
	if r, ok := Check("super+f", rexRes); !ok || r.Terminal != "rex" {
		t.Errorf("super+f = (%+v, %v), want static rex baseline retained", r, ok)
	}
	if _, ok := Check("ctrl+a", rexRes); ok {
		t.Errorf("non-super key ctrl+a should not be included")
	}

	// Verify graceful fallback when rex binary fails or times out.
	rexFallback := Reserved(context.Background(), Options{
		Terminal:     "rex",
		Home:         home,
		OS:           "darwin",
		ProbeTimeout: 20 * time.Millisecond,
		RunRex: func(ctx context.Context) (string, error) {
			<-ctx.Done()
			return "", ctx.Err()
		},
	})
	if r, ok := Check("super+d", rexFallback); !ok || r.Terminal != "rex" {
		t.Errorf("super+d fallback = (%+v, %v), want static rex baseline", r, ok)
	}
	if r, ok := Check("super+p", rexFallback); !ok || !r.Dynamic {
		t.Errorf("super+p fallback = (%+v, %v), want init.lua binding retained", r, ok)
	}
}

func TestParseRexKeymapJSON(t *testing.T) {
	raw := `{
		"bindings": [
			{"keys": ["cmd+d", "super+shift+d"], "action": "split_pane", "source": "config"},
			{"keys": ["ctrl+a"], "action": "prefix", "source": "config"},
			{"keys": ["super+k"], "action": "", "source": "init.lua"},
			{"keys": ["command+alt+r"], "action": "reload", "source": "user"}
		],
		"diagnostics": []
	}`
	got := ParseRexKeymapJSON(raw)
	byKey := make(map[string]Reservation, len(got))
	for _, r := range got {
		if !r.Dynamic || r.Terminal != "rex" {
			t.Errorf("unexpected metadata on %+v", r)
		}
		byKey[r.Key] = r
	}
	if r, ok := byKey["super+d"]; !ok || r.Action != "split_pane" {
		t.Errorf("super+d = (%+v, %v)", r, ok)
	}
	if r, ok := byKey["super+shift+d"]; !ok || r.Action != "split_pane" {
		t.Errorf("super+shift+d = (%+v, %v)", r, ok)
	}
	if r, ok := byKey["super+k"]; !ok || r.Action != "init.lua" {
		t.Errorf("super+k = (%+v, %v), want source fallback init.lua", r, ok)
	}
	if r, ok := byKey["alt+super+r"]; !ok || r.Action != "reload" {
		t.Errorf("alt+super+r = (%+v, %v)", r, ok)
	}
	if _, ok := byKey["ctrl+a"]; ok {
		t.Errorf("ctrl+a should be ignored")
	}
	if len(ParseRexKeymapJSON("")) != 0 {
		t.Errorf("empty JSON should return empty")
	}
	if len(ParseRexKeymapJSON("{not json")) != 0 {
		t.Errorf("malformed JSON should return empty")
	}
	if len(ParseRexKeymapJSON(`{"bindings":[]}`)) != 0 {
		t.Errorf("empty bindings should return empty")
	}
}

func TestWarningMessageAndEdgeCases(t *testing.T) {
	r := Reservation{
		Key:      "super+d",
		Terminal: "rex",
		Action:   "split/window shortcut",
	}
	got := WarningMessage("cmd+d", r)
	want := "Warning: rex reserves super+d (split/window shortcut) — terminal may intercept it"
	if got != want {
		t.Fatalf("WarningMessage() = %q, want %q", got, want)
	}

	noAction := WarningMessage("super+q", Reservation{Terminal: "ghostty"})
	if !strings.Contains(noAction, "Warning: ghostty reserves super+q") {
		t.Errorf("WarningMessage(no action) = %q", noAction)
	}

	// Zero panics on empty/nil/malformed inputs.
	if _, ok := Check("", nil); ok {
		t.Errorf("Check empty should be false")
	}
	if len(ParseGhosttyKeybinds("")) != 0 {
		t.Errorf("ParseGhosttyKeybinds empty should be empty")
	}
	if len(ParseKittyConfig("")) != 0 {
		t.Errorf("ParseKittyConfig empty should be empty")
	}
	if len(ParseRexConfig(`"unterminated`)) != 0 {
		t.Errorf("ParseRexConfig malformed should be empty")
	}
	if len(ReservedForAll("unknown-terminal")) != 0 {
		t.Errorf("ReservedForAll unknown should be empty")
	}
	if len(ReservedForAll("")) == 0 {
		t.Errorf("ReservedForAll empty should return union of known terminals")
	}
	if len(CatalogFor("unknown-terminal")) != 0 {
		t.Errorf("CatalogFor unknown should be empty")
	}
}
