package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mdfranz/gcp-ai/internal/gcp"
)

type browseState int

const (
	stateMenu browseState = iota
	stateActive
)

var (
	styleMenuTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205")).MarginBottom(1)
	styleMenuItem    = lipgloss.NewStyle().PaddingLeft(2)
	styleMenuCursor  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	styleSelected    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("81"))
	styleInstruction = lipgloss.NewStyle().Foreground(lipgloss.Color("244")).MarginTop(1)
	styleMenuBorder  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("240")).Padding(1, 4).MarginTop(1)
)

type BrowseModel struct {
	ctx       context.Context
	state     browseState
	cursor    int
	choices   []string
	subModel  tea.Model
	projects  []string
	accounts  []gcp.BillingAccount
	projInfos []gcp.ProjectInfo
	width     int
	height    int
}

func NewBrowseModel(ctx context.Context, projects []string, accounts []gcp.BillingAccount, projInfos []gcp.ProjectInfo) BrowseModel {
	return BrowseModel{
		ctx:       ctx,
		state:     stateMenu,
		cursor:    0,
		choices:   []string{"AI Usage Metrics", "GCP API Keys", "Billing Budgets"},
		projects:  projects,
		accounts:  accounts,
		projInfos: projInfos,
		width:     80,
	}
}

func (m BrowseModel) Init() tea.Cmd {
	return nil
}

func (m BrowseModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.subModel != nil {
			var cmd tea.Cmd
			m.subModel, cmd = m.subModel.Update(msg)
			return m, cmd
		}
		return m, nil
	}

	if m.state == stateMenu {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "up", "k":
				if m.cursor > 0 {
					m.cursor--
				}
			case "down", "j":
				if m.cursor < len(m.choices)-1 {
					m.cursor++
				}
			case "enter":
				m.state = stateActive
				var cmd tea.Cmd
				switch m.cursor {
				case 0: // AI Usage Metrics
					end := time.Now()
					start := end.Add(-24 * time.Hour)
					services := []string{"aiplatform.googleapis.com", "generativelanguage.googleapis.com"}
					alignPeriod := time.Hour
					usageModel := NewUsageModel(m.ctx, m.projects, start, end, services, alignPeriod)
					m.subModel = usageModel
					cmd = usageModel.Init()
				case 1: // GCP API Keys
					keysModel := NewKeysModel(m.ctx, m.projInfos, false)
					m.subModel = keysModel
					cmd = keysModel.Init()
				case 2: // Billing Budgets
					budgetsModel := NewBudgetsModel(m.ctx, m.accounts)
					m.subModel = budgetsModel
					cmd = budgetsModel.Init()
				}
				// Forward WindowSizeMsg to subModel if we have dimensions
				if m.subModel != nil {
					m.subModel, _ = m.subModel.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
				}
				return m, cmd
			}
		}
		return m, nil
	}

	// We are in stateActive. Intercept escape, backspace, or 'b' to go back.
	if msg, ok := msg.(tea.KeyMsg); ok {
		switch msg.String() {
		case "esc", "backspace", "b":
			m.state = stateMenu
			m.subModel = nil
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		}
	}

	// Delegate remaining events to the sub-model
	var cmd tea.Cmd
	m.subModel, cmd = m.subModel.Update(msg)
	return m, cmd
}

func (m BrowseModel) View() string {
	if m.state == stateMenu {
		var content strings.Builder
		content.WriteString(styleMenuTitle.Render("GCP AI Inspector  —  Browser Menu"))
		content.WriteString("\nSelect a tool to browse available data:\n\n")

		for i, choice := range m.choices {
			cursor := "  "
			if m.cursor == i {
				cursor = styleMenuCursor.Render("➤ ")
				content.WriteString(fmt.Sprintf("%s%s\n", cursor, styleSelected.Render(choice)))
			} else {
				content.WriteString(fmt.Sprintf("%s%s\n", cursor, styleMenuItem.Render(choice)))
			}
		}

		content.WriteString(styleInstruction.Render("j/k or ↑/↓ to navigate  •  enter to select  •  q to quit"))

		return styleMenuBorder.Render(content.String()) + "\n"
	}

	// In stateActive, render subModel view with a helper footer
	subView := m.subModel.View()
	footer := styleInstruction.Render("\n[esc / b: Back to Menu  •  ctrl+c: Quit]")
	return subView + footer
}
