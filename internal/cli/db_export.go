package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

// dbExport is one export of a database to a download link.
type dbExport struct {
	ID          string  `json:"id"`
	OperationID string  `json:"operation_id"`
	Status      string  `json:"status"`
	DataBytes   int64   `json:"data_bytes"`
	SizeBytes   int64   `json:"size_bytes"`
	SHA256      *string `json:"sha256"`
	FailureCode *string `json:"failure_code"`
	CreatedAt   string  `json:"created_at"`
	ExpiresAt   *string `json:"expires_at"`
	DownloadURL *string `json:"download_url"`
	// InternetDownloadURL is the same file through the internet download
	// gateway; download_url works only from servers on the private network.
	InternetDownloadURL *string `json:"internet_download_url"`
}

// link is the export's download link: over the internet when there is one,
// unless privateNetwork asks for the private network's link.
func (e dbExport) link(privateNetwork bool) string {
	if !privateNetwork && str(e.InternetDownloadURL) != "" {
		return str(e.InternetDownloadURL)
	}
	return str(e.DownloadURL)
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func listDBExports(cmd *cobra.Command, c *api.Client, id string) ([]dbExport, []byte, error) {
	var resp struct {
		Exports []dbExport `json:"exports"`
	}
	raw, err := api.Get(ctx(cmd), c, "/databases/"+id+"/exports", &resp)
	return resp.Exports, raw, err
}

func newDBExportCmd(a *app) *cobra.Command {
	var output string
	var noWait, privateNetwork bool
	cmd := &cobra.Command{
		Use:   "export <database>",
		Short: "Export a database to a file you download",
		Long: `Export a database's data as one gzip-compressed SQL file and print a link
to download it. The link works for 24 hours; then the file is deleted.

The file holds every database with its tables, views, routines and triggers,
and the logins without their passwords. Restore it with psql or mysql as the
database's admin. The database keeps serving while it runs, a little slower.

It is billed once, when it succeeds: USD 0.011 per GB of the database's data,
not of the smaller file. With --output it also downloads the file, resuming
after a dropped connection, and checks its SHA-256.

The link works over the internet. --private-network prints the link that
works only from your servers on the private network instead.`,
		Example: `  pantech db export app
  pantech db export app --output app.sql.gz`,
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
			if err := a.confirm(fmt.Sprintf("Export %s? It is billed once it succeeds: USD 0.011 per GB of the database's data.", args[0])); err != nil {
				return err
			}
			var accepted api.Accepted
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/databases/" + id + "/export"}, &accepted)
			if err != nil {
				return err
			}
			if noWait {
				if a.out.JSON {
					a.out.RawJSON(res.Body)
					return nil
				}
				a.out.Line("%s", accepted.OperationID)
				a.out.Next("Then list its link", "pantech db exports "+args[0])
				return nil
			}
			steps := a.out.Steps()
			steps.Start("Exporting " + args[0])
			op, err := api.WaitOperation(ctx(cmd), c, accepted.OperationID, nil)
			if err != nil {
				steps.Fail("", "")
				return err
			}
			steps.Done("Exported "+args[0], "")
			exports, _, err := listDBExports(cmd, c, id)
			if err != nil {
				return err
			}
			var e *dbExport
			for i := range exports {
				if exports[i].OperationID == op.ID {
					e = &exports[i]
				}
			}
			if e == nil || e.link(privateNetwork) == "" {
				return fmt.Errorf("the export finished but has no download link; see pantech db exports %s", args[0])
			}
			if a.out.JSON {
				a.out.Value(e)
			} else {
				a.out.Line("%s", e.link(privateNetwork))
				a.out.Note("%s, data %s. The link works until %s; anyone who has it can download the data.",
					bytesText(e.SizeBytes), bytesText(e.DataBytes), str(e.ExpiresAt))
			}
			if output == "" {
				return nil
			}
			return a.downloadExport(cmd, *e, output, privateNetwork)
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "also download the file to this path")
	cmd.Flags().BoolVar(&noWait, "no-wait", false, "return the operation id once accepted")
	cmd.Flags().BoolVar(&privateNetwork, "private-network", false, "use the link for servers on the private network")
	return cmd
}

func newDBExportsCmd(a *app) *cobra.Command {
	var download, output string
	var privateNetwork bool
	cmd := &cobra.Command{
		Use:   "exports <database>",
		Short: "List a database's exports and their download links",
		Long: `List a database's exports, newest first. A finished export's link works for
24 hours. --download downloads one by its id, resuming after a dropped
connection, and checks its SHA-256.`,
		Example: `  pantech db exports app
  pantech db exports app --download dbx_06h7… --output app.sql.gz`,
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
			exports, raw, err := listDBExports(cmd, c, id)
			if err != nil {
				return err
			}
			if download != "" {
				for _, e := range exports {
					if e.ID == download {
						if output == "" {
							output = args[0] + ".sql.gz"
						}
						return a.downloadExport(cmd, e, output, privateNetwork)
					}
				}
				return fmt.Errorf("no export %s of %s; see pantech db exports %s", download, args[0], args[0])
			}
			if a.out.JSON {
				a.out.RawJSON(raw)
				return nil
			}
			if len(exports) == 0 {
				a.out.Note("No exports.")
				a.out.Next("Export it", "pantech db export "+args[0])
				return nil
			}
			rows := make([][]string, 0, len(exports))
			for _, e := range exports {
				size, until := "", ""
				if e.Status == "succeeded" {
					size = bytesText(e.SizeBytes)
					until = str(e.ExpiresAt)
					if str(e.DownloadURL) == "" {
						until = "expired"
					}
				}
				state := a.out.State(e.Status)
				if f := str(e.FailureCode); f != "" {
					state += " " + f
				}
				rows = append(rows, []string{e.ID, state, bytesText(e.DataBytes), size, e.CreatedAt, until})
			}
			a.out.Table([]string{"ID", "STATUS", "DATA", "FILE", "CREATED", "LINK UNTIL"}, rows)
			return nil
		},
	}
	cmd.Flags().StringVar(&download, "download", "", "download the export with this id")
	cmd.Flags().StringVarP(&output, "output", "o", "", "path for --download (default <database>.sql.gz)")
	cmd.Flags().BoolVar(&privateNetwork, "private-network", false, "with --download, use the link for servers on the private network")
	return cmd
}

