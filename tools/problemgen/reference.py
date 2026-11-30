#!/usr/bin/env python3
"""Trusted reference solutions for the OpenLeet problem catalog.

These implementations live under ``tools/`` only. They are never copied into the
application or the embedded problem assets. The generator runs them to derive the
expected value of every generated fixture and cross-checks the public fixtures
against the outputs published in the cached LeetCode statement.

All solvers are pure Python and use only the standard library.
"""

from __future__ import annotations

import bisect
import copy
import heapq
from collections import Counter, OrderedDict, deque


class TreeNode:
    __slots__ = ("val", "left", "right")

    def __init__(self, val=0, left=None, right=None):
        self.val = val
        self.left = left
        self.right = right


class ListNode:
    __slots__ = ("val", "next")

    def __init__(self, val=0, next=None):
        self.val = val
        self.next = next


class GraphNode:
    __slots__ = ("val", "neighbors")

    def __init__(self, val=0, neighbors=None):
        self.val = val
        self.neighbors = neighbors if neighbors is not None else []


def build_tree(values):
    if not values:
        return None
    root = TreeNode(values[0])
    queue = deque([root])
    index = 1
    while queue and index < len(values):
        node = queue.popleft()
        if index < len(values) and values[index] is not None:
            node.left = TreeNode(values[index])
            queue.append(node.left)
        index += 1
        if index < len(values) and values[index] is not None:
            node.right = TreeNode(values[index])
            queue.append(node.right)
        index += 1
    return root


def tree_values(root):
    if root is None:
        return []
    out = []
    queue = deque([root])
    while queue:
        node = queue.popleft()
        if node is None:
            out.append(None)
            continue
        out.append(node.val)
        queue.append(node.left)
        queue.append(node.right)
    while out and out[-1] is None:
        out.pop()
    return out


def build_list(values):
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


def list_values(head):
    out = []
    while head is not None:
        out.append(head.val)
        head = head.next
    return out


def build_graph(adjacency):
    if not adjacency:
        return None
    nodes = [GraphNode(i + 1) for i in range(len(adjacency))]
    for index, neighbors in enumerate(adjacency):
        nodes[index].neighbors = [nodes[value - 1] for value in neighbors]
    return nodes[0]


def graph_values(node):
    if node is None:
        return []
    nodes = {}
    queue = deque([node])
    nodes[node.val] = node
    while queue:
        current = queue.popleft()
        for neighbor in current.neighbors:
            if neighbor.val not in nodes:
                nodes[neighbor.val] = neighbor
                queue.append(neighbor)
    return [[neighbor.val for neighbor in nodes[value].neighbors] for value in sorted(nodes)]


def find_node(root, value):
    stack = [root]
    while stack:
        node = stack.pop()
        if node is None:
            continue
        if node.val == value:
            return node
        stack.append(node.left)
        stack.append(node.right)
    raise ValueError(f"node {value} not present in tree")


def run_operations(inputs, factory):
    operations = inputs["operations"]
    arguments = inputs["arguments"]
    if len(operations) != len(arguments):
        raise ValueError("operations and arguments must have the same length")
    instance = None
    results = []
    for operation, args in zip(operations, arguments):
        if operation == operations[0]:
            instance = factory(*args)
            results.append(None)
        else:
            results.append(getattr(instance, operation)(*args))
    return results


# --------------------------------------------------------------------------- #
# 018-039
# --------------------------------------------------------------------------- #


def valid_palindrome(s):
    left, right = 0, len(s) - 1
    while left < right:
        while left < right and not s[left].isalnum():
            left += 1
        while left < right and not s[right].isalnum():
            right -= 1
        if s[left].lower() != s[right].lower():
            return False
        left += 1
        right -= 1
    return True


def invert_binary_tree(root):
    def invert(node):
        if node is None:
            return None
        node.left, node.right = invert(node.right), invert(node.left)
        return node

    return tree_values(invert(build_tree(root)))


