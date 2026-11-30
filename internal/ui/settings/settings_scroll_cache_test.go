package settings

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDataSectionScrollReachesDeleteLocalAndClickOpensConfirm(t *testing.T) {
	m := testModel(t, 100, 30)
	m.OpenSection(SectionData)
	for index := 0; index < 6; index++ {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next
	}
	field := m.selectedFieldValue()
	if field == nil || field.ID != "data.delete_local" {
		t.Fatalf("selected field = %#v, want data.delete_local", field)
	}
	if m.sectionOffset == 0 {
		t.Fatal("expected the Data section to scroll")
	}
	y, ok := m.fieldScreenY("data.delete_local")
	if !ok {
		t.Fatal("selected delete row is not visible")
	}
	next, _ := m.Update(tea.MouseMsg{X: m.fieldValueColumnX(), Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = next
	if m.confirm == nil || m.confirm.Action != "data_delete_local" {
		t.Fatalf("click did not open the delete confirm: %#v", m.confirm)
	}
}

func TestSettingsWheelAndPageScrollingClampIndependently(t *testing.T) {
	m := testModel(t, 100, 30)
	m.OpenSection(SectionData)
	viewport := m.contentViewportHeight()
	if viewport <= 0 {
		t.Fatal("invalid viewport")
	}

	next, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	m = next
	if m.sectionOffset != 3 {
		t.Fatalf("wheel offset = %d, want 3", m.sectionOffset)
	}
	selected := m.selectedField
	_ = m.View()
	if m.sectionOffset != 3 || m.selectedField != selected {
		t.Fatalf("View snapped wheel scroll: offset=%d selected=%d", m.sectionOffset, m.selectedField)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = next
	want := min(3+viewport, m.maxSectionOffset())
	if m.sectionOffset != want {
		t.Fatalf("pgdown offset = %d, want %d", m.sectionOffset, want)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	m = next
	if m.sectionOffset != m.maxSectionOffset() {
		t.Fatalf("pgdown did not clamp: %d/%d", m.sectionOffset, m.maxSectionOffset())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = next
	if m.sectionOffset >= want && want < m.maxSectionOffset() {
		t.Fatalf("pgup did not move: %d", m.sectionOffset)
	}
}

func TestThemeHitTestRejectsGapsAndSupportsPartialScroll(t *testing.T) {
	m := testModel(t, 100, 16)
	m.OpenSection(SectionAppearance)
	m.sectionOffset = 5
	start, _, total := m.sectionPage()
	if total <= m.contentViewportHeight() {
		t.Fatalf("appearance content must overflow for this test: total=%d viewport=%d", total, m.contentViewportHeight())
	}
	_ = start
	originX, originY := m.themeGridOrigin()
	top := m.canvasContentOriginY()
	if originY >= top {
		t.Fatalf("expected a partially scrolled theme card, originY=%d top=%d", originY, top)
	}
	if index, ok := m.themeAt(originX+1, top); !ok || index != 0 {
		t.Fatalf("partially scrolled first theme = %d,%v", index, ok)
	}
	cols, cardW := themeGridLayout(m.sectionWidth())
	_ = cols
	gapX := originX + cardW
	if themeCardGap <= 0 {
		gapX = originX
	}
	if _, ok := m.themeAt(gapX, top); ok {
		t.Fatal("theme card gap must not be clickable")
	}
}

func TestSidebarRejectsSearchSpacerAndStatusRows(t *testing.T) {
	m := testModel(t, 100, 30)
	if _, ok := m.sidebarIndexAt(0); ok {
		t.Fatal("search row must not select a section")
	}
	if _, ok := m.sidebarIndexAt(1); ok {
		t.Fatal("spacer row must not select a section")
	}
	if _, ok := m.sidebarIndexAt(2); !ok {
		t.Fatal("first section row should be clickable")
	}
	rowHeight := 3
	if m.height-1 < 38 {
		rowHeight = 2
	}
	spacer := 2 + rowHeight
	if _, ok := m.sidebarIndexAt(spacer); ok {
		t.Fatal("category spacer must not select a section")
	}
	if _, ok := m.sidebarIndexAt(m.height - 1); ok {
		t.Fatal("status row must not select a section")
	}
}

func TestSectionCacheReuseAndInvalidation(t *testing.T) {
	m := testModel(t, 100, 30)
	m.OpenSection(SectionGeneral)
	_ = m.View()
	if m.cache == nil || m.cache.key == "" {
		t.Fatal("expected a populated section cache")
	}
	firstKey := m.cache.key
	firstContent := m.cache.content
	_ = m.View()
	if m.cache.key != firstKey || m.cache.content != firstContent {
		t.Fatal("identical View invalidated the cache")
	}

	revision := m.renderRevision
	m.SetSize(100, 30)
	if m.renderRevision != revision || m.cache.key != firstKey {
		t.Fatal("same-size SetSize invalidated the cache")
	}
	m.SetSize(120, 40)
	if m.renderRevision == revision {
		t.Fatal("dimension change did not invalidate")
	}

	_ = m.View()
	key := m.cache.key
	SetValue(m.cfg, "general.confirm_quit", "on")
	_ = m.View()
	if m.cache.key == key {
		t.Fatal("direct config SetValue did not invalidate the cache")
	}
	key = m.cache.key
	m.selectedField++
	_ = m.View()
	if m.cache.key == key {
		t.Fatal("selection change did not invalidate the cache")
	}
	key = m.cache.key
	m.themeIndex++
	_ = m.View()
	if m.cache.key == key {
		t.Fatal("theme change did not invalidate the cache")
	}
	key = m.cache.key
	m.account.Email = "user@example.com"
	_ = m.View()
	if m.cache.key == key {
		t.Fatal("account change did not invalidate the cache")
	}
}

func TestScrollOffsetExcludedFromCacheKey(t *testing.T) {
	m := testModel(t, 100, 30)
	m.OpenSection(SectionData)
	_ = m.View()
	key := m.cache.key
	m = m.scrollBy(3)
	_ = m.View()
	if m.cache.key != key {
		t.Fatal("scrolling should reuse cached section content")
	}
}

func TestPageStatusAppearsInStatusRow(t *testing.T) {
	m := testModel(t, 100, 30)
	m.OpenSection(SectionData)
	m.sectionOffset = 3
	status := m.pageStatus()
	plain := m.View()
	if !strings.Contains(plain, status) {
		t.Fatalf("status row missing page position %q", status)
	}
}
