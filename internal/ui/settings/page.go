package settings

import (
	"fmt"
	"sort"
	"strings"
)

type sectionRenderCache struct {
	key     string
	content string
}

// providerCardRows is the full height of a provider card, including borders.
func (m Model) providerCardRows(providerID string) int {
	discovered := m.providerStatus[providerID].Models
	if len(discovered) == 0 {
		discovered = CachedProviderModels(m.cfg, providerID)
	}
	if len(discovered) > 0 {
		return providerCardHeight + 1
	}
	return providerCardHeight
}

// sectionContentTop is the body row where the selected tab's first card
// starts: the three-row canvas badge plus one blank row.
const sectionContentTop = canvasBadgeHeight + 1

// canvasHeight is the body height owned by Settings excluding the status row
// and, in narrow layouts, the tab row.
func (m Model) canvasHeight() int {
	height := m.height - 1 // status row
	if height < 1 {
		height = 1
	}
	if m.width < 100 {
		height-- // narrow tab row
	}
	if height < 1 {
		height = 1
	}
	return height
}

// contentViewportHeight is the number of section rows visible under the badge.
func (m Model) contentViewportHeight() int {
	height := m.canvasHeight() - sectionContentTop
	if height < 1 {
		height = 1
	}
	return height
}

// canvasContentOriginY maps a Settings.View-local content row to a row. The app
// already strips its breadcrumb before delivering pointer events to Settings.
func (m Model) canvasContentOriginY() int {
	top := sectionContentTop
	if m.width < 100 {
		top++ // narrow mode adds the top tab row
	}
	return top
}

func (m Model) sectionContentLines() []string {
	return strings.Split(m.sectionContent(), "\n")
}

func (m Model) maxSectionOffset() int {
	total := len(m.sectionContentLines())
	maxOffset := total - m.contentViewportHeight()
	if maxOffset < 0 {
		return 0
	}
	return maxOffset
}

// sectionPage returns the visible half-open content line range and total rows.
func (m Model) sectionPage() (start, end, total int) {
	total = len(m.sectionContentLines())
	viewport := m.contentViewportHeight()
	start = m.sectionOffset
	maxOffset := total - viewport
	if maxOffset < 0 {
		maxOffset = 0
	}
	if start < 0 {
		start = 0
	}
	if start > maxOffset {
		start = maxOffset
	}
	end = start + viewport
	if end > total {
		end = total
	}
	return start, end, total
}

// scrollBy moves the viewport without changing selection. Wheel and page keys
// use it so subsequent View calls never snap back to the selected row.
func (m Model) scrollBy(delta int) Model {
	m.sectionOffset += delta
	if m.sectionOffset < 0 {
		m.sectionOffset = 0
	}
	if maxOffset := m.maxSectionOffset(); m.sectionOffset > maxOffset {
		m.sectionOffset = maxOffset
	}
	return m
}

// ensureSelectionVisible scrolls just enough for the selected row and, when
// present, its help row.
func (m Model) ensureSelectionVisible() Model {
	if m.query != "" {
		return m
	}
	field := m.selectedFieldValue()
	if field == nil {
		return m
	}
	start, end := m.selectedContentSpan(*field)
	if start < 0 {
		return m
	}
	viewport := m.contentViewportHeight()
	if start < m.sectionOffset {
		m.sectionOffset = start
	} else if end >= m.sectionOffset+viewport {
		m.sectionOffset = end - viewport + 1
	}
	if m.sectionOffset < 0 {
		m.sectionOffset = 0
	}
	if maxOffset := m.maxSectionOffset(); m.sectionOffset > maxOffset {
		m.sectionOffset = maxOffset
	}
	return m
}

