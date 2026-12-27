package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

func newVMCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "vm",
		Aliases: []string{"vms", "instance", "instances"},
		Short:   "Create, power and delete virtual machines",
	}
	cmd.AddCommand(
		newVMListCmd(a),
		newVMGetCmd(a),
		newVMCreateCmd(a),
		newVMPowerCmd(a, "start", "Start a stopped VM", "", verb{"Starting", "Started"}),
		newVMPowerCmd(a, "stop", "Stop a running VM", "Stop %s? It stays billed for its disk.", verb{"Stopping", "Stopped"}),
		newVMPowerCmd(a, "reboot", "Reboot a VM", "Reboot %s? Anything running on it is interrupted.", verb{"Rebooting", "Rebooted"}),
		newVMDeleteCmd(a),
		newVMRebuildCmd(a),
		newVMAppCmd(a),
		newVMSSHCmd(a),
		newVMChangeSSHKeyCmd(a),
		newVMPrivateNetworkCmd(a),
		newVMDynamicIPCmd(a),
		newVMAccessCmd(a),
		newVMSizingCmd(a),
		newVMActivityCmd(a),
		newOrdersCmd(a, "/instance-orders", "VM"),
	)
	return cmd
}

func newVMListCmd(a *app) *cobra.Command {
	var state, search string
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List VMs",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			q := url.Values{}
			if state != "" {
				q.Set("observed_state", state)
			}
			if search != "" {
				q.Set("q", search)
			}
			vms, raw, err := listItems[api.Instance](cmd, c, "/instances", q)
			if err != nil {
				return err
			}
			if a.out.JSON {
				// The API's items as sent, not the fields the table uses.
				printList(a, vms, raw, func(vm api.Instance) string { return vm.ID }, "", "")
				return nil
			}
			if a.out.Quiet {
				for _, vm := range vms {
					a.out.Line("%s", vm.ID)
				}
				return nil
			}
			if len(vms) == 0 {
				a.out.Note("No VMs yet.")
				a.out.Next("Create one", "pantech vm create --name web-1 --plan starter --image ubuntu-24-04")
				return nil
			}
			rows := make([][]string, len(vms))
			counts := map[string]int{}
			for i, vm := range vms {
				addr := vm.Address()
				rows[i] = []string{vm.Name, a.out.State(vm.ObservedState), output.Or(vm.PlanSlug), output.Or(&addr), a.out.Dim(vm.ID)}
				counts[vm.ObservedState]++
			}
			a.out.Table([]string{"name", "state", "plan", "ip", "id"}, rows)
			a.out.Summary(append([]string{count(len(vms), "VM")}, stateCounts(counts)...)...)
			return nil
		},
	}
	cmd.Flags().StringVar(&state, "state", "", "only VMs in this state, e.g. running or stopped")
	cmd.Flags().StringVar(&search, "search", "", "only VMs whose name contains this")
	return cmd
}

func newVMGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "get <vm>",
		Aliases: []string{"show"},
		Short:   "Show a VM, by id or name",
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
			var vm api.Instance
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: "/instances/" + url.PathEscape(id)}, &vm)
			if err != nil {
				return err
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Print(vmDetail(a.out, &vm))
			return nil
		},
	}
}

