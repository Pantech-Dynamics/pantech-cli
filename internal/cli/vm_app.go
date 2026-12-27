package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// One-click apps: the catalogue (pantech apps) and the app installed on a
// VM (pantech vm app).

var appHints = map[string]string{
	"APPS_NOT_ENABLED":                notEnabled("One-click apps"),
	"APP_NOT_FOUND":                   "See: pantech apps list",
	"INSTANCE_APP_NOT_FOUND":          "This VM was not created with --app.",
	"APP_CREDENTIALS_ALREADY_SHOWN":   "The generated password was shown once already and has been deleted. If it was not saved, reset the administrator's password from inside the app (its docs explain how).",
	"APP_CREDENTIALS_NOT_FOR_AI_APPS": "An AI app's API key cannot read app passwords. Run this signed in as yourself (pantech auth login).",
	"APP_ADMIN_ALREADY_OPEN":          "The admin page already answers everyone.",
	"APP_FIREWALL_NOT_MANAGED":        "The VM uses a security group you chose, so Pantech does not change it: open the admin port there yourself (pantech security-groups rules add).",
	"APPS_UNAVAILABLE":                "One-click apps are unavailable right now. Try again in a few minutes.",
}

func newAppsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apps",
		Short: "List the one-click apps you can install on a new VM",
		Long: `One-click apps: open-source applications Pantech installs on a new VM at its
first boot, at a pinned and tested version. The app is free; you pay for the
VM. Install one with "pantech vm create --app <slug>", then follow it with
"pantech vm app show <vm>".

Each app has a minimum plan, and one of two ways to set up its administrator:
  preseeded      Pantech creates the administrator with a generated password,
                 which you read once with "pantech vm app password <vm>".
  first_visitor  The first person to open the admin page becomes the
                 administrator, so until you open it ("pantech vm app
                 open-admin <vm>") it answers only your address.
One-click apps are enabled per organization.`,
	}
	list := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List the apps",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			apps, raw, err := listItems[api.App](cmd, c, "/apps", nil)
			if err != nil {
				return withHint(err, appHints)
			}
			if printList(a, apps, raw, func(x api.App) string { return x.Slug }, "No apps are offered right now.", "") {
				return nil
			}
			rows := make([][]string, len(apps))
			for i, x := range apps {
				rows[i] = []string{x.Slug, x.Name + " " + a.out.Dim(x.Version), x.Category, x.MinPlanSlug, x.AdminMode, x.Summary}
			}
			a.out.Table([]string{"app", "name", "category", "min plan", "admin", "summary"}, rows)
			a.out.Summary(count(len(apps), "app"))
			return nil
		},
	}
	get := &cobra.Command{
		Use:     "get <app>",
		Aliases: []string{"show"},
		Short:   "Show an app: its minimums, ports, licence and how to install it",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			var x api.App
			if ok, err := getOne(a, cmd, c, "/apps/"+url.PathEscape(args[0]), &x); !ok {
				return withHint(err, appHints)
			}
			ports := make([]string, 0, len(x.Ports))
			for _, p := range x.Ports {
				s := fmt.Sprintf("%d/%s %s", p.Port, p.Protocol, p.Purpose)
				if p.AdminPage {
					s += " (admin page)"
				}
				ports = append(ports, s)
			}
			install := "pantech vm create --name <name> --plan " + x.MinPlanSlug + " --app " + x.Slug + " --ssh-key <key>"
			if x.AdminEmailRequired {
				install += " --app-admin-email <you@example.com>"
			}
			a.out.Print(output.Detail{
				Title:    x.Name + " " + x.Version,
				Subtitle: x.Slug,
				Sections: [][]output.Pair{
					{{"Summary", x.Summary}, {"Category", x.Category}, {"Licence", x.Licence.Name}},
					{{"Minimum plan", fmt.Sprintf("%s (%d vCPU, %s RAM, %d GB disk)", x.MinPlanSlug, x.Minimums.VCPU, memory(x.Minimums.MemoryMB), x.Minimums.DiskGB)}, {"Image", x.ImageSlug}, {"Ports", joinOr(ports, "—")}},
					{{"Administrator", adminModeText(x.AdminMode)}, {"Admin email", pick(x.AdminEmailRequired, "required", "not needed")}, {"Own domain", pick(x.DomainSupported, "supported (--app-domain)", "not supported")}, {"Install time", fmt.Sprintf("about %d minutes", x.InstallMinutes)}},
					{{"Docs", x.DocsURL}, {"Project", x.ProjectURL}},
				},
				Next: [][2]string{{"Install it", install}},
			})
			return nil
		},
	}
	cmd.AddCommand(list, get)
	return cmd
}

func adminModeText(mode string) string {
	switch mode {
	case "preseeded":
		return "preseeded: a generated password, shown once (pantech vm app password)"
	case "first_visitor":
		return "first_visitor: the first person to open the admin page becomes its administrator"
	}
	return mode
}

func pick(b bool, yes, no string) string {
	if b {
		return yes
	}
	return no
}

func instanceAppPath(vmID string) string { return "/instances/" + url.PathEscape(vmID) + "/app" }

func newVMAppCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "app",
		Short: "See and manage the one-click app installed on a VM",
	}
	show := &cobra.Command{
		Use:     "show <vm>",
		Aliases: []string{"get"},
		Short:   "Show a VM's app: where it answers, its administrator and firewall",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			var x api.InstanceApp
			if ok, err := getOne(a, cmd, c, instanceAppPath(id), &x); !ok {
				return withHint(err, appHints)
			}
			a.out.Print(instanceAppDetail(a.out, args[0], &x))
			return nil
		},
	}
	open := &cobra.Command{
		Use:   "open-admin <vm>",
		Short: "Open a first_visitor app's admin page to everyone, once you have made your account",
		Long: `Open a first_visitor app's admin page to everyone.

Why it starts closed: the first person to open such an app's admin page becomes
its administrator. So until you run this, the admin page (and SSH) answers only
the address the VM was created from (--app-admin-cidr). Open the app, create
your own administrator account, and only then run this. Pantech changes the
VM's own firewall (in a VPC, its subnet's rules); SSH stays limited to your
address. It asks first (--yes to skip).`,
		Example: "  pantech vm app open-admin blog",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Open the admin page of the app on %s to everyone? Do this only after you have created your own administrator account in it.", args[0])); err != nil {
				return err
			}
			var x api.InstanceApp
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: instanceAppPath(id) + "/open-admin"}, &x)
			if err != nil {
				return withHint(err, appHints)
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Success("The admin page of %s now answers everyone.", a.out.Bold(x.AppName))
			return nil
		},
	}
	cmd.AddCommand(show, newVMAppPasswordCmd(a), open)
	return cmd
}

func instanceAppDetail(out *output.Printer, vmRef string, x *api.InstanceApp) output.Detail {
	admin := "open to everyone"
	if !x.AdminOpen {
		admin = "only from " + output.Or(x.AdminAccessCIDR) + out.Dim(" (pantech vm app open-admin once your account exists)")
	}
	password := "—"
	switch {
	case x.PasswordAvailable:
		password = "ready to show once: pantech vm app password " + vmRef
	case x.PasswordShown:
		password = "shown already"
	}
	ports := make([]string, 0, len(x.Ports))
	for _, p := range x.Ports {
		ports = append(ports, fmt.Sprintf("%d %s from %s", p.Port, p.Purpose, p.Source))
	}
	firewall := "yours: open the app's ports yourself"
	if x.FirewallManaged {
		firewall = "managed by Pantech for this app"
	}
	d := output.Detail{
		Title:    x.AppName + " " + x.AppVersion,
		State:    out.State(output.Or(x.InstanceState)),
		Subtitle: x.InstanceID,
		Sections: [][]output.Pair{
			{{"URL", output.Or(x.URL)}, {"Domain", output.Or(x.Domain)}},
			{{"Administrator", adminModeText(x.AdminMode)}, {"Login", output.Or(firstSet(x.AdminUsername, x.AdminEmail))}, {"Password", password}, {"Admin page", admin}},
			{{"Firewall", firewall}, {"Ports", joinOr(ports, "—")}},
		},
	}
	if x.PublicIPState != "" && x.PublicIPState != "none" {
		d.Sections[2] = append(d.Sections[2], output.Pair{"Public IP", x.PublicIPState})
	}
	if x.URL == nil || *x.URL == "" {
		d.Sections[0] = append(d.Sections[0], output.Pair{"Install", fmt.Sprintf("about %d minutes after first boot", x.InstallMinutes)})
	}
	if x.DocsURL != nil && *x.DocsURL != "" {
		d.Sections = append(d.Sections, []output.Pair{{"Docs", *x.DocsURL}})
	}
	return d
}

// stdoutIsTerminal reports whether the printer writes to a terminal.
func (a *app) stdoutIsTerminal() bool {
	f, ok := a.out.Out.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

func newVMAppPasswordCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "password <vm>",
		Short: "Show a preseeded app's generated administrator password, once",
		Long: `Show the administrator password Pantech generated for a preseeded app, once.

The password is deleted as it is shown: a second call is refused, and a password
never shown is deleted after 7 days. Store it in your password manager right
away, then change it inside the app. Every call is recorded in your
organization's activity log.

Because it can be shown only once, this refuses to print it when stdout is not
a terminal (a pipe, a file or a CI log could keep it) unless you pass --yes.
The password is printed alone on stdout; the login and URL go to stderr.`,
		Example: `  pantech vm app password blog
  (umask 077; pantech vm app password blog --yes > blog-admin.txt)   # only you can read the file`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !a.yes && !a.stdoutIsTerminal() {
				return errors.New("the app password is shown only once, and stdout is not a terminal, so it could end up in a pipe, file or log. Run this in a terminal, or pass --yes to print it anyway")
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Show the app administrator password of %s? It is shown once and then deleted.", args[0])); err != nil {
				return err
			}
			// Never retried and with no Idempotency-Key: the password is
			// deleted as it is returned, so it is not kept to replay.
			var cred api.AppCredentials
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: instanceAppPath(id) + "/credentials", NoIdempotencyKey: true, NoRetry: true}, &cred)
			if err != nil {
				return withHint(err, appHints)
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			login := output.Or(cred.Username)
			if cred.Username == nil || strings.TrimSpace(*cred.Username) == "" {
				login = "your admin email"
			}
			a.out.Note("App administrator password for %s (login: %s), shown once and never again. Save it now:", args[0], login)
			a.out.Line("%s", cred.Password)
			if cred.URL != nil && *cred.URL != "" {
				a.out.Note("Sign in at %s and change it.", *cred.URL)
			}
			return nil
		},
	}
}
