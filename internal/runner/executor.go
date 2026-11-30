package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"openleet/internal/model"
)

const sentinelPrefix = "__OPENLEET_RESULT__"

const maxPhaseOutput = 512 * 1024

// Executor manages sandboxed execution of user solutions against test fixtures.
type Executor struct {
	mu       sync.RWMutex
	detector *Detector
	timeout  time.Duration
}

// NewExecutor constructs an Executor with runtime detector and timeout boundary.
func NewExecutor(detector *Detector, timeout time.Duration) *Executor {
	if detector == nil {
		detector = NewDetector()
	}
	if timeout <= 0 {
		timeout = DefaultTimeout()
	}
	return &Executor{detector: detector, timeout: timeout}
}

// SetTimeout updates the per-execution wall-clock limit for future runs.
func (e *Executor) SetTimeout(timeout time.Duration) {
	if e == nil {
		return
	}
	if timeout <= 0 {
		timeout = DefaultTimeout()
	}
	e.mu.Lock()
	e.timeout = timeout
	e.mu.Unlock()
}

// SetDetector swaps the runtime detector for future executions.
func (e *Executor) SetDetector(detector *Detector) {
	if e == nil || detector == nil {
		return
	}
	e.mu.Lock()
	e.detector = detector
	e.mu.Unlock()
}

func (e *Executor) runtimeSnapshot() (*Detector, time.Duration) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	detector := e.detector
	timeout := e.timeout
	if detector == nil {
		detector = NewDetector()
	}
	if timeout <= 0 {
		timeout = DefaultTimeout()
	}
	return detector, timeout
}

// ExecuteCustomCase runs a single user-authored fixture.
func (e *Executor) ExecuteCustomCase(ctx context.Context, problem *model.Problem, language, userCode string, input, expected interface{}) *model.ExecutionResult {
	if problem == nil {
		return &model.ExecutionResult{
			Language:  language,
			Code:      userCode,
			Timestamp: time.Now(),
			Status:    model.StatusInternalError,
			StdErr:    "no problem selected",
		}
	}
	custom := *problem
	custom.TestCases = []model.TestCase{{ID: "custom", Input: input, Expected: expected}}
	return e.Execute(ctx, &custom, language, userCode)
}

