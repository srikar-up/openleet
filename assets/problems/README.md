# Problem authoring

Every problem lives in its own folder under `assets/problems/`. The app embeds
this folder, copies any missing folders into the user's data directory on
startup, and discovers problems automatically. No Go code needs to change when
you add a question.

## Folder layout

```
assets/problems/
  017_contains_duplicate/
    problem.json      required
    description.md    optional, preferred for long statements
```

Use a folder name of `<id>_<slug>`:

- `id` is the three-digit display ID (`017`).
- `slug` is the snake-case problem name (`contains_duplicate`).
- The loader resolves a problem by ID (`017`) or by folder name
  (`017_contains_duplicate`), so the name is enough for normal use.
- Problems are sorted by the `id` field, not by folder name.

## Runtime copy

On Windows the editable problem folder is:

```
%LOCALAPPDATA%\openleet\problems
```

On Linux/macOS it is:

```
~/.local/share/openleet/problems
```

The embedded samples are copied there only when a folder does not already
exist. This means:

- A brand-new `assets/problems/<folder>` appears on the next launch.
- Editing an existing embedded sample will **not** overwrite the user's copy.
  Delete that folder from the data directory (or edit the data copy) to pick up
  changes.
- Adding a folder directly to the data directory works without rebuilding the
  app.

## problem.json

Minimal shape:

```json
{
  "id": "017",
  "slug": "contains_duplicate",
  "title": "Contains Duplicate",
  "category": "array",
  "difficulty": "Easy",
  "topics": ["array", "hash-table"],
  "companies": ["amazon"],
  "acceptance_rate": 61.2,
  "templates": {
    "python": "class Solution:\n    def containsDuplicate(self, nums: list[int]) -> bool:\n        pass\n",
    "go": "package main\n\nfunc containsDuplicate(nums []int) bool {\n    return false\n}\n"
  },
  "test_cases": [
    {
      "id": "tc1",
      "input": {"nums": [1, 2, 3, 1]},
      "expected": true,
      "is_hidden": false
    },
    {
      "id": "tc2",
      "input": {"nums": [1, 2, 3, 4]},
      "expected": false,
      "is_hidden": false
    }
  ]
}
```

### Fields

| Field | Required | Notes |
| :--- | :--- | :--- |
| `id` | yes | Display ID; also controls sort order and the roadmap card number. |
| `slug` | yes | Stable machine name, usually snake_case. |
| `title` | yes | Display title shown in the roadmap, editor, and breadcrumb. |
| `category` | no | Roadmap section. Missing means `dsa`. |
| `difficulty` | yes | `Easy`, `Medium`, or `Hard`. |
| `topics` | yes | Used by the inspector and `/topic` filters. |
| `companies` | no | Shown in the inspector; used by `/company`. |
| `acceptance_rate` | no | Display percentage only. |
| `templates` | yes | Starter buffer per language: `python`, `go`, `java`, and `cpp`. |
| `test_cases` | yes | At least one public fixture for legacy seeds; schema version 1 requires public and hidden fixtures. |
| `scale_test_cases` | no | Optional fixture groups (small, medium, large) for algorithmic curve benchmarking. |
| `description` | no | Markdown statement. `description.md` is preferred. |
| `schema_version` | no | Omitted/0 for legacy seeds. `1` is the canonical generated format and enables strict validation. |
| `collection` | v1 | `grind75` or `extra`. Grind75 sorts before extras, then by numeric ID. |
| `source_url` | v1 | Canonical statement URL. |
| `examples` | v1 | Structured `input`/`output`/optional `explanation` entries. |
| `constraints` | v1 | Constraint lines from the statement. |
| `entrypoints` | v1 | Language ID to callable, e.g. `Solution.twoSum`. |
| `driver` | v1 | Closed driver: `function`, `operations`, `linked_list_cycle`, `tree_lca`, `graph_clone`, `tree_codec`, or `bad_version`. |
| `compare` | v1 | Closed comparator: `exact`, `set`, `multiset`, `nested_set`, `account_set`, or `epsilon`. |
| `signature` | v1 | Typed function/class signature metadata used to build harnesses. |
| `epsilon` | v1 | Absolute tolerance when `compare` is `epsilon`. |

