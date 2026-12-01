package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

func newBillingCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "billing",
		Short: "Export what your organization was billed",
	}
	cmd.AddCommand(newBillingFocusCmd(a))
	return cmd
}

var monthPattern = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

func newBillingFocusCmd(a *app) *cobra.Command {
	var month, format, outPath string
	var force bool
	cmd := &cobra.Command{
		Use:   "focus --month YYYY-MM [--format csv|json] [--output FILE]",
		Short: "Export a month's billed charges as FinOps FOCUS rows",
		Long: `Export your organization's billed charges for one calendar month (UTC) as
FinOps FOCUS 1.2 rows, ready to load into any FOCUS-aware cost tool.

A month holds every invoice whose billing period starts in it, plus purchases
paid from credit (such as domain registrations) and refunds made in it. Each
invoice line is one row; credits, adjustments and each invoice's VAT are rows of
their own. Amounts are exactly what was billed, in your billing currency. The
current month holds what has been billed so far, so it is usually empty until
its invoice is issued.

CSV by default (a header row of the FOCUS columns, in specification order);
--format json (or --json) gives the same rows as objects keyed by column.
Written to stdout, or to --output FILE, which is never overwritten without
--force.`,
		Example: `  pantech billing focus --month 2026-11 > pantech-2026-11.csv
  pantech billing focus --month 2026-11 --format json --output focus.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !monthPattern.MatchString(month) {
				return &usageError{fmt.Errorf("--month must be a calendar month as YYYY-MM, like %s", time.Now().UTC().Format("2006-01")), cmd}
			}
			switch {
			case format == "" && a.out.JSON:
				format = "json"
			case format == "":
				format = "csv"
			case format != "csv" && format != "json":
				return &usageError{errors.New("--format must be csv or json"), cmd}
			case format == "csv" && a.out.JSON:
				return &usageError{errors.New("--json gives JSON: leave out --format csv"), cmd}
			}
			if outPath != "" {
				if err := checkTarget(outPath, force); err != nil {
					if errors.Is(err, errFileExists) {
						return fmt.Errorf("%w (pass --force to overwrite)", err)
					}
					return err
				}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			accept := "text/csv"
			if format == "json" {
				accept = "application/json"
			}
			req := api.Request{
				Method: http.MethodGet,
				Path:   "/billing/focus",
				Query:  url.Values{"month": {month}, "format": {format}},
				Header: http.Header{"Accept": {accept}},
			}
			if outPath == "" {
				_, err := c.Download(ctx(cmd), req, a.out.Out)
				return billingError(err)
			}
			tmp, err := os.CreateTemp(filepath.Dir(outPath), "."+filepath.Base(outPath)+".tmp-*")
			if err != nil {
				return fmt.Errorf("creating %s: %w", outPath, err)
			}
			tmpName := tmp.Name()
			n, err := c.Download(ctx(cmd), req, tmp)
			if err != nil {
				_ = tmp.Close()
				_ = os.Remove(tmpName)
				return billingError(err)
			}
			if err := errors.Join(tmp.Chmod(0o600), tmp.Close()); err != nil {
				_ = os.Remove(tmpName)
				return fmt.Errorf("writing %s: %w", outPath, err)
			}
			if err := os.Rename(tmpName, outPath); err != nil {
				_ = os.Remove(tmpName)
				return fmt.Errorf("writing %s: %w", outPath, err)
			}
			switch {
			case a.out.Quiet:
				a.out.Line("%s", outPath)
			case !a.out.JSON:
				a.out.Success("Saved the FOCUS export for %s to %s (%s).", month, outPath, bytesText(n))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&month, "month", "", "the calendar month, YYYY-MM, in UTC; not in the future (required)")
	f.StringVar(&format, "format", "", "csv (default) or json")
	f.StringVarP(&outPath, "output", "o", "", "write to this file instead of stdout")
	f.BoolVar(&force, "force", false, "overwrite --output if it already exists")
	_ = cmd.MarkFlagRequired("month")
	return cmd
}

// billingError adds what to do to the export's errors.
func billingError(err error) error {
	switch {
	case api.IsCode(err, "INVALID_MONTH"):
		return fmt.Errorf("%w\nUse a past or the current month, as YYYY-MM.", err)
	case api.IsCode(err, "BILLING_UNAVAILABLE"):
		return fmt.Errorf("%w\nTry again in a few seconds.", err)
	}
	return err
}