func vmDetail(out *output.Printer, vm *api.Instance) output.Detail {
	state := out.State(vm.ObservedState)
	if vm.DesiredState != "" && vm.DesiredState != vm.ObservedState && vm.DesiredState != "present" {
		state += out.Dim(" → " + vm.DesiredState)
	}
	size := output.Or(vm.PlanSlug)
	if vm.Spec != nil {
		size += fmt.Sprintf(" · %d vCPU · %s RAM · %d GB disk", vm.Spec.VCPU, memory(vm.Spec.MemoryMB), vm.Spec.DiskGB)
	}
	location := output.Or(vm.Region)
	if vm.Zone != nil {
		location += out.Dim(" (" + *vm.Zone + ")")
	}
	// A standard VM has one address, reachable from outside; a VPC VM has a
	// private one, and a public one only through a static IP.
	addr := vm.Address()
	network := []output.Pair{{"Static IP", output.Or(&addr)}}
	if vm.InVPC() {
		network = []output.Pair{{"Public IP", output.Or(vm.PublicIPv4)}, {"Private IP", output.Or(vm.PrivateIPv4)}, {"Subnet", *vm.SubnetID}}
	}
	if vm.PrivateNetworkState != "" {
		network = append(network, output.Pair{"Private network", privateNetwork(out, vm)})
	}
	image := output.Or(vm.ImageSlug)
	if vm.CustomImageID != nil && *vm.CustomImageID != "" {
		image = *vm.CustomImageID + out.Dim(" (custom image)")
	}
	if vm.Encrypted {
		image += out.Dim(" (encrypted)")
	}
	d := output.Detail{
		Title:    vm.Name,
		State:    state,
		Subtitle: vm.ID,
		Sections: [][]output.Pair{
			{{"Plan", size}, {"Image", image}, {"Location", location}},
			network,
			{{"Created", output.When(vm.CreatedAt)}},
		},
	}
	if vm.UserDataPresent {
		d.Sections[0] = append(d.Sections[0], output.Pair{"User data", "yes" + out.Dim(" (never shown)")})
	}
	if vm.Failure != nil {
		d.Sections = append(d.Sections, []output.Pair{{"Failed", vm.Failure.Reason + out.Dim(" ("+vm.Failure.Code+")")}})
	}
	switch {
	case vm.ObservedState == "running":
		d.Next = [][2]string{{"Connect", "pantech vm ssh " + vm.Name}}
	case vm.ObservedState == "stopped":
		d.Next = [][2]string{{"Start it", "pantech vm start " + vm.Name}}
	}
	return d
}

func count(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// stateCounts is "2 running", "1 stopped"…, most common first.
func stateCounts(counts map[string]int) []string {
	type kv struct {
		state string
		n     int
	}
	var all []kv
	for s, n := range counts {
		all = append(all, kv{s, n})
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].n != all[j].n {
			return all[i].n > all[j].n
		}
		return all[i].state < all[j].state
	})
	out := make([]string, len(all))
	for i, c := range all {
		out[i] = fmt.Sprintf("%d %s", c.n, c.state)
	}
	return out
}

func memory(mb int) string {
	if mb%1024 == 0 {
		return fmt.Sprintf("%d GB", mb/1024)
	}
	return fmt.Sprintf("%d MB", mb)
}

