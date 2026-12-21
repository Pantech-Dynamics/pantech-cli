package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

func newDBParamGroupsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "param-groups",
		Short: "Manage reusable database parameter groups",
	}
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List parameter groups",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var resp struct {
				Groups []struct {
					ID      string `json:"id"`
					Name    string `json:"name"`
					Engine  string `json:"engine"`
					Version string `json:"version"`
				} `json:"parameter_groups"`
			}
			raw, err := api.Get(ctx(cmd), c, "/database-parameter-groups", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Groups) == 0 {
				a.out.Line("No parameter groups.")
				return nil
			}
			for _, g := range resp.Groups {
				a.out.Line("%s  %-20s  %s %s", g.ID, g.Name, g.Engine, g.Version)
			}
			return nil
		},
	}
	var name, engine, version, desc string
	var params []string
	createCmd := &cobra.Command{
		Use:   "create",
		Short: "Create a parameter group",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			pm := map[string]string{}
			for _, kv := range params {
				if k, v, ok := strings.Cut(kv, "="); ok {
					pm[strings.TrimSpace(k)] = strings.TrimSpace(v)
				}
			}
			var out map[string]any
			res, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodPost,
				Path:   "/database-parameter-groups",
				Body:   map[string]any{"name": name, "engine": engine, "version": version, "description": desc, "parameters": pm},
			}, &out)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("Created parameter group %s.", name)
			return nil
		},
	}
	createCmd.Flags().StringVar(&name, "name", "", "group name (required)")
	createCmd.Flags().StringVar(&engine, "engine", "postgresql", "engine slug")
	createCmd.Flags().StringVar(&version, "version", "18", "engine version")
	createCmd.Flags().StringVar(&desc, "description", "", "description")
	createCmd.Flags().StringArrayVar(&params, "param", nil, "key=value parameter (repeatable)")
	_ = createCmd.MarkFlagRequired("name")

	delCmd := &cobra.Command{
		Use:   "delete <group-id>",
		Short: "Delete a parameter group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Delete parameter group %s?", args[0])); err != nil {
				return err
			}
			// Done when it returns: there is no operation to follow.
			if _, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodDelete,
				Path:   "/database-parameter-groups/" + url.PathEscape(args[0]),
			}, nil); err != nil {
				return err
			}
			a.out.Success("Deleted parameter group %s.", args[0])
			return nil
		},
	}
	cmd.AddCommand(listCmd, createCmd, delCmd)
	return cmd
}

func newDBExtensionsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extensions",
		Short: "Manage allowlisted database extensions",
	}
	var exts []string
	var noWait bool
	setCmd := &cobra.Command{
		Use:   "set <database>",
		Short: "Set enabled managed extensions on a database",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPut,
				Path:   "/databases/" + id + "/extensions",
				Body:   map[string]any{"extensions": exts},
			}, noWait, verb{"Updating extensions on", "Updated extensions on"}, args[0])
		},
	}
	setCmd.Flags().StringSliceVar(&exts, "enable", nil, "comma-separated extension names (e.g. pg_stat_statements,vector)")
	setCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(setCmd)
	return cmd
}

func newDBInsightsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "insights <database>",
		Short: "Show the statements that took the most time, read live from the server",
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
			var resp struct {
				Enabled bool `json:"enabled"`
				Queries []struct {
					Query   string  `json:"query"`
					Calls   int64   `json:"calls"`
					TotalMS float64 `json:"total_ms"`
					MeanMS  float64 `json:"mean_ms"`
					Rows    int64   `json:"rows"`
				} `json:"queries"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/insights", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if !resp.Enabled {
				a.out.Line("Statement statistics are off on this database (PostgreSQL: enable the pg_stat_statements extension).")
				return nil
			}
			if len(resp.Queries) == 0 {
				a.out.Line("No statements recorded since the engine last reset its statistics.")
				return nil
			}
			a.out.Line("%-8s %12s %10s %10s  %s", "CALLS", "TOTAL_MS", "MEAN_MS", "ROWS", "QUERY")
			for _, q := range resp.Queries {
				a.out.Line("%-8d %12.1f %10.2f %10d  %s", q.Calls, q.TotalMS, q.MeanMS, q.Rows, output.Clean(q.Query))
			}
			return nil
		},
	}
}

func newDBRecommendationsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "recommendations <database>",
		Short: "Show automated operational recommendations",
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
			var resp struct {
				Recommendations []struct {
					Code     string `json:"code"`
					Severity string `json:"severity"`
					Title    string `json:"title"`
				} `json:"recommendations"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/recommendations", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Recommendations) == 0 {
				a.out.Line("No active recommendations.")
				return nil
			}
			for _, rec := range resp.Recommendations {
				a.out.Line("[%s] %s: %s", rec.Severity, rec.Code, rec.Title)
			}
			return nil
		},
	}
}

