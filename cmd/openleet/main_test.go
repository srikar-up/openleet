package main

import (
	"testing"

	"openleet/internal/config"
)

func TestResolveStartViewDefault(t *testing.T) {
	cfg := config.DefaultConfig()
	if got := resolveStartView("", cfg); got != "home" {
		t.Fatalf("default start view = %q, want home", got)
	}
}

func TestResolveStartViewUsesSetting(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Settings["general.startup"] = " Stats "
	if got := resolveStartView("", cfg); got != "stats" {
		t.Fatalf("configured start view = %q, want stats", got)
	}
}

func TestResolveStartViewFlagWins(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Settings["general.startup"] = "stats"
	if got := resolveStartView(" Roadmap ", cfg); got != "roadmap" {
		t.Fatalf("explicit flag start view = %q, want roadmap", got)
	}
}

func TestParseImagesFlag(t *testing.T) {
	if mode, err := parseImagesFlag(""); err != nil || mode != "" {
		t.Fatalf("empty images flag = %q, %v", mode, err)
	}
	for _, value := range []string{"auto", "off", "kitty", "iterm2", "sixel", "halfblock", "ascii"} {
		if mode, err := parseImagesFlag(value); err != nil || string(mode) != value {
			t.Fatalf("parseImagesFlag(%q) = %q, %v", value, mode, err)
		}
	}
	if _, err := parseImagesFlag("telepathy"); err == nil {
		t.Fatal("expected invalid image mode error")
	}
}
