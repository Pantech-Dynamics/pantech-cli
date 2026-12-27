package cli

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Images: the operating systems in the catalogue, and the organization's
// own custom images (cimg_…), made from a stopped VM or a snapshot.

const customImagePrefix = "cimg_"

var imageHints = map[string]string{
	"CUSTOM_IMAGES_NOT_ENABLED":  notEnabled("Custom images"),
	"IMAGE_SOURCE_NOT_STOPPED":   "Stop the VM first so its disk is consistent: pantech vm stop <vm>",
	"IMAGE_SOURCE_NOT_READY":     "The VM or snapshot is still changing. Wait for it to settle, then run the command again.",
	"IMAGE_SOURCE_ENCRYPTED":     "Encrypted VMs and their snapshots cannot be made into images.",
	"IMAGE_SOURCE_NOT_SUPPORTED": "Windows VMs and VMs copied from another cloud cannot be made into images.",
	"IMAGE_LIMIT_REACHED":        "Delete an image you no longer need (pantech images list --visibility private), then try again.",
	"IMAGE_STILL_CREATING":       "Wait until the image is available or failed, then delete it: pantech images get <image>",
	"IMAGE_NOT_FOUND":            "See: pantech images list --visibility private",
}

func newImagesCmd(a *app) *cobra.Command {
	list := newImagesListCmd(a)
	cmd := &cobra.Command{
		Use:   "images",
		Short: "List operating system images, and make your own from a VM or snapshot",
		Long: `Operating system images: Pantech's catalogue, and your organization's own
custom images.

A custom image (cimg_…) is a copy of a VM's main disk. Make one from a stopped
VM or a snapshot of a VM's main disk, then launch identical VMs from it with
"pantech vm create --image-id <image>" or reinstall a VM with "pantech vm
rebuild <vm> --image-id <image>". This is how you bake software and settings
in once instead of installing them on every new VM.

Before you make an image, remove secrets and machine-specific files from the
VM (SSH host keys, API keys, .env files, shell history, logs): everything on
the disk is copied into every VM launched from the image. A VM launched from
an image gets its own new Pantech agent identity on first boot.

An image launches VMs only in the region it was made in, needs a plan whose
disk is at least its minimum disk size, and is billed per GiB-month of its
stored size at the snapshot rate until you delete it. Custom images are
enabled per organization.

"pantech images" on its own lists them, as "pantech images list" does.`,
		Example: `  pantech images
  pantech images list --visibility private
  pantech vm stop web-1
  pantech images create --name web-base --from-instance web-1 --description "nginx + app deps" --wait
  pantech vm create --name web-2 --plan starter --image-id web-base --ssh-key deploy`,
		Args: cobra.NoArgs,
		RunE: list.RunE,
	}
	cmd.Flags().AddFlagSet(list.Flags())
	cmd.AddCommand(list, newImagesGetCmd(a), newImagesCreateCmd(a), newImagesUpdateCmd(a), newImagesDeleteCmd(a))
	return cmd
}

func newImagesListCmd(a *app) *cobra.Command {
	var visibility string
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List images: the catalogue and your custom images",
		Long: `List images. --visibility public lists Pantech's catalogue, private your
organization's custom images, all (the default) both.

An encrypted image keeps the VM's disk, its snapshots and backups encrypted at
rest, each VM with its own key; it is listed only once encrypted VMs are
enabled for your organization.

The agent column lists the zones where a VM from the image can have the Pantech
agent, and the dynamic ip column those where it can also have a dynamic IP
(--dynamic-ip on "pantech vm create"); "—" means none.

With --quiet a catalogue image prints its slug (for --image) and a custom image
its id (for --image-id).`,
		Example: "  pantech images list\n  pantech images list --visibility private",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch visibility {
			case "", "all", "public", "private":
			default:
				return &usageError{fmt.Errorf("--visibility %q: use all, public or private", visibility), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var q url.Values
			if visibility != "" && visibility != "all" {
				q = url.Values{"visibility": {visibility}}
			}
			images, err := api.ListAll[api.Image](ctx(cmd), c, "/images", q)
			if err != nil {
				return withHint(err, imageHints)
			}
			if printSimple(a, images, imageRef) {
				return nil
			}
			if len(images) == 0 {
				a.out.Note("No images.")
				if visibility == "private" {
					a.out.Next("Make one", "pantech images create --name web-base --from-instance <stopped vm>")
				}
				return nil
			}
			zones := func(in []string) string {
				if len(in) == 0 {
					return a.out.Dim("—")
				}
				return strings.Join(in, ", ")
			}
			rows := make([][]string, len(images))
			for i, img := range images {
				encrypted := a.out.Dim("—")
				if img.Encrypted {
					encrypted = "yes"
				}
				rows[i] = []string{imageRef(img), strings.TrimSpace(img.Name + " " + img.Version), imageType(a.out, img), encrypted, a.out.Dim(strings.Join(img.Zones, ", ")),
					zones(img.AgentZoneList()), zones(img.DynamicIPZoneList())}
			}
			a.out.Table([]string{"image", "name", "type", "encrypted", "zones", "agent", "dynamic ip"}, rows)
			a.out.Summary(count(len(images), "image"))
			return nil
		},
	}
	cmd.Flags().StringVar(&visibility, "visibility", "", "all (default), public (the catalogue) or private (your custom images)")
	completeFlag(cmd, "visibility", "all", "public", "private")
	return cmd
}

