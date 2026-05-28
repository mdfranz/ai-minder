package gcp

import (
	"context"
	"fmt"

	billing "cloud.google.com/go/billing/apiv1"
	"cloud.google.com/go/billing/apiv1/billingpb"
	budgets "cloud.google.com/go/billing/budgets/apiv1"
	"cloud.google.com/go/billing/budgets/apiv1/budgetspb"
	"google.golang.org/api/iterator"
)

type BillingAccount struct {
	ID          string
	DisplayName string
}

type BudgetThreshold struct {
	Percent float64 `json:"percent"`
	Basis   string  `json:"basis"`
}

type BudgetRow struct {
	BillingAccount  string            `json:"billing_account"`
	Name            string            `json:"name"`
	Currency        string            `json:"currency"`
	Amount          float64           `json:"amount"`
	AmountType      string            `json:"amount_type"`
	Period          string            `json:"period"`
	Credits         string            `json:"credits"`
	Projects        []string          `json:"projects"`
	Services        []string          `json:"services"`
	Thresholds      []BudgetThreshold `json:"thresholds"`
	PubsubTopic     string            `json:"pubsub_topic,omitempty"`
	AlertChannels   []string          `json:"alert_channels,omitempty"`
}

type GCPService struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

type SkuTier struct {
	StartUsage float64 `json:"start_usage"`
	UnitPrice  float64 `json:"unit_price"`
	Currency   string  `json:"currency"`
}

type SkuRow struct {
	SkuID          string    `json:"sku_id"`
	Description    string    `json:"description"`
	ServiceName    string    `json:"service_name"`
	ResourceFamily string    `json:"resource_family"`
	ResourceGroup  string    `json:"resource_group"`
	UsageType      string    `json:"usage_type"`
	Regions        []string  `json:"regions"`
	UsageUnit      string    `json:"usage_unit"`
	Tiers          []SkuTier `json:"tiers"`
}

func ListGCPServices(ctx context.Context) ([]GCPService, error) {
	client, err := billing.NewCloudCatalogClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating catalog client: %w", err)
	}
	defer client.Close()

	var svcs []GCPService
	it := client.ListServices(ctx, &billingpb.ListServicesRequest{})
	for {
		svc, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing services: %w", err)
		}
		svcs = append(svcs, GCPService{ID: svc.Name, DisplayName: svc.DisplayName})
	}
	return svcs, nil
}

func ListSKUs(ctx context.Context, serviceID string) ([]SkuRow, error) {
	client, err := billing.NewCloudCatalogClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating catalog client: %w", err)
	}
	defer client.Close()

	var rows []SkuRow
	it := client.ListSkus(ctx, &billingpb.ListSkusRequest{Parent: serviceID})
	for {
		sku, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing SKUs for %s: %w", serviceID, err)
		}

		row := SkuRow{
			SkuID:       sku.SkuId,
			Description: sku.Description,
			Regions:     sku.ServiceRegions,
		}
		if c := sku.Category; c != nil {
			row.ServiceName = c.ServiceDisplayName
			row.ResourceFamily = c.ResourceFamily
			row.ResourceGroup = c.ResourceGroup
			row.UsageType = c.UsageType
		}
		if len(sku.PricingInfo) > 0 {
			pi := sku.PricingInfo[0]
			if pe := pi.PricingExpression; pe != nil {
				row.UsageUnit = pe.UsageUnit
				for _, t := range pe.TieredRates {
					tier := SkuTier{StartUsage: t.StartUsageAmount}
					if up := t.UnitPrice; up != nil {
						tier.Currency = up.CurrencyCode
						tier.UnitPrice = float64(up.Units) + float64(up.Nanos)/1e9
					}
					row.Tiers = append(row.Tiers, tier)
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func ListBillingAccounts(ctx context.Context) ([]BillingAccount, error) {
	client, err := billing.NewCloudBillingClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating billing client: %w", err)
	}
	defer client.Close()

	var accounts []BillingAccount
	it := client.ListBillingAccounts(ctx, &billingpb.ListBillingAccountsRequest{})
	for {
		acct, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing billing accounts: %w", err)
		}
		if acct.Open {
			accounts = append(accounts, BillingAccount{
				ID:          acct.Name,
				DisplayName: acct.DisplayName,
			})
		}
	}
	return accounts, nil
}

func ListBudgets(ctx context.Context, billingAccountName string) ([]BudgetRow, error) {
	client, err := budgets.NewBudgetClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating budgets client: %w", err)
	}
	defer client.Close()

	var rows []BudgetRow
	it := client.ListBudgets(ctx, &budgetspb.ListBudgetsRequest{
		Parent: billingAccountName,
	})
	for {
		b, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("listing budgets for %s: %w", billingAccountName, err)
		}

		row := BudgetRow{
			BillingAccount: billingAccountName,
			Name:           b.DisplayName,
			Projects:       b.BudgetFilter.GetProjects(),
			Services:       b.BudgetFilter.GetServices(),
		}

		// period
		switch b.BudgetFilter.GetUsagePeriod().(type) {
		case *budgetspb.Filter_CalendarPeriod:
			switch b.BudgetFilter.GetCalendarPeriod() {
			case budgetspb.CalendarPeriod_MONTH:
				row.Period = "month"
			case budgetspb.CalendarPeriod_QUARTER:
				row.Period = "quarter"
			case budgetspb.CalendarPeriod_YEAR:
				row.Period = "year"
			default:
				row.Period = "month"
			}
		case *budgetspb.Filter_CustomPeriod:
			cp := b.BudgetFilter.GetCustomPeriod()
			start := cp.GetStartDate()
			end := cp.GetEndDate()
			if end != nil {
				row.Period = fmt.Sprintf("%04d-%02d-%02d/%04d-%02d-%02d",
					start.Year, start.Month, start.Day,
					end.Year, end.Month, end.Day)
			} else {
				row.Period = fmt.Sprintf("%04d-%02d-%02d/ongoing", start.Year, start.Month, start.Day)
			}
		default:
			row.Period = "month"
		}

		// credits
		switch b.BudgetFilter.GetCreditTypesTreatment() {
		case budgetspb.Filter_INCLUDE_ALL_CREDITS:
			row.Credits = "include-all"
		case budgetspb.Filter_EXCLUDE_ALL_CREDITS:
			row.Credits = "exclude-all"
		case budgetspb.Filter_INCLUDE_SPECIFIED_CREDITS:
			row.Credits = "specified"
		default:
			row.Credits = "include-all"
		}

		// notifications
		if n := b.NotificationsRule; n != nil {
			row.PubsubTopic = n.PubsubTopic
			row.AlertChannels = n.MonitoringNotificationChannels
		}

		switch a := b.Amount.BudgetAmount.(type) {
		case *budgetspb.BudgetAmount_SpecifiedAmount:
			m := a.SpecifiedAmount
			row.Currency = m.CurrencyCode
			row.Amount = float64(m.Units) + float64(m.Nanos)/1e9
			row.AmountType = "specified"
		case *budgetspb.BudgetAmount_LastPeriodAmount:
			row.AmountType = "last_period"
		}

		for _, t := range b.ThresholdRules {
			basis := "current"
			if t.SpendBasis == budgetspb.ThresholdRule_FORECASTED_SPEND {
				basis = "forecast"
			}
			row.Thresholds = append(row.Thresholds, BudgetThreshold{
				Percent: t.ThresholdPercent * 100,
				Basis:   basis,
			})
		}

		rows = append(rows, row)
	}
	return rows, nil
}