// selectedContentSpan returns the content rows occupied by the selected card
// target. Custom cards use their real variable-height geometry.
func (m Model) selectedContentSpan(field Field) (int, int) {
	if m.ActiveSection() == SectionAI && field.Kind == KindProviderList {
		top := m.providerContentStart(m.currentFields())
		for index := 0; index < m.providerIndex && index < len(m.providers); index++ {
			top += m.providerCardRows(m.providers[index].ID)
		}
		rows := providerCardHeight
		if m.providerIndex < len(m.providers) {
			rows = m.providerCardRows(m.providers[m.providerIndex].ID)
		}
		return top, top + rows - 1
	}
	if m.ActiveSection() == SectionAppearance && field.Kind == KindThemeGrid {
		cols, _ := themeGridLayout(m.sectionWidth())
		if cols < 1 {
			cols = 1
		}
		row := m.themeIndex / cols
		top := 3 + row*themeCardHeight
		return top, top + themeCardHeight - 1
	}
	content := m.sectionContent()
	line := selectedFieldLine(content, field.Label)
	if line < 0 {
		return -1, -1
	}
	if field.Help != "" {
		return line, line + 1
	}
	return line, line
}

func (m Model) pageStatus() string {
	start, end, total := m.sectionPage()
	if total == 0 {
		return "0/0"
	}
	return fmt.Sprintf("%d-%d/%d", start+1, end, total)
}

// configFingerprint makes direct cfg.SetValue/migration edits invalidate the
// section cache even when no Settings.Update ran.
func (m Model) configFingerprint() string {
	if m.cfg == nil {
		return ""
	}
	keys := make([]string, 0, len(m.cfg.Settings))
	for key := range m.cfg.Settings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, key := range keys {
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(m.cfg.Settings[key])
		b.WriteByte('\x00')
	}
	b.WriteString("|")
	b.WriteString(m.cfg.ConfigDir())
	b.WriteString("|")
	b.WriteString(m.cfg.DataDir())
	return b.String()
}

func (m Model) sectionCacheKey() string {
	editingField := ""
	if m.editField != nil {
		editingField = m.editField.ID
	}
	return fmt.Sprintf("%d|%s|%s|%d|%d|%d|%d|%d|%t|%t|%d|%s|%s|%t|%s|%t|%s|%t|%#v|%#v|%#v|%#v|%s",
		m.renderRevision,
		m.ActiveSection(),
		m.query,
		m.width,
		m.focus,
		m.selectedField,
		m.themeIndex,
		m.providerIndex,
		m.providerDetail,
		m.captureKey,
		m.captureIdx,
		m.conflict,
		editingField,
		m.editing,
		m.editInput.Value(),
		m.reveal,
		m.account.Email,
		m.googleBusy,
		m.pal,
		m.providerStatus,
		m.detected,
		m.keybindings,
		m.configFingerprint(),
	)
}

// sectionContent renders the selected tab, or the search result list while a
// filter is active. The cache deliberately excludes sectionOffset.
func (m Model) sectionContent() string {
	key := m.sectionCacheKey()
	if m.cache != nil && m.cache.key == key {
		return m.cache.content
	}
	var content string
	if m.query != "" {
		content = m.renderSearchResults(m.sectionWidth())
	} else {
		content = m.renderSectionFor(m.ActiveSection(), m.currentFields(), m.sectionWidth())
	}
	if m.cache != nil {
		m.cache.key = key
		m.cache.content = content
	}
	return content
}

// providerContentStart is the first row of the provider stack inside the AI
// canvas content.
func (m Model) providerContentStart(fields []Field) int {
	prelude := m.renderAIPrelude(fields)
	rows := 0
	if strings.TrimSpace(prelude) != "" {
		rows = strings.Count(prelude, "\n") + 1
	}
	return rows + 1
}

// fieldContentLine returns the content row for one field in the selected tab.
// The theme grid, key table, account panel, and about panel are custom cards
// whose field labels are not painted as standalone rows.
func (m Model) fieldContentLine(fields []Field, field Field) int {
	if m.query != "" {
		return -1
	}
	switch field.Kind {
	case KindProviderList:
		return m.providerContentStart(fields)
	case KindThemeGrid, KindKeyTable, KindAccount, KindAbout:
		return 0
	}
	return selectedFieldLine(m.sectionContent(), field.Label)
}

