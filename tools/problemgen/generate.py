#!/usr/bin/env python3
"""Deterministic, offline generator for the Grind75 problem catalog.

Inputs (all checked in):
  tools/problemgen/manifest.json
  tools/problemgen/source/leetcode/<slug>.json
  tools/problemgen/reference.py

Outputs:
  assets/problems/<id>_<slug>/problem.json
  assets/problems/<id>_<slug>/description.md

The generator never touches the network. It fails closed when cached metadata,
official code snippets, examples, constraints, or reference solutions are
missing, and it checks every public expected value against the LeetCode
statement before writing anything.
"""

from __future__ import annotations

import ast
import html
import json
import re
import sys
from pathlib import Path
from typing import Any

ROOT = Path(__file__).resolve().parents[2]
PROBLEMS_DIR = ROOT / "assets" / "problems"
MANIFEST_PATH = ROOT / "tools" / "problemgen" / "manifest.json"
SOURCE_DIR = ROOT / "tools" / "problemgen" / "source" / "leetcode"
OVERRIDE_DIR = ROOT / "tools" / "problemgen" / "overrides"

sys.path.insert(0, str(ROOT / "tools" / "problemgen"))
import reference  # noqa: E402

SCHEMA_VERSION = 2
COLLECTION = "grind75"
EPSILON = 1e-5
LANG_SNIPPETS = {"python": "python3", "go": "golang", "java": "java", "cpp": "cpp"}
TEMPLATE_LANGS = ("python", "go", "java", "cpp")
TYPE_MAP = {
    "integer": "int",
    "double": "float",
    "boolean": "bool",
    "string": "string",
    "character": "char",
    "integer[]": "int[]",
    "integer[][]": "int[][]",
    "string[]": "string[]",
    "string[][]": "string[][]",
    "character[]": "char[]",
    "character[][]": "char[][]",
    "list<integer>": "int[]",
    "list<string>": "string[]",
    "list<list<integer>>": "int[][]",
    "list<list<string>>": "string[][]",
    "TreeNode": "treenode",
    "ListNode": "listnode",
    "ListNode[]": "listnode[]",
    "Node": "graph",
    "void": "void",
}


class GenerationError(RuntimeError):
    pass


def load_json(path: Path) -> Any:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        raise GenerationError(f"cannot read {path.relative_to(ROOT)}: {exc}") from exc


def norm_type(raw: str) -> str:
    key = raw.strip()
    if key in TYPE_MAP:
        return TYPE_MAP[key]
    lowered = key.lower()
    if lowered in TYPE_MAP:
        return TYPE_MAP[lowered]
    raise GenerationError(f"unknown LeetCode type {raw!r}")


def param(name: str, type_name: str) -> dict[str, str]:
    return {"name": name, "type": type_name}


# --------------------------------------------------------------------------- #
# Source parsing
# --------------------------------------------------------------------------- #


def strip_tags(value: str) -> str:
    value = re.sub(r"<br\s*/?>", "\n", value, flags=re.I)
    value = re.sub(r"<sup>", "^", value, flags=re.I)
    value = re.sub(r"</sup>", "", value, flags=re.I)
    value = re.sub(r"<sub>", "_", value, flags=re.I)
    value = re.sub(r"</sub>", "", value, flags=re.I)
    value = re.sub(r"<[^>]+>", "", value)
    return html.unescape(value).replace("\xa0", " ").strip()


def html_to_markdown(content: str) -> str:
    text = content
    text = re.sub(
        r"<pre>(.*?)</pre>",
        lambda m: "\n```\n" + strip_tags(m.group(1)) + "\n```\n",
        text,
        flags=re.S | re.I,
    )
    text = re.sub(r"<img[^>]*>", "", text, flags=re.I)
    text = re.sub(r"<h[1-6][^>]*>", "\n### ", text, flags=re.I)
    text = re.sub(r"</h[1-6]>", "\n", text, flags=re.I)
    text = re.sub(r"<p[^>]*>", "\n\n", text, flags=re.I)
    text = re.sub(r"</p>", "\n", text, flags=re.I)
    text = re.sub(r"<ul[^>]*>", "\n", text, flags=re.I)
    text = re.sub(r"</ul>", "\n", text, flags=re.I)
    text = re.sub(r"<ol[^>]*>", "\n", text, flags=re.I)
    text = re.sub(r"</ol>", "\n", text, flags=re.I)
    text = re.sub(r"<li[^>]*>", "\n- ", text, flags=re.I)
    text = re.sub(r"</li>", "", text, flags=re.I)
    text = re.sub(r"<strong[^>]*>|<b[^>]*>", "**", text, flags=re.I)
    text = re.sub(r"</strong>|</b>", "**", text, flags=re.I)
    text = re.sub(r"<em[^>]*>|</em>|<i[^>]*>|</i>", "", text, flags=re.I)
    text = re.sub(r"<code[^>]*>", "`", text, flags=re.I)
    text = re.sub(r"</code>", "`", text, flags=re.I)
    text = re.sub(r"<sup[^>]*>", "^", text, flags=re.I)
    text = re.sub(r"</sup>", "", text, flags=re.I)
    text = re.sub(r"<sub[^>]*>", "_", text, flags=re.I)
    text = re.sub(r"</sub>", "", text, flags=re.I)
    text = re.sub(r"<br\s*/?>", "\n", text, flags=re.I)
    text = re.sub(r"<[^>]+>", "", text)
    text = html.unescape(text)
    lines = []
    in_fence = False
    for line in text.splitlines():
        if line.strip().startswith("```"):
            in_fence = not in_fence
            lines.append("```")
            continue
        if in_fence:
            lines.append(line.rstrip())
            continue
        cleaned = re.sub(r"[ \t]+", " ", line).strip()
        lines.append(cleaned)
    out: list[str] = []
    blank = False
    for line in lines:
        if line:
            out.append(line)
            blank = False
        elif not blank:
            out.append("")
            blank = True
    return "\n".join(out).strip() + "\n"