def valid_anagram(s, t):
    return Counter(s) == Counter(t)


def flood_fill(image, sr, sc, color):
    rows, cols = len(image), len(image[0])
    start = image[sr][sc]
    if start == color:
        return image
    queue = deque([(sr, sc)])
    image[sr][sc] = color
    while queue:
        row, col = queue.popleft()
        for dr, dc in ((1, 0), (-1, 0), (0, 1), (0, -1)):
            nr, nc = row + dr, col + dc
            if 0 <= nr < rows and 0 <= nc < cols and image[nr][nc] == start:
                image[nr][nc] = color
                queue.append((nr, nc))
    return image


def lowest_common_ancestor_bst(root, p, q):
    node = build_tree(root)
    while node is not None:
        if p < node.val and q < node.val:
            node = node.left
        elif p > node.val and q > node.val:
            node = node.right
        else:
            return node.val
    return None


def insert_interval(intervals, new_interval):
    result = []
    index = 0
    start, end = new_interval
    while index < len(intervals) and intervals[index][1] < start:
        result.append(intervals[index])
        index += 1
    while index < len(intervals) and intervals[index][0] <= end:
        start = min(start, intervals[index][0])
        end = max(end, intervals[index][1])
        index += 1
    result.append([start, end])
    result.extend(intervals[index:])
    return result


def update_matrix(mat):
    rows, cols = len(mat), len(mat[0])
    distance = [[-1] * cols for _ in range(rows)]
    queue = deque()
    for row in range(rows):
        for col in range(cols):
            if mat[row][col] == 0:
                distance[row][col] = 0
                queue.append((row, col))
    while queue:
        row, col = queue.popleft()
        for dr, dc in ((1, 0), (-1, 0), (0, 1), (0, -1)):
            nr, nc = row + dr, col + dc
            if 0 <= nr < rows and 0 <= nc < cols and distance[nr][nc] == -1:
                distance[nr][nc] = distance[row][col] + 1
                queue.append((nr, nc))
    return distance


def k_closest_points(points, k):
    return sorted(points, key=lambda point: point[0] * point[0] + point[1] * point[1])[:k]


def balanced_binary_tree(root):
    def height(node):
        if node is None:
            return 0
        left = height(node.left)
        if left < 0:
            return -1
        right = height(node.right)
        if right < 0:
            return -1
        if abs(left - right) > 1:
            return -1
        return max(left, right) + 1

    return height(build_tree(root)) >= 0


class MyQueue:
    def __init__(self):
        self._inbox = []
        self._outbox = []

    def push(self, x):
        self._inbox.append(x)

    def _shift(self):
        if not self._outbox:
            while self._inbox:
                self._outbox.append(self._inbox.pop())

    def pop(self):
        self._shift()
        return self._outbox.pop()

    def peek(self):
        self._shift()
        return self._outbox[-1]

    def empty(self):
        return not self._inbox and not self._outbox


def first_bad_version(n, bad):
    low, high = 1, n
    while low < high:
        middle = (low + high) // 2
        if middle >= bad:
            high = middle
        else:
            low = middle + 1
    return low


def ransom_note(ransom_note, magazine):
    available = Counter(magazine)
    for char in ransom_note:
        available[char] -= 1
        if available[char] < 0:
            return False
    return True


def longest_substring_without_repeating(s):
    last = {}
    start = 0
    best = 0
    for index, char in enumerate(s):
        if char in last and last[char] >= start:
            start = last[char] + 1
        last[char] = index
        best = max(best, index - start + 1)
    return best


def three_sum(nums):
    nums = sorted(nums)
    result = []
    for index in range(len(nums) - 2):
        if index > 0 and nums[index] == nums[index - 1]:
            continue
        left, right = index + 1, len(nums) - 1
        while left < right:
            total = nums[index] + nums[left] + nums[right]
            if total < 0:
                left += 1
            elif total > 0:
                right -= 1
            else:
                result.append([nums[index], nums[left], nums[right]])
                left += 1
                right -= 1
                while left < right and nums[left] == nums[left - 1]:
                    left += 1
                while left < right and nums[right] == nums[right + 1]:
                    right -= 1
    return result


