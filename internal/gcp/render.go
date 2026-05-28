package gcp

import (
	"encoding/csv"
	"fmt"
	"io"
	"text/tabwriter"
	"time"
)

func RenderTable(rows []UsageRow, alignPeriod time.Duration, w io.Writer) {
	if len(rows) == 0 {
		fmt.Fprintln(w, "no data found for this time range")
		return
	}

	daily := alignPeriod >= 24*time.Hour
	periodSecs := alignPeriod.Seconds()

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if daily {
		fmt.Fprintln(tw, "PROJECT\tSERVICE\tQUOTA METRIC\tLOCATION\tREQ/DAY (EST)\tDATE")
		fmt.Fprintln(tw, "-------\t-------\t------------\t--------\t-------------\t----")
	} else {
		fmt.Fprintln(tw, "PROJECT\tSERVICE\tQUOTA METRIC\tLOCATION\tVALUE (req/s)\tTIMESTAMP")
		fmt.Fprintln(tw, "-------\t-------\t------------\t--------\t-------------\t---------")
	}

	for _, row := range rows {
		ts := row.Timestamp.Format(time.RFC3339)
		val := fmt.Sprintf("%.4f", row.Value)
		if daily {
			ts = row.Timestamp.UTC().Format("2006-01-02")
			val = fmt.Sprintf("%.0f", row.Value*periodSecs)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			row.Project,
			row.Service,
			row.QuotaMetric,
			row.Location,
			val,
			ts,
		)
	}
	tw.Flush()
}

func RenderCSV(rows []UsageRow, alignPeriod time.Duration, w io.Writer) error {
	daily := alignPeriod >= 24*time.Hour
	periodSecs := alignPeriod.Seconds()

	cw := csv.NewWriter(w)
	if daily {
		cw.Write([]string{"project", "service", "quota_metric", "location", "req_per_day", "date"})
	} else {
		cw.Write([]string{"project", "service", "quota_metric", "location", "value_req_per_s", "timestamp"})
	}

	for _, row := range rows {
		ts := row.Timestamp.Format(time.RFC3339)
		val := fmt.Sprintf("%.4f", row.Value)
		if daily {
			ts = row.Timestamp.UTC().Format("2006-01-02")
			val = fmt.Sprintf("%.0f", row.Value*periodSecs)
		}
		cw.Write([]string{row.Project, row.Service, row.QuotaMetric, row.Location, val, ts})
	}

	cw.Flush()
	return cw.Error()
}