// Execute wraps userCode with test fixtures, compiles it if needed, runs it in a
// sandboxed process group, and applies model.Compare to each sentinel result.
func (e *Executor) Execute(ctx context.Context, problem *model.Problem, language, userCode string) *model.ExecutionResult {
	result := &model.ExecutionResult{
		ProblemID: problem.ID,
		Language:  language,
		Code:      userCode,
		Timestamp: time.Now(),
		Results:   make([]model.TestResult, 0),
		Status:    model.StatusInternalError,
	}
	if problem == nil {
		result.StdErr = "no problem selected"
		return result
	}

	detector, timeout := e.runtimeSnapshot()
	rt := detector.Detect(language)
	if !rt.Available {
		result.Status = model.StatusRuntimeUnavailable
		if len(rt.Missing) > 0 {
			result.StdErr = fmt.Sprintf("Runtime not available: missing %s for %s.", strings.Join(rt.Missing, ", "), normalizeLanguage(language))
		} else {
			result.StdErr = fmt.Sprintf("Runtime not available: '%s' is not installed or not in PATH.", language)
		}
		return result
	}

	harness := NewHarness()
	files, entryFile, err := harness.Generate(language, problem, userCode)
	if err != nil {
		result.Status = model.StatusInternalError
		result.StdErr = fmt.Sprintf("Harness generation error: %v", err)
		return result
	}

	tmpDir, err := os.MkdirTemp("", "openleet-run-*")
	if err != nil {
		result.Status = model.StatusInternalError
		result.StdErr = fmt.Sprintf("Failed to initialize sandbox directory: %v", err)
		return result
	}
	defer cleanupSandbox(tmpDir)

	for name, content := range files {
		target := filepath.Join(tmpDir, name)
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			result.Status = model.StatusInternalError
			result.StdErr = fmt.Sprintf("Failed to prepare sandbox: %v", err)
			return result
		}
		if err := os.WriteFile(target, []byte(content), 0600); err != nil {
			result.Status = model.StatusInternalError
			result.StdErr = fmt.Sprintf("Failed to write sandbox file %s: %v", name, err)
			return result
		}
	}

	started := time.Now()
	overall, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	compileCmd, runCmd := buildPhaseCommands(language, rt, tmpDir, entryFile)
	if compileCmd != nil {
		stdout, stderr, phase := runPhase(overall, compileCmd)
		_ = stdout
		if phase == phaseCanceled {
			result.Status = model.StatusCanceled
			result.Duration = time.Since(started)
			result.StdErr = "Execution canceled."
			return result
		}
		if phase == phaseTimeout {
			result.Status = model.StatusTimeout
			result.Duration = time.Since(started)
			result.StdErr = fmt.Sprintf("Time Limit Exceeded: compilation did not finish within %.1f seconds.", timeout.Seconds())
			return result
		}
		if phase == phaseError {
			result.Status = model.StatusCompileError
			result.Duration = time.Since(started)
			result.StdErr = sanitizeOutput(stderr, tmpDir)
			if strings.TrimSpace(result.StdErr) == "" {
				result.StdErr = "Compilation failed."
			}
			return result
		}
	}

	stdout, stderr, phase := runPhase(overall, runCmd)
	result.Duration = time.Since(started)
	switch phase {
	case phaseCanceled:
		result.Status = model.StatusCanceled
		result.StdErr = "Execution canceled."
		return result
	case phaseTimeout:
		result.Status = model.StatusTimeout
		result.StdErr = fmt.Sprintf("Time Limit Exceeded: Execution timed out after %.1f seconds.", timeout.Seconds())
		return result
	case phaseError:
		result.Status = model.StatusRuntimeError
		result.StdErr = sanitizeOutput(stderr, tmpDir)
		if strings.TrimSpace(result.StdErr) == "" {
			result.StdErr = sanitizeOutput(string(stdout), tmpDir)
		}
		return result
	}

	harnessCases, parseErr := parseSentinelOutput(stdout)
	if parseErr != nil {
		result.Status = model.StatusInternalError
		result.StdErr = "Failed to parse runner output: " + sanitizeOutput(parseErr.Error(), tmpDir)
		return result
	}
	if len(harnessCases) == 0 {
		result.Status = model.StatusInternalError
		result.StdErr = "Runner produced no test results."
		if strings.TrimSpace(stderr) != "" {
			result.StdErr += "\n" + sanitizeOutput(stderr, tmpDir)
		}
		return result
	}

	expectedByID := make(map[string]model.TestCase, len(problem.TestCases))
	for _, test := range problem.TestCases {
		expectedByID[test.ID] = test
	}
	for _, hc := range harnessCases {
		test, known := expectedByID[hc.TestCaseID]
		actual := normalizeJSON(hc.Actual)
		expected := normalizeJSON(test.Expected)
		passed := known && hc.Error == "" && CompareResults(problem.Compare, problem.Epsilon, actual, expected)
		result.Results = append(result.Results, model.TestResult{
			TestCaseID: hc.TestCaseID,
			Passed:     passed,
			Actual:     actual,
			Expected:   expected,
			Error:      sanitizeOutput(hc.Error, tmpDir),
			Duration:   time.Duration(hc.DurationMs * float64(time.Millisecond)),
			IsHidden:   hc.IsHidden || test.IsHidden,
		})
		if passed {
			result.PassedTests++
		}
	}
	result.TotalTests = len(result.Results)
	result.Status = model.StatusSuccess
	_ = entryFile
	return result
}

type phaseResult int

const (
	phaseSuccess phaseResult = iota
	phaseError
	phaseTimeout
	phaseCanceled
)

