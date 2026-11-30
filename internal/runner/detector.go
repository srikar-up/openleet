package runner

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

const defaultVersionTimeout = 2 * time.Second

var versionRegex = regexp.MustCompile(`(\d+\.\d+(?:\.\d+)?)`)

// detectionOrder is the deterministic order used by DetectAll and FormatSummary.
var detectionOrder = []string{"python", "go", "java", "cpp"}

type versionOutputFunc func(context.Context, string, ...string) ([]byte, error)

// Detector discovers available host language runtimes.
type Detector struct {
	mu         sync.RWMutex
	candidates map[string][]string
	launchers  map[string][]string
	explicit   map[string]bool
	launcherEx map[string]bool

	lookPath       func(string) (string, error)
	versionOutput  versionOutputFunc
	versionTimeout time.Duration
}

// NewDetector returns a deterministic, platform-independent runtime detector.
func NewDetector() *Detector {
	return &Detector{
		candidates: map[string][]string{
			"python": {"python3", "python"},
			"go":     {"go"},
			"java":   {"javac"},
			"cpp":    {"g++", "clang++"},
		},
		launchers: map[string][]string{
			"java": {"java"},
		},
		explicit:       make(map[string]bool),
		launcherEx:     make(map[string]bool),
		lookPath:       exec.LookPath,
		versionOutput:  defaultVersionOutput,
		versionTimeout: defaultVersionTimeout,
	}
}

func defaultVersionOutput(ctx context.Context, path string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, path, args...).CombinedOutput()
}

// normalizeLanguage maps user-facing aliases onto the four canonical IDs.
func normalizeLanguage(language string) string {
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "py", "python", "python3":
		return "python"
	case "go", "golang":
		return "go"
	case "java", "javac":
		return "java"
	case "c++", "cpp", "cxx":
		return "cpp"
	default:
		return strings.ToLower(strings.TrimSpace(language))
	}
}

// SetExecutable prepends a user-configured compiler/interpreter executable for
// one language. A configured path is authoritative: if it cannot be found the
// detector reports the language unavailable instead of silently falling back.
func (d *Detector) SetExecutable(language, path string) {
	d.setExecutable(language, path, false)
}

// SetLauncherExecutable configures the Java launcher (`java`) separately from
// the compiler (`javac`). Non-Java languages ignore the launcher hint.
func (d *Detector) SetLauncherExecutable(language, path string) {
	d.setExecutable(language, path, true)
}

