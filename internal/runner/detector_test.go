package runner

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func fakeDetector(files map[string]string, versions map[string]string) *Detector {
	d := NewDetector()
	d.lookPath = func(name string) (string, error) {
		if path, ok := files[name]; ok {
			return path, nil
		}
		return "", exec.ErrNotFound
	}
	d.versionOutput = func(ctx context.Context, path string, args ...string) ([]byte, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		if version, ok := versions[path]; ok {
			return []byte(version), nil
		}
		return []byte("v1.2.3"), nil
	}
	return d
}

func TestDetectorGo(t *testing.T) {
	d := NewDetector()
	rt := d.DetectGo()
	if !rt.Available {
		t.Fatal("expected Go to be available in test environment")
	}
	if rt.Version == "" {
		t.Fatal("expected non-empty Go version string")
	}
	if !d.IsAvailable("go") {
		t.Fatal("expected IsAvailable('go') to be true")
	}
}

func TestDetectorPython(t *testing.T) {
	d := NewDetector()
	rt := d.DetectPython()
	if !rt.Available {
		t.Skip("python not available in environment, skipping")
	}
	if rt.Version == "" {
		t.Fatal("expected non-empty Python version string")
	}
	if !strings.HasPrefix(rt.Version, "3.") && !strings.HasPrefix(rt.Version, "2.") {
		t.Fatalf("unexpected python version format: %s", rt.Version)
	}
}

func TestDetectorFormatSummary(t *testing.T) {
	d := NewDetector()
	summary := d.FormatSummary()
	if !strings.Contains(summary, "go") {
		t.Fatal("expected summary to contain 'go'")
	}
}

func TestDetectorSetExecutableOverridesCandidate(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not installed on this host")
	}
	d := NewDetector()
	d.SetExecutable("go", "  "+goPath+"  ")

	d.mu.RLock()
	first := d.candidates["go"][0]
	d.mu.RUnlock()
	if first != goPath {
		t.Fatalf("first go candidate = %q, want %q", first, goPath)
	}

	rt := d.Detect("go")
	if !rt.Available {
		t.Fatal("expected the override executable to be detected")
	}
	if rt.ExecPath != goPath {
		t.Fatalf("ExecPath = %q, want the override %q", rt.ExecPath, goPath)
	}
}

func TestDetectorSetExecutableIgnoresBlankPath(t *testing.T) {
	d := NewDetector()
	before := append([]string(nil), d.candidates["python"]...)
	d.SetExecutable("python", "   ")
	after := d.candidates["python"]
	if len(after) != len(before) {
		t.Fatalf("blank path changed candidates: %v -> %v", before, after)
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("blank path reordered candidates: %v -> %v", before, after)
		}
	}
}

func TestDetectorDetectAllUsesDeterministicOrder(t *testing.T) {
	d := fakeDetector(map[string]string{}, nil)
	var languages []string
	for _, rt := range d.DetectAll() {
		languages = append(languages, rt.Language)
	}
	want := []string{"python", "go", "java", "cpp"}
	if strings.Join(languages, ",") != strings.Join(want, ",") {
		t.Fatalf("DetectAll order = %v, want %v", languages, want)
	}
}

func TestDetectorSelectionIsHostIndependent(t *testing.T) {
	d := fakeDetector(map[string]string{
		"python3": "/usr/bin/python3",
		"go":      "/usr/bin/go",
		"javac":   "/usr/bin/javac",
		"java":    "/usr/bin/java",
		"g++":     "/usr/bin/g++",
	}, map[string]string{
		"/usr/bin/python3": "Python 3.12.1",
		"/usr/bin/go":      "go version go1.22.1 linux/amd64",
		"/usr/bin/java":    `openjdk version "17.0.2" 2022-01-18`,
		"/usr/bin/g++":     "g++ (GCC) 13.2.0",
	})
	run := d.DetectAll()
	if len(run) != 4 {
		t.Fatalf("expected four runtimes, got %d", len(run))
	}
	for _, rt := range run {
		if !rt.Available {
			t.Fatalf("%s should be available: %+v", rt.Language, rt)
		}
	}
	if run[0].ExecPath != "/usr/bin/python3" || run[0].Version != "3.12.1" {
		t.Fatalf("unexpected python runtime: %+v", run[0])
	}
	if run[2].ExecPath != "/usr/bin/javac" || run[2].LauncherPath != "/usr/bin/java" {
		t.Fatalf("unexpected java runtime: %+v", run[2])
	}
	if run[2].Version != "17.0.2" {
		t.Fatalf("unexpected java version: %+v", run[2])
	}
}

