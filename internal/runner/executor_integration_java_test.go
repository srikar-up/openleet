package runner

import (
	"context"
	"testing"
	"time"

	"openleet/internal/model"
)

func TestExecutorJavaOperations(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java toolchain not available")
	}
	e := NewExecutor(d, 20*time.Second)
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
	code := `import java.util.*;
class LRUCache {
    private int capacity;
    private LinkedHashMap<Integer,Integer> data = new LinkedHashMap<>();
    public LRUCache(int capacity) { this.capacity = capacity; }
    public int get(int key) {
        Integer value = data.remove(key);
        if (value == null) return -1;
        data.put(key, value);
        return value;
    }
    public void put(int key, int value) {
        data.remove(key);
        data.put(key, value);
        if (data.size() > capacity) {
            Integer oldest = data.keySet().iterator().next();
            data.remove(oldest);
        }
    }
}
`
	result := e.Execute(context.Background(), problem, "java", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("java operations failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorJavaTreeLCA(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java toolchain not available")
	}
	e := NewExecutor(d, 20*time.Second)
	problem := &model.Problem{
		ID: "lca", Slug: "lca", Driver: model.DriverTreeLCA, Compare: model.CompareExact,
		Signature: model.Signature{Function: "lowestCommonAncestor", Returns: "treenode", Parameters: []model.Parameter{
			{Name: "root", Type: "treenode"}, intParam("p"), intParam("q"),
		}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{3, 5, 1, 6, 2, 0, 8, nil, nil, 7, 4}, "p": 5, "q": 4}, Expected: 5}},
	}
	code := `class Solution {
    public TreeNode lowestCommonAncestor(TreeNode root, int p, int q) {
        if (root == null || root.val == p || root.val == q) return root;
        TreeNode left = lowestCommonAncestor(root.left, p, q);
        TreeNode right = lowestCommonAncestor(root.right, p, q);
        if (left != null && right != null) return root;
        return left != null ? left : right;
    }
}
`
	result := e.Execute(context.Background(), problem, "java", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("java tree LCA failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorJavaCloneGraph(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java toolchain not available")
	}
	e := NewExecutor(d, 20*time.Second)
	problem := &model.Problem{
		ID: "clone", Slug: "clone", Driver: model.DriverGraphClone, Compare: model.CompareExact,
		Signature: model.Signature{Function: "cloneGraph", Returns: "graph", Parameters: []model.Parameter{{Name: "adjList", Type: "graph"}}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"adjList": [][]int{{2}, {1}}}, Expected: [][]int{{2}, {1}}}},
	}
	code := `import java.util.*;
class Solution {
    public Node cloneGraph(Node node) {
        if (node == null) return null;
        Map<Integer, Node> copies = new HashMap<>();
        return clone(node, copies);
    }
    private Node clone(Node node, Map<Integer, Node> copies) {
        if (copies.containsKey(node.val)) return copies.get(node.val);
        Node copy = new Node(node.val);
        copies.put(node.val, copy);
        for (Node neighbor : node.neighbors) copy.neighbors.add(clone(neighbor, copies));
        return copy;
    }
}
`
	result := e.Execute(context.Background(), problem, "java", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("java clone graph failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorJavaTreeCodec(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java toolchain not available")
	}
	e := NewExecutor(d, 20*time.Second)
	problem := &model.Problem{
		ID: "codec", Slug: "codec", Driver: model.DriverTreeCodec, Compare: model.CompareExact,
		Signature: model.Signature{ClassName: "Codec", Methods: []model.Method{
			{Name: "serialize", Parameters: []model.Parameter{{Name: "root", Type: "treenode"}}, Returns: "string"},
			{Name: "deserialize", Parameters: []model.Parameter{{Name: "data", Type: "string"}}, Returns: "treenode"},
		}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{1, 2, 3, nil, nil, 4, 5}}, Expected: []interface{}{1, 2, 3, nil, nil, 4, 5}}},
	}
	code := `import java.util.*;
class Codec {
    public String serialize(TreeNode root) {
        StringBuilder builder = new StringBuilder();
        write(root, builder);
        return builder.toString();
    }
    private void write(TreeNode node, StringBuilder builder) {
        if (node == null) { builder.append("N,"); return; }
        builder.append(node.val).append(",");
        write(node.left, builder);
        write(node.right, builder);
    }
    public TreeNode deserialize(String data) {
        String[] parts = data.split(",");
        int[] index = new int[]{0};
        return read(parts, index);
    }
    private TreeNode read(String[] parts, int[] index) {
        String token = parts[index[0]++];
        if (token.equals("N")) return null;
        TreeNode node = new TreeNode(Integer.parseInt(token));
        node.left = read(parts, index);
        node.right = read(parts, index);
        return node;
    }
}
`
	result := e.Execute(context.Background(), problem, "java", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("java tree codec failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorJavaFirstBadVersion(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java toolchain not available")
	}
	e := NewExecutor(d, 20*time.Second)
	problem := &model.Problem{
		ID: "bad", Slug: "bad", Driver: model.DriverBadVersion, Compare: model.CompareExact,
		Signature: model.Signature{Function: "firstBadVersion", Returns: "integer", Parameters: []model.Parameter{intParam("n")}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"n": 10, "bad": 4}, Expected: 4}},
	}
	code := `class Solution {
    public int firstBadVersion(int n) {
        int low = 1, high = n;
        while (low < high) {
            int mid = low + (high - low) / 2;
            if (isBadVersion(mid)) high = mid;
            else low = mid + 1;
        }
        return low;
    }
}
`
	result := e.Execute(context.Background(), problem, "java", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("java firstBadVersion failed: %+v %s", result, result.StdErr)
	}
}
