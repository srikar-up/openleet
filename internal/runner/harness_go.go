package runner

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"

	"openleet/internal/model"
)

func (h *Harness) generateGo(problem *model.Problem, userCode string) (map[string]string, string, error) {
	fixtures, err := fixturesJSON(problem)
	if err != nil {
		return nil, "", err
	}
	entryName, paramNames, err := goEntry(problem, userCode)
	if err != nil {
		if driver := problemDriver(problem); driver == model.DriverTreeCodec || driver == model.DriverOperations {
			entryName = "func() {}"
			paramNames = nil
			err = nil
		}
	}
	if err != nil {
		return nil, "", err
	}
	signature := problem.Signature
	driver := problemDriver(problem)
	outputParams := make([]string, 0, len(signature.OutputParams))
	for _, name := range signature.OutputParams {
		outputParams = append(outputParams, strconv.Quote(name))
	}
	paramsList := make([]string, 0, len(paramNames))
	for _, name := range paramNames {
		paramsList = append(paramsList, strconv.Quote(name))
	}

	helpers := ""
	if typeNeeded(signature, "treenode", driver) && !strings.Contains(userCode, "type TreeNode struct") {
		helpers += "type TreeNode struct {\n\tVal   int\n\tLeft  *TreeNode\n\tRight *TreeNode\n}\n\n"
	}
	if typeNeeded(signature, "listnode", driver) && !strings.Contains(userCode, "type ListNode struct") {
		helpers += "type ListNode struct {\n\tVal  int\n\tNext *ListNode\n}\n\n"
	}
	if typeNeeded(signature, "graph", driver) && !strings.Contains(userCode, "type Node struct") {
		helpers += "type Node struct {\n\tVal       int\n\tNeighbors []*Node\n}\n\n"
	}

	operations := ""
	if driver == model.DriverOperations {
		operations, err = goOperations(problem)
		if err != nil {
			return nil, "", err
		}
	}

	var b strings.Builder
	b.WriteString(`package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"
)

type fixture struct {
	ID     string          ` + "`json:\"id\"`" + `
	Input  json.RawMessage ` + "`json:\"input\"`" + `
	Hidden bool            ` + "`json:\"is_hidden\"`" + `
}

type caseResult struct {
	TestCaseID string      ` + "`json:\"test_case_id\"`" + `
	Actual     interface{} ` + "`json:\"actual\"`" + `
	Error      string      ` + "`json:\"error,omitempty\"`" + `
	DurationMs float64     ` + "`json:\"duration_ms\"`" + `
	IsHidden   bool        ` + "`json:\"is_hidden\"`" + `
}

var fixturesJSON = `)
	b.WriteString(strconv.Quote(fixtures))
	b.WriteString(`
var userFunc = `)
	b.WriteString(entryName)
	b.WriteString(`
var paramNames = []string{`)
	b.WriteString(strings.Join(paramsList, ", "))
	b.WriteString(`}
var outputParams = []string{`)
	b.WriteString(strings.Join(outputParams, ", "))
	b.WriteString(`}
var openleetBadVersion int

func isBadVersion(version int) bool { return version >= openleetBadVersion }

func decodeInput(raw json.RawMessage) (interface{}, error) {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var value interface{}
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

func asInt(value interface{}) int {
	switch typed := value.(type) {
	case json.Number:
		n, _ := typed.Int64()
		return int(n)
	case float64:
		return int(typed)
	case int:
		return typed
	case int64:
		return int(typed)
	case reflect.Value:
		return asInt(typed.Interface())
	default:
		return 0
	}
}

func asFloat(value interface{}) float64 {
	switch typed := value.(type) {
	case json.Number:
		n, _ := typed.Float64()
		return n
	case float64:
		return typed
	case int:
		return float64(typed)
	case reflect.Value:
		return asFloat(typed.Interface())
	default:
		return 0
	}
}

func asString(value interface{}) string {
	if typed, ok := value.(string); ok {
		return typed
	}
	if typed, ok := value.(reflect.Value); ok {
		return asString(typed.Interface())
	}
	return fmt.Sprint(value)
}

func asBool(value interface{}) bool {
	if typed, ok := value.(bool); ok {
		return typed
	}
	if typed, ok := value.(reflect.Value); ok {
		return asBool(typed.Interface())
	}
	return false
}

func asStrings(value interface{}) []string {
	if typed, ok := value.([]string); ok {
		return typed
	}
	items, _ := value.([]interface{})
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, asString(item))
	}
	return out
}

func asInts(value interface{}) []int {
	if typed, ok := value.([]int); ok {
		return typed
	}
	items, _ := value.([]interface{})
	out := make([]int, 0, len(items))
	for _, item := range items {
		out = append(out, asInt(item))
	}
	return out
}

func asIntMatrix(value interface{}) [][]int {
	if typed, ok := value.([][]int); ok {
		return typed
	}
	items, _ := value.([]interface{})
	out := make([][]int, 0, len(items))
	for _, item := range items {
		out = append(out, asInts(item))
	}
	return out
}

func asStringMatrix(value interface{}) [][]string {
	if typed, ok := value.([][]string); ok {
		return typed
	}
	items, _ := value.([]interface{})
	out := make([][]string, 0, len(items))
	for _, item := range items {
		out = append(out, asStrings(item))
	}
	return out
}

func fieldValue(value reflect.Value, name string) reflect.Value {
	if !value.IsValid() {
		return reflect.Value{}
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return value.FieldByName(name)
}

func buildTreeValue(raw interface{}, target reflect.Type) reflect.Value {
	values, _ := raw.([]interface{})
	if len(values) == 0 || values[0] == nil {
		return reflect.Zero(target)
	}
	elem := target.Elem()
	root := reflect.New(elem)
	root.Elem().FieldByName("Val").SetInt(int64(asInt(values[0])))
	queue := []reflect.Value{root}
	index := 1
	for len(queue) > 0 && index < len(values) {
		node := queue[0]
		queue = queue[1:]
		if index < len(values) && values[index] != nil {
			child := reflect.New(elem)
			child.Elem().FieldByName("Val").SetInt(int64(asInt(values[index])))
			node.Elem().FieldByName("Left").Set(child)
			queue = append(queue, child)
		}
		index++
		if index < len(values) && values[index] != nil {
			child := reflect.New(elem)
			child.Elem().FieldByName("Val").SetInt(int64(asInt(values[index])))
			node.Elem().FieldByName("Right").Set(child)
			queue = append(queue, child)
		}
		index++
	}
	return root
}

func treeValuesValue(root reflect.Value) []interface{} {
	out := []interface{}{}
	if !root.IsValid() || (root.Kind() == reflect.Pointer && root.IsNil()) {
		return out
	}
	queue := []reflect.Value{root}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		if !node.IsValid() || (node.Kind() == reflect.Pointer && node.IsNil()) {
			out = append(out, nil)
			continue
		}
		out = append(out, fieldValue(node, "Val").Interface())
		queue = append(queue, fieldValue(node, "Left"), fieldValue(node, "Right"))
	}
	for len(out) > 0 && out[len(out)-1] == nil {
		out = out[:len(out)-1]
	}
	return out
}

func buildListValue(raw interface{}, target reflect.Type) reflect.Value {
	values, _ := raw.([]interface{})
	elem := target.Elem()
	var head, tail reflect.Value
	for _, value := range values {
		node := reflect.New(elem)
		node.Elem().FieldByName("Val").SetInt(int64(asInt(value)))
		if !head.IsValid() {
			head, tail = node, node
		} else {
			tail.Elem().FieldByName("Next").Set(node)
			tail = node
		}
	}
	if !head.IsValid() {
		return reflect.Zero(target)
	}
	return head
}

func listValuesValue(head reflect.Value) []interface{} {
	out := []interface{}{}
	for head.IsValid() && !(head.Kind() == reflect.Pointer && head.IsNil()) {
		out = append(out, fieldValue(head, "Val").Interface())
		head = fieldValue(head, "Next")
	}
	return out
}

func buildGraphValue(raw interface{}, target reflect.Type) reflect.Value {
	items, _ := raw.([]interface{})
	if len(items) == 0 {
		return reflect.Zero(target)
	}
	elem := target.Elem()
	nodes := make([]reflect.Value, len(items))
	for index := range nodes {
		nodes[index] = reflect.New(elem)
		nodes[index].Elem().FieldByName("Val").SetInt(int64(index + 1))
	}
	for index, item := range items {
		neighbors := nodes[index].Elem().FieldByName("Neighbors")
		neighborType := neighbors.Type().Elem()
		for _, value := range asInts(item) {
			neighbors.Set(reflect.Append(neighbors, nodes[value-1].Convert(neighborType)))
		}
	}
	return nodes[0]
}

func graphValuesValue(node reflect.Value) [][]int {
	if !node.IsValid() || (node.Kind() == reflect.Pointer && node.IsNil()) {
		return [][]int{}
	}
	nodes := map[int]reflect.Value{}
	queue := []reflect.Value{node}
	nodes[asInt(fieldValue(node, "Val").Interface())] = node
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		neighbors := fieldValue(current, "Neighbors")
		for index := 0; index < neighbors.Len(); index++ {
			neighbor := neighbors.Index(index)
			value := asInt(fieldValue(neighbor, "Val").Interface())
			if _, ok := nodes[value]; !ok {
				nodes[value] = neighbor
				queue = append(queue, neighbor)
			}
		}
	}
	out := make([][]int, 0, len(nodes))
	for value := 1; value <= len(nodes); value++ {
		neighbors := []int{}
		entry := fieldValue(nodes[value], "Neighbors")
		for index := 0; index < entry.Len(); index++ {
			neighbors = append(neighbors, asInt(fieldValue(entry.Index(index), "Val").Interface()))
		}
		out = append(out, neighbors)
	}
	return out
}

func findNodeValue(root reflect.Value, value int) reflect.Value {
	stack := []reflect.Value{root}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !node.IsValid() || (node.Kind() == reflect.Pointer && node.IsNil()) {
			continue
		}
		if asInt(fieldValue(node, "Val").Interface()) == value {
			return node
		}
		stack = append(stack, fieldValue(node, "Left"), fieldValue(node, "Right"))
	}
	return reflect.Value{}
}

func toJSONValue(value reflect.Value) interface{} {
	if !value.IsValid() {
		return nil
	}
	for value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		name := value.Type().Elem().Name()
		switch name {
		case "TreeNode":
			return treeValuesValue(value)
		case "ListNode":
			return listValuesValue(value)
		case "Node":
			return graphValuesValue(value)
		}
		return toJSONValue(value.Elem())
	}
	if value.Kind() == reflect.Slice {
		out := make([]interface{}, value.Len())
		for index := 0; index < value.Len(); index++ {
			out[index] = toJSONValue(value.Index(index))
		}
		return out
	}
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return value.Uint()
	case reflect.Float32, reflect.Float64:
		return value.Float()
	case reflect.String:
		return value.String()
	case reflect.Bool:
		return value.Bool()
	default:
		return value.Interface()
	}
}

func convertValue(raw interface{}, target reflect.Type, index int) (reflect.Value, error) {
	if target.Kind() == reflect.Pointer {
		name := target.Elem().Name()
		switch name {
		case "TreeNode":
			return buildTreeValue(raw, target), nil
		case "ListNode":
			return buildListValue(raw, target), nil
		case "Node":
			return buildGraphValue(raw, target), nil
		}
	}
	if target.Kind() == reflect.Slice {
		items, _ := raw.([]interface{})
		out := reflect.MakeSlice(target, 0, len(items))
		for _, item := range items {
			converted, err := convertValue(item, target.Elem(), -1)
			if err != nil {
				return reflect.Value{}, err
			}
			out = reflect.Append(out, converted)
		}
		return out, nil
	}
	switch target.Kind() {
	case reflect.String:
		return reflect.ValueOf(asString(raw)).Convert(target), nil
	case reflect.Bool:
		return reflect.ValueOf(asBool(raw)).Convert(target), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflect.ValueOf(asInt(raw)).Convert(target), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return reflect.ValueOf(uint64(asInt(raw))).Convert(target), nil
	case reflect.Float32, reflect.Float64:
		return reflect.ValueOf(asFloat(raw)).Convert(target), nil
	case reflect.Interface:
		return reflect.ValueOf(raw), nil
	default:
		return reflect.Zero(target), fmt.Errorf("unsupported parameter type %s at %d", target, index)
	}
}

func callFunction(input interface{}, names []string, extra ...reflect.Value) (reflect.Value, error) {
	fn := reflect.ValueOf(userFunc)
	if len(extra) > 0 {
		return fn.Call(extra)[0], nil
	}
	object, ok := input.(map[string]interface{})
	if !ok {
		return reflect.Value{}, fmt.Errorf("expected named input object")
	}
	args := make([]reflect.Value, 0, fn.Type().NumIn())
	for index := 0; index < fn.Type().NumIn(); index++ {
		name := ""
		if index < len(names) {
			name = names[index]
		}
		raw, exists := object[name]
		if !exists {
			return reflect.Value{}, fmt.Errorf("missing argument %q", name)
		}
		converted, err := convertValue(raw, fn.Type().In(index), index)
		if err != nil {
			return reflect.Value{}, err
		}
		args = append(args, converted)
	}
	result := fn.Call(args)
	if len(result) == 0 {
		return reflect.Value{}, nil
	}
	return result[0], nil
}

func runCase(test fixture) (result caseResult) {
	started := time.Now()
	result = caseResult{TestCaseID: test.ID, IsHidden: test.Hidden}
	defer func() {
		if recovered := recover(); recovered != nil {
			result.Error = fmt.Sprintf("panic: %v", recovered)
			result.Actual = nil
		}
		result.DurationMs = float64(time.Since(started).Microseconds()) / 1000.0
	}()
	input, err := decodeInput(test.Input)
	if err != nil {
		result.Error = err.Error()
		return result
	}
`)
	if driver == model.DriverOperations {
		b.WriteString(operations)
	} else if driver == model.DriverBadVersion {
		b.WriteString(`
	object := input.(map[string]interface{})
	openleetBadVersion = asInt(object["bad"])
	actual, err := callFunction(object, []string{"n"})
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Actual = toJSONValue(actual)
`)
	} else if driver == model.DriverTreeLCA {
		b.WriteString(`
	object := input.(map[string]interface{})
	root := buildTreeValue(object["root"], reflect.TypeOf(userFunc).In(0))
	pNode := findNodeValue(root, asInt(object["p"]))
	qNode := findNodeValue(root, asInt(object["q"]))
	pArg := pNode
	qArg := qNode
	if reflect.TypeOf(userFunc).In(1).Kind() != reflect.Pointer {
		pArg = reflect.ValueOf(asInt(object["p"]))
	}
	if reflect.TypeOf(userFunc).In(2).Kind() != reflect.Pointer {
		qArg = reflect.ValueOf(asInt(object["q"]))
	}
	actual, err := callFunction(object, nil, root, pArg, qArg)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Actual = toJSONValue(fieldValue(actual, "Val"))
`)
	} else if driver == model.DriverGraphClone {
		b.WriteString(`
	object := input.(map[string]interface{})
	node := buildGraphValue(object["adjList"], reflect.TypeOf(userFunc).In(0))
	actual, err := callFunction(object, nil, node)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Actual = graphValuesValue(actual)
`)
	} else if driver == model.DriverTreeCodec {
		b.WriteString(`
	object := input.(map[string]interface{})
	codec := Codec{}
	root := buildTreeValue(object["root"], reflect.TypeOf((*TreeNode)(nil)))
	encoded := codec.serialize(root.Interface().(*TreeNode))
	decoded := codec.deserialize(encoded)
	result.Actual = treeValuesValue(reflect.ValueOf(decoded))
`)
	} else if driver == model.DriverLinkedListCycle {
		b.WriteString(`
	object := input.(map[string]interface{})
	head := buildListValue(object["head"], reflect.TypeOf(userFunc).In(0))
	pos := asInt(object["pos"])
	if head.IsValid() && pos >= 0 {
		tail := head
		for !fieldValue(tail, "Next").IsNil() {
			tail = fieldValue(tail, "Next")
		}
		node := head
		for index := 0; index < pos && node.IsValid(); index++ {
			node = fieldValue(node, "Next")
		}
		tail.Elem().FieldByName("Next").Set(node)
	}
	actual, err := callFunction(object, nil, head)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Actual = toJSONValue(actual)
`)
	} else {
		b.WriteString(`
	actual, err := callFunction(input, paramNames)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Actual = toJSONValue(actual)
	if !actual.IsValid() && len(outputParams) > 0 {
		if object, ok := input.(map[string]interface{}); ok {
			if raw, exists := object[outputParams[0]]; exists {
				result.Actual = toJSONValue(reflect.ValueOf(raw))
			}
		}
	}
`)
	}
	b.WriteString(`
	return result
}

func main() {
	var tests []fixture
	if err := json.Unmarshal([]byte(fixturesJSON), &tests); err != nil {
		fmt.Fprintln(os.Stderr, "fixture parse:", err)
		os.Exit(1)
	}
	for _, test := range tests {
		payload, _ := json.Marshal(runCase(test))
		fmt.Println("__OPENLEET_RESULT__" + string(payload))
	}
}
`)
	files := map[string]string{
		"main.go": b.String(),
		"user.go": userCode,
		"go.mod":  "module openleet_run\n\ngo 1.21\n",
	}
	if helpers != "" {
		files["helpers.go"] = "package main\n\n" + helpers
	}
	return files, "main.go", nil
}

