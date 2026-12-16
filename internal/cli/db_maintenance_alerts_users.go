package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

func newDBMaintenanceCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "maintenance",
		Short: "Inspect and apply pending database maintenance events",
	}
	listCmd := &cobra.Command{
		Use:   "list <database>",
		Short: "List pending and completed maintenance events",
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
				Events []struct {
					ID          string `json:"id"`
					Kind        string `json:"kind"`
					Description string `json:"description"`
					Status      string `json:"status"`
					CreatedAt   string `json:"created_at"`
				} `json:"events"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/maintenance", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Events) == 0 {
				a.out.Line("No maintenance events.")
				return nil
			}
			for _, ev := range resp.Events {
				a.out.Line("%s  %-14s  %-10s  %s", ev.ID, ev.Kind, ev.Status, ev.Description)
			}
			return nil
		},
	}
	var noWait bool
	applyCmd := &cobra.Command{
		Use:   "apply <database> <event-id>",
		Short: "Apply a pending maintenance event immediately",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/maintenance/" + url.PathEscape(args[1]) + "/apply",
			}, noWait, verb{"Applying maintenance on", "Applied maintenance on"}, args[0])
		},
	}
	applyCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(listCmd, applyCmd)
	return cmd
}

func newDBLogsCmd(a *app) *cobra.Command {
	var logType string
	var tail int
	cmd := &cobra.Command{
		Use:   "logs <database>",
		Short: "Fetch recent database engine logs",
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
			q := url.Values{"type": {logType}, "tail": {fmt.Sprintf("%d", tail)}}
			var resp struct {
				Type  string   `json:"type"`
				Lines []string `json:"lines"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/logs?"+q.Encode(), &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Lines) == 0 {
				a.out.Line("No %s log lines available.", resp.Type)
				return nil
			}
			// Log lines carry text clients sent the server: cleaned.
			for _, line := range resp.Lines {
				a.out.Line("%s", output.Clean(line))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&logType, "type", "error", "log to read: error, slow or audit")
	cmd.Flags().IntVar(&tail, "tail", 100, "number of lines to return (1-2000)")
	return cmd
}

func newDBAlertsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "alerts",
		Short: "Manage threshold alert rules on a database",
	}
	listCmd := &cobra.Command{
		Use:   "list <database>",
		Short: "List alert rules",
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
				Rules []struct {
					ID        string `json:"id"`
					Metric    string `json:"metric"`
					Threshold int    `json:"threshold"`
					Enabled   bool   `json:"enabled"`
					Firing    bool   `json:"firing"`
					Value     *int   `json:"last_value"`
				} `json:"rules"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/alerts", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Rules) == 0 {
				a.out.Line("No alert rules configured.")
				return nil
			}
			for _, r := range resp.Rules {
				state := "off"
				switch {
				case r.Enabled && r.Value == nil:
					state = "not checked yet"
				case r.Enabled && r.Firing:
					state = fmt.Sprintf("FIRING at %d%%", *r.Value)
				case r.Enabled:
					state = fmt.Sprintf("ok at %d%%", *r.Value)
				}
				a.out.Line("%s  %-20s  >=%d%%  %s", r.ID, r.Metric, r.Threshold, state)
			}
			return nil
		},
	}
	var metric string
	var threshold int
	var enabled bool
	setCmd := &cobra.Command{
		Use:   "set <database>",
		Short: "Create or update an alert rule",
		Long:  "Sets the database's alert rule for one metric. Rules are checked every 5 minutes while the database runs; after two checks in a row at or over the threshold the organization's owners and admins are emailed, and again when it recovers.",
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
			var out map[string]any
			res, err := c.Do(ctx(cmd), api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/alerts",
				Body:   map[string]any{"metric": metric, "threshold": threshold, "enabled": enabled},
			}, &out)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("Saved alert rule for %s (>= %d%%).", metric, threshold)
			return nil
		},
	}
	setCmd.Flags().StringVar(&metric, "metric", "disk_used_percent", "disk_used_percent, cpu_percent or connections_percent")
	setCmd.Flags().IntVar(&threshold, "threshold", 85, "percentage threshold (1-100)")
	setCmd.Flags().BoolVar(&enabled, "enabled", true, "enable or disable the rule")

	var noWait bool
	delCmd := &cobra.Command{
		Use:   "delete <database> <rule-id>",
		Short: "Delete an alert rule",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodDelete,
				Path:   "/databases/" + id + "/alerts/" + url.PathEscape(args[1]),
			}, noWait, verb{"Deleting alert rule on", "Deleted alert rule on"}, args[0])
		},
	}
	delCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(listCmd, setCmd, delCmd)
	return cmd
}

func newDBUsersCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "users",
		Short: "Create or delete managed database users",
	}
	var passwordStdin, noWait bool
	var grantDatabase string
	createCmd := &cobra.Command{
		Use:   "create <database> <username> --password-stdin",
		Short: "Create a managed database user",
		Long: `Create a SQL user on a running database. The name is 1 to 63 lowercase
letters, digits or underscores, starting with a letter, and not the admin
login or a reserved name. The password (16 to 128 printable ASCII characters,
no spaces, quotes or backslashes) is read from stdin (a hidden prompt at a
terminal), never from an argument.

--database gives the user all privileges on one logical database. Without
it the user can sign in but cannot use any database until granted access.`,
		Example: `  pantech db users create app app_user --database appdb --password-stdin
  pantech db users create app app_user --password-stdin < pw.txt`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !passwordStdin {
				return &usageError{errors.New("pass --password-stdin: the password is read from stdin, never from an argument"), cmd}
			}
			password, err := readPassword(true)
			if err != nil {
				return err
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveDatabase(cmd, c, args[0])
			if err != nil {
				return err
			}
			body := map[string]any{"username": args[1], "password": password}
			if grantDatabase != "" {
				body["database"] = grantDatabase
			}
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/users",
				Body:   body,
			}, noWait, verb{"Creating user on", "Created user on"}, args[0])
		},
	}
	createCmd.Flags().BoolVar(&passwordStdin, "password-stdin", false, "read the user's password from stdin (required)")
	createCmd.Flags().StringVar(&grantDatabase, "database", "", "a logical database the user gets all privileges on")
	createCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")

	var delNoWait bool
	delCmd := &cobra.Command{
		Use:   "delete <database> <username>",
		Short: "Delete a managed database user",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodDelete,
				Path:   "/databases/" + id + "/users/" + url.PathEscape(args[1]),
			}, delNoWait, verb{"Deleting user on", "Deleted user on"}, args[0])
		},
	}
	delCmd.Flags().BoolVar(&delNoWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(createCmd, delCmd)
	return cmd
}

func newDBLogicalCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dbs",
		Short: "Create or delete logical databases inside a managed server",
	}
	var noWait bool
	createCmd := &cobra.Command{
		Use:   "create <database> <name>",
		Short: "Create a logical database",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/logical-databases",
				Body:   map[string]any{"name": args[1]},
			}, noWait, verb{"Creating logical database on", "Created logical database on"}, args[0])
		},
	}
	createCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")

	var delNoWait bool
	delCmd := &cobra.Command{
		Use:   "delete <database> <name>",
		Short: "Delete a logical database",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodDelete,
				Path:   "/databases/" + id + "/logical-databases/" + url.PathEscape(args[1]),
			}, delNoWait, verb{"Deleting logical database on", "Deleted logical database on"}, args[0])
		},
	}
	delCmd.Flags().BoolVar(&delNoWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(createCmd, delCmd)
	return cmd
}
