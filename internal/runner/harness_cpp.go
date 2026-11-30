package runner

import (
	"fmt"

	"openleet/internal/model"
)

// generateCpp is reserved for the C++ typed harness follow-up. The detector and
// executor already understand compiler/run phases; this checkpoint deliberately
// fails closed instead of emitting a placeholder harness.
func (h *Harness) generateCpp(problem *model.Problem, userCode string) (map[string]string, string, error) {
	return nil, "", fmt.Errorf("C++ harness generation is not enabled in this checkpoint")
}
