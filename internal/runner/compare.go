package runner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"

	"openleet/internal/model"
)

// CompareResults applies the problem's closed comparison strategy.
func CompareResults(compare model.Compare, epsilon float64, actual, expected interface{}) bool {
	comparator := compare
	if comparator == "" {
		comparator = model.CompareExact
	}
	switch comparator {
	case model.CompareExact:
		return equalJSON(actual, expected)
	case model.CompareSet:
		a, aok := toList(actual)
		e, eok := toList(expected)
		if !aok || !eok {
			return false
		}
		return equalCanonicalSets(a, e, false)
	case model.CompareMultiset:
		a, aok := toList(actual)
		e, eok := toList(expected)
		if !aok || !eok {
			return false
		}
		return equalMultisets(a, e)
	case model.CompareNestedSet:
		return equalJSON(nestedCanonical(actual), nestedCanonical(expected))
	case model.CompareAccountSet:
		a, aok := toList(actual)
		e, eok := toList(expected)
		if !aok || !eok {
			return false
		}
		return equalAccountSets(a, e)
	case model.CompareEpsilon:
		if epsilon <= 0 {
			epsilon = 1e-9
		}
		return equalEpsilon(actual, expected, epsilon)
	default:
		return false
	}
}

func normalizeJSON(value interface{}) interface{} {
	data, err := json.Marshal(value)
	if err != nil {
		return value
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var normalized interface{}
	if err := decoder.Decode(&normalized); err != nil {
		return value
	}
	return normalized
}

func equalJSON(actual, expected interface{}) bool {
	return reflect.DeepEqual(normalizeJSON(actual), normalizeJSON(expected))
}

func toList(value interface{}) ([]interface{}, bool) {
	normalized := normalizeJSON(value)
	list, ok := normalized.([]interface{})
	return list, ok
}

func canonicalKey(value interface{}) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%#v", value)
	}
	return string(data)
}

func equalCanonicalSets(actual, expected []interface{}, nested bool) bool {
	if len(actual) != len(expected) {
		return false
	}
	makeKey := canonicalKey
	if nested {
		makeKey = func(value interface{}) string { return canonicalKey(nestedCanonical(value)) }
	}
	a := make(map[string]int, len(actual))
	e := make(map[string]int, len(expected))
	for _, value := range actual {
		a[makeKey(value)]++
	}
	for _, value := range expected {
		e[makeKey(value)]++
	}
	return reflect.DeepEqual(a, e)
}

func equalMultisets(actual, expected []interface{}) bool {
	if len(actual) != len(expected) {
		return false
	}
	a := make(map[string]int, len(actual))
	e := make(map[string]int, len(expected))
	for _, value := range actual {
		a[canonicalKey(value)]++
	}
	for _, value := range expected {
		e[canonicalKey(value)]++
	}
	return reflect.DeepEqual(a, e)
}

func nestedCanonical(value interface{}) interface{} {
	normalized := normalizeJSON(value)
	switch typed := normalized.(type) {
	case []interface{}:
		items := make([]interface{}, len(typed))
		for index, item := range typed {
			items[index] = nestedCanonical(item)
		}
		sort.SliceStable(items, func(i, j int) bool {
			return canonicalKey(items[i]) < canonicalKey(items[j])
		})
		return items
	default:
		return normalized
	}
}

func equalAccountSets(actual, expected []interface{}) bool {
	account := func(value interface{}) (string, bool) {
		items, ok := toList(value)
		if !ok || len(items) == 0 {
			return "", false
		}
		name, ok := items[0].(string)
		if !ok {
			return "", false
		}
		emails := make([]string, 0, len(items)-1)
		for _, item := range items[1:] {
			email, ok := item.(string)
			if !ok {
				return "", false
			}
			emails = append(emails, email)
		}
		sort.Strings(emails)
		return canonicalKey([]interface{}{name, emails}), true
	}
	if len(actual) != len(expected) {
		return false
	}
	a := make(map[string]bool, len(actual))
	e := make(map[string]bool, len(expected))
	for _, value := range actual {
		key, ok := account(value)
		if !ok {
			return false
		}
		a[key] = true
	}
	for _, value := range expected {
		key, ok := account(value)
		if !ok {
			return false
		}
		e[key] = true
	}
	return reflect.DeepEqual(a, e)
}

func equalEpsilon(actual, expected interface{}, epsilon float64) bool {
	a := normalizeJSON(actual)
	e := normalizeJSON(expected)
	switch left := a.(type) {
	case []interface{}:
		right, ok := e.([]interface{})
		if !ok || len(left) != len(right) {
			return false
		}
		for index := range left {
			if !equalEpsilon(left[index], right[index], epsilon) {
				return false
			}
		}
		return true
	case json.Number:
		right, ok := e.(json.Number)
		if !ok {
			return false
		}
		leftFloat, errLeft := left.Float64()
		rightFloat, errRight := right.Float64()
		if errLeft != nil || errRight != nil {
			return false
		}
		return math.Abs(leftFloat-rightFloat) <= epsilon
	default:
		return reflect.DeepEqual(a, e)
	}
}
