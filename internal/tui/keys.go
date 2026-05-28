package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/mdfranz/gcp-ai/internal/gcp"
)

type keyProjectEntry struct {
	id       string
	status   scanStatus
	count    int
	lastUsed time.Time
	err      error
}

type keyProjectDoneMsg struct {
	id       string
	rows     []gcp.APIKeyRow
	lastUsed time.Time
	err      error
}

type KeysModel struct {
	ctx         context.Context
	entries     []keyProjectEntry
	indexByID   map[string]int
	allRows     []gcp.APIKeyRow
	spinner     spinner.Model
	doneCount   int
	width       int
	showLastUsed bool
}

func NewKeysModel(ctx context.Context, projects []gcp.ProjectInfo, showLastUsed bool) KeysModel {
	entries := make([]keyProjectEntry, len(projects))
	indexByID := make(map[string]int, len(projects))
	for i, p := range projects {
		entries[i] = keyProjectEntry{id: p.ID, status: statusScanning}
		indexByID[p.ID] = i
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))

	return KeysModel{
		ctx:          ctx,
		entries:      entries,
		indexByID:    indexByID,
		spinner:      sp,
		width:        80,
		showLastUsed: showLastUsed,
	}
}

func (m KeysModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	for _, e := range m.entries {
		cmds = append(cmds, fetchKeysCmd(m.ctx, e.id, m.showLastUsed))
	}
	return tea.Batch(cmds...)
}

func (m KeysModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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

	case keyProjectDoneMsg:
		if idx, ok := m.indexByID[msg.id]; ok {
			m.doneCount++
			if msg.err != nil {
				m.entries[idx].status = statusError
				m.entries[idx].err = msg.err
			} else {
				m.entries[idx].status = statusDone
				m.entries[idx].count = len(msg.rows)
				m.entries[idx].lastUsed = msg.lastUsed
				m.allRows = append(m.allRows, msg.rows...)
			}
		}
	}
	return m, nil
}

func (m KeysModel) View() string {
	var sb strings.Builder

	sb.WriteString(styleTitle.Render("GCP API Keys"))
	sb.WriteString("\n\n")

	for _, e := range m.entries {
		switch e.status {
		case statusScanning:
			sb.WriteString(fmt.Sprintf("  %s %s\n", m.spinner.View(), e.id))
		case statusDone:
			meta := fmt.Sprintf("(%d keys)", e.count)
			if !e.lastUsed.IsZero() {
				meta += "  last used: " + e.lastUsed.UTC().Format("2006-01-02 15:04 UTC")
			} else if m.showLastUsed {
				meta += "  last used: no data"
			}
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", styleSuccess.Render("✓"), e.id, styleDim.Render(meta)))
		case statusError:
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", styleError.Render("✗"), e.id, styleError.Render(shortErr(e.err))))
		}
	}

	if m.doneCount == len(m.entries) {
		sb.WriteString("\n")
		if len(m.allRows) == 0 {
			sb.WriteString(styleDim.Render("no API keys found"))
		} else {
			sb.WriteString(styleHeader.Render(fmt.Sprintf("%d key(s) across %d project(s)", len(m.allRows), len(m.entries))))
			sb.WriteString("\n\n")
			sb.WriteString(renderKeysTable(m.allRows, m.showLastUsed))
		}
		sb.WriteString("\n\n")
		sb.WriteString(styleDim.Render("press q or enter to exit"))
	}

	return sb.String()
}

func fetchKeysCmd(ctx context.Context, projectID string, lastUsed bool) tea.Cmd {
	return func() tea.Msg {
		rows, err := gcp.ListAPIKeys(ctx, projectID)
		if err != nil {
			return keyProjectDoneMsg{id: projectID, err: err}
		}
		var t time.Time
		if lastUsed {
			t, _ = gcp.LastProjectAIUsage(ctx, projectID)
			for i := range rows {
				rows[i].ProjectLastUsed = t
			}
		}
		return keyProjectDoneMsg{id: projectID, rows: rows, lastUsed: t}
	}
}

func renderKeysTable(rows []gcp.APIKeyRow, showLastUsed bool) string {
	headers := []string{"PROJECT", "DISPLAY NAME", "UID", "CREATED", "UPDATED", "SERVICES"}
	if showLastUsed {
		headers = append(headers, "PROJECT LAST USED")
	}

	t := table.New().
		Border(lipgloss.NormalBorder()).
		BorderStyle(lipgloss.NewStyle().Foreground(lipgloss.Color("238"))).
		StyleFunc(func(row, col int) lipgloss.Style {
			if row == table.HeaderRow {
				return styleBudgetHeader
			}
			return styleBudgetCell
		}).
		Headers(headers...)

	for _, r := range rows {
		uid := r.UID
		if len(uid) > 8 {
			uid = uid[:8] + "…"
		}
		svcs := styledServices(r.Services)
		row := []string{
			r.Project,
			r.DisplayName,
			styleDim.Render(uid),
			r.CreatedAt.UTC().Format(time.DateOnly),
			r.UpdatedAt.UTC().Format(time.DateOnly),
			svcs,
		}
		if showLastUsed {
			lu := styleDim.Render("-")
			if !r.ProjectLastUsed.IsZero() && r.ProjectLastUsed.After(r.CreatedAt) {
				lu = r.ProjectLastUsed.UTC().Format("2006-01-02")
			}
			row = append(row, lu)
		}
		t.Row(row...)
	}

	return t.Render()
}

func styledServices(svcs []string) string {
	if len(svcs) == 1 && svcs[0] == "unrestricted" {
		return styleYellow.Render("unrestricted")
	}
	return strings.Join(svcs, "\n")
}
