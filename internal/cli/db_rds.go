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
	var deletionProtection, autoMinor, autoscale, tempLogins, auditLogging bool
	var tags []string
	var maintDay string
	var maintHour, backupHour, backupRetention, maxStorage, autoPause int
	var pitr, publicAccess bool
	var evictionPolicy string
	cmd := &cobra.Command{
		Use:   "update <database>",
		Short: "Update a database's name, tags, backups, point-in-time recovery, maintenance window, storage autoscaling, audit log, auto-pause or public access",
		Long: `Update a database's settings. Only the flags you pass change.

Automated backups are taken daily at --backup-hour (UTC) and kept for
--backup-retention days; 0 turns them off. Backups up to the database's own
storage size are free; beyond that they are billed per GB-month.

With --pitr the transaction log is kept too, so "pantech db create
--restore-from <database> --restore-time <time>" can copy the database as it
was at any second in its restore window ("pantech db get" shows it). It needs
backups: --backup-retention of 1 or more. The log is billed with the backups.

With --auto-minor-upgrade, engine updates are applied in the weekly
maintenance window (--maintenance-day, --maintenance-hour, UTC).

With --storage-autoscale, storage grows by 10 GB or 10%, whichever is more,
when less than 10% is free, up to --max-storage-gb (default: the most the
plan allows). The extra storage is billed at the storage rate.

With --temporary-logins, "pantech db iam-token" can make 15-minute logins
for the database.

With --audit-logging the server keeps an audit log, read with "pantech db logs
--type audit". The last 1 GB or so is kept. On PostgreSQL a change
takes effect at the next reboot; on MySQL every statement is recorded, which
slows a busy database.

With --auto-pause-minutes the database is paused after that many minutes with
no connections, 15 to 10080; 0 turns it off. It is billed for storage only and
starts again by itself when someone connects, which takes a few seconds; "pantech
db start" starts it at once. Not for a read replica or a database with a standby.

With --public-access a database in a VPC subnet is also reachable from the
internet, at its own public hostname ("pantech db get" shows it after about a
minute), from the addresses in its access rules ("pantech db access-rules"). The
public address is billed by the hour while it is held, also while the database
is stopped. --public-access=false gives it back.

--eviction-policy (Valkey only) changes what happens when memory is full:
noeviction refuses writes and keeps every key (queues), allkeys-lru removes the
least recently used keys (caches). It is applied to the running server within
about 10 minutes, with no restart and no keys lost.`,
		Example: `  pantech db update app --backup-retention 7 --backup-hour 2
  pantech db update app --backup-retention 7 --pitr
  pantech db update app --auto-minor-upgrade --maintenance-day sun --maintenance-hour 3
  pantech db update app --storage-autoscale --max-storage-gb 200
  pantech db update app --audit-logging --auto-pause-minutes 60
  pantech db update app --public-access
  pantech db update cache --eviction-policy allkeys-lru`,
		Args: cobra.ExactArgs(1),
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
			fl := cmd.Flags()
			if fl.Changed("maintenance-day") {
				d, err := parseWeekday(maintDay)
				if err != nil {
					return &usageError{err, cmd}
				}
				body["maintenance_window_day"] = d
			}
			if fl.Changed("maintenance-hour") {
				body["maintenance_window_hour_utc"] = maintHour
			}
			if fl.Changed("auto-minor-upgrade") {
				body["auto_minor_version_upgrade"] = autoMinor
			}
			if fl.Changed("backup-hour") {
				body["backup_window_hour_utc"] = backupHour
			}
			if fl.Changed("backup-retention") {
				body["backup_retention_days"] = backupRetention
			}
			if fl.Changed("pitr") {
				body["pitr_enabled"] = pitr
			}
			if fl.Changed("storage-autoscale") {
				body["storage_autoscaling_enabled"] = autoscale
			}
			if fl.Changed("max-storage-gb") {
				body["max_storage_gb"] = maxStorage
			}
			if fl.Changed("temporary-logins") {
				body["iam_auth_enabled"] = tempLogins
			}
			if fl.Changed("audit-logging") {
				body["audit_logging_enabled"] = auditLogging
			}
			if fl.Changed("auto-pause-minutes") {
				body["auto_pause_minutes"] = autoPause
			}
			if fl.Changed("public-access") {
				if publicAccess {
					if err := a.confirm(fmt.Sprintf("Make %s reachable from the internet? Its public address is billed by the hour while it is held, also while the database is stopped.", args[0])); err != nil {
						return err
					}
				}
				body["publicly_accessible"] = publicAccess
			}
			if fl.Changed("eviction-policy") {
				if err := checkEvictionPolicy(evictionPolicy); err != nil {
					return &usageError{err, cmd}
				}
				body["eviction_policy"] = evictionPolicy
			}
			if len(body) == 0 {
				return &usageError{fmt.Errorf("pass at least one setting to change (see --help)"), cmd}
			}
			var updated api.Database
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: "/databases/" + id, Body: body}, &updated)
			if err != nil {
				return withHint(api.AsFlags(err, map[string]string{"eviction_policy": "--eviction-policy"}), dbEngineHints)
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
	f.IntVar(&backupRetention, "backup-retention", 0, "days to keep automated daily backups, 0-35 (0 turns them off)")
	f.IntVar(&backupHour, "backup-hour", 0, "hour the daily backup is taken, 0-23 UTC")
	f.BoolVar(&pitr, "pitr", false, "keep the transaction log for point-in-time copies (needs backups); --pitr=false deletes it")
	f.BoolVar(&autoMinor, "auto-minor-upgrade", false, "apply engine updates automatically in the maintenance window")
	f.StringVar(&maintDay, "maintenance-day", "", "day of the weekly maintenance window (sun..sat)")
	f.IntVar(&maintHour, "maintenance-hour", 0, "hour the maintenance window starts, 0-23 UTC")
	f.BoolVar(&autoscale, "storage-autoscale", false, "grow storage automatically when nearly full")
	f.IntVar(&maxStorage, "max-storage-gb", 0, "most storage autoscaling grows to, in GB")
	f.BoolVar(&auditLogging, "audit-logging", false, "keep an audit log on the server (pantech db logs --type audit)")
	f.IntVar(&autoPause, "auto-pause-minutes", 0, "pause the database after this many minutes with no connections, 15-10080; 0 turns it off")
	f.BoolVar(&publicAccess, "public-access", false, "reach the database from the internet, from its access rules (VPC databases; the public address is billed)")
	f.BoolVar(&tempLogins, "temporary-logins", false, "allow 15-minute logins from \"pantech db iam-token\"")
	f.StringVar(&evictionPolicy, "eviction-policy", "", "valkey only: noeviction (queues), allkeys-lru (caches), volatile-lru, allkeys-lfu, volatile-lfu or volatile-ttl")
	completeFlag(cmd, "eviction-policy", evictionPolicies...)
	return cmd
}

// parseWeekday reads sun..sat (or sunday..saturday, or 0-6) as 0-6.
func parseWeekday(s string) (int, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if len(v) == 1 && v[0] >= '0' && v[0] <= '6' {
		return int(v[0] - '0'), nil
	}
	for i, d := range []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"} {
		if len(v) >= 3 && strings.HasPrefix(v, d) {
			return i, nil
		}
	}
	return 0, fmt.Errorf("--maintenance-day %q: use sun, mon, tue, wed, thu, fri or sat", s)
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