func TestDetectorJavaCompilerOnly(t *testing.T) {
	d := fakeDetector(map[string]string{"javac": "/usr/bin/javac"}, nil)
	rt := d.Detect("java")
	if rt.Available {
		t.Fatal("compiler-only java must be unavailable")
	}
	if rt.ExecPath != "/usr/bin/javac" || rt.LauncherPath != "" {
		t.Fatalf("unexpected paths: %+v", rt)
	}
	if len(rt.Missing) != 1 || rt.Missing[0] != "java" {
		t.Fatalf("Missing = %v, want [java]", rt.Missing)
	}
}

func TestDetectorJavaLauncherOnly(t *testing.T) {
	d := fakeDetector(map[string]string{"java": "/usr/bin/java"}, nil)
	rt := d.Detect("java")
	if rt.Available {
		t.Fatal("launcher-only java must be unavailable")
	}
	if rt.ExecPath != "" || rt.LauncherPath != "/usr/bin/java" {
		t.Fatalf("unexpected paths: %+v", rt)
	}
	if len(rt.Missing) != 1 || rt.Missing[0] != "javac" {
		t.Fatalf("Missing = %v, want [javac]", rt.Missing)
	}
}

func TestDetectorJavaBothPresent(t *testing.T) {
	d := fakeDetector(map[string]string{
		"javac": "/opt/jdk/bin/javac",
		"java":  "/opt/jdk/bin/java",
	}, map[string]string{
		"/opt/jdk/bin/java": `openjdk version "21.0.1" 2023-10-17`,
	})
	rt := d.DetectJava()
	if !rt.Available {
		t.Fatalf("expected full java toolchain: %+v", rt)
	}
	if rt.ExecPath != "/opt/jdk/bin/javac" || rt.LauncherPath != "/opt/jdk/bin/java" {
		t.Fatalf("unexpected java paths: %+v", rt)
	}
	if rt.Version != "21.0.1" {
		t.Fatalf("Version = %q, want 21.0.1", rt.Version)
	}
	if len(rt.Missing) != 0 {
		t.Fatalf("Missing = %v, want none", rt.Missing)
	}
}

func TestDetectorJavaMissingBoth(t *testing.T) {
	d := fakeDetector(map[string]string{}, nil)
	rt := d.Detect("java")
	if rt.Available {
		t.Fatal("missing java toolchain must be unavailable")
	}
	if len(rt.Missing) != 2 || rt.Missing[0] != "javac" || rt.Missing[1] != "java" {
		t.Fatalf("Missing = %v, want [javac java]", rt.Missing)
	}
}

func TestDetectorCppFallsBackToClang(t *testing.T) {
	d := fakeDetector(map[string]string{"clang++": "/usr/bin/clang++"}, map[string]string{
		"/usr/bin/clang++": "clang version 18.1.0",
	})
	rt := d.Detect("cpp")
	if !rt.Available || rt.ExecPath != "/usr/bin/clang++" {
		t.Fatalf("expected clang++ fallback: %+v", rt)
	}
}

func TestDetectorConfiguredPathWinsAndDoesNotFallBack(t *testing.T) {
	var calls []string
	d := fakeDetector(map[string]string{
		"/opt/python": "/opt/python",
		"python3":     "/usr/bin/python3",
		"python":      "/usr/bin/python",
	}, nil)
	d.lookPath = func(name string) (string, error) {
		calls = append(calls, name)
		if name == "/opt/python" {
			return "", exec.ErrNotFound
		}
		return "/usr/bin/" + name, nil
	}
	d.SetExecutable("python", "/opt/python")
	rt := d.Detect("python")
	if rt.Available {
		t.Fatalf("invalid configured path must fail, got %+v", rt)
	}
	if len(calls) != 1 || calls[0] != "/opt/python" {
		t.Fatalf("configured path fell back to %v", calls)
	}
	if len(rt.Missing) != 1 || rt.Missing[0] != "/opt/python" {
		t.Fatalf("Missing = %v, want configured path", rt.Missing)
	}
}

func TestDetectorConfiguredValidPathWins(t *testing.T) {
	d := fakeDetector(map[string]string{
		"/opt/go": "/opt/go",
		"go":      "/usr/bin/go",
	}, nil)
	d.SetExecutable("go", "/opt/go")
	rt := d.Detect("go")
	if !rt.Available || rt.ExecPath != "/opt/go" {
		t.Fatalf("configured go path not used: %+v", rt)
	}
}

