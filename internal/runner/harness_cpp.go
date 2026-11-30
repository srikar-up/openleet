package runner

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"openleet/internal/model"
)

func cppType(spec string) string {
	canonical := canonicalType(spec)
	if typeIsList(canonical) {
		return "std::vector<" + cppType(typeElement(canonical)) + ">"
	}
	switch canonical {
	case "int":
		return "int"
	case "double":
		return "double"
	case "bool":
		return "bool"
	case "string":
		return "std::string"
	case "char":
		return "char"
	case "treenode":
		return "TreeNode*"
	case "listnode":
		return "ListNode*"
	case "graph":
		return "Node*"
	case "void":
		return "void"
	default:
		return "int"
	}
}

func cppSlice(value interface{}) []interface{} {
	if typed, ok := value.([]interface{}); ok {
		return typed
	}
	rv := reflect.ValueOf(value)
	if rv.IsValid() && rv.Kind() == reflect.Slice {
		out := make([]interface{}, rv.Len())
		for index := 0; index < rv.Len(); index++ {
			out[index] = rv.Index(index).Interface()
		}
		return out
	}
	return nil
}

func cppInt(value interface{}) int {
	switch typed := value.(type) {
	case float64:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	default:
		return 0
	}
}

func cppStringLiteral(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 32 {
				b.WriteString(fmt.Sprintf(`\%03o`, r))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func cppLiteral(spec string, value interface{}) string {
	canonical := canonicalType(spec)
	if typeIsList(canonical) {
		inner := typeElement(canonical)
		items := cppSlice(value)
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, cppLiteral(inner, item))
		}
		return "std::vector<" + cppType(inner) + ">{" + strings.Join(parts, ", ") + "}"
	}
	switch canonical {
	case "int":
		return strconv.Itoa(cppInt(value))
	case "double":
		switch typed := value.(type) {
		case float64:
			return strconv.FormatFloat(typed, 'f', -1, 64)
		default:
			return "0.0"
		}
	case "bool":
		if typed, ok := value.(bool); ok && typed {
			return "true"
		}
		return "false"
	case "string":
		typed, _ := value.(string)
		return cppStringLiteral(typed)
	case "char":
		typed, _ := value.(string)
		if typed == "" {
			return `'\0'`
		}
		return cppStringLiteral(typed[:1])[0:0] + "'" + strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(typed[:1], `\`, `\\`), "'", `\'`), "\n", `\n`) + "'"
	case "treenode":
		items := cppSlice(value)
		parts := make([]string, 0, len(items))
		for _, item := range items {
			if item == nil {
				parts = append(parts, "std::nullopt")
			} else {
				parts = append(parts, strconv.Itoa(cppInt(item)))
			}
		}
		return "makeTree({ " + strings.Join(parts, ", ") + " })"
	case "listnode":
		items := cppSlice(value)
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, strconv.Itoa(cppInt(item)))
		}
		return "makeList({ " + strings.Join(parts, ", ") + " })"
	case "graph":
		items := cppSlice(value)
		rows := make([]string, 0, len(items))
		for _, item := range items {
			neighbors := cppSlice(item)
			values := make([]string, 0, len(neighbors))
			for _, neighbor := range neighbors {
				values = append(values, strconv.Itoa(cppInt(neighbor)))
			}
			rows = append(rows, "std::vector<int>{ "+strings.Join(values, ", ")+" }")
		}
		return "makeGraph({ " + strings.Join(rows, ", ") + " })"
	default:
		return "0"
	}
}