def extract_pre_blocks(content: str) -> list[str]:
    blocks = []
    for match in re.finditer(r"<pre>(.*?)</pre>", content, flags=re.S | re.I):
        blocks.append(strip_tags(match.group(1)))
    return blocks


def extract_examples(content: str) -> tuple[list[dict[str, str]], list[str]]:
    blocks = re.findall(r'<div class="example-block"[^>]*>(.*?)</div>', content, flags=re.S | re.I)
    if not blocks:
        blocks = extract_pre_blocks(content)
    else:
        blocks = [strip_tags(block) for block in blocks]
    examples: list[dict[str, str]] = []
    outputs: list[str] = []
    for block in blocks:
        lines = [line for line in block.splitlines() if line.strip()]
        input_index = None
        output_index = None
        explanation_index = None
        for index, line in enumerate(lines):
            lowered = line.strip().lower()
            if input_index is None and lowered.startswith("input"):
                input_index = index
            elif output_index is None and lowered.startswith("output"):
                output_index = index
            elif lowered.startswith("explanation"):
                explanation_index = index
                break
        if input_index is None or output_index is None:
            continue

        def inline(line: str, label: str) -> str:
            stripped = line.strip()
            match = re.match(rf"{label}\s*:?\s*(.*)", stripped, flags=re.I)
            return match.group(1).strip() if match else ""

        input_inline = inline(lines[input_index], "input")
        if input_inline:
            input_text = input_inline
        else:
            input_text = "\n".join(lines[input_index + 1 : output_index]).strip()
        output_inline = inline(lines[output_index], "output")
        if output_inline:
            output_text = output_inline
        else:
            output_end = explanation_index if explanation_index is not None else len(lines)
            output_text = "\n".join(lines[output_index + 1 : output_end]).strip()
        explanation = ""
        if explanation_index is not None:
            explanation = " ".join(lines[explanation_index:]).split(":", 1)[-1].strip()
        if not input_text or not output_text:
            continue
        examples.append({"input": input_text, "output": output_text, "explanation": explanation})
        outputs.append(output_text)
    if not examples:
        raise GenerationError("cached statement has no parseable examples")
    return examples, outputs


def extract_constraints(content: str) -> list[str]:
    anchor = re.search(r"<strong>Constraints:?</strong>|<b>Constraints:?</b>", content, flags=re.I)
    if not anchor:
        raise GenerationError("cached statement has no Constraints section")
    tail = content[anchor.end() :]
    list_match = re.search(r"<ul[^>]*>(.*?)</ul>", tail, flags=re.S | re.I)
    items: list[str] = []
    if list_match:
        items = [strip_tags(item) for item in re.findall(r"<li[^>]*>(.*?)</li>", list_match.group(1), flags=re.S | re.I)]
    if not items:
        paragraph = re.search(r"<p[^>]*>(.*?)</p>", tail, flags=re.S | re.I)
        if paragraph:
            items = [line.strip() for line in strip_tags(paragraph.group(1)).splitlines() if line.strip()]
    items = [re.sub(r"\s+", " ", item).strip() for item in items if item.strip()]
    if not items:
        raise GenerationError("constraints section is empty")
    return items


def parse_literal(raw: str, context: str) -> Any:
    text = raw.strip()
    if text == "":
        raise GenerationError(f"empty literal for {context}")
    try:
        return json.loads(text)
    except ValueError:
        try:
            return ast.literal_eval(text.replace("true", "True").replace("false", "False").replace("null", "None"))
        except (ValueError, SyntaxError) as exc:
            raise GenerationError(f"cannot parse {context} literal {raw!r}: {exc}") from exc


# --------------------------------------------------------------------------- #
# Signature metadata
# --------------------------------------------------------------------------- #