func isCustomImage(img api.Image) bool {
	return img.Visibility == "private" || strings.HasPrefix(img.ID, customImagePrefix)
}

// imageRef is what vm create takes for an image: a catalogue image's slug
// (--image) or a custom image's id (--image-id).
func imageRef(img api.Image) string {
	if isCustomImage(img) {
		return img.ID
	}
	return img.Slug
}

func imageType(out *output.Printer, img api.Image) string {
	if !isCustomImage(img) {
		return "catalogue"
	}
	if img.Status != nil && *img.Status != "" {
		return "custom " + out.State(*img.Status)
	}
	return "custom"
}

// resolveCustomImage takes a custom image's id, or its name among the
// organization's custom images.
func resolveCustomImage(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	if strings.HasPrefix(ref, customImagePrefix) {
		return ref, nil
	}
	images, err := api.ListAll[api.Image](ctx(cmd), c, "/images", url.Values{"visibility": {"private"}})
	if err != nil {
		return "", withHint(err, imageHints)
	}
	var ids []string
	for _, img := range images {
		if img.Name == ref {
			ids = append(ids, img.ID)
		}
	}
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("no custom image named %q\nSee: pantech images list --visibility private", ref)
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("%d custom images are named %q: use its id\n(%s)", len(ids), ref, strings.Join(ids, ", "))
	}
}

func imagePath(id string) string { return "/images/" + url.PathEscape(id) }

func imageDetail(out *output.Printer, img *api.Image) output.Detail {
	status := ""
	if img.Status != nil {
		status = out.State(*img.Status)
	}
	size := "—"
	if img.SizeBytes != nil {
		size = bytesText(*img.SizeBytes)
	}
	minDisk := "—"
	if img.MinDiskGB != nil {
		minDisk = fmt.Sprintf("%d GB", *img.MinDiskGB)
	}
	source := output.Or(firstSet(img.SourceInstanceID, img.SourceSnapshotID))
	d := output.Detail{
		Title:    img.Name,
		State:    status,
		Subtitle: img.ID,
		Sections: [][]output.Pair{
			{{"Description", output.Or(img.Description)}, {"Zones", joinOr(img.Zones, "—")}},
			{{"Size", size}, {"Minimum disk", minDisk}, {"Made from", source}, {"Base image", output.Or(img.SourceImageID)}},
			{{"Created", output.When(img.CreatedAt)}},
		},
	}
	if !isCustomImage(*img) {
		d.Sections = [][]output.Pair{{{"Slug", img.Slug}, {"Version", img.Version}, {"Zones", joinOr(img.Zones, "—")}}}
	}
	if img.Status != nil && *img.Status == "available" {
		d.Next = [][2]string{{"Launch a VM from it", "pantech vm create --name <name> --plan <plan> --image-id " + img.ID + " --ssh-key <key>"}}
	}
	return d
}

func newImagesGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "get <image>",
		Aliases: []string{"show"},
		Short:   "Show an image: a custom image by id or name, or a catalogue image by id",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id := args[0]
			if !strings.HasPrefix(id, "img_") {
				if id, err = resolveCustomImage(cmd, c, args[0]); err != nil {
					return err
				}
			}
			var img api.Image
			if ok, err := getOne(a, cmd, c, imagePath(id), &img); !ok {
				return withHint(err, imageHints)
			}
			a.out.Print(imageDetail(a.out, &img))
			return nil
		},
	}
}

