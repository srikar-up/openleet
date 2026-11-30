package storage

import (
	"sort"
	"testing"

	"openleet/internal/model"
)

var legacySlugs = map[string]string{
	"001": "two_sum",
	"002": "valid_parentheses",
	"003": "merge_two_sorted_lists",
	"004": "best_time_to_buy_and_sell_stock",
	"005": "binary_search",
	"006": "trapping_rain_water",
	"007": "fast_input_parsing",
	"008": "prime_sieve",
	"009": "climbing_stairs",
	"010": "edit_distance",
	"011": "maximum_subarray",
	"012": "rotate_array",
	"013": "reverse_linked_list",
	"014": "linked_list_cycle",
	"015": "number_of_islands",
	"016": "course_schedule",
	"017": "contains_duplicate",
}

var generatedSlugs = map[string]string{
	"018": "valid_palindrome",
	"019": "invert_binary_tree",
	"020": "valid_anagram",
	"021": "flood_fill",
	"022": "lowest_common_ancestor_of_a_binary_search_tree",
	"023": "insert_interval",
	"024": "01_matrix",
	"025": "k_closest_points_to_origin",
	"026": "balanced_binary_tree",
	"027": "implement_queue_using_stacks",
	"028": "first_bad_version",
	"029": "ransom_note",
	"030": "longest_substring_without_repeating_characters",
	"031": "3sum",
	"032": "binary_tree_level_order_traversal",
	"033": "clone_graph",
	"034": "evaluate_reverse_polish_notation",
	"035": "implement_trie_prefix_tree",
	"036": "coin_change",
	"037": "product_of_array_except_self",
	"038": "longest_palindrome",
	"039": "min_stack",
	"040": "validate_binary_search_tree",
	"041": "rotting_oranges",
	"042": "search_in_rotated_sorted_array",
	"043": "combination_sum",
	"044": "permutations",
	"045": "merge_intervals",
	"046": "lowest_common_ancestor_of_a_binary_tree",
	"047": "time_based_key_value_store",
	"048": "minimum_window_substring",
	"049": "serialize_and_deserialize_binary_tree",
	"050": "find_median_from_data_stream",
	"051": "majority_element",
	"052": "add_binary",
	"053": "diameter_of_binary_tree",
	"054": "middle_of_the_linked_list",
	"055": "accounts_merge",
	"056": "sort_colors",
	"057": "word_break",
	"058": "partition_equal_subset_sum",
	"059": "string_to_integer_atoi",
	"060": "spiral_matrix",
	"061": "subsets",
	"062": "binary_tree_right_side_view",
	"063": "longest_palindromic_substring",
	"064": "word_ladder",
	"065": "basic_calculator",
	"066": "maximum_profit_in_job_scheduling",
	"067": "merge_k_sorted_lists",
	"068": "largest_rectangle_in_histogram",
	"069": "maximum_depth_of_binary_tree",
	"070": "unique_paths",
	"071": "construct_binary_tree_from_preorder_and_inorder_traversal",
	"072": "container_with_most_water",
	"073": "letter_combinations_of_a_phone_number",
	"074": "word_search",
	"075": "find_all_anagrams_in_a_string",
	"076": "minimum_height_trees",
	"077": "task_scheduler",
	"078": "lru_cache",
	"079": "kth_smallest_element_in_a_bst",
}

