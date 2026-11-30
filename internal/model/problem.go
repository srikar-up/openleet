package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Difficulty represents the problem difficulty level.
type Difficulty string

const (
	DifficultyEasy   Difficulty = "Easy"
	DifficultyMedium Difficulty = "Medium"
	DifficultyHard   Difficulty = "Hard"
)

// Collection represents the problem collection rail.
type Collection string

const (
	CollectionGrind75 Collection = "grind75"
	CollectionExtra   Collection = "extra"
)

// Driver represents the execution harness driver for the problem.
type Driver string

const (
	DriverFunction        Driver = "function"
	DriverOperations      Driver = "operations"
	DriverLinkedListCycle Driver = "linked_list_cycle"
	DriverTreeLCA         Driver = "tree_lca"
	DriverGraphClone      Driver = "graph_clone"
	DriverTreeCodec       Driver = "tree_codec"
	DriverBadVersion      Driver = "bad_version"
)

// Compare represents the evaluation comparison strategy.
type Compare string

const (
	CompareExact      Compare = "exact"
	CompareSet        Compare = "set"
	CompareMultiset   Compare = "multiset"
	CompareNestedSet  Compare = "nested_set"
	CompareAccountSet Compare = "account_set"
	CompareEpsilon    Compare = "epsilon"
)

// Parameter represents a typed parameter in a problem signature.
type Parameter struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Method represents a method in an operations driver signature.
type Method struct {
	Name       string      `json:"name"`
	Parameters []Parameter `json:"parameters,omitempty"`
	Returns    string      `json:"returns,omitempty"`
}

// Signature specifies the callable signature of the user solution.
type Signature struct {
	Function     string      `json:"function,omitempty"`
	ClassName    string      `json:"class_name,omitempty"`
	Parameters   []Parameter `json:"parameters,omitempty"`
	Returns      string      `json:"returns,omitempty"`
	Methods      []Method    `json:"methods,omitempty"`
	OutputParams []string    `json:"output_params,omitempty"`
}

// Example represents a problem example statement.
type Example struct {
	Input       string `json:"input,omitempty"`
	Output      string `json:"output,omitempty"`
	Explanation string `json:"explanation,omitempty"`
}

// TestCase represents a single test fixture for an algorithm problem.
type TestCase struct {
	ID       string      `json:"id"`
	Input    interface{} `json:"input"`
	Expected interface{} `json:"expected"`
	IsHidden bool        `json:"is_hidden"`
}

// Problem represents a DSA problem with metadata, test fixtures, and starter templates.
type Problem struct {
	ID             string                `json:"id"`
	Slug           string                `json:"slug"`
	Title          string                `json:"title"`
	Category       string                `json:"category"`
	Difficulty     Difficulty            `json:"difficulty"`
	Description    string                `json:"description"`
	Topics         []string              `json:"topics"`
	Companies      []string              `json:"companies"`
	TestCases      []TestCase            `json:"test_cases"`
	ScaleTestCases map[string][]TestCase `json:"scale_test_cases,omitempty"`
	Templates      map[string]string     `json:"templates"`
	AcceptanceRate float64               `json:"acceptance_rate"`
	CreatedAt      time.Time             `json:"created_at"`

	// Schema v2 additions
	SchemaVersion int               `json:"schema_version,omitempty"`
	Collection    Collection        `json:"collection,omitempty"`
	SourceURL     string            `json:"source_url,omitempty"`
	Examples      []Example         `json:"examples,omitempty"`
	Constraints   []string          `json:"constraints,omitempty"`
	Entrypoints   map[string]string `json:"entrypoints,omitempty"`
	Driver        Driver            `json:"driver,omitempty"`
	Compare       Compare           `json:"compare,omitempty"`
	Signature     Signature         `json:"signature,omitempty"`
	Epsilon       float64           `json:"epsilon,omitempty"`
}

