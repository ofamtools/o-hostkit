package audio

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolateSTTEnv(t *testing.T) (homeDir, binDir string) {
	t.Helper()
	homeDir = t.TempDir()
	binDir = t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("PATH", binDir)
	t.Setenv("PHONON_SOCKET", "")
	t.Setenv("PHONON_URL", "")
	t.Setenv("PHONON_API_KEY", "")
	t.Setenv("ELEVENLABS_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("WHISPER_CPP_MODEL", "")
	t.Setenv("WHISPER_MODEL_PATH", "")
	return homeDir, binDir
}

func writeFakeTool(t *testing.T, dir, name, script string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeDummyWAV(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sample.wav")
	if err := os.WriteFile(p, []byte("RIFF\x24\x00\x00\x00WAVEfmt "), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPhononWarmHTTPServer(t *testing.T) {
	isolateSTTEnv(t)
	wav := writeDummyWAV(t)

	var gotPath, gotModel, gotPrompt, gotFormat, gotAuth string
	var gotFile []byte
	var gotContentLength int64

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotContentLength = r.ContentLength
		gotAuth = r.Header.Get("Authorization")
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotModel = r.FormValue("model")
		gotPrompt = r.FormValue("prompt")
		gotFormat = r.FormValue("response_format")
		f, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		defer f.Close()
		gotFile, _ = io.ReadAll(f)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"text": "  Hello from warm HTTP phonon.  \n",
		})
	}))
	defer srv.Close()

	t.Run("via PHONON_URL omits non-phonon whisper default model", func(t *testing.T) {
		t.Setenv("PHONON_URL", srv.URL)
		t.Setenv("PHONON_API_KEY", "secret-token")

		cfg := DictationConfig{
			Backend: "auto",
			Model:   "base.en",
			Prompt:  "Kubernetes, Phonon",
		}
		cap := detectDictationCapability("darwin", cfg)
		if cap.STTBackend != "phonon" || cap.STTPath != srv.URL || cap.Model != defaultPhononModel {
			t.Fatalf("unexpected cap: %+v", cap)
		}

		text, backend, err := transcribeAudio(t.Context(), cfg, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" {
			t.Errorf("backend = %q, want phonon", backend)
		}
		if text != "Hello from warm HTTP phonon." {
			t.Errorf("text = %q, want trimmed transcript", text)
		}
		if gotPath != "/v1/audio/transcriptions" {
			t.Errorf("path = %q, want /v1/audio/transcriptions", gotPath)
		}
		if gotContentLength <= 0 {
			t.Errorf("Content-Length = %d, want > 0 (non-chunked)", gotContentLength)
		}
		if gotModel != "" {
			t.Errorf("model = %q, want empty for non-phonon default", gotModel)
		}
		if gotPrompt != "Kubernetes, Phonon" {
			t.Errorf("prompt = %q, want %q", gotPrompt, "Kubernetes, Phonon")
		}
		if gotFormat != "json" {
			t.Errorf("response_format = %q, want json", gotFormat)
		}
		if gotAuth != "Bearer secret-token" {
			t.Errorf("Authorization = %q, want Bearer secret-token", gotAuth)
		}
		if !strings.HasPrefix(string(gotFile), "RIFF") {
			t.Errorf("uploaded file bytes = %q, want WAV payload", string(gotFile))
		}
	})

	t.Run("via cfg.Endpoint forwards explicit phonon model", func(t *testing.T) {
		t.Setenv("PHONON_URL", "")
		t.Setenv("PHONON_API_KEY", "")

		cfg := DictationConfig{
			Backend:  "phonon",
			Model:    "phonon-nano",
			Endpoint: srv.URL + "/v1",
		}
		text, backend, err := transcribeAudio(t.Context(), cfg, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" || text != "Hello from warm HTTP phonon." {
			t.Fatalf("got (%q, %q), want phonon transcript", text, backend)
		}
		if gotPath != "/v1/audio/transcriptions" {
			t.Errorf("path = %q, want /v1/audio/transcriptions", gotPath)
		}
		if gotModel != "phonon-nano" {
			t.Errorf("model = %q, want phonon-nano", gotModel)
		}
	})
}