def level_order(root):
    node = build_tree(root)
    if node is None:
        return []
    result = []
    queue = deque([node])
    while queue:
        level = []
        for _ in range(len(queue)):
            current = queue.popleft()
            level.append(current.val)
            if current.left:
                queue.append(current.left)
            if current.right:
                queue.append(current.right)
        result.append(level)
    return result


def clone_graph(adj_list):
    node = build_graph(adj_list)
    if node is None:
        return []
    copies = {}

    def clone(current):
        if current.val in copies:
            return copies[current.val]
        copy = GraphNode(current.val)
        copies[current.val] = copy
        copy.neighbors = [clone(neighbor) for neighbor in current.neighbors]
        return copy

    clone(node)
    return graph_values(copies[node.val])


def eval_rpn(tokens):
    stack = []
    for token in tokens:
        if token in ("+", "-", "*", "/"):
            right = stack.pop()
            left = stack.pop()
            if token == "+":
                stack.append(left + right)
            elif token == "-":
                stack.append(left - right)
            elif token == "*":
                stack.append(left * right)
            else:
                stack.append(int(left / right))
        else:
            stack.append(int(token))
    return stack[0]


class Trie:
    def __init__(self):
        self._children = {}
        self._word = False

    def insert(self, word):
        node = self
        for char in word:
            node = node._children.setdefault(char, Trie())
        node._word = True

    def _walk(self, word):
        node = self
        for char in word:
            node = node._children.get(char)
            if node is None:
                return None
        return node

    def search(self, word):
        node = self._walk(word)
        return bool(node and node._word)

    def startsWith(self, prefix):
        return self._walk(prefix) is not None


def coin_change(coins, amount):
    unreachable = amount + 1
    dp = [0] + [unreachable] * amount
    for value in range(1, amount + 1):
        for coin in coins:
            if coin <= value:
                dp[value] = min(dp[value], dp[value - coin] + 1)
    return -1 if dp[amount] == unreachable else dp[amount]


def product_except_self(nums):
    result = [1] * len(nums)
    prefix = 1
    for index, value in enumerate(nums):
        result[index] = prefix
        prefix *= value
    suffix = 1
    for index in range(len(nums) - 1, -1, -1):
        result[index] *= suffix
        suffix *= nums[index]
    return result


def longest_palindrome(s):
    counts = Counter(s)
    length = 0
    odd = False
    for count in counts.values():
        length += count // 2 * 2
        if count % 2:
            odd = True
    return length + (1 if odd else 0)


class MinStack:
    def __init__(self):
        self._values = []
        self._minimums = []

    def push(self, value):
        self._values.append(value)
        self._minimums.append(value if not self._minimums else min(value, self._minimums[-1]))

    def pop(self):
        self._values.pop()
        self._minimums.pop()

    def top(self):
        return self._values[-1]

    def getMin(self):
        return self._minimums[-1]


def validate_bst(root):
    node = build_tree(root)

    def walk(current, low, high):
        if current is None:
            return True
        if current.val <= low or current.val >= high:
            return False
        return walk(current.left, low, current.val) and walk(current.right, current.val, high)

    return walk(node, float("-inf"), float("inf"))


def rotting_oranges(grid):
    rows, cols = len(grid), len(grid[0])
    queue = deque()
    fresh = 0
    for row in range(rows):
        for col in range(cols):
            if grid[row][col] == 2:
                queue.append((row, col, 0))
            elif grid[row][col] == 1:
                fresh += 1
    minutes = 0
    while queue:
        row, col, minute = queue.popleft()
        minutes = max(minutes, minute)
        for dr, dc in ((1, 0), (-1, 0), (0, 1), (0, -1)):
            nr, nc = row + dr, col + dc
            if 0 <= nr < rows and 0 <= nc < cols and grid[nr][nc] == 1:
                grid[nr][nc] = 2
                fresh -= 1
                queue.append((nr, nc, minute + 1))
    return -1 if fresh else minutes