func (d *Detector) setExecutable(language, path string, launcher bool) {
	if d == nil {
		return
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	lang := normalizeLanguage(language)
	if lang == "" {
		return
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.candidates == nil {
		d.candidates = make(map[string][]string)
	}
	if d.launchers == nil {
		d.launchers = make(map[string][]string)
	}
	if d.explicit == nil {
		d.explicit = make(map[string]bool)
	}
	if d.launcherEx == nil {
		d.launcherEx = make(map[string]bool)
	}
	target := d.candidates
	if launcher {
		target = d.launchers
	}
	target[lang] = prependUnique(path, target[lang])
	if launcher {
		d.launcherEx[lang] = true
	} else {
		d.explicit[lang] = true
	}
}

func prependUnique(path string, existing []string) []string {
	next := make([]string, 0, len(existing)+1)
	seen := make(map[string]bool, len(existing)+1)
	for _, candidate := range append([]string{path}, existing...) {
		key := strings.ToLower(candidate)
		if candidate == "" || seen[key] {
			continue
		}
		seen[key] = true
		next = append(next, candidate)
	}
	return next
}

// DetectAll probes the four canonical languages in deterministic order.
func (d *Detector) DetectAll() []Runtime {
	results := make([]Runtime, 0, len(detectionOrder))
	for _, language := range detectionOrder {
		results = append(results, d.Detect(language))
	}
	return results
}

// Detect probes a specific language and returns its runtime information.
func (d *Detector) Detect(language string) Runtime {
	lang := normalizeLanguage(language)
	rt := Runtime{Language: lang}
	if d == nil {
		return rt
	}

	d.mu.RLock()
	compilerCandidates := append([]string(nil), d.candidates[lang]...)
	compilerConfigured := d.explicit[lang]
	launcherCandidates := append([]string(nil), d.launchers[lang]...)
	launcherConfigured := d.launcherEx[lang]
	lookPath := d.lookPath
	output := d.versionOutput
	timeout := d.versionTimeout
	d.mu.RUnlock()

	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if output == nil {
		output = defaultVersionOutput
	}
	if timeout <= 0 {
		timeout = defaultVersionTimeout
	}
	if lang == "java" {
		return d.detectJava(rt, compilerCandidates, compilerConfigured, launcherCandidates, launcherConfigured, lookPath, output, timeout)
	}

	if compilerConfigured && len(compilerCandidates) > 0 {
		compilerCandidates = compilerCandidates[:1]
	}
	for _, name := range compilerCandidates {
		path, err := lookPath(name)
		if err != nil || path == "" {
			rt.Missing = append(rt.Missing, name)
			continue
		}
		rt.Available = true
		rt.ExecPath = path
		rt.RawVersion, rt.Version = probeVersion(output, timeout, path, lang)
		return rt
	}
	return rt
}

func (d *Detector) detectJava(
	rt Runtime,
	compilerCandidates []string,
	compilerConfigured bool,
	launcherCandidates []string,
	launcherConfigured bool,
	lookPath func(string) (string, error),
	output versionOutputFunc,
	timeout time.Duration,
) Runtime {
	if compilerConfigured && len(compilerCandidates) > 0 {
		compilerCandidates = compilerCandidates[:1]
	}
	if launcherConfigured && len(launcherCandidates) > 0 {
		launcherCandidates = launcherCandidates[:1]
	}

	for _, name := range compilerCandidates {
		path, err := lookPath(name)
		if err != nil || path == "" {
			continue
		}
		rt.ExecPath = path
		break
	}
	for _, name := range launcherCandidates {
		path, err := lookPath(name)
		if err != nil || path == "" {
			continue
		}
		rt.LauncherPath = path
		break
	}

	if rt.ExecPath == "" {
		rt.Missing = append(rt.Missing, "javac")
	}
	if rt.LauncherPath == "" {
		rt.Missing = append(rt.Missing, "java")
	}
	rt.Available = rt.ExecPath != "" && rt.LauncherPath != ""
	if !rt.Available {
		return rt
	}

	probePath := rt.LauncherPath
	probeLanguage := "java"
	if probePath == "" {
		probePath = rt.ExecPath
	}
	rt.RawVersion, rt.Version = probeVersion(output, timeout, probePath, probeLanguage)
	return rt
}

func probeVersion(output versionOutputFunc, timeout time.Duration, path, language string) (string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	raw, err := output(ctx, path, versionArgs(language)...)
	text := strings.TrimSpace(string(raw))
	if err != nil && text == "" {
		return "", ""
	}
	return text, parseVersion(text)
}

func versionArgs(language string) []string {
	switch language {
	case "go":
		return []string{"version"}
	case "java":
		return []string{"-version"}
	default:
		return []string{"--version"}
	}
}

func parseVersion(raw string) string {
	if raw == "" {
		return ""
	}
	match := versionRegex.FindString(raw)
	if match == "" {
		return raw
	}
	return match
}

// IsAvailable returns true if the specified runtime is fully available.
func (d *Detector) IsAvailable(language string) bool {
	return d.Detect(language).Available
}

// DetectPython is a convenience shortcut for Python runtime detection.
func (d *Detector) DetectPython() Runtime {
	return d.Detect("python")
}

// DetectGo is a convenience shortcut for Go runtime detection.
func (d *Detector) DetectGo() Runtime {
	return d.Detect("go")
}

// DetectJava is a convenience shortcut for Java toolchain detection.
func (d *Detector) DetectJava() Runtime {
	return d.Detect("java")
}

// DetectCpp is a convenience shortcut for C++ toolchain detection.
func (d *Detector) DetectCpp() Runtime {
	return d.Detect("cpp")
}

// FormatSummary returns a deterministic overview of runtime availability,
// including partial toolchains and configured paths that could not be found.
func (d *Detector) FormatSummary() string {
	var b strings.Builder
	for _, rt := range d.DetectAll() {
		var status string
		switch {
		case rt.Available && rt.Language == "java":
			status = fmt.Sprintf("✓ javac %s · java %s (%s)", rt.ExecPath, rt.LauncherPath, rt.Version)
		case rt.Available:
			status = fmt.Sprintf("✓ %s (%s)", rt.ExecPath, rt.Version)
		case len(rt.Missing) > 0:
			status = "✗ missing " + strings.Join(rt.Missing, ", ")
		default:
			status = "✗ not found"
		}
		fmt.Fprintf(&b, "  %-8s %s\n", rt.Language, status)
	}
	return b.String()
}