func TestDetectorConfiguredJavaCompilerAndLauncher(t *testing.T) {
	d := fakeDetector(map[string]string{
		"/opt/javac": "/opt/javac",
		"/opt/java":  "/opt/java",
		"javac":      "/usr/bin/javac",
		"java":       "/usr/bin/java",
	}, nil)
	d.SetExecutable("javac", "/opt/javac")
	d.SetLauncherExecutable("java", "/opt/java")
	rt := d.Detect("java")
	if rt.ExecPath != "/opt/javac" || rt.LauncherPath != "/opt/java" {
		t.Fatalf("configured java paths not used: %+v", rt)
	}
}

func TestDetectorUsesStderrVersionOutput(t *testing.T) {
	d := fakeDetector(map[string]string{
		"javac": "/opt/javac",
		"java":  "/opt/java",
	}, nil)
	d.versionOutput = func(ctx context.Context, path string, args ...string) ([]byte, error) {
		return []byte(`openjdk version "17.0.9" 2023-10-17`), errors.New("exit status 1")
	}
	rt := d.Detect("java")
	if !rt.Available || rt.Version != "17.0.9" {
		t.Fatalf("stderr version not parsed: %+v", rt)
	}
}

func TestDetectorHungVersionProbeIsBounded(t *testing.T) {
	d := fakeDetector(map[string]string{"go": "/opt/go"}, nil)
	d.versionTimeout = 25 * time.Millisecond
	d.versionOutput = func(ctx context.Context, path string, args ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	start := time.Now()
	rt := d.Detect("go")
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("version probe exceeded bound: %v", elapsed)
	}
	if !rt.Available {
		t.Fatalf("presence should survive a hung version probe: %+v", rt)
	}
	if rt.Version != "" {
		t.Fatalf("expected empty version after timeout, got %q", rt.Version)
	}
}

func TestDetectorAliases(t *testing.T) {
	d := fakeDetector(map[string]string{
		"/py":    "/py",
		"/go":    "/go",
		"/cpp":   "/cpp",
		"/javac": "/javac",
		"/java":  "/java",
	}, nil)
	d.SetExecutable("py", "/py")
	d.SetExecutable("golang", "/go")
	d.SetExecutable("c++", "/cpp")
	d.SetExecutable("javac", "/javac")
	d.SetLauncherExecutable("java", "/java")
	if rt := d.Detect("python"); rt.ExecPath != "/py" {
		t.Fatalf("py alias not mapped: %+v", rt)
	}
	if rt := d.Detect("go"); rt.ExecPath != "/go" {
		t.Fatalf("golang alias not mapped: %+v", rt)
	}
	if rt := d.Detect("cpp"); rt.ExecPath != "/cpp" {
		t.Fatalf("c++ alias not mapped: %+v", rt)
	}
	if rt := d.Detect("java"); rt.ExecPath != "/javac" || rt.LauncherPath != "/java" {
		t.Fatalf("java aliases not mapped: %+v", rt)
	}
}

func TestDetectorFormatSummaryDeterministicAndDetailed(t *testing.T) {
	d := fakeDetector(map[string]string{"go": "/usr/bin/go"}, map[string]string{
		"/usr/bin/go": "go version go1.22.1 linux/amd64",
	})
	first := d.FormatSummary()
	second := d.FormatSummary()
	if first != second {
		t.Fatalf("FormatSummary is not deterministic:\n%s\n---\n%s", first, second)
	}
	lines := strings.Split(strings.TrimRight(first, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected four summary lines, got %d:\n%s", len(lines), first)
	}
	wantOrder := []string{"python", "go", "java", "cpp"}
	for index, language := range wantOrder {
		if !strings.Contains(lines[index], language) {
			t.Fatalf("line %d = %q, want %s", index, lines[index], language)
		}
	}
	if !strings.Contains(lines[0], "missing python3, python") {
		t.Fatalf("python detail missing: %q", lines[0])
	}
	if !strings.Contains(lines[2], "missing javac, java") {
		t.Fatalf("java detail missing: %q", lines[2])
	}
	if !strings.Contains(lines[3], "missing g++, clang++") {
		t.Fatalf("cpp detail missing: %q", lines[3])
	}
}
