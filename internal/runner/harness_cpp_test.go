package runner

import (
	"strings"
	"testing"

	"openleet/internal/model"
)

func cppProblem(driver model.Driver, signature model.Signature, cases []model.TestCase) *model.Problem {
	return &model.Problem{ID: "cpp", Slug: "cpp", Driver: driver, Compare: model.CompareExact, Signature: signature, TestCases: cases}
}

func TestCppGoldenScalarStringArrayNested(t *testing.T) {
	problem := cppProblem(model.DriverFunction, model.Signature{
		Function: "mix",
		Parameters: []model.Parameter{
			{Name: "a", Type: "integer"},
			{Name: "s", Type: "string"},
			{Name: "values", Type: "integer[]"},
			{Name: "matrix", Type: "integer[][]"},
		},
		Returns: "integer",
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{
		"a": 2, "s": "a\"b\\c\n", "values": []int{1, 2}, "matrix": [][]int{{3, 4}},
	}, Expected: 2}})
	files, entry, err := NewHarness().Generate("cpp", problem, "class Solution { public: int mix(int a, std::string s, std::vector<int> v, std::vector<std::vector<int>> m) { return a; } };")
	if err != nil {
		t.Fatal(err)
	}
	source := files[entry]
	for _, want := range []string{
		"std::vector<int>{1, 2}",
		"std::vector<std::vector<int>>{std::vector<int>{3, 4}}",
		`"a\"b\\c\n"`,
		"static CaseResult runCase0()",
		"__OPENLEET_RESULT__",
		"std::chrono::steady_clock",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("generated C++ missing %q:\n%s", want, source)
		}
	}
}

func TestCppGoldenOperations(t *testing.T) {
	problem := cppProblem(model.DriverOperations, model.Signature{
		ClassName:  "LRUCache",
		Parameters: []model.Parameter{intParam("capacity")},
		Methods: []model.Method{
			{Name: "get", Parameters: []model.Parameter{intParam("key")}, Returns: "integer"},
			{Name: "put", Parameters: []model.Parameter{intParam("key"), intParam("value")}, Returns: "void"},
		},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{
		"operations": []interface{}{"LRUCache", "put", "get"},
		"arguments":  []interface{}{[]interface{}{2}, []interface{}{1, 5}, []interface{}{1}},
	}, Expected: []interface{}{nil, nil, 5}}})
	files, _, err := NewHarness().Generate("cpp", problem, "class LRUCache { public: LRUCache(int c) {} int get(int k) { return 0; } void put(int k, int v) {} };")
	if err != nil {
		t.Fatal(err)
	}
	source := files["main.cpp"]
	for _, want := range []string{
		"LRUCache obj(2)",
		`outputs.push_back("null")`,
		"jsonValue(obj.get(1))",
		"obj.put(1, 5)",
		"joinValues(outputs)",
	} {
		if !strings.Contains(source, want) {
			t.Fatalf("generated C++ operations missing %q", want)
		}
	}
}

func TestCppGoldenInPlaceOutputParam(t *testing.T) {
	problem := cppProblem(model.DriverFunction, model.Signature{
		Function:     "sortColors",
		Parameters:   []model.Parameter{{Name: "nums", Type: "integer[]"}},
		Returns:      "void",
		OutputParams: []string{"nums"},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"nums": []int{2, 0, 1}}, Expected: []int{0, 1, 2}}})
	files, _, err := NewHarness().Generate("cpp", problem, "class Solution { public: void sortColors(std::vector<int>& nums) {} };")
	if err != nil {
		t.Fatal(err)
	}
	source := files["main.cpp"]
	if !strings.Contains(source, "Solution().sortColors(arg0)") || !strings.Contains(source, "jsonValue(arg0)") {
		t.Fatalf("in-place output generation missing:\n%s", source)
	}
}

