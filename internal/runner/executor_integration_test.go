package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"openleet/internal/model"
	"openleet/internal/storage"
)

func typedProblem(function string, params []model.Parameter, returns string, cases []model.TestCase) *model.Problem {
	return &model.Problem{
		ID:        "test",
		Slug:      strings.ToLower(function),
		Compare:   model.CompareExact,
		Driver:    model.DriverFunction,
		Signature: model.Signature{Function: function, Parameters: params, Returns: returns},
		TestCases: cases,
	}
}

func intParam(name string) model.Parameter { return model.Parameter{Name: name, Type: "integer"} }
func strParam(name string) model.Parameter { return model.Parameter{Name: name, Type: "string"} }
func matrixParam(name string) model.Parameter {
	return model.Parameter{Name: name, Type: "integer[][]"}
}

func TestExecutorGoTypedPassWrongPanicNoise(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
	problem := typedProblem("add", []model.Parameter{intParam("a"), intParam("b")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"a": 2, "b": 3}, Expected: 5},
	})
	code := "package main\n\nimport \"fmt\"\n\nfunc add(a, b int) int { fmt.Println(\"noise from user\"); return a + b }\n"
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess {
		t.Fatalf("status = %s stderr=%s", result.Status, result.StdErr)
	}
	if result.PassedTests != 1 || !result.IsSuccessful() {
		t.Fatalf("expected passing execution: %+v", result)
	}

	wrong := "package main\n\nfunc add(a, b int) int { return a - b }\n"
	result = e.Execute(context.Background(), problem, "go", wrong)
	if result.Status != model.StatusSuccess || result.PassedTests != 0 || result.IsSuccessful() {
		t.Fatalf("wrong answer must be a failed test: %+v", result)
	}

	panicCode := "package main\n\nfunc add(a, b int) int { panic(\"boom\") }\n"
	result = e.Execute(context.Background(), problem, "go", panicCode)
	if result.Status != model.StatusSuccess || result.PassedTests != 0 {
		t.Fatalf("panic must be a per-case failure: %+v", result)
	}
	if len(result.Results) != 1 || !strings.Contains(result.Results[0].Error, "panic") {
		t.Fatalf("panic error missing: %+v", result.Results)
	}
}

func TestExecutorGoNestedTypesAndBackticks(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
	problem := typedProblem("sumMatrix", []model.Parameter{matrixParam("matrix")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"matrix": [][]int{{1, 2}, {3, 4}}}, Expected: 10},
	})
	code := "package main\n\nfunc sumMatrix(matrix [][]int) int { total := 0; for _, row := range matrix { for _, value := range row { total += value } }; return total }\n"
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("nested type execution failed: %+v", result)
	}

	echo := typedProblem("echo", []model.Parameter{strParam("s")}, "string", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"s": "a`b"}, Expected: "a`b"},
	})
	result = e.Execute(context.Background(), echo, "go", "package main\n\nfunc echo(s string) string { return s }\n")
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("backtick fixture failed: %+v", result)
	}
}

