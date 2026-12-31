package audio

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultPhononModel  = "phonon-2.5-en"
	defaultFermionModel = "phonon-nano"
)

type phononEndpoint struct {
	kind string // "unix" or "http"
	addr string // socket path for "unix", URL for "http"
}

func detectPhononBackend(name string, cfg DictationConfig) (sttPath, model string, ok bool) {
	model = resolvePhononModel(name, cfg.Model)
	if ep, live := findLivePhononEndpoint(cfg); live {
		return ep.addr, model, true
	}
	bin, _, found := resolvePhononCLIBinary(name, model)
	if !found {
		return "", "", false
	}
	return bin, model, true
}

func isPhononModel(model string) bool {
	m := strings.TrimSpace(model)
	if m == "" {
		return false
	}
	lower := strings.ToLower(m)
	if strings.HasPrefix(lower, "phonon") || strings.HasPrefix(lower, "fermionresearch/") {
		return true
	}
	expanded := expandHomePath(m)
	if info, err := os.Stat(expanded); err == nil && info.IsDir() {
		for _, marker := range []string{"packed_manifest.json", "phonon_nano.fmn", "config.json"} {
			if _, err := os.Stat(filepath.Join(expanded, marker)); err == nil {
				return true
			}
		}
	}
	return false
}

func resolvePhononModel(backend, configured string) string {
	if isPhononModel(configured) {
		return strings.TrimSpace(configured)
	}
	if strings.EqualFold(strings.TrimSpace(backend), "fermion") {
		return defaultFermionModel
	}
	return defaultPhononModel
}

func needsFermionCLI(model string) bool {
	m := strings.ToLower(strings.TrimSpace(model))
	return m != "" && m != defaultPhononModel && m != "phonon" && m != "phonon25-en" && m != "phonon-2.5-english"
}

func resolvePhononCLIBinary(backend, model string) (bin string, isFermion bool, ok bool) {
	if strings.EqualFold(strings.TrimSpace(backend), "fermion") {
		if path, err := exec.LookPath("fermion"); err == nil && path != "" {
			return path, true, true
		}
		return "", false, false
	}
	if needsFermionCLI(model) {
		if path, err := exec.LookPath("fermion"); err == nil && path != "" {
			return path, true, true
		}
	}
	if path, err := exec.LookPath("phonon"); err == nil && path != "" {
		return path, false, true
	}
	if path, err := exec.LookPath("fermion"); err == nil && path != "" {
		return path, true, true
	}
	return "", false, false
}

func parsePhononEndpoint(raw string) (phononEndpoint, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return phononEndpoint{}, false
	}
	lower := strings.ToLower(raw)
	switch {
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return phononEndpoint{kind: "http", addr: raw}, true
	case strings.HasPrefix(lower, "unix://"):
		p := expandHomePath(strings.TrimPrefix(raw, raw[:len("unix://")]))
		if p == "" {
			return phononEndpoint{}, false
		}
		return phononEndpoint{kind: "unix", addr: p}, true
	case strings.HasPrefix(lower, "http+unix://"):
		p := strings.TrimPrefix(raw, raw[:len("http+unix://")])
		p = strings.TrimSuffix(p, "/v1/audio/transcriptions")
		p = strings.TrimSuffix(p, "/v1")
		p = expandHomePath(p)
		if p == "" {
			return phononEndpoint{}, false
		}
		return phononEndpoint{kind: "unix", addr: p}, true
	default:
		return phononEndpoint{kind: "unix", addr: expandHomePath(raw)}, true
	}
}

func phononEndpoints(cfg DictationConfig) []phononEndpoint {
	var out []phononEndpoint
	seen := make(map[phononEndpoint]struct{})
	add := func(ep phononEndpoint, ok bool) {
		if !ok {
			return
		}
		if _, dup := seen[ep]; dup {
			return
		}
		seen[ep] = struct{}{}
		out = append(out, ep)
	}

	if strings.TrimSpace(cfg.Endpoint) != "" {
		add(parsePhononEndpoint(cfg.Endpoint))
		return out
	}
	if sock := strings.TrimSpace(os.Getenv("PHONON_SOCKET")); sock != "" {
		add(parsePhononEndpoint(sock))
	}
	if rawURL := strings.TrimSpace(os.Getenv("PHONON_URL")); rawURL != "" {
		add(parsePhononEndpoint(rawURL))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		add(phononEndpoint{kind: "unix", addr: filepath.Join(home, ".cache", "phonon", "serve.sock")}, true)
	}
	return out
}

func findLivePhononEndpoint(cfg DictationConfig) (phononEndpoint, bool) {
	for _, ep := range phononEndpoints(cfg) {
		if probePhononEndpoint(ep) {
			return ep, true
		}
	}
	return phononEndpoint{}, false
}

