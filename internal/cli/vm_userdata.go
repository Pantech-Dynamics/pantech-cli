package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

// maxUserData is the most user data the API takes: 10 KiB of UTF-8.
const maxUserData = 10240

// userDataKinds are the first lines cloud-init recognises that the API
// accepts. Base64, gzip and #include are refused.
var userDataKinds = []string{"#cloud-config", "#!", "#cloud-boothook", "## template: jinja", "Content-Type: multipart/mixed"}

const userDataKindsText = `#cloud-config, #!, #cloud-boothook, "## template: jinja" or "Content-Type: multipart/mixed"`

// readUserData reads --user-data: @file, @- for stdin, or the text itself.
// It is returned exactly as written (never base64-encoded) and never
// echoed in an error, since it may hold secrets.
func readUserData(v string) (string, error) {
	var data []byte
	switch {
	case v == "@-":
		b, err := io.ReadAll(io.LimitReader(stdin, maxUserData+1))
		if err != nil {
			return "", fmt.Errorf("--user-data: reading stdin: %w", err)
		}
		data = b
	case strings.HasPrefix(v, "@"):
		path := v[1:]
		if path == "" {
			return "", errors.New("--user-data @: give a file name after @, or @- for stdin")
		}
		f, err := os.Open(path)
		if err != nil {
			return "", fmt.Errorf("--user-data: %w", err)
		}
		defer func() { _ = f.Close() }()
		if st, err := f.Stat(); err == nil && st.IsDir() {
			return "", fmt.Errorf("--user-data: %s is a directory", path)
		}
		b, err := io.ReadAll(io.LimitReader(f, maxUserData+1))
		if err != nil {
			return "", fmt.Errorf("--user-data: reading %s: %w", path, err)
		}
		data = b
	default:
		data = []byte(v)
	}
	if err := checkUserData(data, strings.HasPrefix(v, "@")); err != nil {
		return "", err
	}
	return string(data), nil
}

func checkUserData(data []byte, fromFile bool) error {
	switch {
	case len(bytes.TrimSpace(data)) == 0:
		return errors.New("--user-data is empty")
	case len(data) > maxUserData:
		return fmt.Errorf("--user-data is larger than 10 KiB (10,240 bytes): move large files into the VM another way, such as downloading them from a bucket in a runcmd step")
	case !utf8.Valid(data):
		return errors.New("--user-data is not UTF-8 text: send the cloud-init text itself, not a compressed or binary file")
	}
	for _, k := range userDataKinds {
		if bytes.HasPrefix(data, []byte(k)) {
			return nil
		}
	}
	msg := "--user-data must start with " + userDataKindsText + " (base64, gzip and #include are not accepted: send the text itself)"
	if !fromFile {
		msg += "\nTo read a file, write --user-data @cloud-init.yaml"
	}
	return errors.New(msg)
}

// appFlags are vm create's one-click app flags.
type appFlags struct {
	slug, adminEmail, domain, adminCIDR string
	publicIP                            bool
}

func addAppFlags(cmd *cobra.Command, a *appFlags) {
	f := cmd.Flags()
	f.StringVar(&a.slug, "app", "", "install a one-click app at first boot, by slug (pantech apps list)")
	f.StringVar(&a.adminEmail, "app-admin-email", "", "with --app: the app administrator's email address")
	f.StringVar(&a.domain, "app-domain", "", "with --app: the host name the app will be served at (point its DNS at the VM yourself)")
	f.StringVar(&a.adminCIDR, "app-admin-cidr", "", "with --app: the public IPv4 address or /16 to /32 range the admin page and SSH answer until opened (default: yours)")
	f.BoolVar(&a.publicIP, "app-public-ip", false, "with --app and --subnet: give the VM a static public IP and open the app's ports (billed as a static IP)")
}

func (a *appFlags) settings() map[string]any {
	s := map[string]any{}
	if a.adminEmail != "" {
		s["admin_email"] = a.adminEmail
	}
	if a.domain != "" {
		s["domain"] = a.domain
	}
	if a.adminCIDR != "" {
		s["admin_access_cidr"] = a.adminCIDR
	}
	if a.publicIP {
		s["public_ip"] = true
	}
	return s
}