func TestExecutorGoTreeLCA(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
	problem := &model.Problem{
		ID: "lca", Slug: "lca", Driver: model.DriverTreeLCA, Compare: model.CompareExact,
		Signature: model.Signature{Function: "lowestCommonAncestor", Returns: "treenode", Parameters: []model.Parameter{
			{Name: "root", Type: "treenode"}, {Name: "p", Type: "treenode"}, {Name: "q", Type: "treenode"},
		}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{3, 5, 1, 6, 2, 0, 8, nil, nil, 7, 4}, "p": 5, "q": 4}, Expected: 5}},
	}
	code := `package main

type TreeNode struct { Val int; Left *TreeNode; Right *TreeNode }
func lowestCommonAncestor(root, p, q *TreeNode) *TreeNode {
	if root == nil || root == p || root == q { return root }
	left := lowestCommonAncestor(root.Left, p, q)
	right := lowestCommonAncestor(root.Right, p, q)
	if left != nil && right != nil { return root }
	if left != nil { return left }
	return right
}
`
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("tree LCA failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorGoCloneGraph(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
	problem := &model.Problem{
		ID: "clone", Slug: "clone", Driver: model.DriverGraphClone, Compare: model.CompareExact,
		Signature: model.Signature{Function: "cloneGraph", Returns: "graph", Parameters: []model.Parameter{{Name: "adjList", Type: "graph"}}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"adjList": [][]int{{2}, {1}}}, Expected: [][]int{{2}, {1}}}},
	}
	code := `package main

type Node struct { Val int; Neighbors []*Node }
func cloneGraph(node *Node) *Node {
	if node == nil { return nil }
	copies := map[int]*Node{}
	var clone func(*Node) *Node
	clone = func(current *Node) *Node {
		if existing, ok := copies[current.Val]; ok { return existing }
		copy := &Node{Val: current.Val}
		copies[current.Val] = copy
		for _, neighbor := range current.Neighbors { copy.Neighbors = append(copy.Neighbors, clone(neighbor)) }
		return copy
	}
	return clone(node)
}
`
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("graph clone failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorGoFirstBadVersion(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
	problem := &model.Problem{
		ID: "bad", Slug: "bad", Driver: model.DriverBadVersion, Compare: model.CompareExact,
		Signature: model.Signature{Function: "firstBadVersion", Returns: "integer", Parameters: []model.Parameter{intParam("n")}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"n": 10, "bad": 4}, Expected: 4}},
	}
	code := "package main\n\nfunc firstBadVersion(n int) int { low, high := 1, n; for low < high { mid := (low + high) / 2; if isBadVersion(mid) { high = mid } else { low = mid + 1 } }; return low }\n"
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("bad version failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorGoTreeCodec(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
	problem := &model.Problem{
		ID: "codec", Slug: "codec", Driver: model.DriverTreeCodec, Compare: model.CompareExact,
		Signature: model.Signature{ClassName: "Codec", Methods: []model.Method{
			{Name: "serialize", Parameters: []model.Parameter{{Name: "root", Type: "treenode"}}, Returns: "string"},
			{Name: "deserialize", Parameters: []model.Parameter{{Name: "data", Type: "string"}}, Returns: "treenode"},
		}},
		TestCases: []model.TestCase{{ID: "tc1", Input: map[string]interface{}{"root": []interface{}{1, 2, 3, nil, nil, 4, 5}}, Expected: []interface{}{1, 2, 3, nil, nil, 4, 5}}},
	}
	code := `package main

import "strings"
type TreeNode struct { Val int; Left *TreeNode; Right *TreeNode }
type Codec struct{}
func (c *Codec) serialize(root *TreeNode) string {
	parts := []string{}
	var walk func(*TreeNode)
	walk = func(node *TreeNode) { if node == nil { parts = append(parts, "N"); return }; parts = append(parts, itoa(node.Val)); walk(node.Left); walk(node.Right) }
	walk(root)
	return strings.Join(parts, ",")
}
func itoa(value int) string { if value == 0 { return "0" }; digits := ""; for value > 0 { digits = string(rune('0'+value%10)) + digits; value /= 10 }; return digits }
func (c *Codec) deserialize(data string) *TreeNode {
	parts := strings.Split(data, ",")
	index := 0
	var walk func() *TreeNode
	walk = func() *TreeNode { token := parts[index]; index++; if token == "N" { return nil }; value, _ := atoi(token); node := &TreeNode{Val: value}; node.Left = walk(); node.Right = walk(); return node }
	if data == "" { return nil }; return walk()
}
func atoi(text string) (int, error) { value := 0; for _, c := range text { value = value*10 + int(c-'0') }; return value, nil }
`
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("codec failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorGoOperations(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("go") {
		t.Skip("go not available")
	}
	e := NewExecutor(d, 15*time.Second)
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
	code := `package main
type entry struct { key, value int }
type LRUCache struct { capacity int; order []int; values map[int]int }
func Constructor(capacity int) LRUCache { return LRUCache{capacity: capacity, values: map[int]int{}} }
func (c *LRUCache) touch(key int) { next := []int{}; for _, item := range c.order { if item != key { next = append(next, item) } }; c.order = append(next, key) }
func (c *LRUCache) get(key int) int { if value, ok := c.values[key]; ok { c.touch(key); return value }; return -1 }
func (c *LRUCache) put(key, value int) { c.values[key] = value; c.touch(key); if len(c.order) > c.capacity { oldest := c.order[0]; c.order = c.order[1:]; delete(c.values, oldest) } }
`
	result := e.Execute(context.Background(), problem, "go", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("operations failed: %+v %s", result, result.StdErr)
	}
}