func newVMCreateCmd(a *app) *cobra.Command {
	var name, plan, image, sshKey, region, subnet, securityGroup string
	var dynamicIP, dynamicIPConnections string
	var tags map[string]string
	var noWait, encrypted bool
	var imageID, userData string
	var app appFlags
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a VM",
		Long: `Create a VM. The first payment is taken from your credit, or else your
organization's default card, then the VM is provisioned; this waits until it is
ready unless you pass --no-wait.

Find plans with "pantech plans", images with "pantech images" and your keys with
"pantech ssh-keys list".

--encrypted picks the encrypted variant of --image: the VM's disk, its snapshots
and backups are encrypted at rest, each VM with its own key. Encrypted VMs are
enabled per organization on request.

--dynamic-ip turns on scheduled outbound IPv4 rotation from launch
(every_12_hours +60%, daily +50%, weekly +40%, monthly +30%). It applies to
standard VMs only and requires --security-group pointing at a group that allows
nothing from the private network's range. The image must list the VM's zone
under "dynamic ip" in "pantech images".

--image-id launches from one of your custom images (cimg_…, by id or name;
see "pantech images list --visibility private") instead of --image. It must
be in the VM's region, and the plan's disk at least the image's minimum.

--user-data runs cloud-init on the VM's first boot: install packages, write
files, add users, run commands. Give the text itself or @file (@- reads stdin);
it is sent exactly as written, never base64-encoded, and must be at most 10 KiB
of UTF-8 starting with #cloud-config, #!, #cloud-boothook, "## template: jinja"
or "Content-Type: multipart/mixed". Prefer @file: text on the command line is
kept in your shell history and visible to other users of this machine. User
data may hold secrets: it is stored encrypted until the VM is set up, never
logged and never shown again ("pantech vm get" says only whether there was
some). Not for Windows images.

--app installs a one-click app at first boot (see "pantech apps list"). The
app's own image is used, so leave out --image; --user-data cannot be used with
it. --app-admin-email is the app administrator's email (required by some apps),
--app-domain the host name it will be served at (point its DNS at the VM
yourself), --app-admin-cidr the address its admin page and SSH answer until you
open it (default: the address you run this from), and --app-public-ip gives a
VM in a VPC subnet a static public address with the app's ports opened (billed
as a static IP). Follow the install with "pantech vm app show <vm>".`,
		Example: `  pantech vm create --name web-1 --plan starter --image ubuntu-24-04 --ssh-key deploy
  pantech vm create --name web-1 --plan starter --image ubuntu-24-04 --ssh-key deploy --user-data @cloud-init.yaml
  pantech vm create --name web-2 --plan starter --image-id web-base --ssh-key deploy
  pantech vm create --name blog --plan standard --app wordpress --app-admin-email ada@example.com --ssh-key deploy
  pantech vm create --name vault-1 --plan starter --image ubuntu-24-04 --encrypted --ssh-key deploy
  pantech vm create --name edge-1 --plan starter --image ubuntu-24-04 --ssh-key deploy --security-group locked --dynamic-ip weekly`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			// Images have no password login, so the platform refuses a VM
			// without a key; say so before anything is sent or paid.
			if strings.TrimSpace(sshKey) == "" {
				return &usageError{errors.New(`--ssh-key is required: images have no password login, so it is how you log in (see "pantech ssh-keys list")`), cmd}
			}
			if err := checkVMImageFlags(image, imageID, encrypted, userData, &app); err != nil {
				return &usageError{err, cmd}
			}
			if app.publicIP && subnet == "" {
				return &usageError{errors.New("--app-public-ip is for a VM in a VPC subnet (--subnet): a standard VM has its own public address already"), cmd}
			}
			var userDataText string
			if userData != "" {
				text, err := readUserData(userData)
				if err != nil {
					return &usageError{err, cmd}
				}
				userDataText = text
			}
			if cmd.Flags().Changed("dynamic-ip-connections") && dynamicIP == "" {
				return &usageError{errors.New("--dynamic-ip-connections requires --dynamic-ip"), cmd}
			}
			var dynamicIPSurcharge int
			if dynamicIP != "" {
				pct, ok := validDynamicIPSchedule(dynamicIP)
				if !ok {
					return &usageError{fmt.Errorf("--dynamic-ip must be one of every_12_hours, daily, weekly, monthly (got %q)", dynamicIP), cmd}
				}
				if !validDynamicIPConnections(dynamicIPConnections) {
					return &usageError{fmt.Errorf("--dynamic-ip-connections must be keep or move (got %q)", dynamicIPConnections), cmd}
				}
				if subnet != "" {
					return errors.New("--dynamic-ip is for a standard VM and cannot be used with --subnet")
				}
				if strings.TrimSpace(securityGroup) == "" {
					return errors.New("--dynamic-ip requires --security-group: choose a security group that allows nothing from the private network's range")
				}
				dynamicIPSurcharge = pct
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			if encrypted {
				slug, err := encryptedVariant(cmd, c, image)
				if err != nil {
					return err
				}
				image = slug
			}
			if dynamicIP != "" {
				if err := checkDynamicIPImage(cmd, c, image, region); err != nil {
					return err
				}
			}
			body := map[string]any{"name": name, "plan_slug": plan}
			if image != "" {
				body["image_slug"] = image
			}
			imageLabel := image
			if imageID != "" {
				id, err := resolveImageID(cmd, c, imageID)
				if err != nil {
					return err
				}
				body["image_id"] = id
				imageLabel = "image " + imageID
			}
			if userDataText != "" {
				body["user_data"] = userDataText
			}
			if app.slug != "" {
				body["app_slug"] = app.slug
				if settings := app.settings(); len(settings) > 0 {
					body["app_settings"] = settings
				}
				if imageLabel == "" {
					imageLabel = "app " + app.slug
				} else {
					imageLabel += ", app " + app.slug
				}
			}
			id, err := resolveSSHKey(cmd, c, sshKey)
			if err != nil {
				return err
			}
			body["ssh_key_id"] = id
			if region != "" {
				body["region"] = region
			}
			placement := "standard"
			if subnet != "" {
				id, err := resolveSubnet(cmd, c, subnet)
				if err != nil {
					return err
				}
				body["subnet_id"] = id
				placement = "vpc"
			}
			if securityGroup != "" {
				if subnet != "" {
					return errors.New("--security-group is for a standard VM: a VM in a VPC subnet is protected by the subnet's firewall rules")
				}
				id, err := resolveSecurityGroup(cmd, c, securityGroup)
				if err != nil {
					return err
				}
				body["security_group_id"] = id
			}
			if dynamicIP != "" {
				body["address_rotation"] = map[string]any{
					"schedule":    dynamicIP,
					"connections": dynamicIPConnections,
				}
			}
			if len(tags) > 0 {
				body["tags"] = tags
			}

			question := fmt.Sprintf("Create %s (%s, %s)?", name, plan, imageLabel)
			price := planPrice(cmd, c, plan, placement)
			switch {
			case dynamicIP != "" && price != "":
				question = fmt.Sprintf("Create %s (%s, %s) for about %s a month plus +%d%% for dynamic IP (%s)?", name, plan, imageLabel, price, dynamicIPSurcharge, dynamicIP)
			case dynamicIP != "":
				question = fmt.Sprintf("Create %s (%s, %s) with dynamic IP (%s, +%d%% surcharge)?", name, plan, imageLabel, dynamicIP, dynamicIPSurcharge)
			case price != "":
				question = fmt.Sprintf("Create %s (%s, %s) for about %s a month?", name, plan, imageLabel, price)
			}
			if app.publicIP {
				question = strings.TrimSuffix(question, "?") + ", plus a static public IP for the app?"
			}
			if err := a.confirm(question); err != nil {
				return err
			}

			// Creating a VM answers with an order to follow, not an operation.
			var accepted struct {
				OrderID     string `json:"order_id"`
				InstanceID  string `json:"instance_id"`
				AmountMinor int64  `json:"amount_minor"`
				Currency    string `json:"currency"`
			}
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/instances", Body: body}, &accepted)
			if err != nil {
				err = api.AsFlags(err, map[string]string{
					"name": "--name", "plan_slug": "--plan", "image_slug": "--image", "ssh_key_id": "--ssh-key",
					"region": "--region", "subnet_id": "--subnet", "network_id": "--subnet",
					"security_group_id": "--security-group", "tags": "--tags",
					"address_rotation":             "--dynamic-ip",
					"address_rotation.schedule":    "--dynamic-ip",
					"address_rotation.connections": "--dynamic-ip-connections",
					"image_id":                     "--image-id", "user_data": "--user-data",
					"app_slug": "--app", "app_settings.admin_email": "--app-admin-email",
					"app_settings.domain": "--app-domain", "app_settings.admin_access_cidr": "--app-admin-cidr",
					"app_settings.public_ip": "--app-public-ip",
				})
				return withHint(dynamicIPError(cmd, c, "", name, err), vmCreateHints)
			}
			if noWait {
				switch {
				case a.out.JSON:
					a.out.RawJSON(res.Body)
				case a.out.Quiet:
					a.out.Line("%s", accepted.InstanceID)
				default:
					a.out.Line("order     %s", accepted.OrderID)
					a.out.Line("instance  %s", accepted.InstanceID)
					a.out.Next("Follow it", "pantech vm orders get "+accepted.OrderID)
				}
				return nil
			}

			steps := a.out.Steps()
			steps.Mark("Ordered "+name, money(accepted.AmountMinor, accepted.Currency))
			steps.Start("Taking payment")
			paid := false
			_, err = api.WaitOrder(ctx(cmd), c, accepted.OrderID, func(o *api.InstanceOrder) {
				if !paid && o.Status != "awaiting_payment" && o.Status != "payment_failed" {
					paid = true
					steps.Done("Payment taken", "")
					steps.Start("Provisioning")
				}
				if o.Status == "provisioned" {
					steps.Done("Provisioned", "")
				}
			})
			if err != nil {
				steps.Fail("", "")
				return err
			}
			var vm api.Instance
			vres, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: "/instances/" + url.PathEscape(accepted.InstanceID)}, &vm)
			if err != nil {
				return err
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(vres.Body)
			case a.out.Quiet:
				a.out.Line("%s", vm.ID)
			default:
				a.out.Note("")
				if addr := vm.Address(); addr != "" {
					a.out.Line("%s is ready at %s", a.out.Bold(vm.Name), addr)
					a.out.Next("Connect", "pantech vm ssh "+vm.Name)
				} else {
					a.out.Line("%s is ready", a.out.Bold(vm.Name))
					a.out.Next("Details", "pantech vm get "+vm.Name)
				}
				if dynamicIP != "" {
					a.out.Next("Dynamic IP", "pantech vm dynamic-ip get "+vm.Name)
				}
				if app.slug != "" {
					a.out.Note("The app installs on first boot, which takes a few minutes.")
					a.out.Next("App", "pantech vm app show "+vm.Name)
				}
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "its name, also its hostname (required)")
	f.StringVar(&plan, "plan", "", "plan slug, from pantech plans (required)")
	f.StringVar(&image, "image", "", "image slug, from pantech images (required unless --image-id or --app)")
	f.StringVar(&imageID, "image-id", "", "a custom image instead of --image, by id or name (pantech images list --visibility private)")
	f.StringVar(&userData, "user-data", "", "cloud-init user data run on first boot: @file, @- for stdin, or the text itself (at most 10 KiB, sent as is)")
	addAppFlags(cmd, &app)
	f.StringVar(&sshKey, "ssh-key", "", "SSH key to install, by id or name (required)")
	f.StringVar(&region, "region", "", "region code (default: the platform's region)")
	f.StringVar(&subnet, "subnet", "", "VPC subnet, by id or name, for a VM without its own public IPv4")
	f.StringVar(&securityGroup, "security-group", "", "security group, by id or name, for a standard VM (default: your default group)")
	f.StringVar(&dynamicIP, "dynamic-ip", "", "enable dynamic IP on launch: every_12_hours (+60%), daily (+50%), weekly (+40%), monthly (+30%)")
	f.StringVar(&dynamicIPConnections, "dynamic-ip-connections", "keep", "how dynamic IP handles open outbound connections on rotation: keep or move")
	f.StringToStringVar(&tags, "tags", nil, "tags as key=value pairs, e.g. --tags env=prod,team=web")
	f.BoolVar(&encrypted, "encrypted", false, "use the encrypted variant of --image (disk encrypted at rest)")
	f.BoolVar(&noWait, "no-wait", false, "return once ordered, without waiting for it to provision")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("plan")
	return cmd
}

