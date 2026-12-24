package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"

	"git.buetow.org/yoga/internal/tags"
)

var (
	enterKey = tea.KeyMsg{Type: tea.KeyEnter}
	tabKey   = tea.KeyMsg{Type: tea.KeyTab}
	clearKey = tea.KeyMsg{Type: tea.KeyCtrlU}
)

// drain runs cmd and all commands that follow from it one by one, handing each
// result to Update. Bubble Tea does the same, but concurrently.
func drain(m model, cmd tea.Cmd) model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, next := range batch {
			m = drain(m, next)
		}
		return m
	}
	next, follow := m.Update(msg)
	return drain(next.(model), follow)
}

func sendKeys(m model, keys ...tea.KeyMsg) model {
	for _, key := range keys {
		m = drain(m, func() tea.Msg { return key })
	}
	return m
}

// startModel opens root the way the program does and returns the model once all
// startup work is done. Static cursors keep typed keys from waiting for a blink.
func startModel(t *testing.T, root string) model {
	t.Helper()
	m, err := newModel(Options{Root: root})
	if err != nil {
		t.Fatalf("newModel: %v", err)
	}
	m.tagInput.Cursor.SetMode(cursor.CursorStatic)
	for i := range m.inputs.fields {
		m.inputs.fields[i].Cursor.SetMode(cursor.CursorStatic)
	}
	wantView(t, m, "Loading videos")
	return drain(m, m.Init())
}

func wantView(t *testing.T, m model, wants ...string) {
	t.Helper()
	view := m.View()
	for _, want := range wants {
		if !strings.Contains(view, want) {
			t.Fatalf("view lacks %q:\n%s", want, view)
		}
	}
}

func wantListed(t *testing.T, m model, want ...string) {
	t.Helper()
	var got []string
	for _, v := range m.filtered {
		got = append(got, v.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("listed %v, want %v", got, want)
	}
}

func saveTags(t *testing.T, path string, values ...string) {
	t.Helper()
	if err := tags.Save(path, values); err != nil {
		t.Fatalf("save tags: %v", err)
	}
}

func TestStartupListsVideosAndRemembersDurations(t *testing.T) {
	root := t.TempDir()
	saveTags(t, writeFile(t, root, "clip.mp4"), "calm")

	fakeTool(t, "ffprobe", "echo 90")
	wantView(t, startModel(t, root), "clip.mp4", "01:30", "calm", "Durations ready (1 videos)")

	// The second start has no working ffprobe and must rely on the cache file.
	fakeTool(t, "ffprobe", "exit 1")
	wantView(t, startModel(t, root), "clip.mp4", "01:30", "calm", "Loaded 1 videos")
}

func TestClearedTagsLeaveTagFilter(t *testing.T) {
	root := t.TempDir()
	evening := writeFile(t, root, "evening.mp4")
	saveTags(t, evening, "calm")
	saveTags(t, writeFile(t, root, "morning.mp4"), "power")

	m := sendKeys(startModel(t, root), keyMsg("/"), tabKey, tabKey, tabKey, keyMsg("calm"), enterKey)
	wantListed(t, m, "evening.mp4")

	m = sendKeys(m, keyMsg("t"), clearKey, enterKey)
	wantListed(t, m)
	wantView(t, m, "Tags cleared")
	if saved, err := tags.Load(evening); err != nil || len(saved) != 0 {
		t.Fatalf("tag file holds %v (error %v), want no tags", saved, err)
	}

	wantView(t, sendKeys(m, keyMsg("t")), "No videos to edit")
	wantListed(t, sendKeys(m, keyMsg("r")), "evening.mp4", "morning.mp4")
}

func TestInvalidFilterKeepsEditorOpen(t *testing.T) {
	tests := []struct{ min, max, want string }{
		{"x", "", "invalid min minutes"},
		{"", "x", "invalid max minutes"},
		{"20", "10", "min minutes cannot exceed max minutes"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			m := sendKeys(loadedModel(t), keyMsg("/"), tabKey, keyMsg(tt.min), tabKey, keyMsg(tt.max), enterKey)
			wantView(t, m, "Filter videos", tt.want)
			wantListed(t, m, "clip.mp4")
		})
	}
}

func TestReindexUpdatesAndAddsVideos(t *testing.T) {
	root := t.TempDir()
	clip := writeFile(t, root, "clip.mp4")
	m := startModel(t, root)
	wantListed(t, m, "clip.mp4")

	saveTags(t, clip, "calm")
	writeFile(t, root, "new.mp4")
	m = sendKeys(m, keyMsg("i"))
	wantListed(t, m, "clip.mp4", "new.mp4")
	if got := m.filtered[0].Tags; !slices.Equal(got, []string{"calm"}) {
		t.Fatalf("clip.mp4 has tags %v after re-indexing, want [calm]", got)
	}
}

func TestTagSaveErrorKeepsOldTags(t *testing.T) {
	root := t.TempDir()
	// A directory in place of the tag file can be neither read nor written.
	if err := os.Mkdir(tags.PathFor(writeFile(t, root, "clip.mp4")), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	m := startModel(t, root)
	wantView(t, m, "tag warning: clip.mp4")

	m = sendKeys(m, keyMsg("t"), keyMsg("calm"), enterKey)
	wantView(t, m, "Tag save error")
	if got := m.filtered[0].Tags; len(got) != 0 {
		t.Fatalf("clip.mp4 has tags %v that were never saved", got)
	}
}

func TestStartupWithMissingRoot(t *testing.T) {
	m := startModel(t, filepath.Join(t.TempDir(), "missing"))
	if m.loading || !errors.Is(m.err, fs.ErrNotExist) {
		t.Fatalf("loading = %v, error = %v; want a finished load with a not-exist error", m.loading, m.err)
	}
}

func TestPlayWithoutVLC(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	wantView(t, sendKeys(loadedModel(t), enterKey), "Failed to launch VLC")
}
