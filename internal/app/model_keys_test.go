package app

import (
	"path/filepath"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"
)

// loadedModel returns a model listing one untagged video. Its inputs get static
// cursors: a blinking one answers every typed key with a command that blocks,
// and press has to run the commands to recognise a quit.
func loadedModel(t *testing.T) model {
	t.Helper()
	root := t.TempDir()
	m, err := newModel(Options{Root: root})
	if err != nil {
		t.Fatalf("newModel: %v", err)
	}
	m.tagInput.Cursor.SetMode(cursor.CursorStatic)
	for i := range m.inputs.fields {
		m.inputs.fields[i].Cursor.SetMode(cursor.CursorStatic)
	}
	videos := []video{{Name: "clip.mp4", Path: filepath.Join(root, "clip.mp4")}}
	next, _ := m.Update(videosLoadedMsg{videos: videos})
	return next.(model)
}

// press sends one key through Update, as Bubble Tea does, and reports whether
// the model asked to quit.
func press(m model, key tea.KeyMsg) (model, bool) {
	next, cmd := m.Update(key)
	if cmd == nil {
		return next.(model), false
	}
	_, quit := cmd().(tea.QuitMsg)
	return next.(model), quit
}

func TestEditorsTakeQAsText(t *testing.T) {
	tests := []struct {
		name, open, text string
		value            func(model) string
	}{
		{"filter", "/", "quick", func(m model) string { return m.inputs.fields[0].Value() }},
		{"tag editor", "t", "quiet", func(m model) string { return m.tagInput.Value() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, _ := press(loadedModel(t), keyMsg(tt.open))
			for _, r := range tt.text {
				var quit bool
				if m, quit = press(m, keyMsg(string(r))); quit {
					t.Fatalf("typing %q quit Yoga", r)
				}
			}
			if got := tt.value(m); got != tt.text {
				t.Fatalf("editor holds %q, want %q", got, tt.text)
			}
		})
	}
}

// TestQuitKeysStillQuit pins what must survive q becoming text in the editors:
// only the last key of each sequence quits.
func TestQuitKeysStillQuit(t *testing.T) {
	q, esc, ctrlC := keyMsg("q"), tea.KeyMsg{Type: tea.KeyEsc}, tea.KeyMsg{Type: tea.KeyCtrlC}
	tests := []struct {
		name    string
		loading bool
		keys    []tea.KeyMsg
	}{
		{"q in table", false, []tea.KeyMsg{q}},
		{"q while loading", true, []tea.KeyMsg{q}},
		{"q after closing filter", false, []tea.KeyMsg{keyMsg("/"), esc, q}},
		{"q after closing tag editor", false, []tea.KeyMsg{keyMsg("t"), esc, q}},
		{"ctrl+c in table", false, []tea.KeyMsg{ctrlC}},
		{"ctrl+c while loading", true, []tea.KeyMsg{ctrlC}},
		{"ctrl+c in filter", false, []tea.KeyMsg{keyMsg("/"), ctrlC}},
		{"ctrl+c in tag editor", false, []tea.KeyMsg{keyMsg("t"), ctrlC}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, quit := loadedModel(t), false
			m.loading = tt.loading
			for i, key := range tt.keys {
				m, quit = press(m, key)
				if want := i == len(tt.keys)-1; quit != want {
					t.Fatalf("after key %d (%q): quit = %v, want %v", i, key, quit, want)
				}
			}
		})
	}
}
