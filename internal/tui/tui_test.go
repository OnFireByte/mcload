package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/onfirebyte/mchost/internal/curseforge"
)

// TestViewsFitWidth guards against the frame and progress bar wrapping onto a
// new line: every rendered line must stay within the terminal width.
func TestViewsFitWidth(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100, 160} {
		for _, tc := range []struct {
			name  string
			setup func(*Model)
		}{
			{"input", func(m *Model) { m.stage = stageInput }},
			{"listing", func(m *Model) { m.stage = stageListing }},
			{"fetching", func(m *Model) { m.stage = stageFetching }},
			{"target", func(m *Model) { m.stage = stageTarget }},
			{"subdir", func(m *Model) { m.stage = stageSubdir }},
			{"download", func(m *Model) { m.stage = stageDownload }},
			{"extract", func(m *Model) { m.stage = stageExtract }},
			{"done", func(m *Model) {
				m.stage = stageDone
				m.result = `C:\Users\someone\a-very-long-path\that\keeps\going\and\going\society-sunlit-valley-4.2.2a`
			}},
			{"error", func(m *Model) {
				m.stage = stageError
				m.err = errLong
			}},
		} {
			m := New("society-sunlit-valley")
			m.width, m.height = width, 30
			m.list.SetSize(width-4, 20)
			m.progress.Width = m.contentWidth()
			m.server = curseforge.File{
				FileName:   "SERVER-PACK-Society-Sunlit-Valley-With-An-Extremely-Long-Name-4.2.2a.zip",
				FileLength: 521587025,
			}
			m.selected = curseforge.File{DisplayName: "Society - Sunlit Valley - 4.2.2"}
			m.downloaded, m.downloadTotal = 123456789, 521587025
			m.subdir.Placeholder = "society-sunlit-valley-4.2.2"
			tc.setup(m)

			for _, line := range strings.Split(m.View(), "\n") {
				if got := ansi.StringWidth(line); got > width {
					t.Errorf("width=%d stage=%s: line %q is %d wide", width, tc.name, line, got)
				}
			}
		}
	}
}

func TestContentWidthNeverExceedsFrame(t *testing.T) {
	for _, width := range []int{0, 20, 40, 90, 120, 400} {
		m := New("x")
		m.width = width
		if got, frame := m.boxWidth(), m.frameWidth(); got > frame {
			t.Errorf("width=%d: box width %d exceeds frame %d", width, got, frame)
		}
	}
}

// TestProgressBarOnOneLine ensures the bar's percentage is not pushed onto a
// separate line by the surrounding frame.
func TestProgressBarOnOneLine(t *testing.T) {
	for _, width := range []int{40, 60, 80, 100, 160} {
		m := New("x")
		m.width, m.height = width, 30
		m.stage = stageDownload
		m.progress.Width = m.contentWidth()
		m.server = curseforge.File{FileName: "SERVER-PACK-x.zip", FileLength: 1000}
		m.downloaded, m.downloadTotal = 500, 1000

		var barLines []string
		for _, line := range strings.Split(m.View(), "\n") {
			if strings.Contains(line, "█") || strings.Contains(line, "░") {
				barLines = append(barLines, line)
			}
		}
		if len(barLines) != 1 {
			t.Fatalf("width=%d: expected 1 bar line, got %d", width, len(barLines))
		}
		if !strings.Contains(barLines[0], "%") {
			t.Errorf("width=%d: percentage is not on the bar line: %q", width, barLines[0])
		}
	}
}

func TestProgressBarFitsContent(t *testing.T) {
	m := New("x")
	m.width = 100
	m.progress.Width = m.contentWidth()
	if got := ansi.StringWidth(m.progress.ViewAs(0.42)); got > m.contentWidth() {
		t.Fatalf("progress bar is %d wide, content is %d", got, m.contentWidth())
	}
}

var errLong = &longError{}

type longError struct{}

func (*longError) Error() string {
	return "no server pack file found for Society - Sunlit Valley - 4.2.2 with additional context that is very long"
}