// encryptedVariant is the slug of the encrypted image paired with slug, or
// slug itself when it is already an encrypted image. Encrypted images are
// listed only for organizations they are enabled for, so "none" also covers
// "not enabled for you".
func encryptedVariant(cmd *cobra.Command, c *api.Client, slug string) (string, error) {
	images, err := api.ListAll[api.Image](ctx(cmd), c, "/images", nil)
	if err != nil {
		return "", err
	}
	for _, img := range images {
		if img.Encrypted && (img.Slug == slug || (img.EncryptedVariantOf != nil && *img.EncryptedVariantOf == slug)) {
			return img.Slug, nil
		}
	}
	return "", fmt.Errorf("no encrypted variant of %s is available to your organization: encrypted VMs are enabled per organization on request, and only some images have one (see pantech images)", slug)
}

// planPrice is the plan's monthly estimate where it is placed (standard,
// with its own public IPv4, or vpc, without), formatted, or "" when unknown.
func planPrice(cmd *cobra.Command, c *api.Client, slug, placement string) string {
	return priceOf(findPlan(cmd, c, slug, placement))
}

func findPlan(cmd *cobra.Command, c *api.Client, slug, placement string) *api.Plan {
	plans, err := api.ListAll[api.Plan](ctx(cmd), c, "/plans", url.Values{"placement": {placement}})
	if err != nil {
		return nil
	}
	for i := range plans {
		if plans[i].Slug == slug {
			return &plans[i]
		}
	}
	return nil
}

