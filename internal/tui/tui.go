// Package tui presents mchost's interactive front end. All CurseForge,
// download, and extraction work lives in the sibling packages; this package
// only orchestrates them and renders.
package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/onfirebyte/mchost/internal/curseforge"
	"github.com/onfirebyte/mchost/internal/download"
	"github.com/onfirebyte/mchost/internal/extract"
)

type stage int

const (
	stageInput stage = iota
	stageListing
	stageSelect
	stageFetching
	stageTarget
	stageSubdir
	stageDownload
	stageExtract
	stageDone
	stageError
)

// Model is the bubbletea model driving the whole flow.
type Model struct {
	program *tea.Program
	client  *curseforge.Client

	stage      stage
	ref        curseforge.Reference
	pendingRef string

	input    textinput.Model
	list     list.Model
	spinner  spinner.Model
	progress progress.Model
	subdir   textinput.Model

	selected curseforge.File
	server   curseforge.File
	dest     string
	zipPath  string

	downloaded    int64
	downloadTotal int64

	width  int
	height int

	err    error
	result string
}

// New builds a Model. When ref is empty the user is prompted for it.
func New(ref string) *Model {
	in := textinput.New()
	in.Placeholder = "https://www.curseforge.com/minecraft/modpacks/<slug>"
	in.CharLimit = 0
	in.Focus()

	sp := spinner.New()
	sp.Spinner = spinner.Dot

	pr := progress.New(progress.WithDefaultGradient())

	sd := textinput.New()
	sd.CharLimit = 0

	l := list.New(nil, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Server packs"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(true)
	l.SetShowHelp(true)

	m := &Model{
		stage:      stageInput,
		pendingRef: strings.TrimSpace(ref),
		input:      in,
		spinner:    sp,
		progress:   pr,
		subdir:     sd,
		list:       l,
	}
	if m.pendingRef != "" {
		m.stage = stageListing
	}
	return m
}

// SetProgram records the running program so background work can push progress.
func (m *Model) SetProgram(p *tea.Program) { m.program = p }

func (m *Model) Init() tea.Cmd {
	m.client = curseforge.NewClient()
	if m.stage == stageListing {
		return tea.Batch(m.spinner.Tick, resolveCmd(m.client, m.pendingRef))
	}
	return textinput.Blink
}

func (m *Model) refString() string {
	if m.ref.Slug != "" {
		return m.ref.Slug
	}
	if m.ref.HasID {
		return fmt.Sprintf("%d", m.ref.ModID)
	}
	return ""
}

// --- messages ---

type resolvedMsg struct {
	ref      curseforge.Reference
	versions []curseforge.File
	err      error
}

type serverPackMsg struct {
	file curseforge.File
	ok   bool
	err  error
}

type progressMsg struct{ written, total int64 }

type downloadDoneMsg struct {
	zipPath string
	err     error
}

type extractDoneMsg struct {
	dest string
	err  error
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && k.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width-4, maxInt(msg.Height-8, 5))
		m.progress.Width = m.contentWidth()
		return m, nil
	case resolvedMsg:
		return m.onResolved(msg)
	case serverPackMsg:
		return m.onServerPack(msg)
	case progressMsg:
		m.downloaded, m.downloadTotal = msg.written, msg.total
		return m, nil
	case downloadDoneMsg:
		return m.onDownloadDone(msg)
	case extractDoneMsg:
		return m.onExtractDone(msg)
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}

	switch m.stage {
	case stageInput:
		return m.updateInput(msg)
	case stageSelect:
		return m.updateSelect(msg)
	case stageTarget:
		return m.updateTarget(msg)
	case stageSubdir:
		return m.updateSubdir(msg)
	case stageDone, stageError:
		if _, ok := msg.(tea.KeyMsg); ok {
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m *Model) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && k.String() == "enter" {
		ref := strings.TrimSpace(m.input.Value())
		if ref == "" {
			return m, nil
		}
		m.stage = stageListing
		return m, tea.Batch(m.spinner.Tick, resolveCmd(m.client, ref))
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) updateSelect(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && m.list.FilterState() != list.Filtering {
		switch k.String() {
		case "enter":
			if it, ok := m.list.SelectedItem().(item); ok {
				m.selected = it.f
				m.stage = stageFetching
				return m, tea.Batch(m.spinner.Tick, fetchServerPackCmd(m.client, m.ref.ModID, it.f.ID))
			}
		case "q":
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m *Model) updateTarget(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "1", "enter":
		return m.startDownload(mustGetwd())
	case "2":
		m.stage = stageSubdir
		m.subdir.Focus()
		return m, textinput.Blink
	case "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) updateSubdir(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && k.String() == "enter" {
		name := strings.TrimSpace(m.subdir.Value())
		if name == "" {
			name = m.subdir.Placeholder
		}
		return m.startDownload(filepath.Join(mustGetwd(), sanitize(name)))
	}
	var cmd tea.Cmd
	m.subdir, cmd = m.subdir.Update(msg)
	return m, cmd
}

func (m *Model) onResolved(msg resolvedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	versions := curseforge.WithServerPack(msg.versions)
	if len(versions) == 0 {
		return m.fail(fmt.Errorf("no files with a server pack were found for this modpack"))
	}
	m.ref = msg.ref
	items := make([]list.Item, len(versions))
	for i, f := range versions {
		items[i] = item{f: f}
	}
	m.list.SetItems(items)
	m.list.ResetSelected()
	m.list.Title = "Server packs — " + m.refString()
	m.stage = stageSelect
	return m, nil
}

func (m *Model) onServerPack(msg serverPackMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	if !msg.ok {
		return m.fail(fmt.Errorf("no server pack file found for %s", m.selected.DisplayName))
	}
	m.server = msg.file
	m.subdir.Placeholder = defaultDirName(m.ref, m.selected, m.server)
	m.stage = stageTarget
	return m, nil
}

func (m *Model) onDownloadDone(msg downloadDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	m.stage = stageExtract
	return m, tea.Batch(m.spinner.Tick, extractCmd(msg.zipPath, m.dest))
}

func (m *Model) onExtractDone(msg extractDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	m.result = msg.dest
	m.stage = stageDone
	return m, nil
}

func (m *Model) startDownload(dest string) (tea.Model, tea.Cmd) {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return m.fail(err)
	}
	m.dest = dest
	m.zipPath = filepath.Join(dest, m.server.FileName)
	m.downloaded = 0
	m.downloadTotal = m.server.FileLength
	m.stage = stageDownload

	urls := curseforge.DownloadURLs(m.ref.ModID, m.server.ID, m.server.FileName)
	return m, downloadCmd(m.program, urls, m.zipPath, m.server.FileLength)
}

func (m *Model) fail(err error) (tea.Model, tea.Cmd) {
	m.err = err
	m.stage = stageError
	return m, nil
}

// --- commands ---

func resolveCmd(c *curseforge.Client, ref string) tea.Cmd {
	return func() tea.Msg {
		ctx := context.Background()
		r, err := c.Resolve(ctx, ref)
		if err != nil {
			return resolvedMsg{err: err}
		}
		files, err := c.Files(ctx, r.ModID)
		if err != nil {
			return resolvedMsg{err: err}
		}
		return resolvedMsg{ref: r, versions: files}
	}
}

func fetchServerPackCmd(c *curseforge.Client, modID, fileID int64) tea.Cmd {
	return func() tea.Msg {
		files, err := c.AdditionalFiles(context.Background(), modID, fileID)
		if err != nil {
			return serverPackMsg{err: err}
		}
		f, ok := curseforge.ServerPack(files)
		return serverPackMsg{file: f, ok: ok}
	}
}

func downloadCmd(p *tea.Program, urls []string, dest string, expect int64) tea.Cmd {
	return func() tea.Msg {
		err := download.Download(context.Background(), urls, dest, expect, func(written, total int64) {
			if p != nil {
				p.Send(progressMsg{written: written, total: total})
			}
		})
		return downloadDoneMsg{zipPath: dest, err: err}
	}
}

func extractCmd(zipPath, dest string) tea.Cmd {
	return func() tea.Msg {
		if err := extract.Validate(zipPath); err != nil {
			return extractDoneMsg{err: err}
		}
		err := extract.Archive(zipPath, dest)
		if err == nil {
			os.Remove(zipPath)
		}
		return extractDoneMsg{dest: dest, err: err}
	}
}

// --- view ---

var (
	headerStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("212"))
	helpStyle    = lipgloss.NewStyle().Faint(true)
	errorStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	successStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("82"))
)

