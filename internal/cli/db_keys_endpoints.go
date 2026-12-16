package cli

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

// encryptionKey is one of the organization's own keys, the fields shown.
type encryptionKey struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

const encryptionKeysPath = "/database-encryption-keys"

// resolveEncryptionKey takes an id (ek_…) or a name. The list is short (at
// most 20) and the API has no search on it.
func resolveEncryptionKey(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	if strings.HasPrefix(ref, "ek_") {
		return ref, nil
	}
	var resp struct {
		Keys []encryptionKey `json:"encryption_keys"`
	}
	if _, err := api.Get(ctx(cmd), c, encryptionKeysPath, &resp); err != nil {
		return "", err
	}
	var found []string
	for _, k := range resp.Keys {
		if k.Name == ref {
			found = append(found, k.ID)
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return "", fmt.Errorf("no encryption key is named %q; see: pantech db keys list", ref)
	default:
		return "", fmt.Errorf("%d encryption keys are named %q; use the id: %s", len(found), ref, strings.Join(found, ", "))
	}
}

func newDBKeysCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "keys",
		Aliases: []string{"encryption-keys"},
		Short:   "Manage your own encryption keys for databases",
		Long: `Your own encryption keys for databases. Pantech's key servers hold them;
nobody can read or download one. Create a database with one:

  pantech db create ... --encrypted --encryption-key <key>

While a key is disabled, no database that uses it can start. One that is
already running keeps running until it stops.`,
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "List your encryption keys",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var resp struct {
				Keys []encryptionKey `json:"encryption_keys"`
			}
			raw, err := api.Get(ctx(cmd), c, encryptionKeysPath, &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Keys) == 0 {
				a.out.Line("No encryption keys.")
				return nil
			}
			rows := make([][]string, len(resp.Keys))
			for i, k := range resp.Keys {
				rows[i] = []string{k.ID, k.Name, k.Status, k.CreatedAt}
			}
			a.out.Table([]string{"ID", "NAME", "STATUS", "CREATED"}, rows)
			return nil
		},
	}
	// write sends one change and prints the key as it is now.
	write := func(cmd *cobra.Command, c *api.Client, method, path string, body any) error {
		var k encryptionKey
		res, err := c.Do(ctx(cmd), api.Request{Method: method, Path: path, Body: body}, &k)
		if err != nil {
			return err
		}
		if a.out.JSON {
			a.out.RawJSON(res.Body)
			return nil
		}
		a.out.Success("Encryption key %s (%s) is %s. It takes about a minute: pantech db keys list", k.Name, k.ID, k.Status)
		return nil
	}
	create := &cobra.Command{
		Use:   "create <name>",
		Short: "Create an encryption key",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			return write(cmd, c, http.MethodPost, encryptionKeysPath, map[string]any{"name": args[0]})
		},
	}
	change := func(use, short, ask, method, suffix string) *cobra.Command {
		return &cobra.Command{
			Use:   use + " <key>",
			Short: short,
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				c, err := a.client()
				if err != nil {
					return err
				}
				id, err := resolveEncryptionKey(cmd, c, args[0])
				if err != nil {
					return err
				}
				if ask != "" {
					if err := a.confirm(fmt.Sprintf(ask, args[0])); err != nil {
						return err
					}
				}
				return write(cmd, c, method, encryptionKeysPath+"/"+url.PathEscape(id)+suffix, nil)
			},
		}
	}
	cmd.AddCommand(list, create,
		change("enable", "Let databases start with a key again", "", http.MethodPost, "/enable"),
		change("disable", "Stop databases from starting with a key", "Disable encryption key %s? Databases that use it cannot start, restart or be resized until it is enabled. Running ones keep running.", http.MethodPost, "/disable"),
		change("delete", "Delete a disabled key for good", "Delete encryption key %s for good? Nothing encrypted with it can ever be read again.", http.MethodDelete, ""),
	)
	return cmd
}

// privateEndpoint is a database's private endpoint, the fields shown.
type privateEndpoint struct {
	ID        string `json:"id"`
	SubnetID  string `json:"subnet_id"`
	Status    string `json:"status"`
	Hostname  string `json:"hostname"`
	PrivateIP string `json:"private_ip"`
}

func newDBPrivateEndpointsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "private-endpoints",
		Short: "Reach a database from another of your VPCs, privately",
		Long: `A private endpoint gives a database in a VPC a private address in a subnet of
another of your VPCs in the same zone. Only the database's port and its
connection pooler's can be reached through it.

It is billed by the hour as a server of the smallest plan without a public
address, from when it is active until you delete it, also while the database
is stopped.`,
	}
	// database resolves the first argument every subcommand takes.
	database := func(cmd *cobra.Command, ref string) (*api.Client, string, error) {
		c, err := a.client()
		if err != nil {
			return nil, "", err
		}
		id, err := resolveDatabase(cmd, c, ref)
		return c, "/databases/" + id + "/private-endpoints", err
	}
	list := &cobra.Command{
		Use:   "list <database>",
		Short: "List a database's private endpoints",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, path, err := database(cmd, args[0])
			if err != nil {
				return err
			}
			var resp struct {
				Endpoints []privateEndpoint `json:"private_endpoints"`
			}
			raw, err := api.Get(ctx(cmd), c, path, &resp)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(resp.Endpoints) == 0 {
				a.out.Line("No private endpoints.")
				return nil
			}
			rows := make([][]string, len(resp.Endpoints))
			for i, e := range resp.Endpoints {
				host, ip := e.Hostname, e.PrivateIP
				if host == "" {
					host, ip = "-", "-"
				}
				rows[i] = []string{e.ID, e.Status, e.SubnetID, host, ip}
			}
			a.out.Table([]string{"ID", "STATUS", "SUBNET", "HOSTNAME", "PRIVATE IP"}, rows)
			return nil
		},
	}
	var subnet string
	create := &cobra.Command{
		Use:     "create <database>",
		Short:   "Add a private endpoint in another VPC",
		Example: `  pantech db private-endpoints create orders --subnet apps-subnet`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, path, err := database(cmd, args[0])
			if err != nil {
				return err
			}
			subnetID, err := resolveSubnet(cmd, c, subnet)
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Add a private endpoint for %s? It is billed by the hour as a server of the smallest plan until you delete it.", args[0])); err != nil {
				return err
			}
			var e privateEndpoint
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: path, Body: map[string]any{"subnet_id": subnetID}}, &e)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("Private endpoint %s is %s. Its hostname shows here once it is active, in a few minutes:", e.ID, e.Status)
			a.out.Line("  pantech db private-endpoints list %s", args[0])
			return nil
		},
	}
	create.Flags().StringVar(&subnet, "subnet", "", "subnet of another of your VPCs, name or id (required)")
	_ = create.MarkFlagRequired("subnet")
	del := &cobra.Command{
		Use:   "delete <database> <endpoint-id>",
		Short: "Delete a private endpoint",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, path, err := database(cmd, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Delete private endpoint %s of %s? Connections through it end.", args[1], args[0])); err != nil {
				return err
			}
			var e privateEndpoint
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: path + "/" + url.PathEscape(args[1])}, &e)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("Private endpoint %s is %s.", args[1], e.Status)
			return nil
		},
	}
	cmd.AddCommand(list, create, del)
	return cmd
}
