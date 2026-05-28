package cmd

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/mdfranz/gcp-ai/internal/gcp"
	"github.com/spf13/cobra"
)

var (
	skuService    string
	skuFilter     string
	skuAll        bool
	skuUsed       bool
	skusOutputFmt string
)

// exact catalog display names — avoid picking up "Vertex AI Search", "Vertex AI Vision", etc.
var defaultAIServices = []string{"Vertex AI", "Gemini API"}

var skusCmd = &cobra.Command{
	Use:   "skus",
	Short: "List active Vertex AI + Gemini SKUs (cross-referenced with Cloud Monitoring)",
	RunE:  runSKUs,
}

func init() {
	skusCmd.Flags().StringVar(&skuService, "service", "", "Service display name substring or resource name")
	skusCmd.Flags().StringVar(&skuFilter, "filter", "", "Filter SKUs by description substring (case-insensitive)")
	skusCmd.Flags().BoolVar(&skuAll, "all", false, "Fetch SKUs across all services (slow)")
	skusCmd.Flags().BoolVar(&skuUsed, "used", true, "Only show SKUs with active usage from Cloud Monitoring (last 720h)")
	skusCmd.Flags().StringVar(&skusOutputFmt, "output", "table", "Output format: json, csv, table")
}

func runSKUs(cmd *cobra.Command, args []string) error {
	switch skusOutputFmt {
	case "json", "csv", "table":
	default:
		return fmt.Errorf("--output must be one of: json, csv, table")
	}

	ctx := context.Background()

	services, err := resolveSKUServices(ctx)
	if err != nil {
		return err
	}

	if skuUsed {
		active, err := fetchActiveMonitoringServices(ctx)
		if err != nil {
			return fmt.Errorf("fetching monitoring data: %w", err)
		}
		if len(active) == 0 {
			fmt.Fprintln(os.Stderr, "No active AI service usage found in the last 720h")
			return nil
		}
		fmt.Fprintf(os.Stderr, "Active services: %s\n", strings.Join(active, ", "))
		services = filterServicesByActive(services, active)
	}

	var allRows []gcp.SkuRow
	for _, svc := range services {
		fmt.Fprintf(os.Stderr, "Fetching SKUs for %s...\n", svc.DisplayName)
		rows, err := gcp.ListSKUs(ctx, svc.ID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping %s: %v\n", svc.DisplayName, err)
			continue
		}
		if skuFilter != "" {
			rows = filterSKUs(rows, skuFilter)
		}
		allRows = append(allRows, rows...)
	}

	fmt.Fprintf(os.Stderr, "Found %d SKU(s)\n", len(allRows))

	switch skusOutputFmt {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(allRows)
	case "csv":
		return renderSKUsCSV(allRows, os.Stdout)
	default:
		renderSKUsTable(allRows, os.Stdout)
	}
	return nil
}

func resolveSKUServices(ctx context.Context) ([]gcp.GCPService, error) {
	allSvcs, err := gcp.ListGCPServices(ctx)
	if err != nil {
		return nil, err
	}

	if skuAll {
		return allSvcs, nil
	}

	patterns := defaultAIServices
	if skuService != "" {
		patterns = []string{skuService}
	}

	var matched []gcp.GCPService
	for _, s := range allSvcs {
		name := strings.ToLower(s.DisplayName)
		for _, p := range patterns {
			lower := strings.ToLower(p)
			// for defaults use exact match; --service uses substring
			exact := skuService == "" && name == lower
			substring := skuService != "" && (s.ID == p || strings.Contains(name, lower))
			if exact || substring {
				matched = append(matched, s)
				break
			}
		}
	}
	if len(matched) == 0 {
		return nil, fmt.Errorf("no service matching %v found", patterns)
	}
	return matched, nil
}

func filterSKUs(rows []gcp.SkuRow, substring string) []gcp.SkuRow {
	lower := strings.ToLower(substring)
	var out []gcp.SkuRow
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Description), lower) {
			out = append(out, r)
		}
	}
	return out
}