func (m *Model) View() string {
	switch m.stage {
	case stageInput:
		return m.box(
			header("mchost — CurseForge server packs"),
			"Paste a CurseForge modpack URL, slug, or project id:\n\n"+m.input.View(),
			help("enter confirm · ctrl+c quit"),
		)
	case stageListing:
		return m.box(
			header("mchost — CurseForge server packs"),
			m.spinner.View()+" resolving modpack and listing files…",
			"",
		)
	case stageSelect:
		return m.list.View()
	case stageFetching:
		return m.box(
			header(m.list.Title),
			m.spinner.View()+" locating server pack for "+m.selected.DisplayName+"…",
			"",
		)
	case stageTarget:
		body := fmt.Sprintf("Extract %s\n\n  (1) current directory:  %s\n  (2) new subdirectory:   %s",
			m.server.FileName, mustGetwd(), m.subdir.Placeholder)
		return m.box(header(m.list.Title), body, help("1/2 choose · q quit"))
	case stageSubdir:
		return m.box(
			header(m.list.Title),
			"Name the subdirectory:\n\n"+m.subdir.View(),
			help("enter confirm · ctrl+c quit"),
		)
	case stageDownload:
		total := m.downloadTotal
		if total <= 0 {
			total = 1
		}
		ratio := float64(m.downloaded) / float64(total)
		if ratio > 1 {
			ratio = 1
		}
		body := fmt.Sprintf("Downloading %s\n\n%s\n\n%s / %s",
			m.server.FileName, m.progress.ViewAs(ratio), humanSize(m.downloaded), humanSize(total))
		return m.box(header(m.list.Title), body, "")
	case stageExtract:
		return m.box(
			header(m.list.Title),
			m.spinner.View()+" extracting into "+m.dest+"…",
			"",
		)
	case stageDone:
		return m.box(
			header(m.list.Title),
			successStyle.Render("✓ Installed server pack into:\n")+m.result,
			help("press any key to quit"),
		)
	case stageError:
		return m.box(
			header("mchost"),
			errorStyle.Render("✗ "+m.err.Error()),
			help("press any key to quit"),
		)
	}
	return ""
}