func priceOf(p *api.Plan) string {
	if p == nil || p.Price == nil {
		return ""
	}
	return money(p.Price.MonthlyEstimateMinor, p.Price.Currency)
}

// money formats minor units: 1700000 NGN → NGN 17,000.00.
func money(minor int64, currency string) string {
	whole, cents := minor/100, minor%100
	s := fmt.Sprint(whole)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return fmt.Sprintf("%s %s.%02d", currency, s, cents)
}

type verb struct{ ing, ed string }

func newVMPowerCmd(a *app, action, short, question string, v verb) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:   action + " <vm>",
		Short: short + ", by id or name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			if question != "" {
				if err := a.confirm(fmt.Sprintf(question, args[0])); err != nil {
					return err
				}
			}
			return a.runWrite(cmd, c, api.Request{Method: http.MethodPost, Path: "/instances/" + url.PathEscape(id) + "/" + action}, noWait, v, args[0])
		},
	}
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return the operation id without waiting")
	return cmd
}

func newVMDeleteCmd(a *app) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:     "delete <vm>",
		Aliases: []string{"rm"},
		Short:   "Delete a VM and its root disk, by id or name",
		Long: `Delete a VM and its root disk, by id or name. This cannot be undone; attached
volumes are detached and kept.

A one-click app VM in a VPC that was given a public IP (--app-public-ip) is
deleted in two steps: first the static IP Pantech attached for it is released,
then the VM itself is deleted automatically about a minute later. This command
waits for both (--no-wait returns after asking). The rules and firewall Pantech
made for the app go with it; your own resources are never removed.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Delete %s (%s)? Its root disk is erased and cannot be recovered.", args[0], id)); err != nil {
				return err
			}
			err = a.deleteVM(cmd, c, id, args[0], noWait)
			if api.IsCode(err, "INSTANCE_HAS_PUBLIC_IP") {
				return &hinted{err: err, hint: "Detach its public IP to keep the address (pantech public-ips detach <ip>), or release it (pantech public-ips delete <ip>), then delete the VM.\nSee: pantech public-ips list"}
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return the operation id without waiting")
	return cmd
}

// vmGoneTimeout bounds the wait for a VM the platform deletes by itself
// after releasing its app's address (about a minute).
var vmGoneTimeout = 10 * time.Minute

// deleteVM deletes a VM and follows it. For a one-click app VM in a VPC with
// a static IP the API answers with the address release (an operation on the
// public IP, whose resource_id is the VM) and deletes the VM itself about a
// minute later, so the VM is followed until it is gone too.
func (a *app) deleteVM(cmd *cobra.Command, c *api.Client, id, ref string, noWait bool) error {
	var accepted api.Accepted
	res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: "/instances/" + url.PathEscape(id)}, &accepted)
	if err != nil {
		return err
	}
	if noWait || accepted.OperationID == "" {
		switch {
		case a.out.JSON:
			a.out.RawJSON(res.Body)
		case accepted.OperationID == "":
			a.out.Note("Nothing to change: %s is already as asked.", ref)
		default:
			a.out.Line("%s", accepted.OperationID)
			a.out.Next("Follow it", "pantech operations wait "+accepted.OperationID)
			a.out.Note("For a one-click app VM in a VPC with a public IP, this operation releases the address; the VM itself is deleted about a minute later (pantech vm get %s).", ref)
		}
		return nil
	}
	steps := a.out.Steps()
	steps.Start("Deleting " + ref)
	op, err := api.WaitOperation(ctx(cmd), c, accepted.OperationID, nil)
	if err != nil {
		steps.Fail("", "")
		return err
	}
	if op.ResourceType == "public_ip" || op.Kind == "delete_public_ip" {
		steps.Done("Released the app's static IP of "+ref, "")
		steps.Start("Deleting " + ref + " (the platform does this about a minute after the release)")
		if err := waitVMGone(ctx(cmd), c, id); err != nil {
			steps.Fail("", "")
			if errors.Is(err, context.DeadlineExceeded) {
				return fmt.Errorf("the static IP of %s was released, but the VM is not deleted yet; check it with: pantech vm get %s", ref, ref)
			}
			return err
		}
	}
	steps.Done("Deleted "+ref, "")
	if a.out.JSON {
		a.out.Value(op)
	}
	return nil
}

// waitVMGone polls a VM until the API no longer has it (404) or shows it
// deleted, for at most vmGoneTimeout.
func waitVMGone(parent context.Context, c *api.Client, id string) error {
	cx, cancel := context.WithTimeout(parent, vmGoneTimeout)
	defer cancel()
	for {
		var vm api.Instance
		_, err := c.Do(cx, api.Request{Method: http.MethodGet, Path: "/instances/" + url.PathEscape(id)}, &vm)
		var p *api.Problem
		switch {
		case errors.As(err, &p) && p.Status == http.StatusNotFound:
			return nil
		case err != nil:
			return err
		case vm.ObservedState == "deleted":
			return nil
		}
		select {
		case <-cx.Done():
			return cx.Err()
		case <-time.After(api.PollInterval):
		}
	}
}

// runWrite sends a write that answers with an operation, then follows it:
// "⠼ Stopping web-1  0:03", then "✓ Stopped web-1  9s".
func (a *app) runWrite(cmd *cobra.Command, c *api.Client, req api.Request, noWait bool, v verb, subject string) error {
	var accepted api.Accepted
	res, err := c.Do(ctx(cmd), req, &accepted)
	if err != nil {
		return err
	}
	if noWait || accepted.OperationID == "" {
		switch {
		case a.out.JSON:
			a.out.RawJSON(res.Body)
		case accepted.OperationID == "":
			// The API answers a change that changes nothing with no operation.
			a.out.Note("Nothing to change: %s is already as asked.", subject)
		default:
			a.out.Line("%s", accepted.OperationID)
			a.out.Next("Follow it", "pantech operations wait "+accepted.OperationID)
		}
		return nil
	}
	steps := a.out.Steps()
	steps.Start(v.ing + " " + subject)
	op, err := api.WaitOperation(ctx(cmd), c, accepted.OperationID, nil)
	if err != nil {
		steps.Fail("", "")
		return err
	}
	steps.Done(v.ed+" "+subject, "")
	if a.out.JSON {
		a.out.Value(op)
	}
	return nil
}

func newVMSSHCmd(a *app) *cobra.Command {
	var user string
	var revoke bool
	cmd := &cobra.Command{
		Use:   "ssh <vm> [-- ssh arguments]",
		Short: "Open SSH access to a VM for 15 minutes and connect",
		Long: `Open SSH access to a VM and connect, with your own ssh and keys.