def build_signature(entry: dict, meta: dict) -> tuple[dict, list[dict[str, str]], list[dict], str]:
    """Return signature, visible params, methods, and the input parameter shape."""
    driver = entry["driver"]
    slug = entry["slug"]
    if driver == "operations":
        methods = []
        for method in meta.get("methods", []):
            methods.append(
                {
                    "name": method["name"],
                    "parameters": [
                        param(p["name"], norm_type(p["type"])) for p in method.get("params", [])
                    ],
                    "returns": norm_type(method.get("return", {}).get("type", "void")),
                }
            )
        signature = {
            "class_name": meta["classname"],
            "parameters": [
                param(p["name"], norm_type(p["type"]))
                for p in meta.get("constructor", {}).get("params", [])
            ],
            "methods": methods,
        }
        return signature, signature["parameters"], methods, "operations"
    if driver == "tree_codec":
        signature = {
            "class_name": "Codec",
            "methods": [
                {"name": "serialize", "parameters": [param("root", "treenode")], "returns": "string"},
                {"name": "deserialize", "parameters": [param("data", "string")], "returns": "treenode"},
            ],
        }
        return signature, [], signature["methods"], "codec"
    if slug == "clone_graph":
        signature = {
            "function": "cloneGraph",
            "parameters": [param("adjList", "graph")],
            "returns": "graph",
        }
        return signature, signature["parameters"], [], "clone_graph"
    if slug == "first_bad_version":
        signature = {
            "function": "firstBadVersion",
            "parameters": [param("n", "int")],
            "returns": "int",
        }
        return signature, signature["parameters"], [], "bad_version"
    params = [param(p["name"], norm_type(p["type"])) for p in meta.get("params", [])]
    returns = norm_type(meta.get("return", {}).get("type", "void"))
    signature = {"function": meta["name"], "parameters": params, "returns": returns}
    if slug == "sort_colors":
        signature["output_params"] = ["nums"]
    if driver == "tree_lca":
        # p and q are node values in the fixture; the driver resolves references.
        signature["returns"] = "treenode"
    return signature, params, [], "function"


def entrypoints_for(entry: dict, signature: dict) -> dict[str, str]:
    driver = entry["driver"]
    if driver == "operations":
        name = signature["class_name"]
        return {"python": name, "go": name, "java": name, "cpp": name}
    if driver == "tree_codec":
        return {"python": "Codec", "go": "Codec", "java": "Codec", "cpp": "Codec"}
    name = signature["function"]
    return {
        "python": f"Solution.{name}",
        "go": name,
        "java": f"Solution.{name}",
        "cpp": f"Solution::{name}",
    }


# --------------------------------------------------------------------------- #
# Templates
# --------------------------------------------------------------------------- #

PY_TYPES = {
    "int": "int",
    "float": "float",
    "bool": "bool",
    "string": "str",
    "char": "str",
    "int[]": "list[int]",
    "int[][]": "list[list[int]]",
    "string[]": "list[str]",
    "string[][]": "list[list[str]]",
    "char[]": "list[str]",
    "char[][]": "list[list[str]]",
    "treenode": '"TreeNode"',
    "listnode": '"ListNode"',
    "listnode[]": 'list["ListNode"]',
    "graph": '"Node"',
    "void": "None",
}
GO_TYPES = {
    "int": "int",
    "float": "float64",
    "bool": "bool",
    "string": "string",
    "char": "byte",
    "int[]": "[]int",
    "int[][]": "[][]int",
    "string[]": "[]string",
    "string[][]": "[][]string",
    "char[]": "[]byte",
    "char[][]": "[][]byte",
    "treenode": "*TreeNode",
    "listnode": "*ListNode",
    "listnode[]": "[]*ListNode",
    "graph": "*Node",
    "void": "",
}
JAVA_TYPES = {
    "int": "int",
    "float": "double",
    "bool": "boolean",
    "string": "String",
    "char": "char",
    "int[]": "int[]",
    "int[][]": "int[][]",
    "string[]": "String[]",
    "string[][]": "String[][]",
    "char[]": "char[]",
    "char[][]": "char[][]",
    "treenode": "TreeNode",
    "listnode": "ListNode",
    "listnode[]": "ListNode[]",
    "graph": "Node",
    "void": "void",
}
CPP_TYPES = {
    "int": "int",
    "float": "double",
    "bool": "bool",
    "string": "string",
    "char": "char",
    "int[]": "vector<int>",
    "int[][]": "vector<vector<int>>",
    "string[]": "vector<string>",
    "string[][]": "vector<vector<string>>",
    "char[]": "vector<char>",
    "char[][]": "vector<vector<char>>",
    "treenode": "TreeNode*",
    "listnode": "ListNode*",
    "listnode[]": "vector<ListNode*>",
    "graph": "Node*",
    "void": "void",
}

