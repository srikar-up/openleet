package termimg

import (
	"fmt"
	"strings"
)

// Mode is a terminal image rendering protocol.
type Mode string

const (
	ModeAuto      Mode = "auto"
	ModeKitty     Mode = "kitty"
	ModeITerm2    Mode = "iterm2"
	ModeSixel     Mode = "sixel"
	ModeHalfBlock Mode = "halfblock"
	ModeASCII     Mode = "ascii"
	ModeOff       Mode = "off"
)

// ParseMode validates an explicit mode string. An empty string means auto.
func ParseMode(value string) (Mode, error) {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return ModeAuto, nil
	}
	switch Mode(trimmed) {
	case ModeAuto, ModeKitty, ModeITerm2, ModeSixel, ModeHalfBlock, ModeASCII, ModeOff:
		return Mode(trimmed), nil
	default:
		return ModeAuto, fmt.Errorf("unknown image mode %q", value)
	}
}

// CellSize is the measured pixel size of one terminal cell. A zero or negative
// dimension means the host did not supply metrics.
type CellSize struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// Valid reports whether both cell dimensions are positive.
func (c CellSize) Valid() bool { return c.Width > 0 && c.Height > 0 }

// Capabilities is the conservative terminal feature set used for detection.
type Capabilities struct {
	TERM        string
	TermProgram string
	KittyWindow string
	Tmux        bool
	Unicode     bool
	Sixel       bool
	Cell        CellSize

	// Explicit overrides auto detection when it is not ModeAuto.
	Explicit Mode
}

// DetectMode applies explicit override, then conservative environment
// detection. Native protocols are disabled under tmux unless explicitly chosen.
func DetectMode(caps Capabilities) Mode {
	explicit := caps.Explicit
	if explicit != "" && explicit != ModeAuto {
		if explicit == ModeSixel && !caps.Cell.Valid() {
			if caps.Unicode {
				return ModeHalfBlock
			}
			return ModeASCII
		}
		return explicit
	}
	if caps.Tmux {
		if caps.Unicode {
			return ModeHalfBlock
		}
		return ModeASCII
	}
	term := strings.ToLower(caps.TERM)
	program := strings.ToLower(caps.TermProgram)
	switch {
	case strings.Contains(term, "kitty"), caps.KittyWindow != "":
		return ModeKitty
	case strings.Contains(program, "iterm"):
		return ModeITerm2
	case strings.Contains(program, "wezterm"):
		return ModeKitty
	case strings.Contains(term, "wezterm"):
		return ModeKitty
	case caps.Sixel && caps.Cell.Valid():
		return ModeSixel
	}
	if caps.Unicode {
		return ModeHalfBlock
	}
	return ModeASCII
}
