package audio

import (
	"cmp"
	"fmt"
	"strings"
	"time"
)

// Device kinds.
const (
	DeviceOutput = "output"
	DeviceInput  = "input"
)

// Media playback states and control verbs.
const (
	MediaStatePlaying = "playing"
	MediaStatePaused  = "paused"
	MediaStateStopped = "stopped"
	MediaStateRunning = "running"

	MediaOpPlayPause = "play_pause"
	MediaOpPlay      = "play"
	MediaOpPause     = "pause"
	MediaOpNext      = "next"
	MediaOpPrev      = "prev"
	MediaOpStop      = "stop"
)

// MediaApp represents a running media player or Now Playing source.
type MediaApp struct {
	ID           string  `json:"id"`
	App          string  `json:"app"`
	State        string  `json:"state"` // playing, paused, stopped, running
	Title        string  `json:"title,omitempty"`
	Artist       string  `json:"artist,omitempty"`
	Album        string  `json:"album,omitempty"`
	PositionSec  float64 `json:"positionSec,omitempty"`
	DurationSec  float64 `json:"durationSec,omitempty"`
	Controllable bool    `json:"controllable"`
	Source       string  `json:"source,omitempty"`
}

// TrackLabel formats the media item's track and artist concisely.
func (m MediaApp) TrackLabel() string {
	switch {
	case m.Title != "" && m.Artist != "":
		return m.Title + " — " + m.Artist
	case m.Title != "":
		return m.Title
	case m.Artist != "":
		return m.Artist
	default:
		return "No track metadata"
	}
}

// AudioDevice represents one output or input audio hardware/virtual device.
type AudioDevice struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Kind         string `json:"kind"` // output or input
	Default      bool   `json:"default"`
	Manufacturer string `json:"manufacturer,omitempty"`
	Transport    string `json:"transport,omitempty"`
	SampleRate   int    `json:"sampleRate,omitempty"`
	Channels     int    `json:"channels,omitempty"`
	AVIndex      int    `json:"avIndex"` // AVFoundation index for ffmpeg, -1 when unknown
}

// AudioVolume holds current system output and input levels and mute states.
type AudioVolume struct {
	OutputVolume int  `json:"outputVolume"`
	OutputMuted  bool `json:"outputMuted"`
	InputVolume  int  `json:"inputVolume"`
	InputMuted   bool `json:"inputMuted"`
	AlertVolume  int  `json:"alertVolume,omitempty"`
	Known        bool `json:"known"`
}

// DictationCapability describes detected local/API audio recording and speech-to-text tools.
type DictationCapability struct {
	Platform     string `json:"platform"`
	Recorder     string `json:"recorder,omitempty"`
	RecorderPath string `json:"recorderPath,omitempty"`
	STTBackend   string `json:"sttBackend,omitempty"`
	STTPath      string `json:"sttPath,omitempty"`
	Model        string `json:"model,omitempty"`
	Available    bool   `json:"available"`
	SetupHint    string `json:"setupHint,omitempty"`
}

// Table formats DictationCapability cleanly for CLI output.
func (c DictationCapability) Table() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Platform: %s\n", cmp.Or(c.Platform, "unknown"))
	fmt.Fprintf(&b, "Recorder: %s (%s)\n", cmp.Or(c.Recorder, "missing"), cmp.Or(c.RecorderPath, "-"))
	fmt.Fprintf(&b, "STT:      %s (%s)\n", cmp.Or(c.STTBackend, "missing"), cmp.Or(c.STTPath, "-"))
	if c.Model != "" {
		fmt.Fprintf(&b, "Model:    %s\n", c.Model)
	}
	if c.Available {
		fmt.Fprintln(&b, "Status:   ready")
	} else {
		fmt.Fprintf(&b, "Status:   setup needed — %s\n", cmp.Or(c.SetupHint, "install ffmpeg + whisper"))
	}
	return strings.TrimRight(b.String(), "\n")
}

// AudioView is a live snapshot of Now Playing apps, audio devices, volumes, and dictation status.
type AudioView struct {
	Platform  string              `json:"platform"`
	Media     []MediaApp          `json:"media"`
	Outputs   []AudioDevice       `json:"outputs"`
	Inputs    []AudioDevice       `json:"inputs"`
	Volume    AudioVolume         `json:"volume"`
	Dictation DictationCapability `json:"dictation"`
	Problems  []string            `json:"problems,omitempty"`
	At        time.Time           `json:"at,omitzero"`
}

// DefaultOutput returns the active output device, if known.
func (v AudioView) DefaultOutput() (AudioDevice, bool) {
	for _, d := range v.Outputs {
		if d.Default {
			return d, true
		}
	}
	if len(v.Outputs) > 0 {
		return v.Outputs[0], true
	}
	return AudioDevice{}, false
}

// DefaultInput returns the active input device, if known.
func (v AudioView) DefaultInput() (AudioDevice, bool) {
	for _, d := range v.Inputs {
		if d.Default {
			return d, true
		}
	}
	if len(v.Inputs) > 0 {
		return v.Inputs[0], true
	}
	return AudioDevice{}, false
}