func TestCppGoldenTreeListGraphCodecBadVersion(t *testing.T) {
	treeProblem := cppProblem(model.DriverTreeLCA, model.Signature{
		Function: "lowestCommonAncestor", Returns: "treenode",
		Parameters: []model.Parameter{{Name: "root", Type: "treenode"}, intParam("p"), intParam("q")},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{1, 2, 3}, "p": 2, "q": 3}, Expected: 1}})
	files, _, err := NewHarness().Generate("cpp", treeProblem, "class Solution { public: TreeNode* lowestCommonAncestor(TreeNode* r, int p, int q) { return r; } };")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(files["main.cpp"], "makeTree") || !strings.Contains(files["main.cpp"], "lowestCommonAncestor(root, 2, 3)") {
		t.Fatalf("tree LCA generation missing:\n%s", files["main.cpp"])
	}

	listProblem := cppProblem(model.DriverLinkedListCycle, model.Signature{
		Function: "hasCycle", Returns: "boolean",
		Parameters: []model.Parameter{{Name: "head", Type: "listnode"}, intParam("pos")},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"head": []int{1, 2}, "pos": 1}, Expected: true}})
	files, _, err = NewHarness().Generate("cpp", listProblem, "class Solution { public: bool hasCycle(ListNode* head) { return false; } };")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(files["main.cpp"], "makeList") || !strings.Contains(files["main.cpp"], "tail->next = node") {
		t.Fatalf("linked-list cycle generation missing")
	}

	graphProblem := cppProblem(model.DriverGraphClone, model.Signature{
		Function: "cloneGraph", Returns: "graph",
		Parameters: []model.Parameter{{Name: "adjList", Type: "graph"}},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"adjList": [][]int{{2}, {1}}}, Expected: [][]int{{2}, {1}}}})
	files, _, err = NewHarness().Generate("cpp", graphProblem, "class Solution { public: Node* cloneGraph(Node* node) { return node; } };")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(files["main.cpp"], "makeGraph") || !strings.Contains(files["main.cpp"], "jsonValue(cloned)") {
		t.Fatalf("graph clone generation missing")
	}

	codecProblem := cppProblem(model.DriverTreeCodec, model.Signature{
		ClassName: "Codec",
		Methods: []model.Method{
			{Name: "serialize", Parameters: []model.Parameter{{Name: "root", Type: "treenode"}}, Returns: "string"},
			{Name: "deserialize", Parameters: []model.Parameter{{Name: "data", Type: "string"}}, Returns: "treenode"},
		},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{1, 2}}, Expected: []interface{}{1, 2}}})
	files, _, err = NewHarness().Generate("cpp", codecProblem, "class Codec { public: std::string serialize(TreeNode* root) { return \"\"; } TreeNode* deserialize(std::string data) { return nullptr; } };")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(files["main.cpp"], "Codec codec") || !strings.Contains(files["main.cpp"], "codec.deserialize(codec.serialize(root))") {
		t.Fatalf("codec generation missing")
	}

	badProblem := cppProblem(model.DriverBadVersion, model.Signature{
		Function: "firstBadVersion", Returns: "integer",
		Parameters: []model.Parameter{intParam("n")},
	}, []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"n": 10, "bad": 4}, Expected: 4}})
	files, _, err = NewHarness().Generate("cpp", badProblem, "class Solution { public: int firstBadVersion(int n) { return isBadVersion(n) ? n : n; } };")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(files["main.cpp"], "openleetBadVersion") || !strings.Contains(files["main.cpp"], "isBadVersion") {
		t.Fatalf("bad-version generation missing")
	}
}

func TestCppGoldenSentinelAndHiddenMetadata(t *testing.T) {
	problem := cppProblem(model.DriverFunction, model.Signature{
		Function: "identity", Returns: "integer",
		Parameters: []model.Parameter{intParam("n")},
	}, []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"n": 1}, Expected: 1},
		{ID: "hidden1", Input: map[string]interface{}{"n": 2}, Expected: 2, IsHidden: true},
	})
	files, _, err := NewHarness().Generate("cpp", problem, "class Solution { public: int identity(int n) { return n; } };")
	if err != nil {
		t.Fatal(err)
	}
	source := files["main.cpp"]
	for _, want := range []string{"CASE_IDS", "CASE_HIDDEN", `"hidden1"`, "true", "__OPENLEET_RESULT__"} {
		if !strings.Contains(source, want) {
			t.Fatalf("sentinel/hidden generation missing %q", want)
		}
	}
}