func probePhononEndpoint(ep phononEndpoint) bool {
	switch ep.kind {
	case "unix":
		info, err := os.Stat(ep.addr)
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			return false
		}
		conn, err := net.DialTimeout("unix", ep.addr, 150*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	case "http":
		u, err := url.Parse(ep.addr)
		if err != nil || u.Host == "" {
			return false
		}
		hostPort := u.Host
		if _, _, splitErr := net.SplitHostPort(hostPort); splitErr != nil {
			port := "80"
			if strings.EqualFold(u.Scheme, "https") {
				port = "443"
			}
			hostPort = net.JoinHostPort(u.Hostname(), port)
		}
		conn, err := net.DialTimeout("tcp", hostPort, 200*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	default:
		return false
	}
}

func transcribePhonon(ctx context.Context, backend, sttPath, model string, cfg DictationConfig, wavPath string) (string, error) {
	var warmErr error
	if ep, live := findLivePhononEndpoint(cfg); live {
		text, err := transcribePhononHTTP(ctx, ep, cfg, wavPath)
		if err == nil {
			return text, nil
		}
		warmErr = err
	}

	bin, isFermion, ok := resolvePhononCLIBinary(backend, model)
	if !ok {
		if warmErr != nil {
			return "", warmErr
		}
		if info, err := os.Stat(sttPath); err == nil && !info.IsDir() && info.Mode()&os.ModeSocket == 0 {
			bin = sttPath
			isFermion = strings.EqualFold(filepath.Base(sttPath), "fermion") || strings.EqualFold(backend, "fermion")
			ok = true
		}
	}
	if !ok {
		return "", fmt.Errorf("%s: no reachable warm server and CLI binary not found in PATH", backend)
	}
	return transcribePhononCLI(ctx, bin, isFermion, model, cfg, wavPath)
}

func transcribePhononHTTP(ctx context.Context, ep phononEndpoint, cfg DictationConfig, wavPath string) (string, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := attachMultipartFile(mw, "file", wavPath); err != nil {
		return "", err
	}
	_ = mw.WriteField("response_format", "json")
	if isPhononModel(cfg.Model) {
		_ = mw.WriteField("model", strings.TrimSpace(cfg.Model))
	}
	if prompt := strings.TrimSpace(cfg.Prompt); prompt != "" {
		_ = mw.WriteField("prompt", prompt)
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	targetURL := "http://localhost/v1/audio/transcriptions"
	transport := &http.Transport{}
	defer transport.CloseIdleConnections()

	if ep.kind == "unix" {
		sockPath := ep.addr
		dialer := &net.Dialer{Timeout: 5 * time.Second}
		transport.DialContext = func(dctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(dctx, "unix", sockPath)
		}
	} else {
		targetURL = phononTranscriptionURL(ep.addr)
	}

	// bytes.NewReader ensures Go sets Content-Length instead of chunked transfer encoding,
	// which fermion/phonon serve requires.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body.Bytes()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if apiKey := strings.TrimSpace(os.Getenv("PHONON_API_KEY")); apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   60 * time.Second,
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("phonon server %s: %w", ep.addr, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("phonon server read: %w", err)
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("phonon server HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return parsePhononOutput(string(raw)), nil
}

func transcribePhononCLI(ctx context.Context, bin string, isFermion bool, model string, cfg DictationConfig, wavPath string) (string, error) {
	// Positional arguments must precede --json / --hotwords so fermion's
	// nargs="*" positional parser (and phonon's `fermion transcribe <model> *rest`
	// wrapper) collects MODEL and AUDIO consecutively.
	var args []string
	if isFermion {
		args = []string{"transcribe", cmp.Or(strings.TrimSpace(model), defaultFermionModel), wavPath, "--json"}
	} else {
		args = []string{"transcribe", wavPath, "--json"}
	}
	if hotwords := formatPhononHotwords(cfg.Prompt); hotwords != "" {
		args = append(args, "--hotwords", hotwords)
	}

	stdout, stderr, err := runCommandSplit(ctx, bin, args...)
	if err != nil {
		detail := cmp.Or(strings.TrimSpace(string(stderr)), strings.TrimSpace(string(stdout)))
		if detail != "" {
			return "", fmt.Errorf("%s: %s (%w)", filepath.Base(bin), detail, err)
		}
		return "", fmt.Errorf("%s: %w", filepath.Base(bin), err)
	}
	return parsePhononOutput(string(stdout)), nil
}

func formatPhononHotwords(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ""
	}
	replacer := strings.NewReplacer("\n", ",", ";", ",")
	parts := strings.Split(replacer.Replace(prompt), ",")
	var words []string
	for _, p := range parts {
		w := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(p), "@"))
		if w == "" {
			continue
		}
		words = append(words, w)
		if len(words) == 25 {
			break
		}
	}
	return strings.Join(words, ", ")
}

func parsePhononOutput(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var parsed struct {
		Text *string `json:"text"`
	}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil && parsed.Text != nil {
		return cleanTranscript(*parsed.Text)
	}
	lines := strings.Split(trimmed, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "{") {
			continue
		}
		parsed.Text = nil
		if err := json.Unmarshal([]byte(line), &parsed); err == nil && parsed.Text != nil {
			return cleanTranscript(*parsed.Text)
		}
	}
	return cleanTranscript(trimmed)
}

func phononTranscriptionURL(base string) string {
	u := strings.TrimRight(strings.TrimSpace(base), "/")
	switch {
	case strings.HasSuffix(u, "/v1/audio/transcriptions"):
		return u
	case strings.HasSuffix(u, "/v1"):
		return u + "/audio/transcriptions"
	default:
		return u + "/v1/audio/transcriptions"
	}
}

func expandHomePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