ZERO = {
    "python": {
        "int": "0",
        "float": "0.0",
        "bool": "False",
        "string": '""',
        "char": '""',
        "int[]": "[]",
        "int[][]": "[]",
        "string[]": "[]",
        "string[][]": "[]",
        "char[]": "[]",
        "char[][]": "[]",
        "treenode": "None",
        "listnode": "None",
        "listnode[]": "[]",
        "graph": "None",
        "void": "None",
    },
    "go": {
        "int": "0",
        "float": "0",
        "bool": "false",
        "string": '""',
        "char": "0",
        "int[]": "nil",
        "int[][]": "nil",
        "string[]": "nil",
        "string[][]": "nil",
        "char[]": "nil",
        "char[][]": "nil",
        "treenode": "nil",
        "listnode": "nil",
        "listnode[]": "nil",
        "graph": "nil",
        "void": "",
    },
    "java": {
        "int": "0",
        "float": "0.0",
        "bool": "false",
        "string": '""',
        "char": "'\\0'",
        "int[]": "new int[]{}",
        "int[][]": "new int[][]{}",
        "string[]": "new String[]{}",
        "string[][]": "new String[][]{}",
        "char[]": "new char[]{}",
        "char[][]": "new char[][]{}",
        "treenode": "null",
        "listnode": "null",
        "listnode[]": "new ListNode[]{}",
        "graph": "null",
        "void": "",
    },
    "cpp": {
        "int": "0",
        "float": "0.0",
        "bool": "false",
        "string": '""',
        "char": "'\\0'",
        "int[]": "{}",
        "int[][]": "{}",
        "string[]": "{}",
        "string[][]": "{}",
        "char[]": "{}",
        "char[][]": "{}",
        "treenode": "nullptr",
        "listnode": "nullptr",
        "listnode[]": "{}",
        "graph": "nullptr",
        "void": "",
    },
}


def python_type(type_name: str) -> str:
    return PY_TYPES.get(type_name, type_name)


def signature_params(signature: dict, methods: list[dict]) -> list[dict[str, str]]:
    params = list(signature.get("parameters", []))
    for method in methods:
        params.extend(method.get("parameters", []))
    return params


def needs_type(params: list[dict[str, str]], *names: str) -> bool:
    wanted = set(names)
    return any(p["type"] in wanted for p in params)


def template_type_params(signature: dict, methods: list[dict]) -> list[dict[str, str]]:
    params = signature_params(signature, methods)
    for returns in [signature.get("returns")] + [method.get("returns") for method in methods]:
        if returns:
            params.append({"name": "__return", "type": returns})
    return params


def py_template(signature: dict, methods: list[dict], shape: str) -> str:
    lines: list[str] = []
    params = template_type_params(signature, methods)
    if needs_type(params, "treenode"):
        lines += [
            "class TreeNode:",
            "    def __init__(self, val=0, left=None, right=None):",
            "        self.val = val",
            "        self.left = left",
            "        self.right = right",
            "",
            "",
        ]
    if needs_type(params, "listnode", "listnode[]"):
        lines += [
            "class ListNode:",
            "    def __init__(self, val=0, next=None):",
            "        self.val = val",
            "        self.next = next",
            "",
            "",
        ]
    if needs_type(params, "graph"):
        lines += [
            "class Node:",
            "    def __init__(self, val=0, neighbors=None):",
            "        self.val = val",
            "        self.neighbors = neighbors if neighbors is not None else []",
            "",
            "",
        ]
    if shape in ("operations", "codec"):
        class_name = signature["class_name"]
        lines.append(f"class {class_name}:")
        ctor = signature.get("parameters", [])
        if ctor:
            rendered = ", ".join(f"{p['name']}: {python_type(p['type'])}" for p in ctor)
            lines.append(f"    def __init__(self, {rendered}):")
        else:
            lines.append("    def __init__(self):")
        lines.append("        self.data = {}")
        for method in methods:
            rendered = ", ".join(
                f"{p['name']}: {python_type(p['type'])}" for p in method.get("parameters", [])
            )
            suffix = f", {rendered}" if rendered else ""
            returns = method.get("returns", "void")
            annotation = f" -> {python_type(returns)}" if returns != "void" else ""
            lines.append("")
            lines.append(f"    def {method['name']}(self{suffix}){annotation}:")
            zero = ZERO["python"][returns]
            lines.append(f"        return {zero}" if returns != "void" else "        return None")
        return "\n".join(lines) + "\n"
    rendered = ", ".join(f"{p['name']}: {python_type(p['type'])}" for p in signature["parameters"])
    returns = signature.get("returns", "void")
    annotation = f" -> {python_type(returns)}" if returns != "void" else ""
    zero = ZERO["python"][returns]
    lines += [
        "class Solution:",
        f"    def {signature['function']}(self, {rendered}){annotation}:".replace("(self, )", "(self)"),
        f"        return {zero}" if returns != "void" else "        return None",
    ]
    return "\n".join(lines) + "\n"


