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
		Short: "List and create in-region read replicas",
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
		Short: "Create an asynchronous read replica of a primary database",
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
			return a.runWrite(cmd, c, api.Request{
				Method: http.MethodPost,
				Path:   "/databases/" + id + "/replicas",
				Body:   body,
			}, noWait, verb{"Creating read replica of", "Created read replica of"}, args[0])
		},
	}
	createCmd.Flags().StringVar(&name, "name", "", "replica name (required)")
	createCmd.Flags().StringVar(&planSlug, "plan", "", "optional compute plan slug")
	createCmd.Flags().IntVar(&delaySeconds, "delay-seconds", 0, "optional replication apply delay in seconds")
	createCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	_ = createCmd.MarkFlagRequired("name")

	cmd.AddCommand(listCmd, createCmd)
	return cmd
}

func newDBPromoteCmd(a *app) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:   "promote <replica>",
		Short: "Promote a read replica to a standalone writable primary",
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
			if err := a.confirm(fmt.Sprintf("Promote read replica %s to standalone primary? Replication will stop.", args[0])); err != nil {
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
		Short: "Trigger manual failover on a Multi-AZ HA database",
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
			if err := a.confirm(fmt.Sprintf("Trigger failover on %s? Connections will briefly reconnect to the standby.", args[0])); err != nil {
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
		Short: "Configure managed connection pooling (PgBouncer / ProxySQL)",
	}
	var enabled, noWait bool
	var mode string
	var size int
	setCmd := &cobra.Command{
		Use:   "set <database>",
		Short: "Enable, update, or disable managed connection pooling",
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
				Path:   "/databases/" + id + "/pooling",
				Body:   map[string]any{"enabled": enabled, "pool_mode": mode, "pool_size": size},
			}, noWait, verb{"Updating connection pooling on", "Updated connection pooling on"}, args[0])
		},
	}
	setCmd.Flags().BoolVar(&enabled, "enabled", true, "enable or disable connection pooling")
	setCmd.Flags().StringVar(&mode, "mode", "transaction", "pool mode: transaction, session or statement")
	setCmd.Flags().IntVar(&size, "size", 25, "default server pool size (1-500)")
	setCmd.Flags().BoolVar(&noWait, "no-wait", false, "return once accepted")
	cmd.AddCommand(setCmd)
	return cmd
}
