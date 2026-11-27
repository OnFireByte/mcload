package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/onfirebyte/mchost/internal/curseforge"
)

func sampleFiles() []curseforge.File {
	return []curseforge.File{
		{ID: 1, DisplayName: "Society - Sunlit Valley - 4.2.2", FileName: "Society-Sunlit-Valley-4.2.2.zip", FileLength: 48212189, DateCreated: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)},
		{ID: 2, DisplayName: "Society - Sunlit Valley - 4.2.1", FileName: "Society-Sunlit-Valley-4.2.1.zip", FileLength: 48140579, DateCreated: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)},
		{ID: 3, DisplayName: "Society - Sunlit Valley - 4.2.0", FileName: "Society-Sunlit-Valley-4.2.0.zip", FileLength: 48134037, DateCreated: time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)},
	}
}

func selectModel(width int) *Model {
	m := New("society-sunlit-valley")
	m.width, m.height = width, 30
	m.stage = stageSelect
	m.all = sampleFiles()
	m.refilter()
	return m
}

// TestViewsFitWidth guards against any line wrapping onto a new line.
func TestViewsFitWidth(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100, 160} {
		builders := map[string]func() *Model{
			"input": func() *Model {
				m := New("")
				m.width, m.height = width, 30
				m.input.Width = m.contentWidth() - 4
				m.input.SetValue("https://www.curseforge.com/minecraft/modpacks/society-sunlit-valley")
				return m
			},
			"select": func() *Model {
				m := selectModel(width)
				m.filter = "4.2"
				m.refilter()
				return m
			},
			"select-empty": func() *Model {
				m := selectModel(width)
				m.filter = "zzzz-no-match"
				m.refilter()
				return m
			},
			"target": func() *Model {
				m := selectModel(width)
				m.stage = stageTarget
				m.server = curseforge.File{FileName: "SERVER-PACK-Society-Sunlit-Valley-With-A-Very-Long-Name-4.2.2a.zip", FileLength: 521587025}
				m.subdir.Placeholder = "society-sunlit-valley-4.2.2"
				return m
			},
			"subdir": func() *Model {
				m := selectModel(width)
				m.stage = stageSubdir
				m.subdir.Placeholder = "society-sunlit-valley-4.2.2"
				return m
			},
			"download": func() *Model {
				m := selectModel(width)
				m.stage = stageDownload
				m.server = curseforge.File{FileName: "SERVER-PACK-x.zip", FileLength: 521587025}
				m.downloaded, m.downloadTotal = 231456789, 521587025
				m.resizeProgress()
				return m
			},
		}
		for name, build := range builders {
			for _, line := range strings.Split(build().View(), "\n") {
				if got := ansi.StringWidth(line); got > width {
					t.Errorf("width=%d stage=%s: line %q is %d wide", width, name, line, got)
				}
			}
		}
	}
}

// TestProgressShowsPercentAndSizeOnOneLine covers the reported bug where the
// percentage and the byte totals drifted onto separate lines.
func TestProgressShowsPercentAndSizeOnOneLine(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100, 160} {
		m := selectModel(width)
		m.stage = stageDownload
		m.server = curseforge.File{FileName: "SERVER-PACK-x.zip", FileLength: 521587025}
		m.downloaded, m.downloadTotal = 231456789, 521587025
		m.resizeProgress()

		view := m.View()
		if strings.Contains(view, "\n") {
			t.Fatalf("width=%d: download view has multiple lines: %q", width, view)
		}
		if !strings.Contains(view, "%") {
			t.Errorf("width=%d: missing percentage: %q", width, view)
		}
		if !strings.Contains(view, "/") {
			t.Errorf("width=%d: missing size total: %q", width, view)
		}
	}
}

func TestSizeSuffixWidthIsStable(t *testing.T) {
	total := int64(521587025)
	want := ansi.StringWidth(sizeSuffix(0, total))
	for _, done := range []int64{1, 1024, 5 << 20, 123456789, total} {
		if got := ansi.StringWidth(sizeSuffix(done, total)); got != want {
			t.Errorf("sizeSuffix(%d) width = %d, want %d", done, got, want)
		}
	}
}

func TestSelectRowsShowDateOnly(t *testing.T) {
	m := selectModel(80)
	m.filter = "4.2"
	m.refilter()
	view := m.View()
	if strings.Contains(view, "MB") {
		t.Errorf("version rows should not show a size before selection:\n%s", view)
	}
	if !strings.Contains(view, "2026-11-24") {
		t.Errorf("version rows should show the release date:\n%s", view)
	}
}

func TestTypingFiltersWithoutSlash(t *testing.T) {
	m := selectModel(80)
	if len(m.filtered) != 3 {
		t.Fatalf("expected 3 items, got %d", len(m.filtered))
	}

	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("4.2.1")})
	if len(m.filtered) != 1 {
		t.Fatalf("typing should filter to 1 item, got %d", len(m.filtered))
	}
	if m.filtered[0].ID != 2 {
		t.Fatalf("wrong item filtered: %+v", m.filtered[0])
	}
}

func TestArrowsMoveSelection(t *testing.T) {
	m := selectModel(80)
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.cursor != 1 {
		t.Fatalf("down: cursor = %d, want 1", m.cursor)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Fatalf("up: cursor = %d, want 0", m.cursor)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.cursor != 0 {
		t.Fatalf("up at top: cursor = %d, want 0", m.cursor)
	}
}

func TestEscClearsFilterBeforeQuitting(t *testing.T) {
	m := selectModel(80)
	m.filter = "4.2.1"
	m.refilter()
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.filter != "" || len(m.filtered) != 3 {
		t.Fatalf("esc should clear filter, filter=%q items=%d", m.filter, len(m.filtered))
	}
}

func TestEnterSelectsFilteredItem(t *testing.T) {
	m := selectModel(80)
	m.filter = "4.2.1"
	m.refilter()
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a command on selection")
	}
	if updated.(*Model).selected.ID != 2 {
		t.Fatalf("selected %+v, want id 2", updated.(*Model).selected)
	}
}

func TestTargetArrowSelectsSubdirectory(t *testing.T) {
	m := selectModel(80)
	m.stage = stageTarget
	m.subdir.Placeholder = "society-sunlit-valley-4.2.2"

	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.targetCursor != 1 {
		t.Fatalf("targetCursor = %d, want 1", m.targetCursor)
	}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if updated.(*Model).stage != stageSubdir {
		t.Fatalf("stage = %v, want stageSubdir", updated.(*Model).stage)
	}
}

func TestContentWidthIsSane(t *testing.T) {
	for _, width := range []int{0, 20, 90, 200} {
		m := New("x")
		m.width = width
		if got := m.contentWidth(); got < 20 || got > 90 {
			t.Errorf("width=%d: contentWidth = %d", width, got)
		}
	}
}

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"Society: Sunlit/Valley": "society-sunlit-valley",
		"  My Pack  ":            "my-pack",
	}
	for in, want := range cases {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}