func runPhase(ctx context.Context, cmd *exec.Cmd) ([]byte, string, phaseResult) {
	if cmd == nil {
		return nil, "no command", phaseError
	}
	stdout := &limitedBuffer{limit: maxPhaseOutput}
	stderr := &limitedBuffer{limit: maxPhaseOutput}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		return stdout.Bytes(), err.Error(), phaseError
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case waitErr := <-done:
		if waitErr != nil {
			return stdout.Bytes(), stderr.String(), phaseError
		}
		return stdout.Bytes(), stderr.String(), phaseSuccess
	case <-ctx.Done():
		_ = terminateProcessTree(cmd.Process.Pid)
		<-done
		if ctx.Err() == context.Canceled {
			return stdout.Bytes(), stderr.String(), phaseCanceled
		}
		return stdout.Bytes(), stderr.String(), phaseTimeout
	}
}

func buildPhaseCommands(language string, rt Runtime, tmpDir, entryFile string) (*exec.Cmd, *exec.Cmd) {
	lang := normalizeLanguage(language)
	switch lang {
	case "python":
		run := exec.Command(rt.ExecPath, filepath.Join(tmpDir, entryFile))
		run.Dir = tmpDir
		run.Env = append(os.Environ(), "PYTHONPATH="+tmpDir)
		return nil, run
	case "go":
		compile := exec.Command(rt.ExecPath, "build", "-o", goBinaryName(), ".")
		compile.Dir = tmpDir
		run := exec.Command(filepath.Join(tmpDir, goBinaryName()))
		run.Dir = tmpDir
		return compile, run
	case "java":
		compile := exec.Command(rt.ExecPath, "--release", "8", "Main.java", "Solution.java")
		compile.Dir = tmpDir
		run := exec.Command(rt.LauncherPath, "-cp", tmpDir, "Main")
		run.Dir = tmpDir
		return compile, run
	case "cpp":
		binary := "solver"
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		compile := exec.Command(rt.ExecPath, "-std=c++17", "-O2", entryFile, "-o", binary)
		compile.Dir = tmpDir
		run := exec.Command(filepath.Join(tmpDir, binary))
		run.Dir = tmpDir
		return compile, run
	default:
		run := exec.Command(rt.ExecPath, filepath.Join(tmpDir, entryFile))
		run.Dir = tmpDir
		return nil, run
	}
}

func goBinaryName() string {
	if runtime.GOOS == "windows" {
		return "openleet-app.exe"
	}
	return "openleet-app"
}

type harnessResult struct {
	TestCaseID string      `json:"test_case_id"`
	Actual     interface{} `json:"actual"`
	Error      string      `json:"error,omitempty"`
	DurationMs float64     `json:"duration_ms"`
	IsHidden   bool        `json:"is_hidden"`
}

func parseSentinelOutput(data []byte) ([]harnessResult, error) {
	var results []harnessResult
	for _, line := range strings.Split(string(data), "\n") {
		index := strings.Index(line, sentinelPrefix)
		if index < 0 {
			continue
		}
		payload := strings.TrimSpace(line[index+len(sentinelPrefix):])
		if payload == "" {
			continue
		}
		decoder := json.NewDecoder(strings.NewReader(payload))
		decoder.UseNumber()
		var row harnessResult
		if err := decoder.Decode(&row); err != nil {
			return nil, fmt.Errorf("invalid sentinel payload: %w", err)
		}
		results = append(results, row)
	}
	return results, nil
}

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	original := len(p)
	remaining := b.limit - b.buffer.Len()
	if remaining <= 0 {
		return original, nil
	}
	if len(p) > remaining {
		p = p[:remaining]
	}
	_, _ = b.buffer.Write(p)
	return original, nil
}

func (b *limitedBuffer) Bytes() []byte  { return b.buffer.Bytes() }
func (b *limitedBuffer) String() string { return b.buffer.String() }

func sanitizeOutput(text, tmpDir string) string {
	if text == "" {
		return text
	}
	text = strings.ReplaceAll(text, tmpDir+string(os.PathSeparator), "")
	text = strings.ReplaceAll(text, tmpDir, "")
	return strings.TrimSpace(text)
}

// cleanupSandbox retries removal because Windows can briefly keep a just-killed
// child's handles open after the parent exits.
func cleanupSandbox(path string) {
	for attempt := 0; attempt < 20; attempt++ {
		if err := os.RemoveAll(path); err == nil {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}