def go_type_block(params: list[dict[str, str]]) -> list[str]:
    lines: list[str] = []
    if needs_type(params, "treenode"):
        lines += ["type TreeNode struct {", "\tVal   int", "\tLeft  *TreeNode", "\tRight *TreeNode", "}", ""]
    if needs_type(params, "listnode", "listnode[]"):
        lines += ["type ListNode struct {", "\tVal  int", "\tNext *ListNode", "}", ""]
    if needs_type(params, "graph"):
        lines += ["type Node struct {", "\tVal       int", "\tNeighbors []*Node", "}", ""]
    return lines


def go_template(signature: dict, methods: list[dict], shape: str) -> str:
    params = template_type_params(signature, methods)
    lines = ["package main", ""]
    lines.extend(go_type_block(params))
    if shape in ("operations", "codec"):
        class_name = signature["class_name"]
        lines += [f"type {class_name} struct {{", "}", ""]
        ctor = signature.get("parameters", [])
        rendered_ctor = ", ".join(f"{p['name']} {GO_TYPES[p['type']]}" for p in ctor)
        lines += [
            f"func Constructor({rendered_ctor}) {class_name} {{".replace("() ", "() "),
            f"\treturn {class_name}{{}}",
            "}",
            "",
        ]
        for method in methods:
            rendered = ", ".join(
                f"{p['name']} {GO_TYPES[p['type']]}" for p in method.get("parameters", [])
            )
            returns = method.get("returns", "void")
            return_type = GO_TYPES[returns]
            suffix = f" {return_type}" if return_type else ""
            lines.append(f"func (this *{class_name}) {method['name']}({rendered}){suffix} {{")
            if return_type:
                lines.append(f"\treturn {ZERO['go'][returns]}")
            lines += ["}", ""]
        return "\n".join(lines).rstrip() + "\n"
    rendered = ", ".join(f"{p['name']} {GO_TYPES[p['type']]}" for p in signature["parameters"])
    returns = signature.get("returns", "void")
    return_type = GO_TYPES[returns]
    suffix = f" {return_type}" if return_type else ""
    lines.append(f"func {signature['function']}({rendered}){suffix} {{")
    if return_type:
        lines.append(f"\treturn {ZERO['go'][returns]}")
    lines.append("}")
    return "\n".join(lines) + "\n"


def java_type_block(params: list[dict[str, str]]) -> list[str]:
    lines: list[str] = []
    if needs_type(params, "treenode"):
        lines += [
            "class TreeNode {",
            "    int val;",
            "    TreeNode left;",
            "    TreeNode right;",
            "    TreeNode() {}",
            "    TreeNode(int val) { this.val = val; }",
            "    TreeNode(int val, TreeNode left, TreeNode right) { this.val = val; this.left = left; this.right = right; }",
            "}",
            "",
        ]
    if needs_type(params, "listnode", "listnode[]"):
        lines += [
            "class ListNode {",
            "    int val;",
            "    ListNode next;",
            "    ListNode() {}",
            "    ListNode(int val) { this.val = val; }",
            "    ListNode(int val, ListNode next) { this.val = val; this.next = next; }",
            "}",
            "",
        ]
    if needs_type(params, "graph"):
        lines += [
            "import java.util.*;",
            "",
            "class Node {",
            "    public int val;",
            "    public List<Node> neighbors;",
            "    public Node() { this(0); }",
            "    public Node(int val) { this.val = val; this.neighbors = new ArrayList<>(); }",
            "}",
            "",
        ]
    return lines


def java_template(signature: dict, methods: list[dict], shape: str) -> str:
    params = template_type_params(signature, methods)
    lines = java_type_block(params)
    if shape in ("operations", "codec"):
        class_name = signature["class_name"]
        lines.append(f"class {class_name} {{")
        ctor = signature.get("parameters", [])
        rendered_ctor = ", ".join(f"{JAVA_TYPES[p['type']]} {p['name']}" for p in ctor)
        lines.append(f"    public {class_name}({rendered_ctor}) {{")
        lines.append("    }")
        for method in methods:
            rendered = ", ".join(
                f"{JAVA_TYPES[p['type']]} {p['name']}" for p in method.get("parameters", [])
            )
            returns = method.get("returns", "void")
            lines.append("")
            lines.append(f"    public {JAVA_TYPES[returns]} {method['name']}({rendered}) {{")
            zero = ZERO["java"][returns]
            if zero:
                lines.append(f"        return {zero};")
            lines.append("    }")
        lines.append("}")
        return "\n".join(lines) + "\n"
    rendered = ", ".join(f"{JAVA_TYPES[p['type']]} {p['name']}" for p in signature["parameters"])
    returns = signature.get("returns", "void")
    lines.append("class Solution {")
    lines.append(f"    public {JAVA_TYPES[returns]} {signature['function']}({rendered}) {{")
    zero = ZERO["java"][returns]
    if zero:
        lines.append(f"        return {zero};")
    lines.append("    }")
    lines.append("}")
    return "\n".join(lines) + "\n"


