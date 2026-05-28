package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
	"github.com/mdfranz/gcp-ai/internal/gcp"
)

var (
	styleBudgetHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Padding(0, 1)
	styleBudgetCell   = lipgloss.NewStyle().Padding(0, 1)
	styleGreen        = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	styleYellow       = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	styleRed          = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
)

type accountEntry struct {
	id     string
	name   string
	status scanStatus
	count  int
	err    error
}

type accountDoneMsg struct {
	id   string
	rows []gcp.BudgetRow
	err  error
}

type BudgetsModel struct {
	ctx       context.Context
	entries   []accountEntry
	indexByID map[string]int
	allRows   []gcp.BudgetRow
	spinner   spinner.Model
	doneCount int
	width     int
}

func NewBudgetsModel(ctx context.Context, accounts []gcp.BillingAccount) BudgetsModel {
	entries := make([]accountEntry, len(accounts))
	indexByID := make(map[string]int, len(accounts))
	for i, a := range accounts {
		entries[i] = accountEntry{id: a.ID, name: a.DisplayName, status: statusScanning}
		indexByID[a.ID] = i
	}

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))

	return BudgetsModel{
		ctx:       ctx,
		entries:   entries,
		indexByID: indexByID,
		spinner:   sp,
		width:     80,
	}
}

func (m BudgetsModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	for _, e := range m.entries {
		cmds = append(cmds, fetchBudgetsCmd(m.ctx, e.id))
	}
	return tea.Batch(cmds...)
}

func (m BudgetsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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

	case accountDoneMsg:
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

func (m BudgetsModel) View() string {
	var sb strings.Builder

	sb.WriteString(styleTitle.Render("GCP Billing Budgets"))
	sb.WriteString("\n\n")

	for _, e := range m.entries {
		label := e.name
		if label == "" {
			label = e.id
		}
		switch e.status {
		case statusScanning:
			sb.WriteString(fmt.Sprintf("  %s %s\n", m.spinner.View(), label))
		case statusDone:
			count := styleDim.Render(fmt.Sprintf("(%d budgets)", e.count))
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", styleSuccess.Render("✓"), label, count))
		case statusError:
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n", styleError.Render("✗"), label, styleError.Render(shortErr(e.err))))
		}
	}

	if m.doneCount == len(m.entries) {
		sb.WriteString("\n")
		if len(m.allRows) == 0 {
			sb.WriteString(styleDim.Render("no budgets found"))
		} else {
			sb.WriteString(styleHeader.Render(fmt.Sprintf("%d budget(s)", len(m.allRows))))
			sb.WriteString("\n\n")
			sb.WriteString(renderBudgetTable(m.allRows))
		}
		sb.WriteString("\n\n")
		sb.WriteString(styleDim.Render("press q or enter to exit"))
	}

	return sb.String()
}

func fetchBudgetsCmd(ctx context.Context, accountID string) tea.Cmd {
	return func() tea.Msg {
		rows, err := gcp.ListBudgets(ctx, accountID)
		return accountDoneMsg{id: accountID, rows: rows, err: err}
	}
}

func renderBudgetTable(rows []gcp.BudgetRow) string {
	headers := []string{"NAME", "AMOUNT", "PERIOD", "CREDITS", "PROJECTS", "THRESHOLDS", "NOTIFICATIONS"}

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
		t.Row(
			r.Name,
			styledAmount(r),
			r.Period,
			styledCredits(r.Credits),
			budgetProjectsShort(r),
			styledThresholds(r),
			styledNotify(r),
		)
	}

	return t.Render()
}

func styledAmount(r gcp.BudgetRow) string {
	switch r.AmountType {
	case "specified":
		return styleGreen.Render(fmt.Sprintf("%s %.2f", r.Currency, r.Amount))
	case "last_period":
		return styleDim.Render("(last period)")
	}
	return "-"
}

func styledCredits(c string) string {
	switch c {
	case "exclude-all":
		return styleYellow.Render(c)
	case "specified":
		return styleYellow.Render(c)
	}
	return styleDim.Render(c)
}

func styledThresholds(r gcp.BudgetRow) string {
	var parts []string
	for _, t := range r.Thresholds {
		label := fmt.Sprintf("%.0f%%", t.Percent)
		if t.Basis == "forecast" {
			parts = append(parts, styleYellow.Render(label+"~"))
		} else {
			parts = append(parts, label)
		}
	}
	return strings.Join(parts, " ")
}

func styledNotify(r gcp.BudgetRow) string {
	var parts []string
	if r.PubsubTopic != "" {
		parts = append(parts, styleGreen.Render("pubsub"))
	}
	if len(r.AlertChannels) > 0 {
		parts = append(parts, styleGreen.Render(fmt.Sprintf("%d channel(s)", len(r.AlertChannels))))
	}
	if len(parts) == 0 {
		return styleDim.Render("email-only")
	}
	return strings.Join(parts, "+")
}

func budgetProjectsShort(r gcp.BudgetRow) string {
	if len(r.Projects) == 0 {
		return styleDim.Render("all")
	}
	return strings.Join(r.Projects, ", ")
}
