package runner

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"openleet/internal/model"
)

func (h *Harness) generatePython(problem *model.Problem, userCode string) (map[string]string, string, error) {
	fixtures, err := fixturesJSON(problem)
	if err != nil {
		return nil, "", err
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(fixtures))
	driver := problemDriver(problem)
	signature := problem.Signature
	params := make([]string, 0, len(signature.Parameters))
	for _, parameter := range signature.Parameters {
		params = append(params, fmt.Sprintf("%q: %q", parameter.Name, canonicalType(parameter.Type)))
	}
	methods := make([]string, 0, len(signature.Methods))
	for _, method := range signature.Methods {
		methodParams := make([]string, 0, len(method.Parameters))
		for _, parameter := range method.Parameters {
			methodParams = append(methodParams, fmt.Sprintf("%q: %q", parameter.Name, canonicalType(parameter.Type)))
		}
		methods = append(methods, fmt.Sprintf("{%q: {%s}, %q: %q}", method.Name, strings.Join(methodParams, ", "), "returns", canonicalType(method.Returns)))
	}
	outputParams := make([]string, 0, len(signature.OutputParams))
	for _, name := range signature.OutputParams {
		outputParams = append(outputParams, strconv.Quote(name))
	}

	var b strings.Builder
	b.WriteString(`#!/usr/bin/env python3
import base64
import inspect
import json
import os
import sys
import time
import traceback

import solution

_FIXTURES = json.loads(base64.b64decode("`)
	b.WriteString(encoded)
	b.WriteString(`").decode("utf-8"))
_DRIVER = `)
	b.WriteString(strconv.Quote(string(driver)))
	b.WriteString(`
_FUNCTION = `)
	b.WriteString(strconv.Quote(signature.Function))
	b.WriteString(`
_CLASS = `)
	b.WriteString(strconv.Quote(signature.ClassName))
	b.WriteString(`
_PARAMS = {`)
	b.WriteString(strings.Join(params, ", "))
	b.WriteString(`}
_METHODS = [`)
	b.WriteString(strings.Join(methods, ", "))
	b.WriteString(`]
_OUTPUT_PARAMS = [`)
	b.WriteString(strings.Join(outputParams, ", "))
	b.WriteString(`]
_SLUG = `)
	b.WriteString(strconv.Quote(problem.Slug))
	b.WriteString(`

class TreeNode:
    def __init__(self, val=0, left=None, right=None):
        self.val = val
        self.left = left
        self.right = right

class ListNode:
    def __init__(self, val=0, next=None):
        self.val = val
        self.next = next

class Node:
    def __init__(self, val=0, neighbors=None):
        self.val = val
        self.neighbors = neighbors if neighbors is not None else []

def _build_tree(values):
    if not values:
        return None
    root = TreeNode(values[0])
    queue = [root]
    index = 1
    while queue and index < len(values):
        node = queue.pop(0)
        if index < len(values) and values[index] is not None:
            node.left = TreeNode(values[index])
            queue.append(node.left)
        index += 1
        if index < len(values) and values[index] is not None:
            node.right = TreeNode(values[index])
            queue.append(node.right)
        index += 1
    return root

def _tree_values(root):
    if root is None:
        return []
    out = []
    queue = [root]
    while queue:
        node = queue.pop(0)
        if node is None:
            out.append(None)
            continue
        out.append(node.val)
        queue.append(getattr(node, "left", None))
        queue.append(getattr(node, "right", None))
    while out and out[-1] is None:
        out.pop()
    return out

def _build_list(values):
    head = None
    tail = None
    for value in values:
        node = ListNode(value)
        if head is None:
            head = tail = node
        else:
            tail.next = node
            tail = node
    return head

def _list_values(head):
    out = []
    seen = 0
    while head is not None and seen < 100000:
        out.append(head.val)
        head = head.next
        seen += 1
    return out

def _build_graph(adjacency):
    if not adjacency:
        return None
    nodes = [Node(i + 1) for i in range(len(adjacency))]
    for index, neighbors in enumerate(adjacency):
        nodes[index].neighbors = [nodes[value - 1] for value in neighbors]
    return nodes[0]

def _graph_values(node):
    if node is None:
        return []
    nodes = {}
    queue = [node]
    nodes[node.val] = node
    while queue:
        current = queue.pop(0)
        for neighbor in current.neighbors:
            if neighbor.val not in nodes:
                nodes[neighbor.val] = neighbor
                queue.append(neighbor)
    return [[neighbor.val for neighbor in nodes[value].neighbors] for value in sorted(nodes)]

def _convert(spec, value):
    if spec.endswith("[]"):
        inner = spec[:-2]
        return [_convert(inner, item) for item in value]
    if spec == "treenode":
        return _build_tree(value)
    if spec == "listnode":
        return _build_list(value)
    if spec == "graph":
        return _build_graph(value)
    return value

def _json(value):
    if value is None or isinstance(value, (str, int, float, bool)):
        return value
    if isinstance(value, list):
        return [_json(item) for item in value]
    if isinstance(value, TreeNode) or (hasattr(value, "val") and (hasattr(value, "left") or hasattr(value, "right"))):
        return _tree_values(value)
    if isinstance(value, ListNode) or (hasattr(value, "val") and hasattr(value, "next")):
        return _list_values(value)
    if isinstance(value, Node) or (hasattr(value, "val") and hasattr(value, "neighbors")):
        return _graph_values(value)
    return value

def _find_node(root, value):
    stack = [root]
    while stack:
        node = stack.pop()
        if node is None:
            continue
        if node.val == value:
            return node
        stack.append(getattr(node, "left", None))
        stack.append(getattr(node, "right", None))
    raise ValueError("node not found: %s" % value)

def _method(obj, name):
    if hasattr(obj, name):
        return getattr(obj, name)
    wanted = name.replace("_", "").replace("-", "").lower()
    for candidate in dir(obj):
        if candidate.startswith("_"):
            continue
        if candidate.replace("_", "").replace("-", "").lower() == wanted:
            return getattr(obj, candidate)
    raise AttributeError("method not found: " + name)

def _resolve_function():
    if _FUNCTION:
        if hasattr(solution, _FUNCTION):
            return getattr(solution, _FUNCTION)
        if hasattr(solution, "Solution"):
            return _method(solution.Solution(), _FUNCTION)
        raise AttributeError("solution function not found: " + _FUNCTION)
    wanted = _SLUG.replace("_", "").replace("-", "").lower()
    if hasattr(solution, "Solution"):
        instance = solution.Solution()
        for candidate in dir(instance):
            if candidate.startswith("_"):
                continue
            if candidate.replace("_", "").replace("-", "").lower() == wanted:
                return getattr(instance, candidate)
        methods = [getattr(instance, name) for name in dir(instance) if not name.startswith("_") and callable(getattr(instance, name))]
        if methods:
            return methods[0]
    for candidate in dir(solution):
        if candidate.startswith("_"):
            continue
        value = getattr(solution, candidate)
        if callable(value) and candidate.replace("_", "").replace("-", "").lower() == wanted:
            return value
    raise AttributeError("no solution callable found")

def _build_args(input_value, specs):
    if isinstance(input_value, dict):
        args = {}
        for name, spec in specs.items():
            if name in input_value:
                args[name] = _convert(spec, input_value[name])
        return args, None
    if isinstance(input_value, list):
        return None, [_convert(spec, value) for spec, value in zip(specs.values(), input_value)]
    return None, [_convert(next(iter(specs.values())), input_value)]

def _invoke(fn, input_value, specs):
    if not specs:
        if isinstance(input_value, dict):
            return fn(**input_value), input_value
        if isinstance(input_value, list):
            return fn(*input_value), input_value
        return fn(input_value), input_value
    kwargs, positional = _build_args(input_value, specs)
    if kwargs is not None:
        return fn(**kwargs), kwargs
    return fn(*positional), positional

def _run_case(case):
    started = time.monotonic()
    actual = None
    error = ""
    try:
        input_value = case["input"]
        if _DRIVER == "operations":
            operations = input_value["operations"]
            arguments = input_value["arguments"]
            instance = None
            outputs = []
            for operation, args in zip(operations, arguments):
                if operation == operations[0]:
                    instance = getattr(solution, _CLASS)(*args)
                    outputs.append(None)
                else:
                    method = _method(instance, operation)
                    outputs.append(_json(method(*args)))
            actual = outputs
        elif _DRIVER == "bad_version":
            bad = input_value["bad"]
            setattr(solution, "isBadVersion", lambda version, bad=bad: version >= bad)
            fn = _resolve_function()
            actual = fn(input_value["n"])
        elif _DRIVER == "tree_lca":
            root = _build_tree(input_value["root"])
            p = _find_node(root, input_value["p"])
            q = _find_node(root, input_value["q"])
            fn = _resolve_function()
            node = fn(root, p, q)
            actual = None if node is None else node.val
        elif _DRIVER == "graph_clone":
            node = _build_graph(input_value["adjList"])
            fn = _resolve_function()
            actual = _graph_values(fn(node))
        elif _DRIVER == "tree_codec":
            codec = getattr(solution, "Codec")()
            encoded = codec.serialize(_build_tree(input_value["root"]))
            actual = _tree_values(codec.deserialize(encoded))
        elif _DRIVER == "linked_list_cycle":
            head = _build_list(input_value.get("head", []))
            pos = input_value.get("pos", -1)
            if head is not None and pos >= 0:
                tail = head
                while tail.next is not None:
                    tail = tail.next
                node = head
                for _ in range(pos):
                    node = node.next
                tail.next = node
            fn = _resolve_function()
            actual = fn(head)
        else:
            fn = _resolve_function()
            result, passed_args = _invoke(fn, input_value, _PARAMS)
            actual = _json(result)
            if _OUTPUT_PARAMS and result is None:
                if isinstance(passed_args, dict):
                    actual = _json(passed_args[_OUTPUT_PARAMS[0]])
                else:
                    names = list(_PARAMS)
                    actual = _json(passed_args[names.index(_OUTPUT_PARAMS[0])])
    except Exception:
        error = traceback.format_exc()
    elapsed = (time.monotonic() - started) * 1000.0
    return {
        "test_case_id": case["id"],
        "actual": actual,
        "error": error,
        "duration_ms": round(elapsed, 3),
        "is_hidden": bool(case.get("is_hidden", False)),
    }

for _case in _FIXTURES:
    print("__OPENLEET_RESULT__" + json.dumps(_run_case(_case), ensure_ascii=False))
`)
	return map[string]string{
		"harness.py":  b.String(),
		"solution.py": userCode,
	}, "harness.py", nil
}