Port 22 is closed by default. This asks the platform to open it to your
address for 15 minutes, waits for that, and connects to the host the grant
names. The port closes again after 15 minutes; --revoke closes it as soon
as your session ends.

The user is the image's usual cloud user (ubuntu, debian, rocky, opensuse,
cloud-user on CentOS; root otherwise); --user changes it. Anything after -- goes to ssh.`,
		Example: `  pantech vm ssh web-1
  pantech vm ssh web-1 --revoke
  pantech vm ssh web-1 -- -i ~/.ssh/deploy -L 8080:localhost:80`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			var vm api.Instance
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: "/instances/" + url.PathEscape(id)}, &vm); err != nil {
				return err
			}
			sshPath, err := exec.LookPath("ssh")
			if err != nil {
				return errors.New("no ssh on your PATH")
			}
			grant, opened, err := a.sshTarget(cmd, c, &vm)
			if err != nil {
				return err
			}
			revoke = revoke && opened
			if user == "" {
				user = defaultUser(vm.ImageSlug)
			}
			argv := sshArgv(user, grant, args[1:])
			a.out.Note("%s", a.out.Dim(strings.Join(argv, " ")))
			if !revoke {
				// Replace this process, so ssh owns the terminal and its exit code is ours.
				return syscall.Exec(sshPath, argv, os.Environ())
			}
			session := exec.Command(sshPath, argv[1:]...)
			session.Stdin, session.Stdout, session.Stderr = os.Stdin, os.Stdout, os.Stderr
			runErr := session.Run()
			// Ctrl+C in the session has cancelled the command's context, but
			// the port must still be closed.
			if err := a.revokeSSHAccess(cmd, c, vm.ID, grant.ID); err != nil {
				return fmt.Errorf("the session ended but SSH access is still open until it expires: %w", err)
			}
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) {
				return &exitStatus{code: exitErr.ExitCode()}
			}
			return runErr
		},
	}
	cmd.Flags().StringVarP(&user, "user", "l", "", "user to log in as (default: the image's usual one)")
	cmd.Flags().BoolVar(&revoke, "revoke", false, "close SSH access as soon as the session ends")
	return cmd
}

// openSSHAccess opens port 22 to the caller for 15 minutes, waits for it,
// and returns the grant, which names the host to connect to.
func (a *app) openSSHAccess(cmd *cobra.Command, c *api.Client, vm *api.Instance) (*api.SSHAccessGrant, error) {
	base := "/instances/" + url.PathEscape(vm.ID) + "/ssh-access"
	var accepted api.Accepted
	if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: base}, &accepted); err != nil {
		return nil, fmt.Errorf("opening SSH access to %s: %w", vm.Name, err)
	}
	steps := a.out.Steps()
	steps.Start("Opening SSH access to " + vm.Name)
	if accepted.OperationID != "" {
		if _, err := api.WaitOperation(ctx(cmd), c, accepted.OperationID, nil); err != nil {
			steps.Fail("", "")
			return nil, err
		}
	}
	var grant api.SSHAccessGrant
	if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: base + "/" + url.PathEscape(accepted.ResourceID)}, &grant); err != nil {
		steps.Fail("", "")
		return nil, err
	}
	if grant.Status != "active" {
		steps.Fail("", "")
		return nil, fmt.Errorf("SSH access to %s is %s, not active (grant %s)", vm.Name, grant.Status, grant.ID)
	}
	if grant.Host == nil || *grant.Host == "" {
		// The grant names the host; a standard VM's own address is the fallback.
		addr := vm.Address()
		if addr == "" {
			steps.Fail("", "")
			return nil, fmt.Errorf("SSH access to %s is open but has no host to connect to (grant %s)", vm.Name, grant.ID)
		}
		grant.Host = &addr
	}
	until := ""
	if grant.ExpiresAt != nil {
		until = "until " + output.When(grant.ExpiresAt)
	}
	steps.Done("SSH access open", until)
	return &grant, nil
}

// sshTarget is where to connect: a grant the platform opened (opened), or,
// when it would not open one (the VM shares its security group, the key
// cannot write, ...), the VM's own address, which its security group may
// already allow.
func (a *app) sshTarget(cmd *cobra.Command, c *api.Client, vm *api.Instance) (grant *api.SSHAccessGrant, opened bool, err error) {
	grant, err = a.openSSHAccess(cmd, c, vm)
	if err == nil {
		return grant, true, nil
	}
	addr := vm.Address()
	if !sshAccessRefused(err) || addr == "" {
		return nil, false, err
	}
	a.out.Warn("%v", err)
	a.out.Warn("Connecting to %s directly: this works only if its security group already allows port 22 from you.", addr)
	return &api.SSHAccessGrant{Host: &addr}, false, nil
}

// sshAccessRefused reports whether the platform declined to open SSH access,
// as opposed to the key being refused or the request not getting through.
func sshAccessRefused(err error) bool {
	var p *api.Problem
	if errors.As(err, &p) {
		return p.Status >= 400 && p.Status < 500 && p.Status != http.StatusUnauthorized && p.Status != http.StatusTooManyRequests
	}
	var failed *api.OperationFailed
	return errors.As(err, &failed)
}

// revokeSSHAccess closes a grant's port and waits for it. It runs even once
// the command is interrupted, for up to revokeTimeout.
func (a *app) revokeSSHAccess(cmd *cobra.Command, c *api.Client, vmID, grantID string) error {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx(cmd)), revokeTimeout)
	defer cancel()
	var accepted api.Accepted
	path := "/instances/" + url.PathEscape(vmID) + "/ssh-access/" + url.PathEscape(grantID)
	if _, err := c.Do(rctx, api.Request{Method: http.MethodDelete, Path: path}, &accepted); err != nil {
		return err
	}
	steps := a.out.Steps()
	steps.Start("Closing SSH access")
	if accepted.OperationID != "" {
		if _, err := api.WaitOperation(rctx, c, accepted.OperationID, nil); err != nil {
			steps.Fail("", "")
			return err
		}
	}
	steps.Done("SSH access closed", "")
	return nil
}

var revokeTimeout = 30 * time.Second

func sshArgv(user string, grant *api.SSHAccessGrant, extra []string) []string {
	argv := []string{"ssh"}
	if grant.Port != nil && *grant.Port != 0 && *grant.Port != 22 {
		argv = append(argv, "-p", fmt.Sprint(*grant.Port))
	}
	argv = append(argv, user+"@"+*grant.Host)
	return append(argv, extra...)
}

func defaultUser(image *string) string {
	if image == nil {
		return "root"
	}
	for _, distro := range []string{"ubuntu", "debian", "rocky", "almalinux", "fedora", "opensuse"} {
		if strings.HasPrefix(*image, distro) {
			return distro
		}
	}
	// CentOS Stream's cloud images log in as cloud-user, and refuse root.
	if strings.HasPrefix(*image, "centos") {
		return "cloud-user"
	}
	return "root"
}

func resolveVM(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	if strings.HasPrefix(ref, "vm_") {
		return ref, nil
	}
	vms, err := api.ListAll[api.Instance](ctx(cmd), c, "/instances", url.Values{"q": {ref}})
	if err != nil {
		return "", err
	}
	var ids []string
	for _, vm := range vms {
		if vm.Name == ref {
			ids = append(ids, vm.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("no VM named %q\nSee: pantech vm list", ref)
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("%d VMs are named %q: use its id\n(%s)", len(ids), ref, strings.Join(ids, ", "))
	}
}