# --------------------------------------------------------------------------- #
# 042-062
# --------------------------------------------------------------------------- #


def search_rotated(nums, target):
    low, high = 0, len(nums) - 1
    while low <= high:
        middle = (low + high) // 2
        if nums[middle] == target:
            return middle
        if nums[low] <= nums[middle]:
            if nums[low] <= target < nums[middle]:
                high = middle - 1
            else:
                low = middle + 1
        else:
            if nums[middle] < target <= nums[high]:
                low = middle + 1
            else:
                high = middle - 1
    return -1


def combination_sum(candidates, target):
    candidates = sorted(candidates)
    result = []
    path = []

    def walk(start, remaining):
        if remaining == 0:
            result.append(path[:])
            return
        for index in range(start, len(candidates)):
            value = candidates[index]
            if value > remaining:
                break
            path.append(value)
            walk(index, remaining - value)
            path.pop()

    walk(0, target)
    return result


def permutations(nums):
    result = []
    path = []
    used = [False] * len(nums)

    def walk():
        if len(path) == len(nums):
            result.append(path[:])
            return
        for index, value in enumerate(nums):
            if used[index]:
                continue
            used[index] = True
            path.append(value)
            walk()
            path.pop()
            used[index] = False

    walk()
    return result


def merge_intervals(intervals):
    merged = []
    for start, end in sorted(intervals):
        if merged and start <= merged[-1][1]:
            merged[-1][1] = max(merged[-1][1], end)
        else:
            merged.append([start, end])
    return merged


def lowest_common_ancestor_tree(root, p, q):
    node = build_tree(root)
    p_node = find_node(node, p)
    q_node = find_node(node, q)

    def walk(current):
        if current is None or current is p_node or current is q_node:
            return current
        left = walk(current.left)
        right = walk(current.right)
        if left is not None and right is not None:
            return current
        return left if left is not None else right

    ancestor = walk(node)
    return ancestor.val if ancestor is not None else None


class TimeMap:
    def __init__(self):
        self._store = {}

    def set(self, key, value, timestamp):
        self._store.setdefault(key, []).append((timestamp, value))

    def get(self, key, timestamp):
        entries = self._store.get(key)
        if not entries:
            return ""
        index = bisect.bisect_right(entries, (timestamp, "\uffff")) - 1
        return entries[index][1] if index >= 0 else ""


def min_window(s, t):
    if not t:
        return ""
    need = Counter(t)
    missing = len(t)
    left = 0
    best = None
    for right, char in enumerate(s):
        if need[char] > 0:
            missing -= 1
        need[char] -= 1
        while missing == 0:
            if best is None or right - left + 1 < best[1] - best[0]:
                best = (left, right + 1)
            need[s[left]] += 1
            if need[s[left]] > 0:
                missing += 1
            left += 1
    return "" if best is None else s[best[0] : best[1]]


class Codec:
    def serialize(self, root):
        values = []

        def walk(node):
            if node is None:
                values.append("N")
                return
            values.append(str(node.val))
            walk(node.left)
            walk(node.right)

        walk(root)
        return ",".join(values)

    def deserialize(self, data):
        tokens = data.split(",")
        index = 0

        def walk():
            nonlocal index
            token = tokens[index]
            index += 1
            if token == "N":
                return None
            node = TreeNode(int(token))
            node.left = walk()
            node.right = walk()
            return node

        return walk() if data else None


def tree_codec(root):
    tree = build_tree(root)
    codec = Codec()
    encoded = codec.serialize(tree)
    decoded = codec.deserialize(encoded)
    return tree_values(decoded)