// downloadHTTP fetches export files. It is not the API client: the link
// is signed on its own, and the API key must never go to the file's host.
var downloadHTTP = &http.Client{Timeout: 0}

const downloadAttempts = 8

// downloadExport writes the export to path, resuming with a Range request
// after a dropped connection, and checks the SHA-256 the platform recorded.
func (a *app) downloadExport(cmd *cobra.Command, e dbExport, path string, privateNetwork bool) error {
	link := e.link(privateNetwork)
	if link == "" {
		return fmt.Errorf("export %s has no download link (it is %s, or its link has expired)", e.ID, e.Status)
	}
	part := path + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	// A .part file left by an earlier run is resumed; the SHA-256 check
	// below catches one that belongs to another file.
	var have int64
	if st, err := f.Stat(); err == nil && st.Size() <= e.SizeBytes {
		have = st.Size()
	} else if err := f.Truncate(0); err != nil {
		return err
	}
	steps := a.out.Steps()
	steps.Start("Downloading to " + path)
	for attempt := 1; ; attempt++ {
		have, err = fetchFrom(ctx(cmd), f, link, have)
		if err == nil && have >= e.SizeBytes {
			break
		}
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		var fatal *downloadError
		if errors.As(err, &fatal) || attempt == downloadAttempts || ctx(cmd).Err() != nil {
			steps.Fail("", "")
			return fmt.Errorf("download stopped at %s of %s: %w; run the same command again to resume", bytesText(have), bytesText(e.SizeBytes), err)
		}
		select {
		case <-ctx(cmd).Done():
		case <-time.After(time.Duration(attempt) * time.Second):
		}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if want := str(e.SHA256); want != "" {
		got, err := fileSHA256(part)
		if err != nil {
			return err
		}
		if got != want {
			steps.Fail("", "")
			_ = os.Remove(part)
			return fmt.Errorf("the downloaded file does not match its SHA-256 (%s); it was removed, download it again", want)
		}
	}
	if err := os.Rename(part, path); err != nil {
		return err
	}
	steps.Done("Downloaded "+path, bytesText(have))
	return nil
}

// downloadError is a refusal that another attempt will not change.
type downloadError struct{ status int }

func (e *downloadError) Error() string {
	if e.status == http.StatusForbidden {
		return "the link was refused (it may have expired)"
	}
	return "the link answered " + strconv.Itoa(e.status)
}

// fetchFrom appends the file from offset to f and returns how many bytes
// f then holds.
func fetchFrom(c context.Context, f *os.File, link string, offset int64) (int64, error) {
	req, err := http.NewRequestWithContext(c, http.MethodGet, link, nil)
	if err != nil {
		return offset, err
	}
	req.Header.Set("User-Agent", "pantech-cli/"+Version)
	if offset > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	res, err := downloadHTTP.Do(req)
	if err != nil {
		return offset, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusPartialContent && offset > 0:
	case res.StatusCode == http.StatusOK:
		// The whole file: start over.
		offset = 0
		if err := f.Truncate(0); err != nil {
			return 0, err
		}
	case res.StatusCode == http.StatusRequestedRangeNotSatisfiable:
		return offset, nil
	case res.StatusCode >= 500:
		return offset, fmt.Errorf("the link answered %d", res.StatusCode)
	default:
		return offset, &downloadError{status: res.StatusCode}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return offset, err
	}
	n, err := io.Copy(f, res.Body)
	return offset + n, err
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