def cpp_type_block(params: list[dict[str, str]]) -> list[str]:
    lines = ["#include <bits/stdc++.h>", "using namespace std;", ""]
    if needs_type(params, "treenode"):
        lines += [
            "struct TreeNode {",
            "    int val;",
            "    TreeNode *left;",
            "    TreeNode *right;",
            "    TreeNode() : val(0), left(nullptr), right(nullptr) {}",
            "    TreeNode(int x) : val(x), left(nullptr), right(nullptr) {}",
            "    TreeNode(int x, TreeNode *left, TreeNode *right) : val(x), left(left), right(right) {}",
            "};",
            "",
        ]
    if needs_type(params, "listnode", "listnode[]"):
        lines += [
            "struct ListNode {",
            "    int val;",
            "    ListNode *next;",
            "    ListNode() : val(0), next(nullptr) {}",
            "    ListNode(int x) : val(x), next(nullptr) {}",
            "    ListNode(int x, ListNode *next) : val(x), next(next) {}",
            "};",
            "",
        ]
    if needs_type(params, "graph"):
        lines += [
            "class Node {",
            "public:",
            "    int val;",
            "    vector<Node*> neighbors;",
            "    Node() : val(0) {}",
            "    Node(int _val) : val(_val) {}",
            "};",
            "",
        ]
    return lines


def cpp_template(signature: dict, methods: list[dict], shape: str, output_params: list[str] | None = None) -> str:
    params = template_type_params(signature, methods)
    output_set = set(output_params or [])
    lines = cpp_type_block(params)
    if shape in ("operations", "codec"):
        class_name = signature["class_name"]
        lines.append(f"class {class_name} {{")
        lines.append("public:")
        ctor = signature.get("parameters", [])
        rendered_ctor = ", ".join(f"{CPP_TYPES[p['type']]} {p['name']}" for p in ctor)
        lines.append(f"    {class_name}({rendered_ctor}) {{")
        lines.append("    }")
        for method in methods:
            rendered = ", ".join(
                f"{CPP_TYPES[p['type']]} {p['name']}" for p in method.get("parameters", [])
            )
            returns = method.get("returns", "void")
            lines.append("")
            lines.append(f"    {CPP_TYPES[returns]} {method['name']}({rendered}) {{")
            zero = ZERO["cpp"][returns]
            if zero:
                lines.append(f"        return {zero};")
            lines.append("    }")
        lines.append("};")
        return "\n".join(lines) + "\n"
    rendered = ", ".join(
        f"{CPP_TYPES[p['type']]}{'&' if p['name'] in output_set else ''} {p['name']}"
        for p in signature["parameters"]
    )
    returns = signature.get("returns", "void")
    lines.append("class Solution {")
    lines.append("public:")
    lines.append(f"    {CPP_TYPES[returns]} {signature['function']}({rendered}) {{")
    zero = ZERO["cpp"][returns]
    if zero:
        lines.append(f"        return {zero};")
    lines.append("    }")
    lines.append("};")
    return "\n".join(lines) + "\n"


def build_templates(signature: dict, methods: list[dict], shape: str) -> dict[str, str]:
    return {
        "python": py_template(signature, methods, shape),
        "go": go_template(signature, methods, shape),
        "java": java_template(signature, methods, shape),
        "cpp": cpp_template(signature, methods, shape, signature.get("output_params")),
    }


# --------------------------------------------------------------------------- #
# Fixtures and comparison
# --------------------------------------------------------------------------- #


def canonical(value: Any) -> Any:
    if isinstance(value, list):
        return tuple(canonical(item) for item in value)
    if isinstance(value, dict):
        return tuple(sorted((key, canonical(item)) for key, item in value.items()))
    return value


def nested_canonical(value: Any) -> Any:
    if isinstance(value, list):
        return tuple(sorted((nested_canonical(item) for item in value), key=repr))
    if isinstance(value, dict):
        return tuple(sorted((key, nested_canonical(item)) for key, item in value.items()))
    return value


def values_equal(actual: Any, expected: Any, compare: str) -> bool:
    if compare == "exact":
        return actual == expected
    if compare == "set":
        return set(map(canonical, actual)) == set(map(canonical, expected))
    if compare == "multiset":
        from collections import Counter

        return Counter(map(canonical, actual)) == Counter(map(canonical, expected))
    if compare == "nested_set":
        return nested_canonical(actual) == nested_canonical(expected)
    if compare == "account_set":
        def account(value: list) -> Any:
            return (value[0], tuple(sorted(value[1:])))

        return {account(item) for item in actual} == {account(item) for item in expected}
    if compare == "epsilon":
        def close(a: Any, b: Any) -> bool:
            if isinstance(a, list) and isinstance(b, list):
                return len(a) == len(b) and all(close(x, y) for x, y in zip(a, b))
            if isinstance(a, (int, float)) and isinstance(b, (int, float)):
                return abs(a - b) <= EPSILON
            return a == b

        return close(actual, expected)
    raise GenerationError(f"unknown comparator {compare!r}")


