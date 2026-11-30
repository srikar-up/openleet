package runner

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"openleet/internal/model"
)

func javaType(spec string) string {
	canonical := canonicalType(spec)
	if typeIsList(canonical) {
		inner := typeElement(canonical)
		switch inner {
		case "int":
			return "int[]"
		case "string":
			return "String[]"
		case "char":
			return "char[]"
		case "listnode":
			return "ListNode[]"
		default:
			if typeIsList(inner) {
				switch typeElement(inner) {
				case "int":
					return "int[][]"
				case "string":
					return "String[][]"
				case "char":
					return "char[][]"
				}
			}
		}
	}
	switch canonical {
	case "int":
		return "int"
	case "double":
		return "double"
	case "bool":
		return "boolean"
	case "string":
		return "String"
	case "char":
		return "char"
	case "treenode":
		return "TreeNode"
	case "listnode":
		return "ListNode"
	case "graph":
		return "Node"
	case "void":
		return "void"
	default:
		return "Object"
	}
}

func javaInt(value interface{}) int {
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

func javaSlice(value interface{}) []interface{} {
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

func javaLiteral(spec string, value interface{}) string {
	canonical := canonicalType(spec)
	if typeIsList(canonical) {
		inner := typeElement(canonical)
		items := javaSlice(value)
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, javaLiteral(inner, item))
		}
		elementType := javaType(inner)
		if inner == "char" {
			elementType = "char"
		}
		return "new " + elementType + "[]{" + strings.Join(parts, ", ") + "}"
	}
	switch canonical {
	case "int":
		return strconv.Itoa(javaInt(value))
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
		return strconv.Quote(typed)
	case "char":
		typed, _ := value.(string)
		if typed == "" {
			return "'\\0'"
		}
		return "'" + strings.ReplaceAll(typed[:1], "'", "\\'") + "'"
	case "treenode":
		items := javaSlice(value)
		parts := make([]string, 0, len(items))
		for _, item := range items {
			if item == nil {
				parts = append(parts, "null")
			} else {
				parts = append(parts, strconv.Itoa(javaInt(item)))
			}
		}
		return "tree(new Integer[]{" + strings.Join(parts, ", ") + "})"
	case "listnode":
		items := javaSlice(value)
		parts := make([]string, 0, len(items))
		for _, item := range items {
			parts = append(parts, strconv.Itoa(javaInt(item)))
		}
		return "list(new int[]{" + strings.Join(parts, ", ") + "})"
	case "graph":
		items := javaSlice(value)
		rows := make([]string, 0, len(items))
		for _, item := range items {
			neighbors := javaSlice(item)
			values := make([]string, 0, len(neighbors))
			for _, neighbor := range neighbors {
				values = append(values, strconv.Itoa(javaInt(neighbor)))
			}
			rows = append(rows, "new int[]{"+strings.Join(values, ", ")+"}")
		}
		return "graph(new int[][]{" + strings.Join(rows, ", ") + "})"
	default:
		return "null"
	}
}