// checkVMImageFlags checks the image, custom image, user data and app flags
// go together before anything is sent or paid.
func checkVMImageFlags(image, imageID string, encrypted bool, userData string, app *appFlags) error {
	switch {
	case image != "" && imageID != "":
		return errors.New("give --image or --image-id, not both")
	case image == "" && imageID == "" && app.slug == "":
		return errors.New(`--image is required: an image slug from "pantech images" (or --image-id for one of your custom images, or --app for a one-click app)`)
	case encrypted && imageID != "":
		return errors.New("--encrypted picks the encrypted version of a catalogue --image; it cannot be used with --image-id")
	}
	if app.slug == "" {
		if app.adminEmail != "" || app.domain != "" || app.adminCIDR != "" || app.publicIP {
			return errors.New("--app-admin-email, --app-domain, --app-admin-cidr and --app-public-ip go with --app")
		}
		return nil
	}
	switch {
	case userData != "":
		return errors.New("--app installs the app with its own first-boot setup, so --user-data cannot be used with it")
	case imageID != "" || encrypted:
		return errors.New("--app uses the app's own image: leave out --image-id and --encrypted")
	}
	if app.adminCIDR != "" {
		if err := checkAdminCIDR(app.adminCIDR); err != nil {
			return err
		}
	}
	if app.adminEmail != "" && (len(app.adminEmail) > 254 || strings.Count(app.adminEmail, "@") != 1) {
		return fmt.Errorf("--app-admin-email %q is not an email address", app.adminEmail)
	}
	return nil
}

func checkAdminCIDR(v string) error {
	ip := net.ParseIP(v)
	if ip == nil {
		var n *net.IPNet
		var err error
		ip, n, err = net.ParseCIDR(v)
		if err != nil {
			return fmt.Errorf("--app-admin-cidr %q: give a public IPv4 address (203.0.113.4) or range (203.0.113.0/24)", v)
		}
		if ones, _ := n.Mask.Size(); ones < 16 {
			return fmt.Errorf("--app-admin-cidr %q: a range is /16 to /32", v)
		}
	}
	if ip.To4() == nil {
		return fmt.Errorf("--app-admin-cidr %q: give an IPv4 address or range", v)
	}
	if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return fmt.Errorf("--app-admin-cidr %q is not a public address: give the public address you connect from", v)
	}
	return nil
}

// resolveImageID takes an image id (img_… or cimg_…) or a custom image's
// name.
func resolveImageID(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	if strings.HasPrefix(ref, "img_") {
		return ref, nil
	}
	return resolveCustomImage(cmd, c, ref)
}

var vmCreateHints = map[string]string{
	"USER_DATA_NOT_SUPPORTED_FOR_IMAGE": "User data runs on Linux images only: leave out --user-data for a Windows image.",
	"USER_DATA_UNRECOGNISED":            "Start --user-data with " + userDataKindsText + ", and send the text itself, not base64 or gzip.",
	"USER_DATA_INVALID":                 "The #cloud-config YAML does not parse: check its indentation (spaces, not tabs) with a YAML linter.",
	"USER_DATA_TOO_LARGE":               "Keep --user-data to 10 KiB: download larger files in a runcmd step instead.",
	"USER_DATA_UNAVAILABLE":             "User data cannot be accepted right now. Try again in a few minutes.",
	"IMAGE_NOT_IN_REGION":               "A custom image launches VMs only in the region it was made in: pass that --region, or make an image there.",
	"IMAGE_REFERENCE_CONFLICT":          "Give --image or --image-id, not both.",
	"PLAN_TOO_SMALL_FOR_IMAGE":          "Choose a plan whose disk is at least the image's minimum disk (pantech images get <image>, pantech plans).",
	"CUSTOM_IMAGES_NOT_ENABLED":         notEnabled("Custom images"),
	"APPS_NOT_ENABLED":                  notEnabled("One-click apps"),
	"APP_NOT_FOUND":                     "See: pantech apps list",
	"APP_USER_DATA_CONFLICT":            "--app cannot be used with --user-data.",
	"APP_IMAGE_MISMATCH":                "--app uses the app's own image: leave out --image, --image-id and --encrypted (pantech apps get <app> shows it).",
	"APP_PLAN_TOO_SMALL":                "Choose a plan at least the app's minimum: pantech apps get <app>",
	"APP_PUBLIC_IP_NOT_IN_VPC":          "--app-public-ip is for a VM in a VPC subnet (--subnet).",
	"APP_ADMIN_EMAIL_REQUIRED":          "This app needs --app-admin-email.",
	"INVALID_APP_ADMIN_EMAIL":           "--app-admin-email takes letters, digits and . _ % + - before the @.",
	"INVALID_APP_DOMAIN":                "--app-domain is a host name such as blog.example.com.",
	"APP_DOMAIN_NOT_SUPPORTED":          "This app does not take --app-domain: leave it out.",
	"INVALID_APP_ADMIN_ACCESS_CIDR":     "--app-admin-cidr is a public IPv4 address or a /16 to /32 range.",
	"APP_ADMIN_ACCESS_REQUIRED":         "Your public address could not be worked out: pass --app-admin-cidr with the public IPv4 address you connect from.",
	"APPS_UNAVAILABLE":                  "One-click apps are unavailable right now. Try again in a few minutes.",
}