func renderSKUsTable(rows []gcp.SkuRow, w io.Writer) {
	if len(rows) == 0 {
		fmt.Fprintln(w, "no SKUs found")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SKU ID\tDESCRIPTION\tFAMILY\tGROUP\tUSAGE TYPE\tUNIT\tPRICE (tier 1)\tREGIONS")
	fmt.Fprintln(tw, "------\t-----------\t------\t-----\t----------\t----\t--------------\t-------")
	for _, r := range rows {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.SkuID,
			r.Description,
			r.ResourceFamily,
			r.ResourceGroup,
			r.UsageType,
			r.UsageUnit,
			formatTier1(r),
			formatRegions(r.Regions),
		)
	}
	tw.Flush()
}

func renderSKUsCSV(rows []gcp.SkuRow, w io.Writer) error {
	cw := csv.NewWriter(w)
	cw.Write([]string{"sku_id", "description", "service", "resource_family", "resource_group", "usage_type", "usage_unit", "tier1_price", "tier1_currency", "regions"})
	for _, r := range rows {
		price, currency := "", ""
		if len(r.Tiers) > 0 {
			t := r.Tiers[0]
			price = fmt.Sprintf("%.10f", t.UnitPrice)
			currency = t.Currency
		}
		cw.Write([]string{
			r.SkuID,
			r.Description,
			r.ServiceName,
			r.ResourceFamily,
			r.ResourceGroup,
			r.UsageType,
			r.UsageUnit,
			price,
			currency,
			strings.Join(r.Regions, "|"),
		})
	}
	cw.Flush()
	return cw.Error()
}

func formatTier1(r gcp.SkuRow) string {
	if len(r.Tiers) == 0 {
		return "-"
	}
	t := r.Tiers[0]
	if t.UnitPrice == 0 {
		// check if there's a paid tier
		if len(r.Tiers) > 1 {
			t = r.Tiers[1]
			return fmt.Sprintf("free then %.6f %s", t.UnitPrice, t.Currency)
		}
		return "free"
	}
	return fmt.Sprintf("%.6f %s", t.UnitPrice, t.Currency)
}

// monitoringToCatalog maps monitoring service hostnames to billing catalog display names.
var monitoringToCatalog = map[string]string{
	"aiplatform.googleapis.com":          "Vertex AI",
	"generativelanguage.googleapis.com":  "Gemini API",
}

func fetchActiveMonitoringServices(ctx context.Context) ([]string, error) {
	projects, err := resolveProjects(ctx, resolvedProject)
	if err != nil {
		return nil, err
	}

	end := time.Now()
	start := end.Add(-720 * time.Hour)
	monitoringServices := []string{"aiplatform.googleapis.com", "generativelanguage.googleapis.com"}

	active := make(map[string]bool)
	for _, proj := range projects {
		rows, err := gcp.FetchUsageMetrics(ctx, proj, start, end, monitoringServices, time.Hour)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: skipping project %s: %v\n", proj, err)
			continue
		}
		for _, r := range rows {
			if r.Value > 0 {
				if catalog, ok := monitoringToCatalog[r.Service]; ok {
					active[catalog] = true
				}
			}
		}
	}

	names := make([]string, 0, len(active))
	for name := range active {
		names = append(names, name)
	}
	return names, nil
}

func filterServicesByActive(services []gcp.GCPService, active []string) []gcp.GCPService {
	activeSet := make(map[string]bool, len(active))
	for _, a := range active {
		activeSet[strings.ToLower(a)] = true
	}
	var out []gcp.GCPService
	for _, s := range services {
		if activeSet[strings.ToLower(s.DisplayName)] {
			out = append(out, s)
		}
	}
	return out
}

func formatRegions(regions []string) string {
	if len(regions) == 0 {
		return "global"
	}
	if len(regions) > 3 {
		return fmt.Sprintf("%s +%d", strings.Join(regions[:3], ","), len(regions)-3)
	}
	return strings.Join(regions, ",")
}