func newDBUpgradeCmd(a *app) *cobra.Command {
	var targetVersion string
	var noWait bool
	cmd := &cobra.Command{
		Use:   "upgrade <database>",
		Short: "Upgrade a database to a newer major engine version",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/upgrade",
				Body:   map[string]any{"target_version": targetVersion},
			}, noWait, verb{"Upgrading", "Upgraded"}, args[0])
		},
	}
	cmd.Flags().StringVar(&targetVersion, "target-version", "", "target major engine version (required)")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	_ = cmd.MarkFlagRequired("target-version")
	return cmd
}

func newDBBlueGreenCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "blue-green",
		Short: "Change a database with one short interruption",
		Long: `A blue-green deployment builds a green copy of a database with a change: a newer
engine version, another plan, another parameter group, or just a fresh server.
The green follows every write until you switch over, and you can test it on its
own hostname first.

The switchover pauses writes briefly while the green catches up and takes
over; the database keeps its id, hostname and password. The old server is kept
stopped for 24 hours, then deleted. The green is billed by the hour at its
plan's rate until it is switched in or cancelled.

A version upgrade (--engine-version) cannot be undone with your new data: the
old server keeps the data as it was at the switchover. While the green
follows a PostgreSQL database, a schema change stops it until the same change
is made on the green, so make schema changes before or after.`,
	}
	listCmd := &cobra.Command{
		Use:   "list <database>",
		Short: "List a database's blue-green deployments",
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
			var resp struct {
				Deployments []blueGreenDeployment `json:"deployments"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/blue-green", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Deployments) == 0 {
				a.out.Line("No blue-green deployments.")
				return nil
			}
			dash := func(v string) string {
				if v == "" {
					return "-"
				}
				return v
			}
			rows := make([][]string, 0, len(resp.Deployments))
			for _, d := range resp.Deployments {
				status := d.Status
				if d.FailureCode != "" {
					status += " (" + d.FailureCode + ")"
				}
				rows = append(rows, []string{d.ID, status, dash(d.TargetEngineVersion), dash(d.TargetPlanID), dash(d.GreenHostname), dash(d.RetainedUntil)})
			}
			a.out.Table([]string{"ID", "STATUS", "VERSION", "PLAN", "GREEN HOSTNAME", "OLD SERVER KEPT UNTIL"}, rows)
			return nil
		},
	}
	var plan, group, version string
	createCmd := &cobra.Command{
		Use:   "create <database>",
		Short: "Build a green copy with a newer version, a new plan or parameter group",
		Example: `  pantech db blue-green create orders --plan db-large
  pantech db blue-green create orders --param-group dbpg_...
  pantech db blue-green create orders --engine-version 9.7`,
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
			if err := a.confirm(fmt.Sprintf("Build a green copy of %s? It is billed by the hour at its plan's rate until it is switched in or cancelled.", args[0])); err != nil {
				return err
			}
			body := map[string]any{}
			if plan != "" {
				body["target_plan"] = plan
			}
			if group != "" {
				body["target_parameter_group_id"] = group
			}
			if version != "" {
				body["target_engine_version"] = version
			}
			var out blueGreenDeployment
			res, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/blue-green",
				Body:   body,
			}, &out)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("Building green copy %s of %s. Switch over once it is available:", out.ID, args[0])
			a.out.Line("  pantech db blue-green switchover %s %s", args[0], out.ID)
			return nil
		},
	}
	createCmd.Flags().StringVar(&plan, "plan", "", "the green's plan (default: the database's own)")
	createCmd.Flags().StringVar(&group, "param-group", "", "the green's parameter group id (default: the database's own)")
	createCmd.Flags().StringVar(&version, "engine-version", "", "a newer engine version for the green (default: the database's own)")

	var noWait bool
	switchCmd := &cobra.Command{
		Use:   "switchover <database> <deployment-id>",
		Short: "Move the database onto its green",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Switch %s over to its green? Writes pause briefly and every connection drops once.", args[0])); err != nil {
				return err
			}
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/blue-green/" + url.PathEscape(args[1]) + "/switchover",
			}, noWait, verb{"Switching over", "Switched over"}, args[0])
		},
	}
	switchCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")

	cancelCmd := &cobra.Command{
		Use:   "cancel <database> <deployment-id>",
		Short: "Delete the green, or after a switchover the old server",
		Long: `Before the switchover, deletes the green; the database is unchanged. After it,
deletes the old server now instead of when its 24 hours are over: there is
then no way back.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Cancel blue-green deployment %s of %s? Its green, or the old server, is deleted.", args[1], args[0])); err != nil {
				return err
			}
			var out blueGreenDeployment
			res, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/blue-green/" + url.PathEscape(args[1]) + "/cancel",
			}, &out)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("Blue-green deployment %s is %s.", out.ID, out.Status)
			return nil
		},
	}
	cmd.AddCommand(listCmd, createCmd, switchCmd, cancelCmd)
	return cmd
}