func newVMRebuildCmd(a *app) *cobra.Command {
	var image, imageID, userData string
	var noWait bool
	cmd := &cobra.Command{
		Use:   "rebuild <vm> [--image SLUG | --image-id IMAGE] [--user-data @file]",
		Short: "Erase a VM's main disk and reinstall it, from the same or another image",
		Long: `Erase a VM's main disk and install an image on it again: the same image by
default, another catalogue image with --image, or one of your custom images
with --image-id. The VM keeps its name, plan, addresses, attached volumes and
SSH key. Everything on the main disk is lost, so this asks first (--yes to
skip); take a snapshot first if you may need anything on it.

--user-data gives the reinstalled disk new cloud-init user data (@file, @- for
stdin, or the text itself; sent as is, never base64). Left out, the VM keeps
the user data it had. It is never shown again.`,
		Example: `  pantech vm rebuild web-1
  pantech vm rebuild web-1 --image ubuntu-24-04 --user-data @cloud-init.yaml
  pantech vm rebuild web-1 --image-id web-base`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if image != "" && imageID != "" {
				return &usageError{errors.New("give --image or --image-id, not both"), cmd}
			}
			body := map[string]any{}
			if userData != "" {
				text, err := readUserData(userData)
				if err != nil {
					return &usageError{err, cmd}
				}
				body["user_data"] = text
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveVM(cmd, c, args[0])
			if err != nil {
				return err
			}
			what := "its current image"
			if image != "" {
				body["image_slug"] = image
				what = image
			}
			if imageID != "" {
				iid, err := resolveImageID(cmd, c, imageID)
				if err != nil {
					return err
				}
				body["image_id"] = iid
				what = imageID
			}
			if err := a.confirm(fmt.Sprintf("Rebuild %s from %s? Everything on its main disk is erased.", args[0], what)); err != nil {
				return err
			}
			req := api.Request{Method: http.MethodPost, Path: "/instances/" + url.PathEscape(id) + "/rebuild", Body: body}
			err = a.runWrite(cmd, c, req, noWait, verb{"Rebuilding", "Rebuilt"}, args[0])
			return withHint(api.AsFlags(err, map[string]string{"image_slug": "--image", "image_id": "--image-id", "user_data": "--user-data"}), vmCreateHints)
		},
	}
	f := cmd.Flags()
	f.StringVar(&image, "image", "", "install this catalogue image, by slug (default: the current image)")
	f.StringVar(&imageID, "image-id", "", "install one of your custom images, by id or name")
	f.StringVar(&userData, "user-data", "", "new cloud-init user data: @file, @- for stdin, or the text itself (at most 10 KiB)")
	f.BoolVar(&noWait, "no-wait", false, "return the operation id without waiting")
	return cmd
}
