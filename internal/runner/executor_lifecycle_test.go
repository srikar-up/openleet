package runner

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"openleet/internal/model"
)

func pythonAddProblem() *model.Problem {
	return typedProblem("add", []model.Parameter{intParam("a"), intParam("b")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"a": 1, "b": 2}, Expected: 3},
	})
}

func assertSandboxCleaned(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "openleet-run-") {
			t.Fatalf("sandbox leaked: %s", entry.Name())
		}
	}
}

func TestExecutorTimeoutAndCancelAreDistinct(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("python") {
		t.Skip("python not available")
	}
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	t.Setenv("TMPDIR", temp)

	e := NewExecutor(d, 400*time.Millisecond)
	problem := pythonAddProblem()
	code := "class Solution:\n    def add(self, a, b):\n        while True:\n            pass\n"
	result := e.Execute(context.Background(), problem, "python", code)
	if result.Status != model.StatusTimeout {
		t.Fatalf("infinite loop status = %s, want timeout", result.Status)
	}
	if !strings.Contains(result.StdErr, "Time Limit Exceeded") {
		t.Fatalf("timeout message missing: %q", result.StdErr)
	}
	assertSandboxCleaned(t, temp)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result = e.Execute(ctx, problem, "python", code)
	if result.Status != model.StatusCanceled {
		t.Fatalf("canceled context status = %s, want canceled", result.Status)
	}
	if strings.Contains(result.StdErr, "Time Limit Exceeded") {
		t.Fatalf("canceled execution must not report a timeout: %q", result.StdErr)
	}
	assertSandboxCleaned(t, temp)
}

func TestExecutorCompilePhaseTimeout(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	t.Setenv("TMPDIR", temp)
	e := NewExecutor(d, 20*time.Millisecond)
	problem := typedProblem("add", []model.Parameter{intParam("a"), intParam("b")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"a": 1, "b": 2}, Expected: 3},
	})
	result := e.Execute(context.Background(), problem, "go", "package main\n\nfunc add(a, b int) int { return a + b }\n")
	if result.Status != model.StatusTimeout {
		t.Fatalf("compile timeout status = %s, want timeout (stderr=%q)", result.Status, result.StdErr)
	}
	assertSandboxCleaned(t, temp)
}

func TestExecutorTempCleanupForSuccessCompileRuntime(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("python") || !d.IsAvailable("go") {
		t.Skip("python and go are required")
	}
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	t.Setenv("TMPDIR", temp)
	e := NewExecutor(d, 10*time.Second)
	problem := pythonAddProblem()

	success := "class Solution:\n    def add(self, a, b):\n        return a + b\n"
	result := e.Execute(context.Background(), problem, "python", success)
	if result.Status != model.StatusSuccess {
		t.Fatalf("success status = %s: %s", result.Status, result.StdErr)
	}
	assertSandboxCleaned(t, temp)

	compileCode := "package main\n\nfunc add(a, b int) int { return a + b \n"
	result = e.Execute(context.Background(), problem, "go", compileCode)
	if result.Status != model.StatusCompileError {
		t.Fatalf("compile error status = %s", result.Status)
	}
	assertSandboxCleaned(t, temp)

	runtimeCode := "raise SystemExit(3)\nclass Solution:\n    def add(self, a, b):\n        return a + b\n"
	result = e.Execute(context.Background(), problem, "python", runtimeCode)
	if result.Status != model.StatusRuntimeError {
		t.Fatalf("runtime error status = %s (stderr=%q)", result.Status, result.StdErr)
	}
	assertSandboxCleaned(t, temp)
}

func TestExecutorJavaWarningsDoNotFailSuccessfulExecution(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java not available")
	}
	e := NewExecutor(d, 20*time.Second)
	problem := typedProblem("add", []model.Parameter{intParam("a"), intParam("b")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"a": 1, "b": 2}, Expected: 3},
	})
	result := e.Execute(context.Background(), problem, "java", "class Solution { public int add(int a, int b) { return a + b; } }\n")
	if result.Status != model.StatusSuccess {
		t.Fatalf("javac warnings must not fail execution: %s %s", result.Status, result.StdErr)
	}
	if !result.IsSuccessful() {
		t.Fatalf("expected successful result: %+v", result)
	}
}

func TestParseSentinelIgnoresNoise(t *testing.T) {
	output := strings.Join([]string{
		"user stdout before",
		`__OPENLEET_RESULT__{"test_case_id":"tc1","actual":3,"duration_ms":1.5,"is_hidden":false}`,
		"unrelated [brackets]",
		`__OPENLEET_RESULT__{"test_case_id":"tc2","actual":[1,2],"error":"","duration_ms":2,"is_hidden":true}`,
	}, "\n")
	results, err := parseSentinelOutput([]byte(output))
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results[0].TestCaseID != "tc1" || results[1].TestCaseID != "tc2" {
		t.Fatalf("unexpected sentinel parse: %+v", results)
	}
	if _, err := parseSentinelOutput([]byte("__OPENLEET_RESULT__{bad json}\n")); err == nil {
		t.Fatal("expected malformed sentinel to fail")
	}
}

func TestLimitedBufferBoundsOutput(t *testing.T) {
	buffer := &limitedBuffer{limit: 4}
	data := []byte("0123456789")
	if n, err := buffer.Write(data); err != nil || n != len(data) {
		t.Fatalf("Write = %d, %v", n, err)
	}
	if got := buffer.String(); got != "0123" {
		t.Fatalf("buffer = %q, want capped prefix", got)
	}
}

func TestExecutorCustomCaseTempLayoutUsesPrivateFiles(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("python") {
		t.Skip("python not available")
	}
	temp := t.TempDir()
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	t.Setenv("TMPDIR", temp)
	e := NewExecutor(d, 5*time.Second)
	problem := pythonAddProblem()
	result := e.ExecuteCustomCase(context.Background(), problem, "python", "class Solution:\n    def add(self, a, b):\n        return a + b\n", map[string]interface{}{"a": 4, "b": 5}, 9)
	if !result.IsSuccessful() {
		t.Fatalf("custom case failed: %+v", result)
	}
	assertSandboxCleaned(t, temp)
}