// TestProblemAssetsComplete asserts the final 79-problem catalog shape.
func TestProblemAssetsComplete(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	problems, err := mgr.ListProblems()
	if err != nil {
		t.Fatalf("ListProblems: %v", err)
	}
	if len(problems) != 79 {
		t.Fatalf("expected 79 problems, got %d", len(problems))
	}

	grind, extras := 0, 0
	seenIDs := map[string]bool{}
	seenSlugs := map[string]bool{}
	for _, p := range problems {
		if seenIDs[p.ID] {
			t.Fatalf("duplicate problem ID %s", p.ID)
		}
		seenIDs[p.ID] = true
		if seenSlugs[p.Slug] {
			t.Fatalf("duplicate problem slug %s", p.Slug)
		}
		seenSlugs[p.Slug] = true
		switch p.Collection {
		case model.CollectionExtra:
			extras++
		case model.CollectionGrind75:
			grind++
		default:
			t.Fatalf("%s has unexpected collection %q", p.ID, p.Collection)
		}
	}
	if grind != 75 || extras != 4 {
		t.Fatalf("expected 75 Grind75 + 4 extras, got %d + %d", grind, extras)
	}

	for id := range legacySlugs {
		if !seenIDs[id] {
			t.Fatalf("legacy problem %s is missing", id)
		}
	}
	for id, slug := range generatedSlugs {
		if !seenIDs[id] {
			t.Fatalf("generated problem %s is missing", id)
		}
		if !seenSlugs[slug] {
			t.Fatalf("generated slug %s (%s) is missing", slug, id)
		}
	}

	// IDs 001-079 must all be present exactly once: 75 Grind75 plus four extras.
	numbers := make([]int, 0, len(problems))
	for id := range seenIDs {
		number, ok := model.ProblemIDNumber(id)
		if !ok {
			t.Fatalf("non-numeric problem ID %q", id)
		}
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)
	for index, number := range numbers {
		if number != index+1 {
			t.Fatalf("problem IDs are not exactly 1..79: index %d has %d", index, number)
		}
	}

	// Extras sort after every Grind75 problem.
	for index, p := range problems {
		isExtra := p.Collection == model.CollectionExtra
		if index < 75 && isExtra {
			t.Fatalf("extra %s sorted inside Grind75 at index %d", p.ID, index)
		}
		if index >= 75 && !isExtra {
			t.Fatalf("Grind75 %s sorted after extras at index %d", p.ID, index)
		}
	}
	last := map[string]bool{}
	for _, p := range problems[75:] {
		last[p.ID] = true
	}
	for _, id := range []string{"007", "008", "010", "012"} {
		if !last[id] {
			t.Fatalf("extra %s is not in the final four", id)
		}
	}

	for _, p := range problems {
		if p.Title == "" || p.Description == "" || len(p.Topics) == 0 {
			t.Fatalf("%s is missing statement content", p.ID)
		}
		if len(p.TestCases) == 0 {
			t.Fatalf("%s has no fixtures", p.ID)
		}
		if p.Templates["python"] == "" || p.Templates["go"] == "" {
			t.Fatalf("%s is missing python/go templates", p.ID)
		}
		if p.SchemaVersion == 0 {
			continue
		}
		if p.SchemaVersion != 2 {
			t.Fatalf("%s has schema_version %d", p.ID, p.SchemaVersion)
		}
		if p.Collection != model.CollectionGrind75 || p.SourceURL == "" {
			t.Fatalf("%s is missing generated collection/source metadata", p.ID)
		}
		if p.CategoryKey() == "" || len(p.Examples) == 0 || len(p.Constraints) == 0 {
			t.Fatalf("%s is missing examples/constraints/category", p.ID)
		}
		if len(p.Entrypoints) != 4 {
			t.Fatalf("%s has %d entrypoints, want 4", p.ID, len(p.Entrypoints))
		}
		for _, language := range []string{"python", "go", "java", "cpp"} {
			if p.Templates[language] == "" {
				t.Fatalf("%s is missing the %s template", p.ID, language)
			}
		}
		public, hidden := 0, 0
		for _, tc := range p.TestCases {
			if tc.IsHidden {
				hidden++
			} else {
				public++
			}
		}
		if public == 0 || hidden == 0 {
			t.Fatalf("%s needs public and hidden fixtures, got %d/%d", p.ID, public, hidden)
		}
		if p.Driver == "" || p.Compare == "" {
			t.Fatalf("%s is missing driver/compare", p.ID)
		}
		if p.Driver == model.DriverOperations || p.Driver == model.DriverTreeCodec {
			if p.Signature.ClassName == "" || len(p.Signature.Methods) == 0 {
				t.Fatalf("%s is missing class signature", p.ID)
			}
		} else if p.Signature.Function == "" {
			t.Fatalf("%s is missing function signature", p.ID)
		}
	}

	course := findProblem(problems, "016")
	if course == nil {
		t.Fatal("016 course_schedule is missing")
	}
	fixtures := course.TestCases
	if len(fixtures) == 0 {
		t.Fatal("016 has no fixtures")
	}
	prerequisites, ok := fixtures[0].Input.(map[string]interface{})["prerequisites"].([]interface{})
	if !ok || len(prerequisites) != 1 {
		t.Fatalf("016 first fixture prerequisites must be [[1,0]], got %#v", fixtures[0].Input)
	}
	first, ok := prerequisites[0].([]interface{})
	if !ok || len(first) != 2 || first[0] != float64(1) || first[1] != float64(0) {
		t.Fatalf("016 first fixture prerequisites must be [[1,0]], got %#v", prerequisites)
	}
}

func findProblem(problems []*model.Problem, id string) *model.Problem {
	for _, p := range problems {
		if p.ID == id {
			return p
		}
	}
	return nil
}
