package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/mdfranz/gcp-ai/internal/tui"
	"github.com/spf13/cobra"
)

var (
	keysLastUsed  bool
	keysOutputFmt string
)

var keysCmd = &cobra.Command{
	Use:   "keys",
	Short: "Commands for GCP API keys",
}

var keysListCmd = &cobra.Command{
	Use:   "list",
	Short: "List API keys across projects",
	RunE:  runKeysList,
}

func init() {
	keysListCmd.Flags().BoolVar(&keysLastUsed, "last-used", false, "Query Cloud Logging for most recent AI service call per project (requires logging API enabled)")
	keysListCmd.Flags().StringVar(&keysOutputFmt, "output", "", "Output format: json, csv, table (default: tui)")
	keysCmd.AddCommand(keysListCmd)
	rootCmd.AddCommand(keysCmd)
}

func runKeysList(cmd *cobra.Command, args []string) error {
	switch keysOutputFmt {
	case "", "tui":
	case "json", "csv", "table":
	default:
		return fmt.Errorf("--output must be one of: json, csv, table")
	}

	ctx := context.Background()

	projectInfos, err := resolveProjectInfos(ctx, resolvedProject)
	if err != nil {
		return err
	}

	switch keysOutputFmt {
	case "", "tui":
		m := tui.NewKeysModel(ctx, projectInfos, keysLastUsed)
		p := tea.NewProgram(m)
		if _, err := p.Run(); err != nil {
			return fmt.Errorf("tui error: %w", err)
		}
		return nil
	}

	// Optionally fetch last-used timestamps per project from Cloud Logging
	lastUsed := make(map[string]time.Time)
	if keysLastUsed {
		fmt.Fprintln(os.Stderr, "Querying Cloud Logging for last AI service usage per project...")
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, p := range projectInfos {
			wg.Add(1)
			go func(p gcp.ProjectInfo) {
				defer wg.Done()
				t, err := gcp.LastProjectAIUsage(ctx, p.ID)
				if err != nil {
					fmt.Fprintf(os.Stderr, "  %s: error: %v\n", p.ID, err)
					return
				}
				mu.Lock()
				lastUsed[p.ID] = t
				mu.Unlock()
			}(p)
		}
		wg.Wait()
	}

	var allRows []gcp.APIKeyRow
	for _, p := range projectInfos {
		rows, err := gcp.ListAPIKeys(ctx, p.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping project %s: %v\n", p.ID, err)
			continue
		}
		for i := range rows {
			rows[i].ProjectNumber = p.Number
			rows[i].ProjectLastUsed = lastUsed[p.ID]
		}
		allRows = append(allRows, rows...)
	}

	switch keysOutputFmt {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(allRows)
	default:
		renderAPIKeys(allRows, keysLastUsed, os.Stdout)
	}
	return nil
}

// resolveProjectInfos returns full ProjectInfo (including number).
// If an explicit project ID is given, Number will be empty.
func resolveProjectInfos(ctx context.Context, explicit string) ([]gcp.ProjectInfo, error) {
	if explicit != "" {
		return []gcp.ProjectInfo{{ID: explicit}}, nil
	}
	if !forceScan && len(globalCfg.Projects) > 0 {
		var infos []gcp.ProjectInfo
		for _, id := range globalCfg.Projects {
			infos = append(infos, gcp.ProjectInfo{ID: id})
		}
		return infos, nil
	}
	fmt.Fprintln(os.Stderr, "No project specified — discovering accessible projects...")
	infos, err := gcp.ListAccessibleProjects(ctx)
	if err != nil {
		return nil, fmt.Errorf("discovering projects: %w", err)
	}
	if len(infos) == 0 {
		return nil, fmt.Errorf("no accessible GCP projects found")
	}
	fmt.Fprintf(os.Stderr, "Found %d project(s)\n", len(infos))
	return infos, nil
}

func renderAPIKeys(rows []gcp.APIKeyRow, showLastUsed bool, w *os.File) {
	if len(rows) == 0 {
		fmt.Fprintln(w, "no API keys found")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	header := "PROJECT\tPROJECT NUMBER\tDISPLAY NAME\tUID\tCREATED\tUPDATED\tSERVICES"
	divider := "-------\t--------------\t------------\t---\t-------\t-------\t--------"
	if showLastUsed {
		header += "\tLAST USED (project)"
		divider += "\t-------------------"
	}
	fmt.Fprintln(tw, header)
	fmt.Fprintln(tw, divider)

	for _, r := range rows {
		line := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s",
			r.Project,
			r.ProjectNumber,
			r.DisplayName,
			r.UID[:8]+"...",
			r.CreatedAt.UTC().Format(time.DateOnly),
			r.UpdatedAt.UTC().Format(time.DateOnly),
			strings.Join(r.Services, "; "),
		)
		if showLastUsed {
			lu := "-"
			if !r.ProjectLastUsed.IsZero() && r.ProjectLastUsed.After(r.CreatedAt) {
				lu = r.ProjectLastUsed.UTC().Format(time.RFC3339)
			}
			line += "\t" + lu
		}
		fmt.Fprintln(tw, line)
	}
	tw.Flush()
}