func (h *Harness) generateJava(problem *model.Problem, userCode string) (map[string]string, string, error) {
	if problem.Signature.Function == "" && problem.Signature.ClassName == "" {
		return nil, "", fmt.Errorf("Java harness requires typed signature metadata")
	}
	driver := problemDriver(problem)
	signature := problem.Signature
	outputParams := signature.OutputParams
	haveTree := strings.Contains(userCode, "class TreeNode")
	haveList := strings.Contains(userCode, "class ListNode")
	haveNode := strings.Contains(userCode, "class Node")

	var b strings.Builder
	b.WriteString(`import java.util.*;

`)
	if !haveTree {
		b.WriteString(`class TreeNode {
    int val;
    TreeNode left;
    TreeNode right;
    TreeNode() {}
    TreeNode(int val) { this.val = val; }
    TreeNode(int val, TreeNode left, TreeNode right) { this.val = val; this.left = left; this.right = right; }
}
`)
	}
	if !haveList {
		b.WriteString(`class ListNode {
    int val;
    ListNode next;
    ListNode() {}
    ListNode(int val) { this.val = val; }
    ListNode(int val, ListNode next) { this.val = val; this.next = next; }
}
`)
	}
	if !haveNode {
		b.WriteString(`class Node {
    public int val;
    public List<Node> neighbors;
    public Node() { this(0); }
    public Node(int val) { this.val = val; this.neighbors = new ArrayList<>(); }
}
`)
	}
	b.WriteString(`
class Main {
    static int badVersion = 0;
    static boolean isBadVersion(int version) { return version >= badVersion; }

    static TreeNode tree(Integer[] values) {
        if (values.length == 0 || values[0] == null) return null;
        TreeNode root = new TreeNode(values[0]);
        List<TreeNode> queue = new ArrayList<>();
        queue.add(root);
        int index = 1;
        while (!queue.isEmpty() && index < values.length) {
            TreeNode node = queue.remove(0);
            if (index < values.length && values[index] != null) {
                node.left = new TreeNode(values[index]);
                queue.add(node.left);
            }
            index++;
            if (index < values.length && values[index] != null) {
                node.right = new TreeNode(values[index]);
                queue.add(node.right);
            }
            index++;
        }
        return root;
    }

    static ListNode list(int[] values) {
        ListNode head = null, tail = null;
        for (int value : values) {
            ListNode node = new ListNode(value);
            if (head == null) { head = tail = node; } else { tail.next = node; tail = node; }
        }
        return head;
    }

    static Node graph(int[][] adjacency) {
        if (adjacency.length == 0) return null;
        Node[] nodes = new Node[adjacency.length];
        for (int i = 0; i < nodes.length; i++) { nodes[i] = new Node(i + 1); }
        for (int i = 0; i < adjacency.length; i++) {
            for (int neighbor : adjacency[i]) { nodes[i].neighbors.add(nodes[neighbor - 1]); }
        }
        return nodes[0];
    }

    static TreeNode findNode(TreeNode root, int value) {
        if (root == null) return null;
        if (root.val == value) return root;
        TreeNode left = findNode(root.left, value);
        return left != null ? left : findNode(root.right, value);
    }

    static String json(Object value) {
        if (value == null) return "null";
        if (value instanceof String) return quote((String) value);
        if (value instanceof Character) return quote(String.valueOf(value));
        if (value instanceof Boolean || value instanceof Number) return String.valueOf(value);
        if (value instanceof TreeNode) {
            List<Object> out = new ArrayList<>();
            List<TreeNode> queue = new ArrayList<>();
            queue.add((TreeNode) value);
            while (!queue.isEmpty()) {
                TreeNode node = queue.remove(0);
                if (node == null) { out.add(null); continue; }
                out.add(node.val);
                queue.add(node.left);
                queue.add(node.right);
            }
            while (!out.isEmpty() && out.get(out.size() - 1) == null) out.remove(out.size() - 1);
            return json(out);
        }
        if (value instanceof ListNode) {
            List<Object> out = new ArrayList<>();
            ListNode node = (ListNode) value;
            while (node != null) { out.add(node.val); node = node.next; }
            return json(out);
        }
        if (value instanceof Node) {
            TreeMap<Integer, Node> seen = new TreeMap<>();
            List<Node> queue = new ArrayList<>();
            queue.add((Node) value);
            seen.put(((Node) value).val, (Node) value);
            while (!queue.isEmpty()) {
                Node current = queue.remove(0);
                for (Node neighbor : current.neighbors) {
                    if (!seen.containsKey(neighbor.val)) { seen.put(neighbor.val, neighbor); queue.add(neighbor); }
                }
            }
            List<Object> out = new ArrayList<>();
            for (Node node : seen.values()) {
                List<Object> neighbors = new ArrayList<>();
                for (Node neighbor : node.neighbors) neighbors.add(neighbor.val);
                out.add(neighbors);
            }
            return json(out);
        }
        if (value.getClass().isArray()) {
            List<Object> out = new ArrayList<>();
            int length = java.lang.reflect.Array.getLength(value);
            for (int i = 0; i < length; i++) out.add(java.lang.reflect.Array.get(value, i));
            return json(out);
        }
        if (value instanceof Collection) {
            List<Object> out = new ArrayList<>();
            for (Object item : (Collection<?>) value) out.add(json(item));
            return "[" + join(out) + "]";
        }
        return quote(String.valueOf(value));
    }

    static String join(List<Object> values) {
        StringBuilder builder = new StringBuilder();
        for (int i = 0; i < values.size(); i++) {
            if (i > 0) builder.append(",");
            builder.append(values.get(i));
        }
        return builder.toString();
    }

    static String quote(String value) {
        StringBuilder builder = new StringBuilder("\"");
        for (int i = 0; i < value.length(); i++) {
            char c = value.charAt(i);
            switch (c) {
                case '"': builder.append("\\\""); break;
                case '\\': builder.append("\\\\"); break;
                case '\n': builder.append("\\n"); break;
                case '\r': builder.append("\\r"); break;
                case '\t': builder.append("\\t"); break;
                default: builder.append(c);
            }
        }
        return builder.append("\"").toString();
    }

    static Object run(int index) throws Exception {
        switch (index) {
`)
	for index, test := range problem.TestCases {
		b.WriteString(fmt.Sprintf("            case %d: {\n", index))
		code, err := javaCase(problem, test.Input, driver, signature, outputParams, index)
		if err != nil {
			return nil, "", err
		}
		b.WriteString(code)
		b.WriteString("            }\n")
	}
	b.WriteString(`            default: return null;
        }
    }

    static String[] IDS = new String[]{`)
	for index, test := range problem.TestCases {
		if index > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(test.ID))
	}
	b.WriteString(`};
    static boolean[] HIDDEN = new boolean[]{`)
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

    public static void main(String[] args) {
        for (int i = 0; i < IDS.length; i++) {
            long started = System.nanoTime();
            Object actual = null;
            String error = "";
            try {
                actual = run(i);
            } catch (Throwable throwable) {
                error = throwable.toString();
            }
            double elapsed = (System.nanoTime() - started) / 1000000.0;
            System.out.println("__OPENLEET_RESULT__{\"test_case_id\":" + quote(IDS[i]) +
                ",\"actual\":" + json(actual) +
                ",\"error\":" + quote(error) +
                ",\"duration_ms\":" + elapsed +
                ",\"is_hidden\":" + HIDDEN[i] + "}");
        }
    }
}
`)
	files := map[string]string{
		"Main.java":     b.String(),
		"Solution.java": javaUserSource(problem, userCode),
	}
	return files, "Main.java", nil
}

func javaUserSource(problem *model.Problem, userCode string) string {
	if problemDriver(problem) != model.DriverBadVersion {
		return userCode
	}
	helper := "\n    static boolean isBadVersion(int version) { return Main.isBadVersion(version); }\n"
	if strings.Contains(userCode, "class Solution") && strings.Contains(userCode, "class Solution {") {
		return strings.Replace(userCode, "class Solution {", "class Solution {"+helper, 1)
	}
	return userCode
}

func javaCase(problem *model.Problem, input interface{}, driver model.Driver, signature model.Signature, outputParams []string, index int) (string, error) {
	object, _ := input.(map[string]interface{})
	if driver == model.DriverOperations {
		operations, _ := object["operations"].([]interface{})
		arguments, _ := object["arguments"].([]interface{})
		var builder strings.Builder
		builder.WriteString("                List<Object> out = new ArrayList<>();\n")
		if len(operations) == 0 {
			return "                return out;\n", nil
		}
		constructorArgs := javaArgs(signature.Parameters, arguments[0])
		builder.WriteString("                " + signature.ClassName + " obj = new " + signature.ClassName + "(" + constructorArgs + ");\n")
		builder.WriteString("                out.add(null);\n")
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
				return "", fmt.Errorf("unknown Java operation %q", name)
			}
			call := "obj." + method.Name + "(" + javaArgs(method.Parameters, arguments[opIndex]) + ")"
			if canonicalType(method.Returns) == "void" {
				builder.WriteString("                " + call + ";\n")
				builder.WriteString("                out.add(null);\n")
			} else {
				builder.WriteString("                out.add(" + call + ");\n")
			}
		}
		builder.WriteString("                return out;\n")
		return builder.String(), nil
	}
	switch driver {
	case model.DriverBadVersion:
		return fmt.Sprintf("                badVersion = %d;\n                return new Solution().firstBadVersion(%d);\n", javaInt(object["bad"]), javaInt(object["n"])), nil
	case model.DriverTreeLCA:
		root := javaLiteral("treenode", object["root"])
		pExpr := fmt.Sprintf("findNode(root, %d)", javaInt(object["p"]))
		qExpr := fmt.Sprintf("findNode(root, %d)", javaInt(object["q"]))
		if len(signature.Parameters) > 1 && canonicalType(signature.Parameters[1].Type) == "treenode" {
			// already a node expression
		} else {
			pExpr = strconv.Itoa(javaInt(object["p"]))
		}
		if len(signature.Parameters) > 2 && canonicalType(signature.Parameters[2].Type) == "treenode" {
			// already a node expression
		} else {
			qExpr = strconv.Itoa(javaInt(object["q"]))
		}
		return fmt.Sprintf("                TreeNode root = %s;\n                return new Solution().lowestCommonAncestor(root, %s, %s).val;\n", root, pExpr, qExpr), nil
	case model.DriverGraphClone:
		return "                return new Solution().cloneGraph(" + javaLiteral("graph", object["adjList"]) + ");\n", nil
	case model.DriverTreeCodec:
		return "                Codec codec = new Codec();\n                return codec.deserialize(codec.serialize(" + javaLiteral("treenode", object["root"]) + "));\n", nil
	case model.DriverLinkedListCycle:
		return fmt.Sprintf("                ListNode head = %s;\n                int pos = %d;\n                if (head != null && pos >= 0) { ListNode tail = head; while (tail.next != null) tail = tail.next; ListNode node = head; for (int i = 0; i < pos && node != null; i++) node = node.next; tail.next = node; }\n                return new Solution().hasCycle(head);\n", javaLiteral("listnode", object["head"]), javaInt(object["pos"])), nil
	default:
		if canonicalType(signature.Returns) == "void" && len(outputParams) > 0 {
			var builder strings.Builder
			for _, parameter := range signature.Parameters {
				builder.WriteString(fmt.Sprintf("                %s %s = %s;\n", javaType(parameter.Type), parameter.Name, javaLiteral(parameter.Type, object[parameter.Name])))
			}
			names := make([]string, 0, len(signature.Parameters))
			for _, parameter := range signature.Parameters {
				names = append(names, parameter.Name)
			}
			builder.WriteString("                new Solution()." + signature.Function + "(" + strings.Join(names, ", ") + ");\n")
			builder.WriteString("                return " + javaParamName(signature.Parameters, outputParams[0]) + ";\n")
			return builder.String(), nil
		}
		args := javaArgs(signature.Parameters, input)
		call := "new Solution()." + signature.Function + "(" + args + ")"
		return "                return " + call + ";\n", nil
	}
}

func javaParamName(params []model.Parameter, name string) string {
	for _, parameter := range params {
		if parameter.Name == name {
			return parameter.Name
		}
	}
	return "null"
}

func javaArgs(params []model.Parameter, input interface{}) string {
	values, _ := input.([]interface{})
	if object, ok := input.(map[string]interface{}); ok {
		parts := make([]string, 0, len(params))
		for _, parameter := range params {
			parts = append(parts, javaLiteral(parameter.Type, object[parameter.Name]))
		}
		return strings.Join(parts, ", ")
	}
	parts := make([]string, 0, len(params))
	for index, parameter := range params {
		if index < len(values) {
			parts = append(parts, javaLiteral(parameter.Type, values[index]))
		}
	}
	return strings.Join(parts, ", ")
}
