package runner

import (
	"testing"

	"openleet/internal/model"
)

func TestCompareResultsStrategies(t *testing.T) {
	cases := []struct {
		name     string
		compare  model.Compare
		actual   interface{}
		expected interface{}
		want     bool
	}{
		{"exact equal", model.CompareExact, []interface{}{1.0, 2.0}, []interface{}{1, 2}, true},
		{"exact different", model.CompareExact, []interface{}{1, 2}, []interface{}{2, 1}, false},
		{"set order", model.CompareSet, []interface{}{[]interface{}{1, 2}, []interface{}{3}}, []interface{}{[]interface{}{3}, []interface{}{1, 2}}, true},
		{"set mismatch", model.CompareSet, []interface{}{[]interface{}{1}}, []interface{}{[]interface{}{2}}, false},
		{"multiset", model.CompareMultiset, []interface{}{1, 1, 2}, []interface{}{1, 2, 1}, true},
		{"multiset cardinality", model.CompareMultiset, []interface{}{1, 1, 2}, []interface{}{1, 2, 2}, false},
		{"nested set", model.CompareNestedSet, []interface{}{[]interface{}{1, 2}, []interface{}{3}}, []interface{}{[]interface{}{3}, []interface{}{2, 1}}, true},
		{"accounts", model.CompareAccountSet, []interface{}{[]interface{}{"A", "b", "a"}}, []interface{}{[]interface{}{"A", "a", "b"}}, true},
		{"epsilon", model.CompareEpsilon, []interface{}{1.000001, 2.0}, []interface{}{1.0, 2.0}, true},
		{"epsilon outside", model.CompareEpsilon, []interface{}{1.1}, []interface{}{1.0}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got := CompareResults(test.compare, 1e-5, test.actual, test.expected)
			if got != test.want {
				t.Fatalf("CompareResults = %v, want %v", got, test.want)
			}
		})
	}
}

func TestNormalizeLanguageAliases(t *testing.T) {
	cases := map[string]string{
		"py": "python", "python3": "python", "golang": "go",
		"c++": "cpp", "cxx": "cpp", "javac": "java",
	}
	for input, want := range cases {
		if got := normalizeLanguage(input); got != want {
			t.Fatalf("normalizeLanguage(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestCanonicalTypeAliases(t *testing.T) {
	cases := map[string]string{
		"integer": "int", "boolean": "bool", "long": "int",
		"character": "char", "double": "double",
		"integer[]": "int[]", "list<integer>": "int[]",
		"list<list<string>>": "string[][]", "ListNode": "listnode",
	}
	for input, want := range cases {
		if got := canonicalType(input); got != want {
			t.Fatalf("canonicalType(%q) = %q, want %q", input, got, want)
		}
	}
}