func typeNeeded(signature model.Signature, kind string, driver model.Driver) bool {
	if kind == "treenode" && (driver == model.DriverTreeCodec || driver == model.DriverTreeLCA) {
		return true
	}
	if kind == "listnode" && driver == model.DriverLinkedListCycle {
		return true
	}
	if kind == "graph" && driver == model.DriverGraphClone {
		return true
	}
	check := func(spec string) bool { return canonicalType(spec) == kind }
	if check(signature.Returns) {
		return true
	}
	for _, parameter := range signature.Parameters {
		if check(parameter.Type) {
			return true
		}
	}
	for _, method := range signature.Methods {
		if check(method.Returns) {
			return true
		}
		for _, parameter := range method.Parameters {
			if check(parameter.Type) {
				return true
			}
		}
	}
	return false
}

func goEntry(problem *model.Problem, userCode string) (string, []string, error) {
	if problem.Signature.Function != "" {
		names := make([]string, 0, len(problem.Signature.Parameters))
		for _, parameter := range problem.Signature.Parameters {
			names = append(names, parameter.Name)
		}
		return problem.Signature.Function, names, nil
	}
	source := userCode
	if !strings.Contains(source, "package ") {
		source = "package main\n\n" + source
	}
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, "user.go", source, 0)
	if err != nil {
		return "", nil, fmt.Errorf("parse Go solution: %w", err)
	}
	slug := camelCase(problem.Slug)
	var chosen *ast.FuncDecl
	for _, declaration := range node.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name == "main" || fn.Name.Name == "init" {
			continue
		}
		if fn.Name.Name == slug {
			chosen = fn
			break
		}
		if chosen == nil {
			chosen = fn
		}
	}
	if chosen == nil {
		return "", nil, fmt.Errorf("no user function found in Go code")
	}
	var names []string
	if chosen.Type.Params != nil {
		for _, field := range chosen.Type.Params.List {
			if len(field.Names) == 0 {
				names = append(names, "")
				continue
			}
			for _, name := range field.Names {
				names = append(names, name.Name)
			}
		}
	}
	return chosen.Name.Name, names, nil
}