// blueGreenDeployment is the API's blue-green deployment, the fields shown.
type blueGreenDeployment struct {
	ID                  string `json:"id"`
	Status              string `json:"status"`
	TargetEngineVersion string `json:"target_engine_version"`
	TargetPlanID        string `json:"target_plan_id"`
	GreenHostname       string `json:"green_hostname"`
	RetainedUntil       string `json:"retained_until"`
	FailureCode         string `json:"failure_code"`
}

func newDBIAMTokenCmd(a *app) *cobra.Command {
	var user string
	cmd := &cobra.Command{
		Use:   "iam-token <database>",
		Short: "Get a 15-minute login that acts as one of a database's users",
		Long: `Make a login on the database that acts as --user and stops working
15 minutes later. Connect over TLS with the printed login as the user name
and the token as the password. Sessions open when it expires keep running.

The database must be running with temporary logins on
("pantech db update <database> --temporary-logins"). The token is shown
once; each call makes a new login, and each is recorded.

With --quiet only the token is printed, for a password variable.`,
		Example: `  pantech db iam-token app --user app
  PGPASSWORD=$(pantech db iam-token app --user app -q) psql "host=... user=..."`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(user) == "" {
				return &usageError{fmt.Errorf("--user is required: the database user the login acts as"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			var resp struct {
				Login        string `json:"login"`
				Token        string `json:"token"`
				DatabaseUser string `json:"database_user"`
				ExpiresAt    string `json:"expires_at"`
			}
			// No Idempotency-Key and no retry: the token is not kept to
			// replay, so a retried request would make a second login.
			res, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodPost, Path: "/databases/" + id + "/iam-token",
				Body:             map[string]any{"database_user": strings.TrimSpace(user)},
				NoIdempotencyKey: true, NoRetry: true,
			}, &resp)
			if err != nil {
				return err
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", resp.Token)
			default:
				a.out.Line("login:      %s", resp.Login)
				a.out.Line("token:      %s", resp.Token)
				a.out.Line("acts as:    %s", resp.DatabaseUser)
				a.out.Line("expires at: %s", resp.ExpiresAt)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "the database user the login acts as (required)")
	return cmd
}