// CategoryKey returns the normalized roadmap bucket for the problem. Problems
// written before the category field existed belong to the DSA roadmap.
func (p *Problem) CategoryKey() string {
	if p == nil {
		return ""
	}
	return NormalizeCategory(p.Category)
}

// NormalizeCategory lowercases a category label and strips separators so
// "LINK LIST", "link_list" and "linked-list" all compare equal.
func NormalizeCategory(value string) string {
	if value == "" {
		return "dsa"
	}
	cleaned := strings.ToLower(strings.TrimSpace(value))
	cleaned = strings.NewReplacer(" ", "", "-", "", "_", "").Replace(cleaned)
	if cleaned == "" {
		return "dsa"
	}
	return cleaned
}

// GetVisibleTestCases returns non-hidden test fixtures.
func (p *Problem) GetVisibleTestCases() []TestCase {
	var visible []TestCase
	for _, tc := range p.TestCases {
		if !tc.IsHidden {
			visible = append(visible, tc)
		}
	}
	return visible
}

// IsLegacyExtraID returns true if the problem ID corresponds to one of the
// four original extra non-Grind75 problems: 007, 008, 010, 012.
func IsLegacyExtraID(id string) bool {
	norm := strings.TrimLeft(strings.TrimSpace(id), "0")
	switch norm {
	case "7", "8", "10", "12":
		return true
	default:
		return false
	}
}

// Normalize ensures zero-value schema v1 fields are defaulted safely without
// rejecting legacy problems. Legacy collection defaults assign 007, 008, 010, 012
// to extra and all other legacy IDs to grind75. It does not infer collection
// from category.
func (p *Problem) Normalize() {
	if p == nil {
		return
	}
	if p.Category == "" {
		p.Category = "dsa"
	}
	if p.Driver == "" {
		p.Driver = DriverFunction
	}
	if p.Compare == "" {
		p.Compare = CompareExact
	}
	if p.Collection == "" {
		if IsLegacyExtraID(p.ID) {
			p.Collection = CollectionExtra
		} else {
			p.Collection = CollectionGrind75
		}
	}
}

