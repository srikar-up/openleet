package settings

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"openleet/internal/runner"
)

func TestToolchainSchemaDefaults(t *testing.T) {
	language, ok := fieldByID("editor.default_language")
	if !ok {
		t.Fatal("default language field missing")
	}
	hasJava := false
	for _, option := range language.Options {
		if option.Value == "java" {
			hasJava = true
		}
	}
	if !hasJava {
		t.Fatalf("default language options missing Java: %#v", language.Options)
	}
	want := map[string]string{
		"runner.javac_path": "javac",
		"runner.java_path":  "java",
		"runner.cpp_path":   "g++",
	}
	for id, defaultValue := range want {
		field, ok := fieldByID(id)
		if !ok {
			t.Fatalf("%s field missing", id)
		}
		if field.Default != defaultValue {
			t.Fatalf("%s default = %q, want %q", id, field.Default, defaultValue)
		}
		if field.Card != "Toolchains" {
			t.Fatalf("%s card = %q, want Toolchains", id, field.Card)
		}
	}
}

func TestToolchainDetectorUsesConfiguredPathsWithoutFallback(t *testing.T) {
	m := testModel(t, 100, 30)
	m.cfg.Settings["runner.javac_path"] = "/definitely/missing/javac"
	m.cfg.Settings["runner.java_path"] = "/definitely/missing/java"
	detector := m.toolchainDetector()
	rt := detector.Detect("java")
	if rt.Available {
		t.Fatalf("invalid configured Java paths must not fall back: %+v", rt)
	}
	joined := strings.Join(rt.Missing, ",")
	if joined != "javac,java" {
		t.Fatalf("Missing = %v, want exact javac,java components", rt.Missing)
	}
	if rt.ExecPath != "" || rt.LauncherPath != "" {
		t.Fatalf("invalid configured Java paths must not preserve fallback paths: %+v", rt)
	}
}

func TestHomeImagesSettingOptions(t *testing.T) {
	field, ok := fieldByID("appearance.images")
	if !ok {
		t.Fatal("appearance.images field missing")
	}
	if field.Default != "auto" || field.Card != "Interface" || field.Kind != KindSelect {
		t.Fatalf("unexpected image field: %+v", field)
	}
	want := []string{"auto", "off", "kitty", "iterm2", "sixel", "halfblock", "ascii"}
	if len(field.Options) != len(want) {
		t.Fatalf("options = %#v", field.Options)
	}
	for index, value := range want {
		if field.Options[index].Value != value {
			t.Fatalf("option %d = %q, want %q", index, field.Options[index].Value, value)
		}
	}
}

func TestRunnerSectionRendersPartialJavaAndMissingCpp(t *testing.T) {
	for _, size := range []struct{ width, height int }{{100, 30}, {120, 40}} {
		m := testModel(t, size.width, size.height)
		m.OpenSection(SectionRunner)
		m.detected = []runner.Runtime{
			{Language: "python", Available: true, ExecPath: "/usr/bin/python3", Version: "3.12.1"},
			{Language: "java", Available: false, ExecPath: "/usr/bin/javac", Missing: []string{"java"}},
			{Language: "cpp", Available: false, Missing: []string{"g++", "clang++"}},
		}
		m.status = "Detected 3 toolchains"
		frame := m.View()
		lines := strings.Split(frame, "\n")
		if len(lines) != size.height {
			t.Fatalf("%dx%d rows = %d, want %d", size.width, size.height, len(lines), size.height)
		}
		for row, line := range lines {
			if width := ansi.StringWidth(line); width != size.width {
				t.Fatalf("%dx%d row %d width = %d", size.width, size.height, row, width)
			}
		}
		plain := ansi.Strip(frame)
		for _, want := range []string{"DETECTED TOOLCHAINS", "missing java", "missing g++, clang++", "Detected 3 toolchains", "/usr/bin/javac"} {
			if !strings.Contains(plain, want) {
				t.Fatalf("%dx%d missing %q:\n%s", size.width, size.height, want, plain)
			}
		}
	}
}

func TestRunnerSectionRendersAvailableJavaPaths(t *testing.T) {
	m := testModel(t, 120, 40)
	m.OpenSection(SectionRunner)
	m.detected = []runner.Runtime{{
		Language:     "java",
		Available:    true,
		ExecPath:     "/opt/jdk/bin/javac",
		LauncherPath: "/opt/jdk/bin/java",
		Version:      "21.0.1",
	}}
	plain := ansi.Strip(m.View())
	for _, want := range []string{"javac /opt/jdk/bin/javac", "java /opt/jdk/bin/java", "21.0.1"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("available Java row missing %q:\n%s", want, plain)
		}
	}
}