`description.md` takes precedence over a `description` field in JSON. Keep the
statement in Markdown so headings, code blocks, examples, and constraints render
through Glamour.

### Categories

The category selects the roadmap rail:

| `category` | Rail |
| :--- | :--- |
| `dsa` or omitted | DSA |
| `cp` | CP |
| `dp` | DP |
| `array` | ARRAY |
| `link_list` | LINK LIST |
| `graph` | GRAPH |

Spacing, hyphens, and case do not matter (`"link list"`, `"link-list"`, and
`"LINK_LIST"` all match).

### Test case inputs

`input` is passed to the solution as keyword arguments when it is an object:

```json
"input": {"nums": [2, 7, 11, 15], "target": 9}
```

When it is an array the values are passed positionally:

```json
"input": [2, 7]
```

`expected` is compared to the returned value. Set `is_hidden: true` for a
fixture that challenges the user without being shown in the visible examples.

### Scale test cases

Problems can optionally supply `scale_test_cases` grouped by input size. The
scaling runner requires at least a `small` and a `large` group; `medium` is
optional but recommended. Each group is an array of the same fixture shape used
by `test_cases`:

```json
"scale_test_cases": {
  "small": [
    {"id": "small_1", "input": {"n": 10}, "expected": 55}
  ],
  "medium": [
    {"id": "medium_1", "input": {"n": 1000}, "expected": 500500}
  ],
  "large": [
    {"id": "large_1", "input": {"n": 100000}, "expected": 5000050000}
  ]
}
```

The example above is for a `sum_to_n` problem, not a fixed size rule. Use
whatever argument shape the problem actually needs; the runner measures only the
function call, not interpreter startup or fixture generation. Keep the
`scale_test_cases` inputs larger than the ordinary `test_cases` so the growth
ratio is meaningful.

### Starter templates

Template keys must match the language IDs the editor uses:

- `python`
- `go`
- `java`
- `cpp`

Schema version 1 problems must provide all four. The loader merges absent
templates from the embedded defaults in memory, so an older install receives
Java and C++ starters without its edited files being rewritten.

## Hidden fixtures

`is_hidden` fixtures are executed like every other fixture, but the workspace
console and the Socratic coach redact their input, expected value, and actual
value. Only the fixture ID and pass/fail state are shown. Never seed a hidden
fixture with data that is already visible in the statement if the point is to
test an unshown edge case.

## Generated catalog

The Grind75 catalog is generated offline from a checked-in manifest and cached
source metadata; generation and CI never call the network:

```bash
python tools/problemgen/fetch_source.py        # one-time acquisition only
python scripts/generate-problems.py            # writes assets/problems/<id>_<slug>/
python scripts/generate-problems.py --check    # fail if generated files drift
python scripts/validate-problems.py            # shape, content, IDs, templates
python scripts/test_problemgen.py              # generator/validator unit tests
python scripts/update-seed-manifest.py         # refresh canonical hashes
```

`tools/problemgen/manifest.json` is the authoritative ID/slug/driver/test
mapping. `tools/problemgen/source/leetcode/` holds the cached statement JSON,
`tools/problemgen/reference.py` holds trusted reference solutions used to derive
and validate expected values, and `tools/problemgen/overrides/` holds manual
driver metadata for LeetCode's custom judge problems. Reference solutions are
never copied into the application or into the embedded assets.

## Adding a problem

1. Add the entry to `tools/problemgen/manifest.json`, including hidden fixture
   inputs and manual driver overrides when needed.
2. Add its trusted reference solution to `tools/problemgen/reference.py`.
3. Run the generator, then the validator. Public expected values are checked
   against the cached statement; hidden expected values are computed by the
   reference solution.
4. Refresh `assets/problems/.seed-manifest.json`. The app extracts the new
   folder on the next launch and hash-gated upgrades refresh untouched seed
   files while preserving user edits.
5. Run the app to confirm the problem appears. If the app is already running
   against an older data directory, restart it so the new folder is copied.

For an editor schema, see `assets/problems/problem.schema.json`.
