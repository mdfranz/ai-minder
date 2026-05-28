package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/spf13/cobra"
)

var keysAuditLimit int32

var keysAuditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Show raw auth fields from recent AI service audit logs to probe per-key tracking",
	RunE:  runKeysAudit,
}

func init() {
	keysAuditCmd.Flags().Int32Var(&keysAuditLimit, "limit", 20, "Number of recent log entries to fetch per project")
	keysCmd.AddCommand(keysAuditCmd)
}

// --- bubbletea model ---

type auditScanStatus int

const (
	auditScanning auditScanStatus = iota
	auditDone
	auditErr
)

type auditProjectEntry struct {
	id     string
	status auditScanStatus
	count  int
	err    error
}

type auditDoneMsg struct {
	id      string
	entries []gcp.AuditAuthEntry
	err     error
}

type auditModel struct {
	ctx       context.Context
	entries   []auditProjectEntry
	byID      map[string]int
	allData   []gcp.AuditAuthEntry
	spinner   spinner.Model
	doneCount int
	limit     int32
}

func newAuditModel(ctx context.Context, projects []gcp.ProjectInfo, limit int32) auditModel {
	entries := make([]auditProjectEntry, len(projects))
	byID := make(map[string]int, len(projects))
	for i, p := range projects {
		entries[i] = auditProjectEntry{id: p.ID, status: auditScanning}
		byID[p.ID] = i
	}
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("220"))
	return auditModel{ctx: ctx, entries: entries, byID: byID, spinner: sp, limit: limit}
}

func (m auditModel) Init() tea.Cmd {
	cmds := []tea.Cmd{m.spinner.Tick}
	for _, e := range m.entries {
		cmds = append(cmds, auditFetchCmd(m.ctx, e.id, m.limit))
	}
	return tea.Batch(cmds...)
}

func (m auditModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
	case spinner.TickMsg:
		if m.doneCount < len(m.entries) {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
	case auditDoneMsg:
		if idx, ok := m.byID[msg.id]; ok {
			m.doneCount++
			if msg.err != nil {
				m.entries[idx].status = auditErr
				m.entries[idx].err = msg.err
			} else {
				m.entries[idx].status = auditDone
				m.entries[idx].count = len(msg.entries)
				m.allData = append(m.allData, msg.entries...)
			}
		}
		if m.doneCount == len(m.entries) {
			return m, tea.Quit
		}
	}
	return m, nil
}

var (
	auditStyleTitle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	auditStyleSuccess = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	auditStyleError   = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	auditStyleDim     = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
)

func (m auditModel) View() string {
	var sb strings.Builder
	sb.WriteString(auditStyleTitle.Render("GCP Audit Auth Probe") + "\n\n")
	for _, e := range m.entries {
		switch e.status {
		case auditScanning:
			sb.WriteString(fmt.Sprintf("  %s %s\n", m.spinner.View(), e.id))
		case auditDone:
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n",
				auditStyleSuccess.Render("✓"), e.id,
				auditStyleDim.Render(fmt.Sprintf("(%d entries)", e.count))))
		case auditErr:
			msg := e.err.Error()
			if len(msg) > 60 {
				msg = msg[:57] + "..."
			}
			sb.WriteString(fmt.Sprintf("  %s  %s  %s\n",
				auditStyleError.Render("✗"), e.id, auditStyleError.Render(msg)))
		}
	}
	return sb.String()
}

func auditFetchCmd(ctx context.Context, projectID string, limit int32) tea.Cmd {
	return func() tea.Msg {
		entries, err := gcp.FetchAuditAuthInfo(ctx, projectID, limit)
		return auditDoneMsg{id: projectID, entries: entries, err: err}
	}
}

// --- command ---

func runKeysAudit(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	projectInfos, err := resolveProjectInfos(ctx, resolvedProject)
	if err != nil {
		return err
	}

	m := newAuditModel(ctx, projectInfos, keysAuditLimit)
	p := tea.NewProgram(m)
	result, err := p.Run()
	if err != nil {
		return fmt.Errorf("tui error: %w", err)
	}

	final := result.(auditModel)
	if len(final.allData) == 0 {
		fmt.Fprintln(os.Stderr, "\nNo audit log entries found — Data Access audit logs may not be enabled.")
		return nil
	}

	fmt.Println()

	if jsonOutput {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(final.allData)
	}

	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "TIMESTAMP\tPROJECT\tSERVICE\tMETHOD\tPRINCIPAL\tSUBJECT\tCALLER IP\tTHIRD PARTY")
	fmt.Fprintln(tw, "---------\t-------\t-------\t------\t---------\t-------\t---------\t-----------")
	for _, e := range final.allData {
		tp := "-"
		if len(e.ThirdParty) > 0 {
			tp = fmt.Sprintf("%v", e.ThirdParty)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			e.Timestamp.UTC().Format("2006-01-02 15:04:05"),
			e.Project,
			e.Service,
			e.Method,
			e.PrincipalEmail,
			e.PrincipalSubject,
			e.CallerIP,
			tp,
		)
	}
	tw.Flush()
	return nil
}
