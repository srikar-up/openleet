package runner

import (
	"context"
	"strings"
	"testing"
	"time"

	"openleet/internal/model"
)

func requireCpp(t *testing.T) *Executor {
	t.Helper()
	d := NewDetector()
	rt := d.Detect("cpp")
	if !rt.Available {
		t.Skipf("C++ toolchain not detected: missing %s", strings.Join(rt.Missing, ", "))
	}
	return NewExecutor(d, 20*time.Second)
}

func TestExecutorCppTypedPassWrongCompileRuntimeNoise(t *testing.T) {
	e := requireCpp(t)
	problem := typedProblem("add", []model.Parameter{intParam("a"), intParam("b")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"a": 2, "b": 3}, Expected: 5},
	})
	pass := "#include <iostream>\nclass Solution { public: int add(int a, int b) { std::cout << \"noise\\n\"; return a + b; } };\n"
	result := e.Execute(context.Background(), problem, "cpp", pass)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("cpp pass failed: %+v %s", result, result.StdErr)
	}

	wrong := "class Solution { public: int add(int a, int b) { return a - b; } };\n"
	result = e.Execute(context.Background(), problem, "cpp", wrong)
	if result.Status != model.StatusSuccess || result.PassedTests != 0 || result.IsSuccessful() {
		t.Fatalf("cpp wrong answer must fail its test: %+v", result)
	}

	compileError := "class Solution { public: int add(int a, int b) { return a + b } };\n"
	result = e.Execute(context.Background(), problem, "cpp", compileError)
	if result.Status != model.StatusCompileError {
		t.Fatalf("cpp compile status = %s stderr=%s", result.Status, result.StdErr)
	}

	runtimeCode := "#include <stdexcept>\nclass Solution { public: int add(int a, int b) { throw std::runtime_error(\"boom\"); } };\n"
	result = e.Execute(context.Background(), problem, "cpp", runtimeCode)
	if result.Status != model.StatusSuccess || result.PassedTests != 0 {
		t.Fatalf("cpp per-case exception should fail the test: %+v", result)
	}
}