func goOperations(problem *model.Problem) (string, error) {
	signature := problem.Signature
	if signature.ClassName == "" || len(signature.Methods) == 0 {
		return "", fmt.Errorf("operations driver requires class_name and methods")
	}
	var builder strings.Builder
	builder.WriteString(`
	object := input.(map[string]interface{})
	operations := object["operations"].([]interface{})
	arguments := object["arguments"].([]interface{})
`)
	builder.WriteString("\tvar instance " + signature.ClassName + "\n")
	builder.WriteString("\toutputs := []interface{}{}\n")
	builder.WriteString("\tfor index, operation := range operations {\n")
	builder.WriteString("\t\targs := arguments[index].([]interface{})\n")
	builder.WriteString("\t\tswitch operation {\n")
	constructorArgs := make([]string, 0, len(signature.Parameters))
	for index, parameter := range signature.Parameters {
		constructorArgs = append(constructorArgs, fmt.Sprintf("as%s(args[%d])", goConverter(parameter.Type), index))
	}
	builder.WriteString("\t\tcase \"" + signature.ClassName + "\":\n")
	builder.WriteString("\t\t\tinstance = Constructor(" + strings.Join(constructorArgs, ", ") + ")\n")
	builder.WriteString("\t\t\toutputs = append(outputs, nil)\n")
	for _, method := range signature.Methods {
		callArgs := make([]string, 0, len(method.Parameters))
		for index, parameter := range method.Parameters {
			callArgs = append(callArgs, fmt.Sprintf("as%s(args[%d])", goConverter(parameter.Type), index))
		}
		builder.WriteString("\t\tcase \"" + method.Name + "\":\n")
		call := "instance." + method.Name + "(" + strings.Join(callArgs, ", ") + ")"
		if canonicalType(method.Returns) == "void" {
			builder.WriteString("\t\t\t" + call + "\n")
			builder.WriteString("\t\t\toutputs = append(outputs, nil)\n")
		} else {
			builder.WriteString("\t\t\toutputs = append(outputs, toJSONValue(reflect.ValueOf(" + call + ")))\n")
		}
	}
	builder.WriteString("\t\tdefault:\n")
	builder.WriteString("\t\t\tresult.Error = \"unknown operation: \" + operation.(string)\n")
	builder.WriteString("\t\t\treturn result\n")
	builder.WriteString("\t\t}\n\t}\n")
	builder.WriteString("\tresult.Actual = outputs\n")
	return builder.String(), nil
}

func goConverter(spec string) string {
	switch canonicalType(spec) {
	case "int":
		return "Int"
	case "double":
		return "Float"
	case "bool":
		return "Bool"
	case "string", "char":
		return "String"
	case "int[]":
		return "Ints"
	case "int[][]":
		return "IntMatrix"
	case "string[]":
		return "Strings"
	case "string[][]":
		return "StringMatrix"
	default:
		return "String"
	}
}