def visible_params(entry: dict, signature: dict, meta: dict) -> list[str]:
    if entry["driver"] == "operations":
        return ["operations", "arguments"]
    if entry["driver"] == "bad_version":
        return ["n", "bad"]
    if entry["slug"] == "clone_graph":
        return ["adjList"]
    if entry["driver"] == "tree_codec":
        return ["root"]
    return [p["name"] for p in signature["parameters"]]


def build_public_inputs(entry: dict, signature: dict, meta: dict, question: dict, examples: list[dict]) -> list[dict]:
    raw_lines = [line for line in question["exampleTestcases"].splitlines() if line.strip()]
    names = visible_params(entry, signature, meta)
    driver = entry["driver"]
    if driver == "operations":
        if len(raw_lines) % 2:
            raise GenerationError("operations exampleTestcases must contain operation/argument line pairs")
        inputs = []
        for index in range(0, len(raw_lines), 2):
            operations = parse_literal(raw_lines[index], "operations")
            arguments = parse_literal(raw_lines[index + 1], "arguments")
            inputs.append({"operations": operations, "arguments": arguments})
        return inputs
    if len(raw_lines) % len(names):
        raise GenerationError(
            f"exampleTestcases has {len(raw_lines)} lines for {len(names)} parameters"
        )
    inputs = []
    for index in range(0, len(raw_lines), len(names)):
        values = [parse_literal(raw_lines[index + offset], names[offset]) for offset in range(len(names))]
        inputs.append(dict(zip(names, values)))
    return inputs


def public_tests(entry: dict, signature: dict, meta: dict, question: dict, examples: list[dict]) -> list[dict]:
    inputs = build_public_inputs(entry, signature, meta, question, examples)
    if len(inputs) != len(examples):
        raise GenerationError(
            f"{len(inputs)} example inputs but {len(examples)} parsed example outputs"
        )
    tests = []
    for index, (fixture, example) in enumerate(zip(inputs, examples), 1):
        names = [p["name"] for p in signature["parameters"]] if "function" in signature else None
        expected = reference.solve(entry["slug"], entry["driver"], fixture, param_names=names)
        published = parse_literal(example["output"], f"{entry['slug']} public output {index}")
        if not values_equal(expected, published, entry["compare"]):
            raise GenerationError(
                f"{entry['slug']} reference mismatch on public example {index}: "
                f"reference={expected!r} published={published!r}"
            )
        tests.append(
            {
                "id": f"tc{index}",
                "input": fixture,
                "expected": expected,
                "is_hidden": False,
            }
        )
    return tests


def hidden_tests(entry: dict, signature: dict) -> list[dict]:
    fixtures = entry.get("hidden_tests") or []
    if not fixtures:
        raise GenerationError(f"{entry['id']} {entry['slug']} has no hidden fixtures")
    tests = []
    names = [p["name"] for p in signature["parameters"]] if "function" in signature else None
    for index, fixture in enumerate(fixtures, 1):
        data = fixture["input"]
        expected = reference.solve(entry["slug"], entry["driver"], data, param_names=names)
        tests.append(
            {
                "id": f"hidden{index}",
                "input": data,
                "expected": expected,
                "is_hidden": True,
            }
        )
    return tests


# --------------------------------------------------------------------------- #
# Assembly
# --------------------------------------------------------------------------- #


def category_for(question: dict, fallback: str) -> str:
    tags = {tag["slug"] for tag in question.get("topicTags") or []}
    if "linked-list" in tags:
        return "link_list"
    if tags & {"graph", "union-find", "topological-sort", "shortest-path"}:
        return "graph"
    if "dynamic-programming" in tags and not (tags & {"breadth-first-search", "matrix"}):
        return "dp"
    if "array" in tags:
        return "array"
    return fallback if fallback in {"dsa", "cp", "dp", "array", "link_list", "graph"} else "dsa"


def fixture_input_key(value: Any) -> str:
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)


