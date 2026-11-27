// Package tui presents mchost's interactive front end. All CurseForge,
// download, and extraction work lives in the sibling packages; this package
// only orchestrates them and renders.
//
// The program renders inline, like a typical installer: completed steps are
// printed permanently above, and only the active prompt is redrawn in place.
package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/progress"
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
	stageResolving
	stageSelect
	stageFetching
	stageTarget
	stageSubdir
	stageDownload
	stageExtracting
)

// Model is the bubbletea model driving the whole flow.
type Model struct {
	program *tea.Program
	client  *curseforge.Client

	stage      stage
	ref        curseforge.Reference
	pendingRef string

	input    textinput.Model
	subdir   textinput.Model
	progress progress.Model

	all        []curseforge.File
	filtered   []curseforge.File
	filter     string
	cursor     int
	offset     int
	totalFiles int

	selected     curseforge.File
	server       curseforge.File
	targetCursor int
	dest         string
	zipPath      string

	downloaded    int64
	downloadTotal int64
	downloadStart time.Time

	width  int
	height int

	err error
}

// New builds a Model. When ref is empty the user is prompted for it.
func New(ref string) *Model {
	in := textinput.New()
	in.Placeholder = "https://www.curseforge.com/minecraft/modpacks/<slug>"
	in.CharLimit = 0
	in.Prompt = "> "
	in.Focus()

	sd := textinput.New()
	sd.CharLimit = 0
	sd.Prompt = "> "

	m := &Model{
		stage:      stageInput,
		pendingRef: strings.TrimSpace(ref),
		input:      in,
		subdir:     sd,
		progress:   progress.New(progress.WithDefaultGradient()),
	}
	if m.pendingRef != "" {
		m.stage = stageResolving
	}
	return m
}

// SetProgram records the running program so background work can push progress.
func (m *Model) SetProgram(p *tea.Program) { m.program = p }

// Err reports the error that ended the run, if any.
func (m *Model) Err() error { return m.err }

func (m *Model) Init() tea.Cmd {
	m.client = curseforge.NewClient()
	if m.stage == stageResolving {
		return tea.Batch(tea.Println(status("Resolving "+m.pendingRef+"…")), resolveCmd(m.client, m.pendingRef))
	}
	return textinput.Blink
}

// --- messages ---

type resolvedMsg struct {
	ref   curseforge.Reference
	files []curseforge.File
	err   error
}

type serverPackMsg struct {
	file curseforge.File
	ok   bool
	err  error
}

type progressMsg struct{ written, total int64 }

type downloadDoneMsg struct {
	zipPath string
	elapsed time.Duration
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
		m.input.Width = maxInt(m.contentWidth()-4, 10)
		m.subdir.Width = maxInt(m.contentWidth()-4, 10)
		if m.stage == stageDownload {
			m.resizeProgress()
		}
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
	}
	return m, nil
}

func (m *Model) updateInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok && k.String() == "enter" {
		ref := strings.TrimSpace(m.input.Value())
		if ref == "" {
			return m, nil
		}
		m.stage = stageResolving
		return m, tea.Batch(tea.Println(status("Resolving "+ref+"…")), resolveCmd(m.client, ref))
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m *Model) updateSelect(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.Type {
	case tea.KeyUp, tea.KeyCtrlP:
		m.moveCursor(-1)
	case tea.KeyDown, tea.KeyCtrlN:
		m.moveCursor(1)
	case tea.KeyEnter:
		if len(m.filtered) == 0 {
			return m, nil
		}
		f := m.filtered[m.cursor]
		m.selected = f
		m.stage = stageFetching
		return m, tea.Batch(
			tea.Println(status("Looking up the server pack for "+f.DisplayName+"…")),
			fetchServerPackCmd(m.client, m.ref.ModID, f.ID),
		)
	case tea.KeyEsc:
		if m.filter != "" {
			m.filter = ""
			m.cursor, m.offset = 0, 0
			m.refilter()
			return m, nil
		}
		return m, tea.Quit
	case tea.KeyBackspace:
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
			m.cursor, m.offset = 0, 0
			m.refilter()
		}
	case tea.KeySpace:
		m.filter += " "
		m.refilter()
	case tea.KeyRunes:
		m.filter += string(k.Runes)
		m.refilter()
	}
	return m, nil
}