class MedianFinder:
    def __init__(self):
        self._low = []
        self._high = []

    def addNum(self, num):
        heapq.heappush(self._low, -num)
        heapq.heappush(self._high, -heapq.heappop(self._low))
        if len(self._high) > len(self._low):
            heapq.heappush(self._low, -heapq.heappop(self._high))

    def findMedian(self):
        if len(self._low) > len(self._high):
            return float(-self._low[0])
        return (-self._low[0] + self._high[0]) / 2.0


def majority_element(nums):
    candidate = None
    count = 0
    for value in nums:
        if count == 0:
            candidate = value
        count += 1 if value == candidate else -1
    return candidate


def add_binary(a, b):
    result = []
    carry = 0
    index_a, index_b = len(a) - 1, len(b) - 1
    while index_a >= 0 or index_b >= 0 or carry:
        total = carry
        if index_a >= 0:
            total += int(a[index_a])
            index_a -= 1
        if index_b >= 0:
            total += int(b[index_b])
            index_b -= 1
        result.append(str(total % 2))
        carry = total // 2
    return "".join(reversed(result))


def diameter_of_binary_tree(root):
    diameter = 0

    def height(node):
        nonlocal diameter
        if node is None:
            return 0
        left = height(node.left)
        right = height(node.right)
        diameter = max(diameter, left + right)
        return 1 + max(left, right)

    height(build_tree(root))
    return diameter


