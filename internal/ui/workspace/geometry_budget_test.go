package workspace

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/viewport"
)

func TestDescriptionScrollLabelUsesFullContentHeight(t *testing.T) {
	vp := viewport.New(20, 5)
	vp.SetContent(strings.Repeat("line\n", 20))
	vp.SetYOffset(8)
	m := DescriptionModel{viewport: vp}
	if got := m.scrollLabel(); got == "" || got == "scroll: top" {
		t.Fatalf("scroll label ignored content height: %q", got)
	}
}

func TestExplicitPaneWidthsCannotStarveEditor(t *testing.T) {
	for _, width := range []int{100, 120, 160} {
		layout := ComputeLayoutWith(width, 40, LayoutOptions{
			DescriptionWidth: width,
			SidebarWidth:     width,
		})
		if layout.EditorWidth < MinEditorWidth {
			t.Fatalf("width %d: editor width %d, want at least %d (layout %+v)",
				width, layout.EditorWidth, MinEditorWidth, layout)
		}
		if layout.TotalWidth() != width {
			t.Fatalf("width %d: total width %d, want %d (layout %+v)",
				width, layout.TotalWidth(), width, layout)
		}
	}
}

func TestRailDragCannotStarveEditor(t *testing.T) {
	ws := New(nil, "python", nil, nil, nil, 120, 40)
	layout := ws.layout()
	// Push the sidebar rail far to the left, which would otherwise leave a
	// 1-cell editor.
	ws.resizeDivider(1, 21, layout)
	next := ws.layout()
	if next.EditorWidth < MinEditorWidth {
		t.Fatalf("editor width %d after drag, want at least %d", next.EditorWidth, MinEditorWidth)
	}
}