func (m *Model) updateTarget(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "up", "k":
		m.targetCursor = 0
	case "down", "j":
		m.targetCursor = 1
	case "1":
		return m.startDownload(mustGetwd())
	case "2":
		m.stage = stageSubdir
		m.subdir.Focus()
		return m, textinput.Blink
	case "enter":
		if m.targetCursor == 0 {
			return m.startDownload(mustGetwd())
		}
		m.stage = stageSubdir
		m.subdir.Focus()
		return m, textinput.Blink
	case "esc", "q":
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) updateSubdir(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "enter":
			name := strings.TrimSpace(m.subdir.Value())
			if name == "" {
				name = m.subdir.Placeholder
			}
			return m.startDownload(filepath.Join(mustGetwd(), sanitize(name)))
		case "esc":
			m.stage = stageTarget
			m.subdir.Blur()
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.subdir, cmd = m.subdir.Update(msg)
	return m, cmd
}

func (m *Model) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor > len(m.filtered)-1 {
		m.cursor = len(m.filtered) - 1
	}
	m.ensureCursorVisible()
}

func (m *Model) ensureCursorVisible() {
	vis := m.visibleItems()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+vis {
		m.offset = m.cursor - vis + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *Model) refilter() {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	m.filtered = m.filtered[:0]
	for _, f := range m.all {
		if q == "" || strings.Contains(strings.ToLower(f.FileName+" "+f.DisplayName), q) {
			m.filtered = append(m.filtered, f)
		}
	}
	if m.cursor > len(m.filtered)-1 {
		m.cursor = maxInt(len(m.filtered)-1, 0)
	}
	m.ensureCursorVisible()
}

func (m *Model) onResolved(msg resolvedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	versions := curseforge.WithServerPack(msg.files)
	if len(versions) == 0 {
		return m.fail(fmt.Errorf("no files with a server pack were found for this modpack"))
	}
	m.ref = msg.ref
	m.all = versions
	m.totalFiles = len(msg.files)
	m.filter, m.cursor, m.offset = "", 0, 0
	m.refilter()
	m.stage = stageSelect
	return m, tea.Println(success(fmt.Sprintf("Found %d of %d versions with a server pack.", len(versions), m.totalFiles)))
}

func (m *Model) onServerPack(msg serverPackMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	if !msg.ok {
		return m.fail(fmt.Errorf("no server pack file found for %s", m.selected.DisplayName))
	}
	m.server = msg.file
	m.targetCursor = 0
	m.subdir.Placeholder = defaultDirName(m.ref, m.selected, m.server)
	m.stage = stageTarget
	return m, tea.Println(success(fmt.Sprintf("Server pack: %s (%s)", m.server.FileName, humanSize(m.server.FileLength))))
}

func (m *Model) onDownloadDone(msg downloadDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	m.stage = stageExtracting
	return m, tea.Batch(
		tea.Println(success(fmt.Sprintf("Downloaded %s in %s.", humanSize(m.server.FileLength), msg.elapsed.Round(time.Second)))),
		extractCmd(msg.zipPath, m.dest),
	)
}

func (m *Model) onExtractDone(msg extractDoneMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(msg.err)
	}
	return m, tea.Sequence(tea.Println(success("Installed into "+msg.dest)), tea.Quit)
}

func (m *Model) startDownload(dest string) (tea.Model, tea.Cmd) {
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return m.fail(err)
	}
	m.dest = dest
	m.zipPath = filepath.Join(dest, m.server.FileName)
	m.downloaded = 0
	m.downloadTotal = m.server.FileLength
	m.downloadStart = time.Now()
	m.stage = stageDownload
	m.resizeProgress()

	urls := curseforge.DownloadURLs(m.ref.ModID, m.server.ID, m.server.FileName)
	return m, tea.Batch(
		tea.Println(status("Downloading "+m.server.FileName+"…")),
		downloadCmd(m.program, urls, m.zipPath, m.server.FileLength, m.downloadStart),
	)
}

func (m *Model) fail(err error) (tea.Model, tea.Cmd) {
	m.err = err
	return m, tea.Sequence(tea.Println(errorLine(err.Error())), tea.Quit)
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
		return resolvedMsg{ref: r, files: files}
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

func downloadCmd(p *tea.Program, urls []string, dest string, expect int64, start time.Time) tea.Cmd {
	return func() tea.Msg {
		err := download.Download(context.Background(), urls, dest, expect, func(written, total int64) {
			if p != nil {
				p.Send(progressMsg{written: written, total: total})
			}
		})
		return downloadDoneMsg{zipPath: dest, elapsed: time.Since(start), err: err}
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
	titleStyle = lipgloss.NewStyle().Bold(true)
	dimStyle   = lipgloss.NewStyle().Faint(true)
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("196")).Bold(true)
	pickStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("212")).Bold(true)
)

func status(s string) string    { return dimStyle.Render("• " + s) }
func success(s string) string   { return okStyle.Render("✓ " + s) }
func errorLine(s string) string { return errStyle.Render("✗ " + s) }
func hint(s string) string      { return dimStyle.Render(s) }

func (m *Model) View() string {
	return truncate(m.view(), m.contentWidth())
}

