package app

import (
	"fmt"
	"math/rand"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if cmd, handled := m.globalKeyHandler(msg); handled {
		return m, cmd
	}
	if m.loading {
		return m, nil
	}
	if m.editingTags {
		return m.handleTagKey(msg)
	}
	if m.showFilters {
		return m.handleFilterKey(msg)
	}
	return m.handleTableKey(msg)
}

// globalKeyHandler handles the quit keys before the key reaches any view, so
// they also work while videos are loading. Ctrl+C always quits. While the tag or
// filter editor is open, q is left for its text input: quitting there would make
// q impossible to type and throw away the unsaved text.
func (m model) globalKeyHandler(msg tea.KeyMsg) (tea.Cmd, bool) {
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit, true
	case "q":
		if m.editingTags || m.showFilters {
			return nil, false
		}
		return tea.Quit, true
	default:
		return nil, false
	}
}

func (m model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.showFilters = false
		m.statusMessage = "Filter closed"
		return m, nil
	case "enter":
		cmd := m.applyFiltersFromInputs()
		return m, cmd
	case "tab":
		m.inputs.focus = (m.inputs.focus + 1) % len(m.inputs.fields)
	case "shift+tab":
		m.inputs.focus = (m.inputs.focus - 1 + len(m.inputs.fields)) % len(m.inputs.fields)
	}
	m.syncFilterFocus()
	updated, cmd := m.updateFilterInputs(msg)
	m.inputs = updated
	return m, cmd
}

func (m *model) applyFiltersFromInputs() tea.Cmd {
	if err := m.applyFilterInputs(); err != nil {
		m.statusMessage = err.Error()
		return nil
	}
	m.showFilters = false
	m.applyFiltersAndSort()
	m.statusMessage = fmt.Sprintf("Filters applied (%d videos)", len(m.filtered))
	return nil
}

func (m *model) syncFilterFocus() {
	for i := range m.inputs.fields {
		if i == m.inputs.focus {
			m.inputs.fields[i].Focus()
			continue
		}
		m.inputs.fields[i].Blur()
	}
}

func (m model) handleTableKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "/", "f":
		return m.openFilters()
	case "enter":
		return m.playSelection()
	case "n":
		return m.sortAndReport(sortByName)
	case "l":
		return m.sortAndReport(sortByDuration)
	case "a":
		return m.sortAndReport(sortByAge)
	case "c":
		return m.toggleCrop()
	case "t":
		return m.openTagEditor()
	case "H":
		return m.hideHelpBar()
	case "h":
		return m.showHelpBar()
	case "r":
		return m.resetFilterState()
	case "i":
		return m, func() tea.Msg { return reindexVideosMsg{} }
	case "x":
		return m.selectRandomVideo()
	default:
		return m.updateTable(msg)
	}
}

func (m model) openFilters() (tea.Model, tea.Cmd) {
	m.showFilters = true
	m.statusMessage = "Editing filters"
	return m, nil
}

func (m model) playSelection() (tea.Model, tea.Cmd) {
	if len(m.filtered) == 0 {
		return m, nil
	}
	idx := m.table.Cursor()
	if idx < 0 || idx >= len(m.filtered) {
		return m, nil
	}
	video := m.filtered[idx]
	m.statusMessage = fmt.Sprintf("Launching VLC: %s", video.Name)
	return m, playVideoCmd(video.Path, m.activeCrop())
}

func (m model) sortAndReport(field sortField) (tea.Model, tea.Cmd) {
	m.toggleSort(field)
	m.applyFiltersAndSort()
	m.statusMessage = fmt.Sprintf("Sorted %d videos", len(m.filtered))
	return m, nil
}

func (m model) toggleCrop() (tea.Model, tea.Cmd) {
	if m.cropValue == "" {
		m.statusMessage = "No crop value set (start with --crop)"
		return m, nil
	}
	m.cropEnabled = !m.cropEnabled
	if m.cropEnabled {
		m.statusMessage = fmt.Sprintf("Crop enabled (%s)", m.cropValue)
		return m, nil
	}
	m.statusMessage = "Crop disabled"
	return m, nil
}

func (m model) resetFilterState() (tea.Model, tea.Cmd) {
	m.resetFilters()
	m.applyFiltersAndSort()
	m.statusMessage = fmt.Sprintf("Filters cleared (%d videos)", len(m.filtered))
	return m, nil
}

func (m model) selectRandomVideo() (tea.Model, tea.Cmd) {
	if len(m.filtered) == 0 {
		m.statusMessage = "No videos to select from"
		return m, nil
	}
	idx := rand.Intn(len(m.filtered))
	m.table.SetCursor(idx)
	video := m.filtered[idx]
	m.statusMessage = fmt.Sprintf("Randomly selected: %s", video.Name)
	return m, nil
}