// Validate checks problem consistency. Schema version 1 is the canonical
// generated format and receives strict validation: required identity/content,
// closed enums, all four template keys (python, go, java, cpp), public and
// hidden test fixtures, examples, constraints, and typed signature metadata.
// Problems without a schema_version are legacy seeds (version 0) and receive
// minimal validation so existing user-authored problems keep loading.
func (p *Problem) Validate() error {
	if p == nil {
		return fmt.Errorf("problem is nil")
	}
	if strings.TrimSpace(p.ID) == "" {
		return fmt.Errorf("id is required")
	}
	if strings.TrimSpace(p.Slug) == "" {
		return fmt.Errorf("slug is required")
	}
	if strings.TrimSpace(p.Title) == "" {
		return fmt.Errorf("title is required")
	}
	switch p.Difficulty {
	case DifficultyEasy, DifficultyMedium, DifficultyHard:
	default:
		return fmt.Errorf("invalid difficulty: %q", p.Difficulty)
	}
	if len(p.TestCases) == 0 {
		return fmt.Errorf("test_cases must not be empty")
	}

	// Version 0 problems are legacy seeds and are accepted without strict
	// requirements.
	if p.SchemaVersion < 1 {
		return nil
	}

	// Canonical v1 strict validation:
	switch p.CategoryKey() {
	case "dsa", "cp", "dp", "array", "linklist", "graph":
	default:
		return fmt.Errorf("invalid category: %q", p.Category)
	}
	if strings.TrimSpace(p.Description) == "" {
		return fmt.Errorf("description is required for schema version 1")
	}
	if strings.TrimSpace(p.SourceURL) == "" {
		return fmt.Errorf("source_url is required for schema version 1")
	}
	if len(p.Examples) == 0 {
		return fmt.Errorf("examples must not be empty for schema version 1")
	}
	if len(p.Constraints) == 0 {
		return fmt.Errorf("constraints must not be empty for schema version 1")
	}

	switch p.Collection {
	case CollectionGrind75, CollectionExtra:
	default:
		return fmt.Errorf("invalid collection: %q", p.Collection)
	}

	switch p.Driver {
	case DriverFunction, DriverOperations, DriverLinkedListCycle, DriverTreeLCA, DriverGraphClone, DriverTreeCodec, DriverBadVersion:
	default:
		return fmt.Errorf("invalid driver: %q", p.Driver)
	}

	switch p.Compare {
	case CompareExact, CompareSet, CompareMultiset, CompareNestedSet, CompareAccountSet, CompareEpsilon:
	default:
		return fmt.Errorf("invalid compare: %q", p.Compare)
	}

	if p.Compare == CompareEpsilon && p.Epsilon <= 0 {
		return fmt.Errorf("epsilon must be positive when compare is epsilon")
	}

	// All four starter templates must be present and non-empty.
	if p.Templates == nil {
		return fmt.Errorf("templates map is required")
	}
	for _, lang := range []string{"python", "go", "java", "cpp"} {
		tmpl, ok := p.Templates[lang]
		if !ok || strings.TrimSpace(tmpl) == "" {
			return fmt.Errorf("missing or empty template for %q", lang)
		}
	}

	// Public + hidden test fixtures must both be present.
	hasPublic := false
	hasHidden := false
	for _, tc := range p.TestCases {
		if tc.IsHidden {
			hasHidden = true
		} else {
			hasPublic = true
		}
	}
	if !hasPublic {
		return fmt.Errorf("v2 problem must include at least one public test case")
	}
	if !hasHidden {
		return fmt.Errorf("v2 problem must include at least one hidden test case")
	}

	// Entrypoints / signature as applicable
	if p.Driver == DriverOperations {
		if strings.TrimSpace(p.Signature.ClassName) == "" && len(p.Signature.Methods) == 0 {
			return fmt.Errorf("operations driver requires signature class_name or methods")
		}
	} else {
		if strings.TrimSpace(p.Signature.Function) == "" && len(p.Entrypoints) == 0 {
			return fmt.Errorf("driver %q requires signature function or entrypoints", p.Driver)
		}
	}

	return nil
}

// LessProblem orders Grind75 problems first, Extra problems second,
// numeric ID within collection, and slug as a tiebreak.
func LessProblem(a, b *Problem) bool {
	if a == nil && b == nil {
		return false
	}
	if a == nil {
		return false
	}
	if b == nil {
		return true
	}

	colRank := func(c Collection) int {
		switch c {
		case CollectionGrind75:
			return 0
		case CollectionExtra:
			return 1
		default:
			return 2
		}
	}

	getCol := func(p *Problem) Collection {
		if p.Collection != "" {
			return p.Collection
		}
		if IsLegacyExtraID(p.ID) {
			return CollectionExtra
		}
		return CollectionGrind75
	}

	aRank := colRank(getCol(a))
	bRank := colRank(getCol(b))
	if aRank != bRank {
		return aRank < bRank
	}

	aNum, aIsNum := parseProblemIDNum(a.ID)
	bNum, bIsNum := parseProblemIDNum(b.ID)
	if aIsNum && bIsNum {
		if aNum != bNum {
			return aNum < bNum
		}
	} else if aIsNum != bIsNum {
		return aIsNum
	} else if a.ID != b.ID {
		return a.ID < b.ID
	}

	if a.Slug != b.Slug {
		return a.Slug < b.Slug
	}
	return a.ID < b.ID
}

func parseProblemIDNum(id string) (int, bool) {
	trimmed := strings.TrimSpace(id)
	n, err := strconv.Atoi(trimmed)
	if err == nil {
		return n, true
	}
	return 0, false
}

// ProblemIDNumber parses a padded or unpadded numeric problem ID. The boolean is
// false for non-numeric IDs.
func ProblemIDNumber(id string) (int, bool) {
	return parseProblemIDNum(id)
}