func (m *Model) view() string {
	switch m.stage {
	case stageInput:
		return strings.Join([]string{
			titleStyle.Render("mchost — CurseForge server packs"),
			"",
			"Paste a modpack URL, slug, or project id:",
			m.input.View(),
			"",
			hint("enter to resolve · ctrl+c to quit"),
		}, "\n")
	case stageSelect:
		return m.selectView()
	case stageTarget:
		return m.targetView()
	case stageSubdir:
		return strings.Join([]string{
			"Extract to a new subdirectory:",
			m.subdir.View(),
			"",
			hint("enter to confirm · esc to go back"),
		}, "\n")
	case stageDownload:
		return m.downloadView()
	}
	return ""
}

func (m *Model) selectView() string {
	var b strings.Builder
	b.WriteString("filter: ")
	b.WriteString(m.filter)
	b.WriteString(pickStyle.Render("▌"))
	b.WriteString("\n")
	b.WriteString(hint("type to filter · ↑/↓ select · enter confirm · esc clears filter"))
	b.WriteString("\n\n")

	if len(m.filtered) == 0 {
		b.WriteString(dimStyle.Render("  no matching versions"))
		b.WriteString("\n")
	} else {
		width := m.contentWidth()
		vis := m.visibleItems()
		end := m.offset + vis
		if end > len(m.filtered) {
			end = len(m.filtered)
		}
		for i := m.offset; i < end; i++ {
			row := m.rowLine(m.filtered[i], i == m.cursor, width)
			b.WriteString(row)
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(hint(fmt.Sprintf("  %d of %d", len(m.filtered), len(m.all))))
	return b.String()
}

func (m *Model) rowLine(f curseforge.File, selected bool, width int) string {
	prefix := "  "
	if selected {
		prefix = "> "
	}
	meta := fmt.Sprintf("%10s  %s", humanSize(f.FileLength), f.DateCreated.Format("2006-01-02"))
	nameWidth := maxInt(width-ansi.StringWidth(prefix)-ansi.StringWidth(meta)-2, 8)
	name := truncate(f.DisplayName, nameWidth)
	line := prefix + padRight(name, nameWidth) + "  " + meta
	line = truncate(line, width)
	if selected {
		return pickStyle.Render(line)
	}
	return line
}

func (m *Model) targetView() string {
	options := []string{
		"(1) current directory:  " + mustGetwd(),
		"(2) new subdirectory:   " + m.subdir.Placeholder,
	}
	var b strings.Builder
	b.WriteString("Extract " + m.server.FileName + " to:\n\n")
	for i, opt := range options {
		line := "  " + truncate(opt, m.contentWidth()-2)
		if i == m.targetCursor {
			line = pickStyle.Render("> " + truncate(opt, m.contentWidth()-2))
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(hint("↑/↓ select · enter confirm · esc quit"))
	return b.String()
}

func (m *Model) downloadView() string {
	ratio := 0.0
	if m.downloadTotal > 0 {
		ratio = float64(m.downloaded) / float64(m.downloadTotal)
	}
	if ratio > 1 {
		ratio = 1
	}
	return m.progress.ViewAs(ratio) + sizeSuffix(m.downloaded, m.downloadTotal)
}

func (m *Model) resizeProgress() {
	suffix := sizeSuffix(0, m.downloadTotal)
	m.progress.Width = maxInt(m.contentWidth()-ansi.StringWidth(suffix), 10)
}

// sizeSuffix renders "  220.7 MB / 497.4 MB" with a stable width, so the bar
// does not jitter as the downloaded size grows.
func sizeSuffix(done, total int64) string {
	t := humanSize(total)
	d := humanSize(done)
	if pad := ansi.StringWidth(t) - ansi.StringWidth(d); pad > 0 {
		d = strings.Repeat(" ", pad) + d
	}
	return "  " + d + " / " + t
}

// contentWidth is the usable text width, capped for readability.
func (m *Model) contentWidth() int {
	w := m.width
	if w <= 0 {
		w = 80
	}
	if w > 90 {
		w = 90
	}
	return maxInt(w, 20)
}

// visibleItems is how many list rows fit on screen.
func (m *Model) visibleItems() int {
	h := m.height
	if h <= 0 {
		h = 24
	}
	v := h - 8
	if v < 5 {
		v = 5
	}
	if v > 15 {
		v = 15
	}
	return v
}

// truncate clips every line to width so nothing can wrap mid-render.
func truncate(s string, width int) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}
	return strings.Join(lines, "\n")
}

func padRight(s string, w int) string {
	if n := ansi.StringWidth(s); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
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
	s = dashRun.ReplaceAllString(s, "-")
	return strings.ToLower(strings.Trim(s, "-"))
}

var dashRun = regexp.MustCompile(`-+`)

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