func (h *Harness) generateCpp(problem *model.Problem, userCode string) (map[string]string, string, error) {
	if problem.Signature.Function == "" && problem.Signature.ClassName == "" {
		return nil, "", fmt.Errorf("C++ harness requires typed signature metadata")
	}
	driver := problemDriver(problem)
	signature := problem.Signature
	haveTree := strings.Contains(userCode, "struct TreeNode")
	haveList := strings.Contains(userCode, "struct ListNode")
	haveNode := strings.Contains(userCode, "struct Node") || strings.Contains(userCode, "class Node")

	var b strings.Builder
	b.WriteString(`#include <algorithm>
#include <array>
#include <chrono>
#include <climits>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <deque>
#include <functional>
#include <iostream>
#include <iterator>
#include <limits>
#include <map>
#include <optional>
#include <queue>
#include <set>
#include <sstream>
#include <stack>
#include <string>
#include <unordered_map>
#include <unordered_set>
#include <utility>
#include <vector>

using namespace std;
`)
	if !haveTree {
		b.WriteString(`
struct TreeNode {
    int val;
    TreeNode *left;
    TreeNode *right;
    TreeNode() : val(0), left(nullptr), right(nullptr) {}
    TreeNode(int x) : val(x), left(nullptr), right(nullptr) {}
    TreeNode(int x, TreeNode *left, TreeNode *right) : val(x), left(left), right(right) {}
};
`)
	}
	if !haveList {
		b.WriteString(`
struct ListNode {
    int val;
    ListNode *next;
    ListNode() : val(0), next(nullptr) {}
    ListNode(int x) : val(x), next(nullptr) {}
    ListNode(int x, ListNode *next) : val(x), next(next) {}
};
`)
	}
	if !haveNode {
		b.WriteString(`
class Node {
public:
    int val;
    vector<Node*> neighbors;
    Node() : val(0) {}
    Node(int _val) : val(_val) {}
    Node(int _val, vector<Node*> _neighbors) : val(_val), neighbors(_neighbors) {}
};
`)
	}
	if driver == model.DriverBadVersion {
		b.WriteString(`
static int openleetBadVersion = 0;
static bool isBadVersion(int version) { return version >= openleetBadVersion; }
`)
	}
	b.WriteString("\n// ==================== USER SOLUTION BEGIN ====================\n")
	b.WriteString(userCode)
	b.WriteString("\n// ==================== USER SOLUTION END ======================\n")

	b.WriteString(`
static TreeNode* makeTree(const vector<optional<int>>& values) {
    if (values.empty() || !values[0].has_value()) return nullptr;
    TreeNode* root = new TreeNode(*values[0]);
    queue<TreeNode*> pending;
    pending.push(root);
    size_t index = 1;
    while (!pending.empty() && index < values.size()) {
        TreeNode* node = pending.front(); pending.pop();
        if (index < values.size() && values[index].has_value()) {
            node->left = new TreeNode(*values[index]);
            pending.push(node->left);
        }
        index++;
        if (index < values.size() && values[index].has_value()) {
            node->right = new TreeNode(*values[index]);
            pending.push(node->right);
        }
        index++;
    }
    return root;
}

static ListNode* makeList(const vector<int>& values) {
    ListNode* head = nullptr; ListNode* tail = nullptr;
    for (int value : values) {
        ListNode* node = new ListNode(value);
        if (head == nullptr) { head = tail = node; } else { tail->next = node; tail = node; }
    }
    return head;
}

static Node* makeGraph(const vector<vector<int>>& adjacency) {
    if (adjacency.empty()) return nullptr;
    vector<Node*> nodes;
    for (size_t i = 0; i < adjacency.size(); i++) nodes.push_back(new Node(static_cast<int>(i) + 1));
    for (size_t i = 0; i < adjacency.size(); i++) {
        for (int neighbor : adjacency[i]) nodes[i]->neighbors.push_back(nodes[neighbor - 1]);
    }
    return nodes[0];
}

static TreeNode* findNode(TreeNode* root, int value) {
    if (root == nullptr) return nullptr;
    if (root->val == value) return root;
    TreeNode* left = findNode(root->left, value);
    return left != nullptr ? left : findNode(root->right, value);
}

static string joinValues(const vector<string>& values) {
    string out = "[";
    for (size_t i = 0; i < values.size(); i++) {
        if (i) out += ",";
        out += values[i];
    }
    return out + "]";
}

static string jsonValue(std::nullptr_t) { return "null"; }
static string jsonValue(bool value) { return value ? "true" : "false"; }
static string jsonValue(int value) { return to_string(value); }
static string jsonValue(long value) { return to_string(value); }
static string jsonValue(long long value) { return to_string(value); }
static string jsonValue(unsigned value) { return to_string(value); }
static string jsonValue(double value) {
    if (!std::isfinite(value)) return "null";
    ostringstream stream; stream << value; return stream.str();
}
static string jsonValue(float value) { return jsonValue(static_cast<double>(value)); }
static string jsonValue(const string& value) {
    string out = "\"";
    for (unsigned char c : value) {
        switch (c) {
            case '"': out += "\\\""; break;
            case '\\': out += "\\\\"; break;
            case '\n': out += "\\n"; break;
            case '\r': out += "\\r"; break;
            case '\t': out += "\\t"; break;
            case '\b': out += "\\b"; break;
            case '\f': out += "\\f"; break;
            default:
                if (c < 32) { char buffer[8]; snprintf(buffer, sizeof(buffer), "\\u%04x", c); out += buffer; }
                else out += static_cast<char>(c);
        }
    }
    return out + "\"";
}
static string jsonValue(char value) { return jsonValue(string(1, value)); }
template <typename T>
static string jsonValue(const vector<T>& values) {
    vector<string> parts;
    for (const auto& value : values) parts.push_back(jsonValue(value));
    return joinValues(parts);
}
static string jsonValue(TreeNode* root) {
    vector<string> parts;
    if (root == nullptr) return "[]";
    queue<TreeNode*> pending;
    pending.push(root);
    while (!pending.empty()) {
        TreeNode* node = pending.front(); pending.pop();
        if (node == nullptr) { parts.push_back("null"); continue; }
        parts.push_back(to_string(node->val));
        pending.push(node->left);
        pending.push(node->right);
    }
    while (!parts.empty() && parts.back() == "null") parts.pop_back();
    return joinValues(parts);
}
static string jsonValue(ListNode* head) {
    vector<string> parts;
    while (head != nullptr) { parts.push_back(to_string(head->val)); head = head->next; }
    return joinValues(parts);
}
static string jsonValue(Node* node) {
    if (node == nullptr) return "[]";
    map<int, Node*> nodes;
    queue<Node*> pending;
    nodes[node->val] = node;
    pending.push(node);
    while (!pending.empty()) {
        Node* current = pending.front(); pending.pop();
        for (Node* neighbor : current->neighbors) {
            if (!nodes.count(neighbor->val)) { nodes[neighbor->val] = neighbor; pending.push(neighbor); }
        }
    }
    vector<string> rows;
    for (const auto& entry : nodes) {
        vector<string> neighbors;
        for (Node* neighbor : entry.second->neighbors) neighbors.push_back(to_string(neighbor->val));
        rows.push_back(joinValues(neighbors));
    }
    return joinValues(rows);
}

struct CaseResult { string actual; string error; bool hidden; };
`)

	for index, test := range problem.TestCases {
		code, err := cppCase(problem, test.Input, driver, signature, index)
		if err != nil {
			return nil, "", err
		}
		b.WriteString(fmt.Sprintf(`
static CaseResult runCase%d() {
    try {
%s
    } catch (const std::exception& exception) {
        return CaseResult{"null", std::string("exception: ") + exception.what(), %t};
    } catch (...) {
        return CaseResult{"null", "unknown exception", %t};
    }
}
`, index, code, test.IsHidden, test.IsHidden))
	}

	b.WriteString(`
static CaseResult runCase(int index) {
    switch (index) {
`)
	for index := range problem.TestCases {
		b.WriteString(fmt.Sprintf("        case %d: return runCase%d();\n", index, index))
	}
	b.WriteString(`        default: return CaseResult{"null", "bad case index", false};
    }
}

static const char* CASE_IDS[] = {`)
	for index, test := range problem.TestCases {
		if index > 0 {
			b.WriteString(", ")
		}
		b.WriteString(cppStringLiteral(test.ID))
	}
	b.WriteString(`};
static const bool CASE_HIDDEN[] = {`)
	for index, test := range problem.TestCases {
		if index > 0 {
			b.WriteString(", ")
		}
		if test.IsHidden {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	}
	b.WriteString(`};

int main() {
    const int count = ` + strconv.Itoa(len(problem.TestCases)) + `;
    for (int index = 0; index < count; index++) {
        auto started = std::chrono::steady_clock::now();
        CaseResult result = runCase(index);
        double elapsed = std::chrono::duration<double, std::milli>(std::chrono::steady_clock::now() - started).count();
        std::cout << "__OPENLEET_RESULT__" << "{\"test_case_id\":" << jsonValue(std::string(CASE_IDS[index]))
                  << ",\"actual\":" << result.actual
                  << ",\"error\":" << jsonValue(result.error)
                  << ",\"duration_ms\":" << elapsed
                  << ",\"is_hidden\":" << (CASE_HIDDEN[index] ? "true" : "false")
                  << "}" << std::endl;
    }
    return 0;
}
`)
	return map[string]string{"main.cpp": b.String()}, "main.cpp", nil
}

func cppCase(problem *model.Problem, input interface{}, driver model.Driver, signature model.Signature, index int) (string, error) {
	object, _ := input.(map[string]interface{})
	hidden := problem.TestCases[index].IsHidden
	hiddenLiteral := "false"
	if hidden {
		hiddenLiteral = "true"
	}
	if driver == model.DriverOperations {
		operations, _ := object["operations"].([]interface{})
		arguments, _ := object["arguments"].([]interface{})
		if len(operations) == 0 {
			return "        return CaseResult{\"[]\", \"\", " + hiddenLiteral + "};", nil
		}
		var builder strings.Builder
		constructor := cppConstructorArgs(signature.Parameters, arguments[0])
		if constructor == "" {
			builder.WriteString("        " + signature.ClassName + " obj;\n")
		} else {
			builder.WriteString("        " + signature.ClassName + " obj(" + constructor + ");\n")
		}
		builder.WriteString("        std::vector<std::string> outputs;\n")
		builder.WriteString("        outputs.push_back(\"null\");\n")
		for opIndex := 1; opIndex < len(operations); opIndex++ {
			name, _ := operations[opIndex].(string)
			var method *model.Method
			for methodIndex := range signature.Methods {
				if strings.EqualFold(signature.Methods[methodIndex].Name, name) {
					method = &signature.Methods[methodIndex]
					break
				}
			}
			if method == nil {
				return "", fmt.Errorf("unknown C++ operation %q", name)
			}
			args := cppMethodArgs(method.Parameters, arguments[opIndex])
			call := "obj." + method.Name + "(" + args + ")"
			if canonicalType(method.Returns) == "void" {
				builder.WriteString("        " + call + ";\n")
				builder.WriteString("        outputs.push_back(\"null\");\n")
			} else {
				builder.WriteString("        outputs.push_back(jsonValue(" + call + "));\n")
			}
		}
		builder.WriteString("        return CaseResult{joinValues(outputs), \"\", " + hiddenLiteral + "};\n")
		return builder.String(), nil
	}

	switch driver {
	case model.DriverBadVersion:
		return fmt.Sprintf("        openleetBadVersion = %d;\n        auto result = Solution().firstBadVersion(%d);\n        return CaseResult{jsonValue(result), \"\", %s};\n",
			cppInt(object["bad"]), cppInt(object["n"]), hiddenLiteral), nil
	case model.DriverTreeLCA:
		pArg := fmt.Sprintf("findNode(root, %d)", cppInt(object["p"]))
		qArg := fmt.Sprintf("findNode(root, %d)", cppInt(object["q"]))
		if len(signature.Parameters) <= 1 || canonicalType(signature.Parameters[1].Type) != "treenode" {
			pArg = strconv.Itoa(cppInt(object["p"]))
		}
		if len(signature.Parameters) <= 2 || canonicalType(signature.Parameters[2].Type) != "treenode" {
			qArg = strconv.Itoa(cppInt(object["q"]))
		}
		return fmt.Sprintf("        TreeNode* root = %s;\n        TreeNode* node = Solution().lowestCommonAncestor(root, %s, %s);\n        return CaseResult{node ? jsonValue(node->val) : \"null\", \"\", %s};\n",
			cppLiteral("treenode", object["root"]), pArg, qArg, hiddenLiteral), nil
	case model.DriverGraphClone:
		return fmt.Sprintf("        Node* node = %s;\n        Node* cloned = Solution().cloneGraph(node);\n        if (cloned == node && node != nullptr) { return CaseResult{\"null\", \"cloneGraph returned the original node\", %s}; }\n        return CaseResult{jsonValue(cloned), \"\", %s};\n",
			cppLiteral("graph", object["adjList"]), hiddenLiteral, hiddenLiteral), nil
	case model.DriverTreeCodec:
		return fmt.Sprintf("        Codec codec;\n        TreeNode* root = %s;\n        auto decoded = codec.deserialize(codec.serialize(root));\n        return CaseResult{jsonValue(decoded), \"\", %s};\n",
			cppLiteral("treenode", object["root"]), hiddenLiteral), nil
	case model.DriverLinkedListCycle:
		return fmt.Sprintf("        ListNode* head = %s;\n        int pos = %d;\n        if (head != nullptr && pos >= 0) { ListNode* tail = head; while (tail->next != nullptr) tail = tail->next; ListNode* node = head; for (int i = 0; i < pos && node != nullptr; i++) node = node->next; tail->next = node; }\n        auto result = Solution().hasCycle(head);\n        return CaseResult{jsonValue(result), \"\", %s};\n",
			cppLiteral("listnode", object["head"]), cppInt(object["pos"]), hiddenLiteral), nil
	default:
		var builder strings.Builder
		for paramIndex, parameter := range signature.Parameters {
			builder.WriteString(fmt.Sprintf("        auto arg%d = %s;\n", paramIndex, cppLiteral(parameter.Type, object[parameter.Name])))
		}
		args := make([]string, 0, len(signature.Parameters))
		for paramIndex := range signature.Parameters {
			args = append(args, fmt.Sprintf("arg%d", paramIndex))
		}
		call := "Solution()." + signature.Function + "(" + strings.Join(args, ", ") + ")"
		if canonicalType(signature.Returns) == "void" && len(signature.OutputParams) > 0 {
			builder.WriteString("        " + call + ";\n")
			outputIndex := -1
			for paramIndex, parameter := range signature.Parameters {
				if parameter.Name == signature.OutputParams[0] {
					outputIndex = paramIndex
					break
				}
			}
			if outputIndex >= 0 {
				builder.WriteString(fmt.Sprintf("        return CaseResult{jsonValue(arg%d), \"\", %s};\n", outputIndex, hiddenLiteral))
			} else {
				builder.WriteString("        return CaseResult{\"null\", \"missing output parameter\", " + hiddenLiteral + "};\n")
			}
			return builder.String(), nil
		}
		builder.WriteString("        auto result = " + call + ";\n")
		builder.WriteString("        return CaseResult{jsonValue(result), \"\", " + hiddenLiteral + "};\n")
		return builder.String(), nil
	}
}

func cppConstructorArgs(params []model.Parameter, input interface{}) string {
	values := cppSlice(input)
	parts := make([]string, 0, len(params))
	for index, parameter := range params {
		if index < len(values) {
			parts = append(parts, cppLiteral(parameter.Type, values[index]))
		}
	}
	return strings.Join(parts, ", ")
}

func cppMethodArgs(params []model.Parameter, input interface{}) string {
	values := cppSlice(input)
	parts := make([]string, 0, len(params))
	for index, parameter := range params {
		if index < len(values) {
			parts = append(parts, cppLiteral(parameter.Type, values[index]))
		}
	}
	return strings.Join(parts, ", ")
}
