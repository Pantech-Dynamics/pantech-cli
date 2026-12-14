package cli

import (
	"fmt"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

func newDBReplicasCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "replicas",
		Short: "List and create read replicas",
		Long: `A read replica is a database of its own, with its own hostname, that copies
a database and then follows it, read only, on a different server. It has its
primary's engine, version, zone, network, admin login and password, and starts
with its primary's access rules. It is billed like any database of its plan.
A database with read replicas cannot be deleted until they are promoted or
deleted.`,
	}
	listCmd := &cobra.Command{
		Use:   "list <database>",
		Short: "List read replicas attached to a primary database",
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
				Replicas []api.Database `json:"replicas"`
			}
			raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/replicas", &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Replicas) == 0 {
				a.out.Line("No read replicas.")
				return nil
			}
			for _, r := range resp.Replicas {
				lag := "0ms"
				if r.ReplicationLagMS != nil {
					lag = fmt.Sprintf("%dms", *r.ReplicationLagMS)
				}
				a.out.Line("%s  %-20s  %-12s  lag=%s", r.ID, r.Name, r.ObservedState, lag)
			}
			return nil
		},
	}

	var name, planSlug string
	var delaySeconds int
	var noWait bool
	createCmd := &cobra.Command{
		Use:   "create <primary-database>",
		Short: "Create a read replica of a database",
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
			body := map[string]any{"name": name}
			if planSlug != "" {
				body["plan_slug"] = planSlug
			}
			if delaySeconds > 0 {
				body["replication_delay_seconds"] = delaySeconds
			}
			if err := a.confirm(fmt.Sprintf("Create read replica %s of %s? It is billed like any database of its plan.", name, args[0])); err != nil {
				return err
			}
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/replicas",
				Body:   body,
			}, noWait, verb{"Creating read replica of", "Created read replica of"}, args[0])
		},
	}
	createCmd.Flags().StringVar(&name, "name", "", "replica name (required)")
	createCmd.Flags().StringVar(&planSlug, "plan", "", "optional compute plan slug")
	createCmd.Flags().IntVar(&delaySeconds, "delay-seconds", 0, "replication apply delay in seconds (not available yet)")
	_ = createCmd.Flags().MarkHidden("delay-seconds")
	createCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	_ = createCmd.MarkFlagRequired("name")

	cmd.AddCommand(listCmd, createCmd)
	return cmd
}

func newDBPromoteCmd(a *app) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:   "promote <replica>",
		Short: "Make a read replica a standalone, writable database",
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
			if err := a.confirm(fmt.Sprintf("Promote read replica %s? It stops following its primary for good: later writes to the primary are not copied to it.", args[0])); err != nil {
				return err
			}
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/promote",
			}, noWait, verb{"Promoting", "Promoted"}, args[0])
		},
	}
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	return cmd
}

func newDBFailoverCmd(a *app) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:   "failover <database>",
		Short: "Move a database onto its standby",
		Long: `Moves a database created with --standby onto its standby, a copy on another
server host in the same zone. The database stops taking writes, the standby
takes over everything written until then, and the hostname, password and
access rules move to it. Connections drop once; clients reconnect to the same
hostname. A new standby is then built in the background.

A standby protects against a server host failing, not the loss of a zone.`,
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
			if err := a.confirm(fmt.Sprintf("Fail %s over to its standby? Every connection drops once.", args[0])); err != nil {
				return err
			}
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/failover",
			}, noWait, verb{"Failing over", "Failed over"}, args[0])
		},
	}
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	return cmd
}

func newDBPoolingCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pooling",
		Short: "Turn the database's connection pooler on or off",
		Long: `The connection pooler runs on the database's own server: port 6432 on
PostgreSQL, 6033 on MySQL and MariaDB, at the database's hostname, with the
same logins and TLS. It is billed while it runs: the database's vCPUs, at
least 2, at USD 0.0165 per vCPU-hour.`,
	}
	// pooling sends the request and waits for the server to apply it.
	pooling := func(cmd *cobra.Command, name string, enabled bool, mode string, size int, noWait bool) error {
		c, err := a.client()
		if err != nil {
			return err
		}
		id, err := resolveDatabase(cmd, c, name)
		if err != nil {
			return err
		}
		if enabled {
			if err := a.confirm(fmt.Sprintf("Turn on connection pooling for %s? It is billed while it runs: the database's vCPUs (at least 2) at USD 0.0165 per vCPU-hour.", name)); err != nil {
				return err
			}
		}
		body := map[string]any{"enabled": enabled}
		if mode != "" {
			body["pool_mode"] = mode
		}
		if size > 0 {
			body["pool_size"] = size
		}
		v := verb{"Turning off connection pooling on", "Turned off connection pooling on"}
		if enabled {
			v = verb{"Turning on connection pooling on", "Turned on connection pooling on"}
		}
		return a.runWrite(cmd, c, api.Request{Method: http.MethodPut, Path: "/databases/" + id + "/pooling", Body: body}, noWait, v, name)
	}

	var onNoWait, offNoWait, setNoWait, enabled bool
	var onMode, setMode string
	var onSize, setSize int
	onCmd := &cobra.Command{
		Use:   "on <database>",
		Short: "Start the pooler, or change its mode or pool size",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return pooling(cmd, args[0], true, onMode, onSize, onNoWait)
		},
	}
	onCmd.Flags().StringVar(&onMode, "mode", "", "transaction (the default) or session")
	onCmd.Flags().IntVar(&onSize, "size", 0, "server connections per database and login, 1-500 (default 25)")
	onCmd.Flags().BoolVar(&onNoWait, "no-wait", false, "return once accepted")

	offCmd := &cobra.Command{
		Use:   "off <database>",
		Short: "Stop the pooler and close its port",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return pooling(cmd, args[0], false, "", 0, offNoWait)
		},
	}
	offCmd.Flags().BoolVar(&offNoWait, "no-wait", false, "return once accepted")

	setCmd := &cobra.Command{
		Use:    "set <database>",
		Short:  "Turn connection pooling on or off (same as on and off)",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return pooling(cmd, args[0], enabled, setMode, setSize, setNoWait)
		},
	}
	setCmd.Flags().BoolVar(&enabled, "enabled", true, "turn connection pooling on (true) or off (false)")
	setCmd.Flags().StringVar(&setMode, "mode", "", "transaction (the default) or session")
	setCmd.Flags().IntVar(&setSize, "size", 0, "server connections per database and login, 1-500 (default 25)")
	setCmd.Flags().BoolVar(&setNoWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(onCmd, offCmd, setCmd)
	return cmd
}
