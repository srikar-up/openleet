package model

import "time"

// ExecutionStatus categorizes the outcome of a complete execution.
type ExecutionStatus string

const (
	StatusSuccess            ExecutionStatus = "success"
	StatusCompileError       ExecutionStatus = "compile_error"
	StatusRuntimeError       ExecutionStatus = "runtime_error"
	StatusTimeout            ExecutionStatus = "timeout"
	StatusCanceled           ExecutionStatus = "canceled"
	StatusRuntimeUnavailable ExecutionStatus = "runtime_unavailable"
	StatusInternalError      ExecutionStatus = "internal_error"
)

// TestResult represents the outcome of executing a single test case.
type TestResult struct {
	TestCaseID string        `json:"test_case_id"`
	Passed     bool          `json:"passed"`
	Actual     interface{}   `json:"actual"`
	Expected   interface{}   `json:"expected"`
	Error      string        `json:"error,omitempty"`
	Duration   time.Duration `json:"duration"`
	IsHidden   bool          `json:"is_hidden"`
}

// ExecutionResult represents the complete run output across all test cases.
type ExecutionResult struct {
	ProblemID   string          `json:"problem_id"`
	Language    string          `json:"language"`
	Code        string          `json:"code"`
	Results     []TestResult    `json:"results"`
	TotalTests  int             `json:"total_tests"`
	PassedTests int             `json:"passed_tests"`
	Duration    time.Duration   `json:"duration"`
	Timestamp   time.Time       `json:"timestamp"`
	StdErr      string          `json:"stderr,omitempty"`
	Status      ExecutionStatus `json:"status,omitempty"`
}

// IsSuccessful returns true only for a successful execution in which every test
// passed. Legacy results without a Status remain compatible.
func (r *ExecutionResult) IsSuccessful() bool {
	if r == nil {
		return false
	}
	if r.Status != "" && r.Status != StatusSuccess {
		return false
	}
	return r.TotalTests > 0 && r.PassedTests == r.TotalTests && r.StdErr == ""
}