func TestExecutorCppOperations(t *testing.T) {
	e := requireCpp(t)
	problem := &model.Problem{
		ID: "lru", Slug: "lru", Driver: model.DriverOperations, Compare: model.CompareExact,
		Signature: model.Signature{ClassName: "LRUCache",
			Parameters: []model.Parameter{intParam("capacity")},
			Methods: []model.Method{
				{Name: "get", Parameters: []model.Parameter{intParam("key")}, Returns: "integer"},
				{Name: "put", Parameters: []model.Parameter{intParam("key"), intParam("value")}, Returns: "void"},
			}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{
			"operations": []interface{}{"LRUCache", "put", "put", "get", "put", "get"},
			"arguments":  []interface{}{[]interface{}{2}, []interface{}{1, 1}, []interface{}{2, 2}, []interface{}{1}, []interface{}{3, 3}, []interface{}{2}},
		}, Expected: []interface{}{nil, nil, nil, 1, nil, -1}}},
	}
	code := `#include <list>
#include <unordered_map>
class LRUCache {
public:
    LRUCache(int capacity) : capacity(capacity) {}
    int get(int key) {
        auto found = values.find(key);
        if (found == values.end()) return -1;
        order.erase(positions[key]);
        order.push_back(key);
        positions[key] = std::prev(order.end());
        return found->second;
    }
    void put(int key, int value) {
        if (values.count(key)) { order.erase(positions[key]); }
        values[key] = value;
        order.push_back(key);
        positions[key] = std::prev(order.end());
        if (static_cast<int>(order.size()) > capacity) {
            int oldest = order.front();
            order.pop_front();
            positions.erase(oldest);
            values.erase(oldest);
        }
    }
private:
    int capacity;
    std::list<int> order;
    std::unordered_map<int,int> values;
    std::unordered_map<int,std::list<int>::iterator> positions;
};
`
	result := e.Execute(context.Background(), problem, "cpp", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("cpp operations failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorCppDrivers(t *testing.T) {
	e := requireCpp(t)

	lca := &model.Problem{
		ID: "lca", Slug: "lca", Driver: model.DriverTreeLCA, Compare: model.CompareExact,
		Signature: model.Signature{Function: "lowestCommonAncestor", Returns: "treenode", Parameters: []model.Parameter{
			{Name: "root", Type: "treenode"}, intParam("p"), intParam("q"),
		}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{3, 5, 1, 6, 2, 0, 8, nil, nil, 7, 4}, "p": 5, "q": 4}, Expected: 5}},
	}
	code := `class Solution { public:
    TreeNode* lowestCommonAncestor(TreeNode* root, int p, int q) {
        if (root == nullptr || root->val == p || root->val == q) return root;
        TreeNode* left = lowestCommonAncestor(root->left, p, q);
        TreeNode* right = lowestCommonAncestor(root->right, p, q);
        if (left != nullptr && right != nullptr) return root;
        return left != nullptr ? left : right;
    }
};`
	result := e.Execute(context.Background(), lca, "cpp", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("cpp tree LCA failed: %+v %s", result, result.StdErr)
	}

	clone := &model.Problem{
		ID: "clone", Slug: "clone", Driver: model.DriverGraphClone, Compare: model.CompareExact,
		Signature: model.Signature{Function: "cloneGraph", Returns: "graph", Parameters: []model.Parameter{{Name: "adjList", Type: "graph"}}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"adjList": [][]int{{2}, {1}}}, Expected: [][]int{{2}, {1}}}},
	}
	code = `#include <unordered_map>
class Solution { public:
    Node* cloneGraph(Node* node) {
        if (node == nullptr) return nullptr;
        std::unordered_map<int, Node*> copies;
        return clone(node, copies);
    }
    Node* clone(Node* node, std::unordered_map<int, Node*>& copies) {
        if (copies.count(node->val)) return copies[node->val];
        Node* copy = new Node(node->val);
        copies[node->val] = copy;
        for (Node* neighbor : node->neighbors) copy->neighbors.push_back(clone(neighbor, copies));
        return copy;
    }
};`
	result = e.Execute(context.Background(), clone, "cpp", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("cpp clone graph failed: %+v %s", result, result.StdErr)
	}

	codec := &model.Problem{
		ID: "codec", Slug: "codec", Driver: model.DriverTreeCodec, Compare: model.CompareExact,
		Signature: model.Signature{ClassName: "Codec", Methods: []model.Method{
			{Name: "serialize", Parameters: []model.Parameter{{Name: "root", Type: "treenode"}}, Returns: "string"},
			{Name: "deserialize", Parameters: []model.Parameter{{Name: "data", Type: "string"}}, Returns: "treenode"},
		}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{1, 2, 3, nil, nil, 4, 5}}, Expected: []interface{}{1, 2, 3, nil, nil, 4, 5}}},
	}
	code = `#include <sstream>
class Codec { public:
    std::string serialize(TreeNode* root) { std::string out; write(root, out); return out; }
    void write(TreeNode* node, std::string& out) {
        if (node == nullptr) { out += "N,"; return; }
        out += std::to_string(node->val) + ",";
        write(node->left, out); write(node->right, out);
    }
    TreeNode* deserialize(std::string data) { index = 0; std::stringstream stream(data); std::string token; std::vector<std::string> parts; while (std::getline(stream, token, ',')) parts.push_back(token); return read(parts); }
    TreeNode* read(std::vector<std::string>& parts) {
        if (index >= parts.size() || parts[index] == "N") { index++; return nullptr; }
        TreeNode* node = new TreeNode(std::stoi(parts[index++]));
        node->left = read(parts); node->right = read(parts); return node;
    }
private:
    size_t index = 0;
};`
	result = e.Execute(context.Background(), codec, "cpp", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("cpp codec failed: %+v %s", result, result.StdErr)
	}

	bad := &model.Problem{
		ID: "bad", Slug: "bad", Driver: model.DriverBadVersion, Compare: model.CompareExact,
		Signature: model.Signature{Function: "firstBadVersion", Returns: "integer", Parameters: []model.Parameter{intParam("n")}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"n": 10, "bad": 4}, Expected: 4}},
	}
	code = "class Solution { public: int firstBadVersion(int n) { int low = 1, high = n; while (low < high) { int mid = low + (high - low) / 2; if (isBadVersion(mid)) high = mid; else low = mid + 1; } return low; } };"
	result = e.Execute(context.Background(), bad, "cpp", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("cpp firstBadVersion failed: %+v %s", result, result.StdErr)
	}
}