func (m *Model) box(parts ...string) string {
	width := m.contentWidth()
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, truncate(p, width))
		}
	}
	return lipgloss.NewStyle().Width(m.boxWidth()).Padding(1, 2).Render(strings.Join(kept, "\n\n"))
}

// frameWidth is the total width the box may occupy, capped for readability.
func (m *Model) frameWidth() int {
	w := m.width
	if w <= 0 {
		w = 80
	}
	if w > 90 {
		w = 90
	}
	return w
}

// contentWidth is the usable text width inside the box.
func (m *Model) contentWidth() int {
	return maxInt(m.frameWidth()-4, 1)
}

// boxWidth is the value to give lipgloss Width: it counts horizontal padding as
// part of the width, so the padding must be added back.
func (m *Model) boxWidth() int {
	return m.contentWidth() + 4
}

// truncate clips every line to width so nothing can wrap mid-render.
func truncate(s string, width int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

func header(s string) string { return headerStyle.Render(s) }
func help(s string) string   { return helpStyle.Render(s) }

// item adapts a CurseForge file to the bubbletea list.
type item struct{ f curseforge.File }

func (i item) Title() string       { return i.f.DisplayName }
func (i item) Description() string { return describe(i.f) }
func (i item) FilterValue() string { return i.f.FileName + " " + i.f.DisplayName }

func describe(f curseforge.File) string {
	return fmt.Sprintf("%s · %s · %s", humanSize(f.FileLength), releaseName(f.ReleaseType), f.DateCreated.Format("2006-01-02"))
}

func releaseName(t int) string {
	switch t {
	case 2:
		return "beta"
	case 3:
		return "alpha"
	default:
		return "release"
	}
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func defaultDirName(ref curseforge.Reference, client, server curseforge.File) string {
	name := ref.Slug
	if name == "" {
		name = fmt.Sprintf("mod-%d", ref.ModID)
	}
	version := lastSegment(client.DisplayName)
	if version == "" {
		version = strings.TrimSuffix(server.FileName, filepath.Ext(server.FileName))
	}
	if version != "" {
		name = name + "-" + version
	}
	return sanitize(name)
}

func lastSegment(s string) string {
	if parts := strings.Split(s, " - "); len(parts) > 1 {
		return strings.TrimSpace(parts[len(parts)-1])
	}
	return ""
}

func sanitize(s string) string {
	s = strings.TrimSpace(s)
	repl := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "-", "?", "-", "\"", "-", "<", "-", ">", "-", "|", "-")
	s = repl.Replace(s)
	s = strings.Join(strings.Fields(s), "-")
	return strings.ToLower(strings.Trim(s, "-"))
}

func mustGetwd() string {
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