func newImagesCreateCmd(a *app) *cobra.Command {
	var name, description, fromInstance, fromSnapshot string
	var wait bool
	cmd := &cobra.Command{
		Use:   "create --name NAME (--from-instance VM | --from-snapshot SNAPSHOT)",
		Short: "Make a custom image from a stopped VM or a snapshot",
		Long: `Make a custom image from a stopped VM's main disk (--from-instance) or from a
snapshot of a VM's main disk (--from-snapshot).

Why a stopped VM: a running disk changes while it is copied, so the image could
be inconsistent. Stop it first ("pantech vm stop <vm>"); it cannot be started
again until the image is made. A snapshot can be imaged at any time.

Before you image a VM, remove anything that should not be in every copy:
SSH host keys, API keys and tokens, .env files, shell history and logs.

The image is made in the source's region and launches VMs only there. It is
billed per GiB-month of its stored size at the snapshot rate from when it is
available until you delete it, so this asks first (--yes to skip). Making an
image takes a few minutes: --wait waits for it, otherwise follow it with
"pantech operations wait <operation>" or "pantech images get <image>".

Encrypted VMs, Windows VMs and VMs copied from another cloud cannot be imaged.`,
		Example: `  pantech vm stop web-1
  pantech images create --name web-base --from-instance web-1 --description "nginx + app deps" --wait
  pantech images create --name web-base-2026-12 --from-snapshot nightly-2026-12-27`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if (fromInstance == "") == (fromSnapshot == "") {
				return &usageError{errors.New("give exactly one of --from-instance (a stopped VM) or --from-snapshot"), cmd}
			}
			if err := checkImageName(name); err != nil {
				return &usageError{err, cmd}
			}
			if len(description) > 255 {
				return &usageError{errors.New("--description is at most 255 characters"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			source := map[string]string{}
			from := fromInstance
			if fromInstance != "" {
				id, err := resolveVM(cmd, c, fromInstance)
				if err != nil {
					return err
				}
				source["instance_id"] = id
			} else {
				id, err := resolveSnapshot(cmd, c, fromSnapshot)
				if err != nil {
					return err
				}
				source["snapshot_id"] = id
				from = "snapshot " + fromSnapshot
			}
			body := map[string]any{"name": name, "source": source}
			if description != "" {
				body["description"] = description
			}
			if err := a.confirm(fmt.Sprintf("Make image %s from %s? It is billed per GiB-month of its size, at the snapshot rate, until you delete it.", name, from)); err != nil {
				return err
			}
			err = a.runCreate(cmd, c, api.Request{Method: http.MethodPost, Path: "/images", Body: body}, !wait, "image "+name)
			return withHint(api.AsFlags(err, map[string]string{
				"name": "--name", "description": "--description", "source": "--from-instance",
				"source.instance_id": "--from-instance", "source.snapshot_id": "--from-snapshot",
			}), imageHints)
		},
	}
	f := cmd.Flags()
	f.StringVar(&name, "name", "", "1 to 64 characters, no leading or trailing spaces (required)")
	f.StringVar(&description, "description", "", "what is on it, at most 255 characters")
	f.StringVar(&fromInstance, "from-instance", "", "a stopped VM, by id or name")
	f.StringVar(&fromSnapshot, "from-snapshot", "", "a snapshot of a VM's main disk, by id or name")
	f.BoolVar(&wait, "wait", false, "wait until the image is available")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func checkImageName(name string) error {
	switch {
	case name == "" || len([]rune(name)) > 64:
		return errors.New("--name is 1 to 64 characters")
	case strings.TrimSpace(name) != name:
		return errors.New("--name cannot start or end with a space")
	}
	return nil
}

func newImagesUpdateCmd(a *app) *cobra.Command {
	var name, description string
	cmd := &cobra.Command{
		Use:     "update <image> [--name NAME] [--description TEXT]",
		Short:   "Rename a custom image or change its description",
		Example: `  pantech images update web-base --description "nginx 1.28 + app deps, Dec 2026"`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{}
			if cmd.Flags().Changed("name") {
				if err := checkImageName(name); err != nil {
					return &usageError{err, cmd}
				}
				body["name"] = name
			}
			if cmd.Flags().Changed("description") {
				if len(description) > 255 {
					return &usageError{errors.New("--description is at most 255 characters"), cmd}
				}
				body["description"] = description
			}
			if len(body) == 0 {
				return &usageError{errors.New("pass --name, --description or both"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveCustomImage(cmd, c, args[0])
			if err != nil {
				return err
			}
			var img api.Image
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: imagePath(id), Body: body}, &img)
			if err != nil {
				return withHint(api.AsFlags(err, map[string]string{"name": "--name", "description": "--description"}), imageHints)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", img.ID)
			default:
				a.out.Success("Updated %s.", a.out.Bold(img.Name))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new name, 1 to 64 characters")
	cmd.Flags().StringVar(&description, "description", "", "new description, at most 255 characters (\"\" clears it)")
	return cmd
}

func newImagesDeleteCmd(a *app) *cobra.Command {
	var noWait bool
	cmd := &cobra.Command{
		Use:     "delete <image>",
		Aliases: []string{"rm"},
		Short:   "Delete a custom image, by id or name",
		Long: `Delete a custom image. Its billing stops. VMs already launched from it keep
running and are not changed, but no new VM can be launched or rebuilt from it.
This cannot be undone, so it asks first (--yes to skip).`,
		Example: "  pantech images delete web-base",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveCustomImage(cmd, c, args[0])
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Delete image %s (%s)? VMs launched from it keep running; no new VM can be launched from it. This cannot be undone.", args[0], id)); err != nil {
				return err
			}
			err = a.runWrite(cmd, c, api.Request{Method: http.MethodDelete, Path: imagePath(id)}, noWait, verb{"Deleting", "Deleted"}, "image "+args[0])
			return withHint(err, imageHints)
		},
	}
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return the operation id without waiting")
	return cmd
}