func TestExecutorJavaTypedPassWrongCompileRuntime(t *testing.T) {
	d := NewDetector()
	if !d.IsAvailable("java") {
		t.Skip("java toolchain not available")
	}
	e := NewExecutor(d, 20*time.Second)
	problem := typedProblem("add", []model.Parameter{intParam("a"), intParam("b")}, "integer", []model.TestCase{
		{ID: "tc1", Input: map[string]interface{}{"a": 2, "b": 3}, Expected: 5},
	})
	code := "class Solution { public int add(int a, int b) { return a + b; } }\n"
	result := e.Execute(context.Background(), problem, "java", code)
	if result.Status != model.StatusSuccess || result.PassedTests != 1 {
		t.Fatalf("java pass failed: %+v %s", result, result.StdErr)
	}
	wrong := "class Solution { public int add(int a, int b) { return a - b; } }\n"
	result = e.Execute(context.Background(), problem, "java", wrong)
	if result.Status != model.StatusSuccess || result.PassedTests != 0 {
		t.Fatalf("java wrong answer should be a failed test: %+v", result)
	}
	compileError := "class Solution { public int add(int a, int b) { return a + b } }\n"
	result = e.Execute(context.Background(), problem, "java", compileError)
	if result.Status != model.StatusCompileError {
		t.Fatalf("java compile error status = %s stderr=%s", result.Status, result.StdErr)
	}
	runtimeCode := "class Solution { public int add(int a, int b) { throw new RuntimeException(\"boom\"); } }\n"
	result = e.Execute(context.Background(), problem, "java", runtimeCode)
	if result.Status != model.StatusSuccess || result.PassedTests != 0 {
		t.Fatalf("java per-case runtime should fail the test: %+v", result)
	}
}

func TestExecutorCppSkipsWithoutCompiler(t *testing.T) {
	d := NewDetector()
	rt := d.Detect("cpp")
	if !rt.Available {
		t.Log("C++ toolchain not detected; C++ execution skipped:", strings.Join(rt.Missing, ", "))
		t.Skip("no g++/clang++")
	}
}

func TestGeneratedStartersCompileWithHostToolchains(t *testing.T) {
	dirs, err := storage.EmbeddedProblemDirs()
	if err != nil {
		t.Fatal(err)
	}
	d := NewDetector()
	for _, dir := range dirs {
		problem, err := storage.LoadEmbeddedProblem(dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if problem.SchemaVersion == 0 {
			continue
		}
		for _, language := range []string{"python", "go", "java", "cpp"} {
			template := problem.Templates[language]
			if template == "" {
				continue
			}
			rt := d.Detect(language)
			if !rt.Available {
				t.Logf("%s %s skipped: missing %v", dir, language, rt.Missing)
				continue
			}
			files, entry, err := NewHarness().Generate(language, problem, template)
			if err != nil {
				t.Fatalf("%s %s harness: %v", dir, language, err)
			}
			temp, err := os.MkdirTemp("", "openleet-compile-*")
			if err != nil {
				t.Fatal(err)
			}
			for name, content := range files {
				target := filepath.Join(temp, name)
				_ = os.MkdirAll(filepath.Dir(target), 0700)
				if err := os.WriteFile(target, []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var cmd *exec.Cmd
			switch language {
			case "python":
				cmd = exec.Command(rt.ExecPath, "-m", "py_compile", entry)
			case "go":
				cmd = exec.Command(rt.ExecPath, "build", "-o", goBinaryName(), ".")
			case "java":
				cmd = exec.Command(rt.ExecPath, "--release", "8", "Main.java", "Solution.java")
			case "cpp":
				cmd = exec.Command(rt.ExecPath, "-std=c++17", "-O2", entry, "-o", "solver")
			}
			if cmd != nil {
				cmd.Dir = temp
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s %s compile failed: %v\n%s", dir, language, err, output)
				}
			}
			_ = os.RemoveAll(temp)
		}
	}
}
