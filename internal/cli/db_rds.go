package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

func newDBCACertCmd(a *app) *cobra.Command {
	var outFile string
	cmd := &cobra.Command{
		Use:   "ca-certificate",
		Short: "Download the managed database root CA certificate (PEM)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var resp struct {
				CertificatePEM string `json:"certificate_pem"`
			}
			raw, err := api.Get(ctx(cmd), c, "/database-ca-certificate", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if outFile != "" {
				if err := os.WriteFile(outFile, []byte(resp.CertificatePEM), 0o644); err != nil {
					return err
				}
				a.out.Success("Wrote CA certificate to %s", outFile)
				return nil
			}
			a.out.Line("%s", strings.TrimRight(resp.CertificatePEM, "\n"))
			return nil
		},
	}
	cmd.Flags().StringVar(&outFile, "out", "", "write PEM certificate to this file instead of stdout")
	return cmd
}

func newDBUpdateCmd(a *app) *cobra.Command {
	var name string
	var deletionProtection bool
	var tags []string
	cmd := &cobra.Command{
		Use:   "update <database>",
		Short: "Update a database's name, deletion protection or tags",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			body := map[string]any{}
			if cmd.Flags().Changed("name") {
				body["name"] = name
			}
			if cmd.Flags().Changed("deletion-protection") {
				body["deletion_protection"] = deletionProtection
			}
			if cmd.Flags().Changed("tag") {
				m := make(map[string]string, len(tags))
				for _, kv := range tags {
					k, v, ok := strings.Cut(kv, "=")
					if !ok || strings.TrimSpace(k) == "" {
						return &usageError{fmt.Errorf("tag %q must be key=value", kv), cmd}
					}
					m[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
				body["tags"] = m
			}
			if len(body) == 0 {
				return &usageError{fmt.Errorf("pass at least one of --name, --deletion-protection or --tag"), cmd}
			}
			var updated api.Database
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: "/databases/" + id, Body: body}, &updated)
			if err != nil {
				return err
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", updated.ID)
			default:
				a.out.Success("Updated %s.", a.out.Bold(updated.Name))
				a.out.Print(dbDetail(a.out, &updated))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "new display name")
	f.BoolVar(&deletionProtection, "deletion-protection", false, "enable or disable server-side deletion protection")
	f.StringArrayVar(&tags, "tag", nil, "key=value tag (repeatable; replaces all tags)")
	return cmd
}

func newDBResizeCmd(a *app) *cobra.Command {
	var plan string
	var noWait bool
	cmd := &cobra.Command{
		Use:   "resize <database>",
		Short: "Vertically resize a database to another compute plan",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Resize database %s to plan %s? The server will restart briefly.", args[0], plan)); err != nil {
				return err
			}
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/resize",
				Body:   map[string]any{"plan_slug": plan},
			}, noWait, verb{"Resizing", "Resized"}, args[0])
		},
	}
	cmd.Flags().StringVar(&plan, "plan", "", "target plan slug (required)")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return once the resize is accepted")
	_ = cmd.MarkFlagRequired("plan")
	return cmd
}

func newDBMetricsCmd(a *app) *cobra.Command {
	var interval string
	cmd := &cobra.Command{
		Use:   "metrics <database>",
		Short: "Show database utilization and data-disk usage metrics",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			q := url.Values{"interval": {interval}}
			var resp struct {
				Interval             string  `json:"interval"`
				Available            bool    `json:"available"`
				DiskTotalBytes       *int64  `json:"disk_total_bytes"`
				DiskUsedBytes        *int64  `json:"disk_used_bytes"`
				DiskAvailBytes       *int64  `json:"disk_avail_bytes"`
				DiskUsedPercent      *int    `json:"disk_used_percent"`
				DiskMetricsUpdatedAt *string `json:"disk_metrics_updated_at"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/metrics?"+q.Encode(), &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if resp.DiskTotalBytes != nil && resp.DiskUsedPercent != nil {
				a.out.Line("Disk usage: %d%% (%d / %d bytes)", *resp.DiskUsedPercent, *resp.DiskUsedBytes, *resp.DiskTotalBytes)
			} else {
				a.out.Line("Disk usage: not yet reported")
			}
			a.out.Line("Series interval: %s (available=%v)", resp.Interval, resp.Available)
			return nil
		},
	}
	cmd.Flags().StringVar(&interval, "interval", "24h", "time window: 1h, 24h, 7d or 30d")
	return cmd
}
