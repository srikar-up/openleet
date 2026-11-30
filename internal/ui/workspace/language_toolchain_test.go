package workspace

import (
	"strings"
	"testing"

	"openleet/internal/model"
	"openleet/internal/storage"
)

func TestJavaAndCppLanguageIdentity(t *testing.T) {
	if got := normalizeLanguage("jvm"); got != "java" {
		t.Fatalf("jvm alias = %q, want java", got)
	}
	if got := fileExtension("java"); got != "java" {
		t.Fatalf("java extension = %q", got)
	}
	if got := fileExtension("cpp"); got != "cpp" {
		t.Fatalf("cpp extension = %q", got)
	}
	if got := languageLabel("java"); got != "Java" {
		t.Fatalf("java label = %q", got)
	}
	if got := languageLabel("cpp"); got != "C++" {
		t.Fatalf("cpp label = %q", got)
	}
	if lexerForLanguage("java") == nil || lexerForLanguage("cpp") == nil {
		t.Fatal("expected Java and C++ lexers")
	}
}

func TestLanguageOptionsIncludeJavaAndCpp(t *testing.T) {
	prob := makeTestProblem()
	prob.Templates["java"] = "class Solution {}"
	prob.Templates["cpp"] = "class Solution {};"
	ws := New(prob, "python", nil, nil, nil, 120, 36)
	languages := ws.Languages()
	for _, want := range []string{"java", "cpp"} {
		found := false
		for _, language := range languages {
			if language == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("language picker missing %s: %v", want, languages)
		}
	}
}

func TestJavaAndCppBuffersAreIndependent(t *testing.T) {
	prob := makeTestProblem()
	prob.Templates["java"] = "java_template"
	prob.Templates["cpp"] = "cpp_template"
	mgr, err := storage.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ws := New(prob, "java", mgr, nil, nil, 120, 36)
	if ws.editor.FileName() != "solution.java" {
		t.Fatalf("java filename = %q", ws.editor.FileName())
	}
	ws.editor.SetContent("java_marker")
	cmd := ws.SwitchLanguage("cpp")
	if cmd == nil {
		t.Fatal("expected language switch command")
	}
	msg := cmd().(LanguageSwitchedMsg)
	if msg.Content != "cpp_template" || msg.HasBuffer {
		t.Fatalf("cpp switch = %+v", msg)
	}
	ws, _ = ws.Update(BufferLoadedMsg{ProblemID: prob.ID, Content: msg.Content, Language: msg.Language})
	if ws.Language() != "cpp" || ws.editor.FileName() != "solution.cpp" || ws.Code() != "cpp_template" {
		t.Fatalf("cpp switch state: language=%q file=%q code=%q", ws.Language(), ws.editor.FileName(), ws.Code())
	}
	ws.editor.SetContent("cpp_marker")
	cmd = ws.SwitchLanguage("java")
	msg = cmd().(LanguageSwitchedMsg)
	if msg.Content != "java_marker" || !msg.HasBuffer {
		t.Fatalf("java switch back = %+v", msg)
	}
	ws, _ = ws.Update(BufferLoadedMsg{ProblemID: prob.ID, Content: msg.Content, Language: msg.Language})
	if ws.Language() != "java" || ws.editor.FileName() != "solution.java" || ws.Code() != "java_marker" {
		t.Fatalf("java switch state: language=%q file=%q code=%q", ws.Language(), ws.editor.FileName(), ws.Code())
	}
	if saved, _ := mgr.LoadCodeBuffer(prob.ID, "cpp"); saved != "cpp_marker" {
		t.Fatalf("cpp buffer = %q", saved)
	}
}

func TestConsoleShowsExecutionStatusHeadings(t *testing.T) {
	cases := []struct {
		status model.ExecutionStatus
		want   string
	}{
		{model.StatusRuntimeUnavailable, "RUNTIME UNAVAILABLE"},
		{model.StatusCompileError, "COMPILE ERROR"},
		{model.StatusRuntimeError, "RUNTIME ERROR"},
		{model.StatusTimeout, "TIME LIMIT EXCEEDED"},
		{model.StatusCanceled, "CANCELED"},
		{model.StatusInternalError, "INTERNAL ERROR"},
	}
	for _, test := range cases {
		m := NewConsoleModel(DefaultWorkspaceTheme(), 100, 24, nil)
		m.SetResult(&model.ExecutionResult{
			Status:  test.status,
			StdErr:  "detail for " + string(test.status),
			Results: []model.TestResult{},
		})
		view := m.View()
		if !strings.Contains(view, test.want) {
			t.Fatalf("status %s missing heading %q:\n%s", test.status, test.want, view)
		}
	}
}