func startUnixTranscriptionServer(t *testing.T, sockPath string, handler http.Handler) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(sockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix %s: %v", sockPath, err)
	}
	srv := &http.Server{Handler: handler}
	go func() {
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
		_ = os.Remove(sockPath)
	})
}

func TestPhononWarmUnixSocketServer(t *testing.T) {
	isolateSTTEnv(t)
	wav := writeDummyWAV(t)

	// Short /tmp directory avoids macOS 104-byte Unix socket path limit.
	shortDir, err := os.MkdirTemp("/tmp", "ohk-ph-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(shortDir) })

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			http.NotFound(w, r)
			return
		}
		if r.ContentLength <= 0 {
			http.Error(w, "chunked not allowed", http.StatusBadRequest)
			return
		}
		if err := r.ParseMultipartForm(4 << 20); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if _, _, err := r.FormFile("file"); err != nil {
			http.Error(w, "missing file", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"text":"  Unix socket fast path!  "}`)
	})

	t.Run("PHONON_SOCKET", func(t *testing.T) {
		sockPath := filepath.Join(shortDir, "env.sock")
		startUnixTranscriptionServer(t, sockPath, handler)
		t.Setenv("PHONON_SOCKET", sockPath)

		cap := detectDictationCapability("darwin", DictationConfig{})
		if cap.STTBackend != "phonon" || cap.STTPath != sockPath {
			t.Fatalf("cap = %+v, want phonon on %s", cap, sockPath)
		}
		text, backend, err := transcribeAudio(t.Context(), DictationConfig{}, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" || text != "Unix socket fast path!" {
			t.Fatalf("got (%q, %q)", text, backend)
		}
	})

	t.Run("default ~/.cache/phonon/serve.sock", func(t *testing.T) {
		t.Setenv("PHONON_SOCKET", "")
		t.Setenv("HOME", shortDir)
		sockPath := filepath.Join(shortDir, ".cache", "phonon", "serve.sock")
		startUnixTranscriptionServer(t, sockPath, handler)

		cap := detectDictationCapability("darwin", DictationConfig{})
		if cap.STTBackend != "phonon" || cap.STTPath != sockPath {
			t.Fatalf("cap = %+v, want phonon on %s", cap, sockPath)
		}
		text, backend, err := transcribeAudio(t.Context(), DictationConfig{}, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" || text != "Unix socket fast path!" {
			t.Fatalf("got (%q, %q)", text, backend)
		}
	})

	t.Run("cfg.Endpoint http+unix URI", func(t *testing.T) {
		t.Setenv("PHONON_SOCKET", "")
		sockPath := filepath.Join(shortDir, "uri.sock")
		startUnixTranscriptionServer(t, sockPath, handler)

		cfg := DictationConfig{Endpoint: "http+unix://" + sockPath + "/v1"}
		text, backend, err := transcribeAudio(t.Context(), cfg, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" || text != "Unix socket fast path!" {
			t.Fatalf("got (%q, %q)", text, backend)
		}
	})
}

func TestPhononCLIFallbackJSONAndPlainText(t *testing.T) {
	_, binDir := isolateSTTEnv(t)
	wav := writeDummyWAV(t)

	// Point PHONON_SOCKET to a nonexistent path to prove clean fallback to CLI.
	t.Setenv("PHONON_SOCKET", filepath.Join(t.TempDir(), "missing.sock"))

	t.Run("JSON output with stderr noise and hotwords", func(t *testing.T) {
		argsLog := filepath.Join(t.TempDir(), "args.txt")
		writeFakeTool(t, binDir, "phonon", `
printf '%s\n' "$@" > `+argsLog+`
echo "[fermion] using cached model" >&2
echo "[fermion] decode backend: metal" >&2
printf '{"text":"  Hello from phonon JSON!  ","decode_seconds":0.08}\n'
`)
		cfg := DictationConfig{
			Backend: "auto",
			Prompt:  "@secret, Phonon, Fermion",
		}
		text, backend, err := transcribeAudio(t.Context(), cfg, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" {
			t.Errorf("backend = %q, want phonon", backend)
		}
		if text != "Hello from phonon JSON!" {
			t.Errorf("text = %q, want %q", text, "Hello from phonon JSON!")
		}
		rawArgs, err := os.ReadFile(argsLog)
		if err != nil {
			t.Fatal(err)
		}
		gotArgs := strings.Split(strings.TrimSpace(string(rawArgs)), "\n")
		wantArgs := []string{"transcribe", wav, "--json", "--hotwords", "secret, Phonon, Fermion"}
		if strings.Join(gotArgs, "|") != strings.Join(wantArgs, "|") {
			t.Errorf("args = %q, want %q", gotArgs, wantArgs)
		}
	})

	t.Run("plain text output fallback", func(t *testing.T) {
		writeFakeTool(t, binDir, "phonon", `
echo "[fermion] notice on stderr" >&2
printf '  Plain text transcript line 1\n  line 2  \n'
`)
		text, backend, err := transcribeAudio(t.Context(), DictationConfig{Backend: "phonon"}, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" {
			t.Errorf("backend = %q, want phonon", backend)
		}
		if text != "Plain text transcript line 1 line 2" {
			t.Errorf("text = %q, want %q", text, "Plain text transcript line 1 line 2")
		}
	})

	t.Run("warm server 404 model mismatch falls back to fermion CLI", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, `{"error":{"message":"model 'phonon-nano' is not served here"}}`, http.StatusNotFound)
		}))
		defer srv.Close()
		t.Setenv("PHONON_SOCKET", "")
		t.Setenv("PHONON_URL", srv.URL)

		writeFakeTool(t, binDir, "fermion", `
if [ "$1" = "transcribe" ] && [ "$2" = "phonon-nano" ]; then
  printf '{"text":"Fallback to fermion nano"}\n'
  exit 0
fi
exit 1
`)
		text, backend, err := transcribeAudio(t.Context(), DictationConfig{
			Backend: "phonon",
			Model:   "phonon-nano",
		}, wav)
		if err != nil {
			t.Fatalf("transcribeAudio: %v", err)
		}
		if backend != "phonon" || text != "Fallback to fermion nano" {
			t.Fatalf("got (%q, %q)", text, backend)
		}
	})
}

func TestFermionAndPhononModelRouting(t *testing.T) {
	_, binDir := isolateSTTEnv(t)
	wav := writeDummyWAV(t)

	writeFakeTool(t, binDir, "phonon", `printf '{"text":"phonon:%s:%s"}\n' "$1" "$3"`)
	writeFakeTool(t, binDir, "fermion", `printf '{"text":"fermion:%s:%s:%s"}\n' "$1" "$2" "$4"`)

	cases := []struct {
		name        string
		cfg         DictationConfig
		wantBackend string
		wantModel   string
		wantText    string
	}{
		{
			name:        "auto default selects phonon binary with phonon-2.5-en",
			cfg:         DictationConfig{Backend: "auto"},
			wantBackend: "phonon",
			wantModel:   "phonon-2.5-en",
			wantText:    "phonon:transcribe:--json",
		},
		{
			name:        "auto with explicit phonon-nano selects fermion CLI",
			cfg:         DictationConfig{Backend: "auto", Model: "phonon-nano"},
			wantBackend: "phonon",
			wantModel:   "phonon-nano",
			wantText:    "fermion:transcribe:phonon-nano:--json",
		},
		{
			name:        "phonon with phonon-2 selects fermion CLI",
			cfg:         DictationConfig{Backend: "phonon", Model: "phonon-2"},
			wantBackend: "phonon",
			wantModel:   "phonon-2",
			wantText:    "fermion:transcribe:phonon-2:--json",
		},
		{
			name:        "explicit fermion defaults to phonon-nano",
			cfg:         DictationConfig{Backend: "fermion"},
			wantBackend: "fermion",
			wantModel:   "phonon-nano",
			wantText:    "fermion:transcribe:phonon-nano:--json",
		},
		{
			name:        "explicit fermion honors phonon-2.5-en",
			cfg:         DictationConfig{Backend: "fermion", Model: "phonon-2.5-en"},
			wantBackend: "fermion",
			wantModel:   "phonon-2.5-en",
			wantText:    "fermion:transcribe:phonon-2.5-en:--json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cap := detectDictationCapability("darwin", tc.cfg)
			if cap.STTBackend != tc.wantBackend || cap.Model != tc.wantModel {
				t.Fatalf("detect = (%q, %q), want (%q, %q)", cap.STTBackend, cap.Model, tc.wantBackend, tc.wantModel)
			}
			text, backend, err := transcribeAudio(t.Context(), tc.cfg, wav)
			if err != nil {
				t.Fatalf("transcribeAudio: %v", err)
			}
			if backend != tc.wantBackend || text != tc.wantText {
				t.Fatalf("got (%q, %q), want (%q, %q)", text, backend, tc.wantText, tc.wantBackend)
			}
		})
	}
}

func TestDetectDictationPriority(t *testing.T) {
	homeDir, binDir := isolateSTTEnv(t)

	// Prepare whisper.cpp ggml model > 1 MiB in ~/.cache/whisper so whisper-cli can activate.
	whisperDir := filepath.Join(homeDir, ".cache", "whisper")
	if err := os.MkdirAll(whisperDir, 0o755); err != nil {
		t.Fatal(err)
	}
	modelFile := filepath.Join(whisperDir, "ggml-base.en.bin")
	if err := os.WriteFile(modelFile, make([]byte, 1024*1024+16), 0o644); err != nil {
		t.Fatal(err)
	}

	writeFakeTool(t, binDir, "ffmpeg", "exit 0")
	writeFakeTool(t, binDir, "whisper", "exit 0")
	writeFakeTool(t, binDir, "whisper-cli", "exit 0")

	// Without phonon or mlx_whisper, whisper-cli beats whisper.
	cap := detectDictationCapability("darwin", DictationConfig{})
	if cap.STTBackend != "whisper-cli" || !cap.Available {
		t.Fatalf("want whisper-cli when phonon/mlx absent, got %+v", cap)
	}

	// Remove whisper-cli -> falls back to whisper.
	if err := os.Remove(filepath.Join(binDir, "whisper-cli")); err != nil {
		t.Fatal(err)
	}
	cap = detectDictationCapability("darwin", DictationConfig{})
	if cap.STTBackend != "whisper" || !cap.Available {
		t.Fatalf("want whisper fallback, got %+v", cap)
	}

	// Add mlx_whisper -> beats whisper.
	writeFakeTool(t, binDir, "mlx_whisper", "exit 0")
	cap = detectDictationCapability("darwin", DictationConfig{})
	if cap.STTBackend != "mlx_whisper" {
		t.Fatalf("want mlx_whisper over whisper, got %+v", cap)
	}

	// Add fermion -> phonon backend beats mlx_whisper.
	writeFakeTool(t, binDir, "fermion", "exit 0")
	cap = detectDictationCapability("darwin", DictationConfig{})
	if cap.STTBackend != "phonon" || filepath.Base(cap.STTPath) != "fermion" {
		t.Fatalf("want phonon (via fermion) #1 in auto, got %+v", cap)
	}

	// Add phonon -> prefers phonon binary for default model.
	writeFakeTool(t, binDir, "phonon", "exit 0")
	cap = detectDictationCapability("darwin", DictationConfig{})
	if cap.STTBackend != "phonon" || filepath.Base(cap.STTPath) != "phonon" {
		t.Fatalf("want phonon binary #1 in auto, got %+v", cap)
	}
}

func TestResolveWhisperCPPModel(t *testing.T) {
	homeDir, _ := isolateSTTEnv(t)

	// Tiny file (< 1 MiB) should be ignored.
	cacheDir := filepath.Join(homeDir, ".cache", "whisper")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cacheDir, "ggml-tiny.bin"), make([]byte, 512), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveWhisperCPPModel(""); got != "" {
		t.Fatalf("tiny file should be skipped, got %q", got)
	}

	// Valid model in macOS Application Support dir should be found and short model name prioritized.
	macDir := filepath.Join(homeDir, "Library", "Application Support", "whisper.cpp")
	if err := os.MkdirAll(macDir, 0o755); err != nil {
		t.Fatal(err)
	}
	baseModel := filepath.Join(macDir, "ggml-base.en.bin")
	smallModel := filepath.Join(macDir, "ggml-small.en.bin")
	for _, p := range []string{baseModel, smallModel} {
		if err := os.WriteFile(p, make([]byte, 1024*1024+32), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if got := resolveWhisperCPPModel(""); got != baseModel {
		t.Errorf("default model = %q, want %q", got, baseModel)
	}
	if got := resolveWhisperCPPModel("small.en"); got != smallModel {
		t.Errorf("configured small.en = %q, want %q", got, smallModel)
	}
}