def middle_node(head):
    values = list_values(build_list(head))
    return values[len(values) // 2 :] if values else []


def accounts_merge(accounts):
    parent = list(range(len(accounts)))

    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x

    def union(a, b):
        ra, rb = find(a), find(b)
        if ra != rb:
            parent[rb] = ra

    owner = {}
    for index, account in enumerate(accounts):
        for email in account[1:]:
            if email in owner:
                union(index, owner[email])
            else:
                owner[email] = index

    grouped = {}
    for email, index in owner.items():
        grouped.setdefault(find(index), []).append(email)

    result = []
    for index, emails in grouped.items():
        result.append([accounts[index][0]] + sorted(emails))
    return sorted(result)


def sort_colors(nums):
    counts = [0, 0, 0]
    for value in nums:
        counts[value] += 1
    nums[:] = [0] * counts[0] + [1] * counts[1] + [2] * counts[2]
    return nums


def word_break(s, word_dict):
    words = set(word_dict)
    reachable = [False] * (len(s) + 1)
    reachable[0] = True
    for end in range(1, len(s) + 1):
        for start in range(end):
            if reachable[start] and s[start:end] in words:
                reachable[end] = True
                break
    return reachable[len(s)]


def can_partition(nums):
    total = sum(nums)
    if total % 2:
        return False
    target = total // 2
    reachable = 1
    for value in nums:
        reachable |= reachable << value
    return bool((reachable >> target) & 1)


def my_atoi(s):
    index = 0
    length = len(s)
    while index < length and s[index] == " ":
        index += 1
    sign = 1
    if index < length and s[index] in "+-":
        if s[index] == "-":
            sign = -1
        index += 1
    value = 0
    while index < length and s[index].isdigit():
        value = value * 10 + int(s[index])
        index += 1
    value *= sign
    value = max(-(2**31), min(2**31 - 1, value))
    return value


def spiral_order(matrix):
    if not matrix:
        return []
    result = []
    top, bottom = 0, len(matrix) - 1
    left, right = 0, len(matrix[0]) - 1
    while top <= bottom and left <= right:
        for col in range(left, right + 1):
            result.append(matrix[top][col])
        top += 1
        for row in range(top, bottom + 1):
            result.append(matrix[row][right])
        right -= 1
        if top <= bottom:
            for col in range(right, left - 1, -1):
                result.append(matrix[bottom][col])
            bottom -= 1
        if left <= right:
            for row in range(bottom, top - 1, -1):
                result.append(matrix[row][left])
            left += 1
    return result


def subsets(nums):
    result = []
    for mask in range(1 << len(nums)):
        result.append([nums[index] for index in range(len(nums)) if mask & (1 << index)])
    return result


def right_side_view(root):
    node = build_tree(root)
    if node is None:
        return []
    result = []
    queue = deque([node])
    while queue:
        size = len(queue)
        for index in range(size):
            current = queue.popleft()
            if index == size - 1:
                result.append(current.val)
            if current.left:
                queue.append(current.left)
            if current.right:
                queue.append(current.right)
    return result


def longest_palindromic_substring(s):
    if not s:
        return ""
    best_start, best_length = 0, 1

    def expand(left, right):
        nonlocal best_start, best_length
        while left >= 0 and right < len(s) and s[left] == s[right]:
            if right - left + 1 > best_length:
                best_start, best_length = left, right - left + 1
            left -= 1
            right += 1

    for index in range(len(s)):
        expand(index, index)
        expand(index, index + 1)
    return s[best_start : best_start + best_length]


# --------------------------------------------------------------------------- #
# 063-079
# --------------------------------------------------------------------------- #


def word_ladder(begin_word, end_word, word_list):
    words = set(word_list)
    if end_word not in words:
        return 0
    queue = deque([(begin_word, 1)])
    visited = {begin_word}
    while queue:
        word, distance = queue.popleft()
        if word == end_word:
            return distance
        for index in range(len(word)):
            for letter in "abcdefghijklmnopqrstuvwxyz":
                candidate = word[:index] + letter + word[index + 1 :]
                if candidate in words and candidate not in visited:
                    visited.add(candidate)
                    queue.append((candidate, distance + 1))
    return 0


def basic_calculator(s):
    stack = []
    result = 0
    number = 0
    sign = 1
    for char in s:
        if char.isdigit():
            number = number * 10 + int(char)
        elif char in "+-":
            result += sign * number
            number = 0
            sign = 1 if char == "+" else -1
        elif char == "(":
            stack.append(result)
            stack.append(sign)
            result = 0
            sign = 1
        elif char == ")":
            result += sign * number
            number = 0
            result *= stack.pop()
            result += stack.pop()
    result += sign * number
    return result


def job_scheduling(start_time, end_time, profit):
    jobs = sorted(zip(end_time, start_time, profit))
    ends = [job[0] for job in jobs]
    dp = [0] * (len(jobs) + 1)
    for index, (end, start, value) in enumerate(jobs, 1):
        previous = bisect.bisect_right(ends, start, 0, index - 1)
        dp[index] = max(dp[index - 1], dp[previous] + value)
    return dp[-1]


def merge_k_lists(lists):
    heap = []
    for index, values in enumerate(lists):
        if values:
            heap.append((values[0], index, 0))
    heapq.heapify(heap)
    result = []
    while heap:
        value, list_index, element_index = heapq.heappop(heap)
        result.append(value)
        next_index = element_index + 1
        if next_index < len(lists[list_index]):
            heapq.heappush(heap, (lists[list_index][next_index], list_index, next_index))
    return result


def largest_rectangle_area(heights):
    stack = []
    best = 0
    for index, height in enumerate(heights + [0]):
        while stack and heights[stack[-1]] >= height:
            top = stack.pop()
            width = index if not stack else index - stack[-1] - 1
            best = max(best, heights[top] * width)
        stack.append(index)
    return best


def max_depth(root):
    node = build_tree(root)

    def walk(current):
        if current is None:
            return 0
        return 1 + max(walk(current.left), walk(current.right))

    return walk(node)


def unique_paths(m, n):
    total = m + n - 2
    choose = min(m - 1, n - 1)
    result = 1
    for index in range(choose):
        result = result * (total - index) // (index + 1)
    return result


def build_tree_from_traversals(preorder, inorder):
    index_of = {value: index for index, value in enumerate(inorder)}

    def walk(pre_start, in_start, in_end):
        if in_start > in_end:
            return None
        root = TreeNode(preorder[pre_start])
        middle = index_of[root.val]
        root.left = walk(pre_start + 1, in_start, middle - 1)
        root.right = walk(pre_start + 1 + middle - in_start, middle + 1, in_end)
        return root

    return tree_values(walk(0, 0, len(inorder) - 1))


def max_area(height):
    left, right = 0, len(height) - 1
    best = 0
    while left < right:
        best = max(best, min(height[left], height[right]) * (right - left))
        if height[left] < height[right]:
            left += 1
        else:
            right -= 1
    return best


def letter_combinations(digits):
    if not digits:
        return []
    mapping = {
        "2": "abc",
        "3": "def",
        "4": "ghi",
        "5": "jkl",
        "6": "mno",
        "7": "pqrs",
        "8": "tuv",
        "9": "wxyz",
    }
    result = [""]
    for digit in digits:
        result = [prefix + letter for prefix in result for letter in mapping[digit]]
    return result


def exist(board, word):
    rows, cols = len(board), len(board[0])

    def walk(row, col, index):
        if index == len(word):
            return True
        if row < 0 or row >= rows or col < 0 or col >= cols:
            return False
        if board[row][col] != word[index]:
            return False
        saved = board[row][col]
        board[row][col] = "#"
        found = (
            walk(row + 1, col, index + 1)
            or walk(row - 1, col, index + 1)
            or walk(row, col + 1, index + 1)
            or walk(row, col - 1, index + 1)
        )
        board[row][col] = saved
        return found

    for row in range(rows):
        for col in range(cols):
            if walk(row, col, 0):
                return True
    return False


def find_anagrams(s, p):
    if len(p) > len(s):
        return []
    need = Counter(p)
    window = Counter(s[: len(p)])
    result = [0] if window == need else []
    for index in range(len(p), len(s)):
        window[s[index]] += 1
        window[s[index - len(p)]] -= 1
        if window[s[index - len(p)]] == 0:
            del window[s[index - len(p)]]
        if window == need:
            result.append(index - len(p) + 1)
    return result


def find_min_height_trees(n, edges):
    if n == 1:
        return [0]
    graph = [[] for _ in range(n)]
    degree = [0] * n
    for a, b in edges:
        graph[a].append(b)
        graph[b].append(a)
        degree[a] += 1
        degree[b] += 1
    leaves = [node for node in range(n) if degree[node] == 1]
    remaining = n
    while remaining > 2:
        remaining -= len(leaves)
        next_leaves = []
        for leaf in leaves:
            degree[leaf] = 0
            for neighbor in graph[leaf]:
                if degree[neighbor] > 0:
                    degree[neighbor] -= 1
                    if degree[neighbor] == 1:
                        next_leaves.append(neighbor)
        leaves = next_leaves
    return sorted(leaves)


def least_interval(tasks, n):
    counts = Counter(tasks)
    maximum = max(counts.values())
    ties = sum(1 for count in counts.values() if count == maximum)
    return max(len(tasks), (maximum - 1) * (n + 1) + ties)


class LRUCache:
    def __init__(self, capacity):
        self._capacity = capacity
        self._data = OrderedDict()

    def get(self, key):
        if key not in self._data:
            return -1
        self._data.move_to_end(key)
        return self._data[key]

    def put(self, key, value):
        if key in self._data:
            self._data.move_to_end(key)
        self._data[key] = value
        if len(self._data) > self._capacity:
            self._data.popitem(last=False)


def kth_smallest(root, k):
    stack = []
    node = build_tree(root)
    while stack or node is not None:
        while node is not None:
            stack.append(node)
            node = node.left
        node = stack.pop()
        k -= 1
        if k == 0:
            return node.val
        node = node.right
    return None


# --------------------------------------------------------------------------- #
# Dispatch
# --------------------------------------------------------------------------- #

FUNCTION_SOLVERS = {
    "valid_palindrome": valid_palindrome,
    "invert_binary_tree": invert_binary_tree,
    "valid_anagram": valid_anagram,
    "flood_fill": flood_fill,
    "insert_interval": insert_interval,
    "01_matrix": update_matrix,
    "k_closest_points_to_origin": k_closest_points,
    "balanced_binary_tree": balanced_binary_tree,
    "ransom_note": ransom_note,
    "longest_substring_without_repeating_characters": longest_substring_without_repeating,
    "3sum": three_sum,
    "binary_tree_level_order_traversal": level_order,
    "evaluate_reverse_polish_notation": eval_rpn,
    "coin_change": coin_change,
    "product_of_array_except_self": product_except_self,
    "longest_palindrome": longest_palindrome,
    "validate_binary_search_tree": validate_bst,
    "rotting_oranges": rotting_oranges,
    "search_in_rotated_sorted_array": search_rotated,
    "combination_sum": combination_sum,
    "permutations": permutations,
    "merge_intervals": merge_intervals,
    "minimum_window_substring": min_window,
    "majority_element": majority_element,
    "add_binary": add_binary,
    "diameter_of_binary_tree": diameter_of_binary_tree,
    "middle_of_the_linked_list": middle_node,
    "accounts_merge": accounts_merge,
    "sort_colors": sort_colors,
    "word_break": word_break,
    "partition_equal_subset_sum": can_partition,
    "string_to_integer_atoi": my_atoi,
    "spiral_matrix": spiral_order,
    "subsets": subsets,
    "binary_tree_right_side_view": right_side_view,
    "longest_palindromic_substring": longest_palindromic_substring,
    "word_ladder": word_ladder,
    "basic_calculator": basic_calculator,
    "maximum_profit_in_job_scheduling": job_scheduling,
    "merge_k_sorted_lists": merge_k_lists,
    "largest_rectangle_in_histogram": largest_rectangle_area,
    "maximum_depth_of_binary_tree": max_depth,
    "unique_paths": unique_paths,
    "construct_binary_tree_from_preorder_and_inorder_traversal": build_tree_from_traversals,
    "container_with_most_water": max_area,
    "letter_combinations_of_a_phone_number": letter_combinations,
    "word_search": exist,
    "find_all_anagrams_in_a_string": find_anagrams,
    "minimum_height_trees": find_min_height_trees,
    "task_scheduler": least_interval,
    "kth_smallest_element_in_a_bst": kth_smallest,
}

OPERATION_FACTORIES = {
    "implement_queue_using_stacks": MyQueue,
    "implement_trie_prefix_tree": Trie,
    "min_stack": MinStack,
    "time_based_key_value_store": TimeMap,
    "find_median_from_data_stream": MedianFinder,
    "lru_cache": LRUCache,
}


def solve(slug, driver, inputs, param_names=None):
    """Return the JSON value a correct solution must produce for one fixture."""
    inputs = copy.deepcopy(inputs)
    if driver == "operations":
        return run_operations(inputs, OPERATION_FACTORIES[slug])
    if driver == "bad_version":
        return first_bad_version(inputs["n"], inputs["bad"])
    if driver == "tree_lca":
        if slug.startswith("lowest_common_ancestor_of_a_binary_search_tree"):
            return lowest_common_ancestor_bst(inputs["root"], inputs["p"], inputs["q"])
        return lowest_common_ancestor_tree(inputs["root"], inputs["p"], inputs["q"])
    if driver == "graph_clone":
        return clone_graph(inputs["adjList"])
    if driver == "tree_codec":
        return tree_codec(inputs["root"])
    if slug == "invert_binary_tree":
        return invert_binary_tree(inputs["root"])
    if slug == "middle_of_the_linked_list":
        return middle_node(inputs["head"])
    if slug == "merge_k_sorted_lists":
        return merge_k_lists(inputs["lists"])
    solver = FUNCTION_SOLVERS[slug]
    if param_names:
        return solver(*[inputs[name] for name in param_names])
    return solver(**inputs)
