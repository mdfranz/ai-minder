package tui

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mdfranz/gcp-ai/internal/gcp"
)

type scanStatus int

const (
	statusScanning scanStatus = iota
	statusDone
	statusError
)

type projectEntry struct {
	id     string
	status scanStatus
	count  int
	err    error
}

type projectDoneMsg struct {
	id   string
	rows []gcp.UsageRow
	err  error
}

var (
	styleTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	styleSuccess = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleError   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	styleDim     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	styleHeader  = lipgloss.NewStyle().Bold(true).Underline(true)
)

// UsageModel is the bubbletea model for the ai usage TUI.
type UsageModel struct {
	ctx         context.Context
	entries     []projectEntry
	indexByID   map[string]int
	allRows     []gcp.UsageRow
	spinner     spinner.Model
	start       time.Time
	end         time.Time
	services    []string
	alignPeriod time.Duration
	doneCount   int
	width       int
}

func NewUsageModel(ctx context.Context, projects []string, start, end time.Time, services []string, alignPeriod time.Duration) UsageModel {
	entries := make([]projectEntry, len(projects))
	indexByID := make(map[string]int, len(projects))
	for i, id := range projects {
		entries[i] = projectEntry{id: id, status: statusScanning}
		indexByID[id] = i
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))

	return UsageModel{
		ctx:         ctx,
		entries:     entries,
		indexByID:   indexByID,
		spinner:     sp,
		start:       start,
		end:         end,
		services:    services,
		alignPeriod: alignPeriod,
		width:       80,
	}
}

func (m UsageModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	for _, e := range m.entries {
		cmds = append(cmds, scanCmd(m.ctx, e.id, m.start, m.end, m.services, m.alignPeriod))
	}
	return tea.Batch(cmds...)
}

func (m UsageModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width

	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "enter", " ":
			return m, tea.Quit
		}

	case spinner.TickMsg:
		if m.doneCount < len(m.entries) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}

	case projectDoneMsg:
		if idx, ok := m.indexByID[msg.id]; ok {
			m.doneCount++
			if msg.err != nil {
				m.entries[idx].status = statusError
				m.entries[idx].err = msg.err
			} else {
				m.entries[idx].status = statusDone
				m.entries[idx].count = len(msg.rows)
				m.allRows = append(m.allRows, msg.rows...)
			}
		}
	}
	return m, nil
}

func (m UsageModel) View() string {
	var sb strings.Builder

	hours := int(m.end.Sub(m.start).Hours())
	sb.WriteString(styleTitle.Render(fmt.Sprintf("GCP AI Usage  —  last %dh", hours)))
	sb.WriteString("\n\n")

	for _, e := range m.entries {
		switch e.status {
		case statusScanning:
			sb.WriteString(fmt.Sprintf("  %s %s\n", m.spinner.View(), e.id))
		case statusDone:
			count := styleDim.Render(fmt.Sprintf("(%d metrics)", e.count))
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", styleSuccess.Render("✓"), e.id, count))
		case statusError:
			errMsg := styleError.Render(shortErr(e.err))
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", styleError.Render("✗"), e.id, errMsg))
		}
	}

	if m.doneCount == len(m.entries) {
		sb.WriteString("\n")
		if len(m.allRows) == 0 {
			sb.WriteString(styleDim.Render("no data found for this time range"))
			sb.WriteString("\n")
		} else {
			sb.WriteString(styleHeader.Render(fmt.Sprintf("%d metrics across %d project(s)", len(m.allRows), countProjects(m.allRows))))
			sb.WriteString("\n\n")
			sb.WriteString(renderTable(m.allRows, m.alignPeriod))
		}
		sb.WriteString("\n")
		sb.WriteString(styleDim.Render("press q or enter to exit"))
	}

	return sb.String()
}

func scanCmd(ctx context.Context, projectID string, start, end time.Time, services []string, alignPeriod time.Duration) tea.Cmd {
	return func() tea.Msg {
		rows, err := gcp.FetchUsageMetrics(ctx, projectID, start, end, services, alignPeriod)
		return projectDoneMsg{id: projectID, rows: rows, err: err}
	}
}

func renderTable(rows []gcp.UsageRow, alignPeriod time.Duration) string {
	var buf bytes.Buffer
	gcp.RenderTable(rows, alignPeriod, &buf)
	return buf.String()
}

func countProjects(rows []gcp.UsageRow) int {
	seen := make(map[string]struct{})
	for _, r := range rows {
		seen[r.Project] = struct{}{}
	}
	return len(seen)
}

func shortErr(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	// Trim verbose gRPC prefix for display
	if i := strings.Index(msg, "desc = "); i >= 0 {
		msg = msg[i+7:]
	}
	if len(msg) > 60 {
		msg = msg[:57] + "..."
	}
	return msg
}