def build_problem(entry: dict, question: dict) -> tuple[dict, str]:
    meta = json.loads(question["metaData"])
    signature, _, methods, shape = build_signature(entry, meta)
    if entry["id"] == "049" or entry["driver"] == "tree_codec":
        shape = "codec"
    description = html_to_markdown(question["content"])
    examples, _ = extract_examples(question["content"])
    constraints = extract_constraints(question["content"])
    tests = public_tests(entry, signature, meta, question, examples) + hidden_tests(entry, signature)
    seen_inputs: dict[str, str] = {}
    seen_test_ids: set[str] = set()
    for test in tests:
        if test["id"] in seen_test_ids:
            raise GenerationError(f"{entry['slug']}: duplicate fixture id {test['id']}")
        seen_test_ids.add(test["id"])
        key = fixture_input_key(test["input"])
        if key in seen_inputs:
            raise GenerationError(
                f"{entry['slug']}: duplicate fixture input shared by {seen_inputs[key]} and {test['id']}"
            )
        seen_inputs[key] = test["id"]
    for lang in TEMPLATE_LANGS:
        if not any(snippet["langSlug"] == LANG_SNIPPETS[lang] for snippet in question.get("codeSnippets") or []):
            raise GenerationError(f"{entry['slug']} is missing the official {lang} code snippet")
    templates = build_templates(signature, methods, shape)
    entrypoints = entrypoints_for(entry, signature)
    problem = {
        "schema_version": SCHEMA_VERSION,
        "collection": COLLECTION,
        "source_url": f"https://leetcode.com/problems/{entry['leetcode_slug']}/",
        "id": entry["id"],
        "slug": entry["slug"],
        "title": question["title"],
        "category": entry.get("category") or category_for(question, "dsa"),
        "difficulty": entry.get("difficulty") or question["difficulty"],
        "description": description.strip() + "\n",
        "topics": [tag["slug"] for tag in question.get("topicTags") or []],
        "examples": examples,
        "constraints": constraints,
        "entrypoints": entrypoints,
        "driver": entry["driver"],
        "compare": entry["compare"],
        "signature": signature,
        "templates": templates,
        "test_cases": tests,
    }
    if entry["compare"] == "epsilon":
        problem["epsilon"] = EPSILON
    markdown = f"# {entry['id']}. {question['title']}\n\n{description}"
    return problem, markdown


def render_problem(problem: dict, markdown: str) -> tuple[str, str]:
    return (
        json.dumps(problem, indent=2, ensure_ascii=False) + "\n",
        markdown if markdown.endswith("\n") else markdown + "\n",
    )


def generate_all(check: bool = False) -> int:
    manifest = load_json(MANIFEST_PATH)
    entries = manifest.get("problems") or []
    if len(entries) != 62:
        raise GenerationError(f"manifest must contain 62 new problems, found {len(entries)}")
    outputs: dict[str, tuple[str, str]] = {}
    for entry in entries:
        source_path = SOURCE_DIR / f"{entry['leetcode_slug']}.json"
        if not source_path.exists():
            raise GenerationError(f"{entry['id']} {entry['slug']}: missing cached source {source_path.name}")
        question = load_json(source_path)
        for field in ("title", "difficulty", "content", "exampleTestcases", "metaData", "codeSnippets"):
            if not question.get(field):
                raise GenerationError(f"{entry['id']} {entry['slug']}: cached source missing {field}")
        problem, markdown = build_problem(entry, question)
        doc, desc = render_problem(problem, markdown)
        folder = f"{entry['id']}_{entry['slug']}"
        outputs[folder] = (doc, desc)

    folders = sorted(outputs)
    if len(folders) != 62:
        raise GenerationError(f"expected 62 generated folders, got {len(folders)}")

    problems_dir = PROBLEMS_DIR
    if check:
        problems_dir = Path(str(PROBLEMS_DIR) + "-check")
    written: list[str] = []
    for folder in folders:
        target = problems_dir / folder
        target.mkdir(parents=True, exist_ok=True)
        doc, desc = outputs[folder]
        (target / "problem.json").write_text(doc, encoding="utf-8")
        (target / "description.md").write_text(desc, encoding="utf-8")
        written.append(folder)
    if check:
        import shutil

        shutil.rmtree(problems_dir, ignore_errors=True)
    print(f"generated {len(written)} problems")
    return 0


def main() -> int:
    if len(sys.argv) > 1 and sys.argv[1] == "--check":
        return check_generated()
    try:
        return generate_all(check=False)
    except GenerationError as exc:
        print(f"generation failed: {exc}", file=sys.stderr)
        return 1


def check_generated() -> int:
    manifest = load_json(MANIFEST_PATH)
    changed: list[str] = []
    for entry in manifest["problems"]:
        source_path = SOURCE_DIR / f"{entry['leetcode_slug']}.json"
        question = load_json(source_path)
        problem, markdown = build_problem(entry, question)
        doc, desc = render_problem(problem, markdown)
        folder = f"{entry['id']}_{entry['slug']}"
        actual_doc = (PROBLEMS_DIR / folder / "problem.json").read_text(encoding="utf-8")
        actual_desc = (PROBLEMS_DIR / folder / "description.md").read_text(encoding="utf-8")
        if actual_doc != doc or actual_desc != desc:
            changed.append(folder)
    if changed:
        print("generated problem drift detected: " + ", ".join(changed), file=sys.stderr)
        return 1
    print(f"generated problems are current ({len(manifest['problems'])} folders)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