// fieldScreenY maps a field row to Settings.View-local row used by mouse hits.
func (m Model) fieldScreenY(id string) (int, bool) {
	if m.query != "" {
		return 0, false
	}
	fields := m.currentFields()
	for _, field := range fields {
		if field.ID != id {
			continue
		}
		line := m.fieldContentLine(fields, field)
		if line < 0 {
			return 0, false
		}
		start, _, _ := m.sectionPage()
		row := line - start
		if row < 0 || row >= m.contentViewportHeight() {
			return 0, false
		}
		return m.canvasContentOriginY() + row, true
	}
	return 0, false
}

// themeGridOrigin is the top-left cell of the first theme preview card.
func (m Model) themeGridOrigin() (x, y int) {
	x = m.canvasOriginX() + 3 // content indent, card border, card padding
	if m.ActiveSection() != SectionAppearance || m.query != "" {
		return x, -1
	}
	start, _, _ := m.sectionPage()
	return x, m.canvasContentOriginY() + 3 - start
}

// providerListOriginY is the first View-local row of the first provider card.
func (m Model) providerListOriginY() int {
	if m.ActiveSection() != SectionAI || m.query != "" {
		return -1
	}
	fields := m.currentFields()
	if len(fields) == 0 {
		return -1
	}
	start, _, _ := m.sectionPage()
	return m.canvasContentOriginY() + m.providerContentStart(fields) - start
}

// fieldRowAt maps a Settings.View-local row to a field using one section render.
func (m Model) fieldRowAt(y int) (int, bool) {
	if m.query != "" {
		return 0, false
	}
	top := m.canvasContentOriginY()
	bottom := top + m.contentViewportHeight() - 1
	if y < top || y > bottom {
		return 0, false
	}
	content := m.sectionContent()
	fields := m.currentFields()
	start, _, _ := m.sectionPage()
	for index, field := range fields {
		line := m.fieldContentLine(fields, field)
		if line < 0 {
			continue
		}
		_ = content
		row := line - start
		if row < 0 || row >= m.contentViewportHeight() {
			continue
		}
		if top+row == y {
			return index, true
		}
	}
	return 0, false
}

func (m Model) themeAt(x, y int) (int, bool) {
	cols, cardW := themeGridLayout(m.sectionWidth())
	originX, originY := m.themeGridOrigin()
	if originY < 0 || x < originX || y < originY {
		return 0, false
	}
	top := m.canvasContentOriginY()
	bottom := top + m.contentViewportHeight() - 1
	if y < top || y > bottom {
		return 0, false
	}
	relY := y - originY
	row := relY / themeCardHeight
	relX := x - originX
	step := cardW + themeCardGap
	if step <= 0 {
		return 0, false
	}
	col := relX / step
	if relX%step >= cardW || col < 0 || col >= cols {
		return 0, false // theme card gap
	}
	index := row*cols + col
	cardTop := originY + row*themeCardHeight
	if y < cardTop || y >= cardTop+themeCardHeight {
		return 0, false
	}
	if index < 0 || index >= len(m.themes) {
		return 0, false
	}
	return index, true
}

func (m Model) providerAt(x, y int) (int, bool) {
	if m.ActiveSection() != SectionAI || m.query != "" || x < m.canvasOriginX() || x >= m.width {
		return 0, false
	}
	top := m.providerListOriginY()
	viewportTop := m.canvasContentOriginY()
	viewportBottom := viewportTop + m.contentViewportHeight() - 1
	if y < viewportTop || y > viewportBottom {
		return 0, false
	}
	for index := 0; index < len(m.providers); index++ {
		rows := m.providerCardRows(m.providers[index].ID)
		if y >= top && y < top+rows {
			return index, true
		}
		top += rows
	}
	return 0, false
}
