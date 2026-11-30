package runner

import (
	"encoding/json"
	"fmt"
	"strings"

	"openleet/internal/model"
)

// Harness generates language-specific, multi-file test wrappers around user solutions.
type Harness struct{}

// NewHarness returns an initialized Harness generator.
func NewHarness() *Harness {
	return &Harness{}
}

// Generate creates the runnable harness files for the given language. The
// returned entry file is the file the executor runs or compiles first.
func (h *Harness) Generate(language string, problem *model.Problem, userCode string) (map[string]string, string, error) {
	if problem == nil {
		return nil, "", fmt.Errorf("problem is required")
	}
	switch strings.ToLower(strings.TrimSpace(language)) {
	case "python":
		return h.generatePython(problem, userCode)
	case "go":
		return h.generateGo(problem, userCode)
	case "java":
		return h.generateJava(problem, userCode)
	case "cpp", "c++":
		return h.generateCpp(problem, userCode)
	default:
		return nil, "", fmt.Errorf("unsupported language: %s", language)
	}
}

type harnessFixture struct {
	ID     string      `json:"id"`
	Input  interface{} `json:"input"`
	Hidden bool        `json:"is_hidden"`
}

func harnessFixtures(problem *model.Problem) []harnessFixture {
	fixtures := make([]harnessFixture, 0, len(problem.TestCases))
	for _, test := range problem.TestCases {
		fixtures = append(fixtures, harnessFixture{ID: test.ID, Input: test.Input, Hidden: test.IsHidden})
	}
	return fixtures
}

func fixturesJSON(problem *model.Problem) (string, error) {
	data, err := json.Marshal(harnessFixtures(problem))
	if err != nil {
		return "", fmt.Errorf("marshal fixtures: %w", err)
	}
	return string(data), nil
}

func normalizedName(value string) string {
	replacer := strings.NewReplacer("_", "", "-", "", " ", "")
	return strings.ToLower(replacer.Replace(strings.TrimSpace(value)))
}

func entrypointFunction(problem *model.Problem, language string) string {
	if problem.Entrypoints != nil {
		if entry, ok := problem.Entrypoints[language]; ok && entry != "" {
			if index := strings.LastIndexAny(entry, ".:"); index >= 0 {
				return entry[index+1:]
			}
			return entry
		}
	}
	if problem.Signature.Function != "" {
		return problem.Signature.Function
	}
	return problem.Slug
}

func problemDriver(problem *model.Problem) model.Driver {
	if problem.Driver == "" {
		return model.DriverFunction
	}
	return problem.Driver
}

// SourceFileName returns the conventional user source file name for a language.
func SourceFileName(language string) string {
	switch strings.ToLower(language) {
	case "python":
		return "solution.py"
	case "go":
		return "user.go"
	case "java":
		return "Solution.java"
	case "cpp", "c++":
		return "main.cpp"
	default:
		return "solution.txt"
	}
}
