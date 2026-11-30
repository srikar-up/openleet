package runner

import "strings"

// canonicalType normalizes the signature aliases used by generated problems.
func canonicalType(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	value = strings.ReplaceAll(value, " ", "")
	if strings.HasSuffix(value, "[]") {
		return canonicalType(strings.TrimSuffix(value, "[]")) + "[]"
	}
	if strings.HasPrefix(value, "list<") && strings.HasSuffix(value, ">") {
		return canonicalType(value[len("list<"):len(value)-1]) + "[]"
	}
	switch value {
	case "integer", "int", "long", "longlong", "short", "byte":
		return "int"
	case "bool", "boolean":
		return "bool"
	case "string", "str":
		return "string"
	case "double", "float", "number":
		return "double"
	case "character", "char":
		return "char"
	case "listnode":
		return "listnode"
	case "treenode":
		return "treenode"
	case "node", "graph", "graphnode":
		return "graph"
	case "void", "none", "null":
		return "void"
	default:
		return value
	}
}

func typeIsList(spec string) bool { return strings.HasSuffix(spec, "[]") }

func typeElement(spec string) string { return strings.TrimSuffix(spec, "[]") }
