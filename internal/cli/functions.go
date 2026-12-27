package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

var functionKind = kind{prefix: "fn_", path: "/functions", noun: "function", listCmd: "pantech functions list", noSearch: true}

const (
	functionInlineMax = 256 << 10
	functionZipMax    = 25 << 20
)

func newFunctionsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "functions",
		Aliases: []string{"function", "fn"},
		Short:   "Serverless functions: create, deploy, invoke, logs, versions, keys, schedules, secrets",
		Long: `Serverless functions run your code on each request to its own HTTPS URL, on a
schedule, or when you invoke them, and stop when idle.

  1. pantech functions create hello --public
  2. pantech functions deploy hello ./hello --runtime nodejs24
  3. curl https://hello-<project code>.fn.pantechdynamics.com/

deploy takes one file, a folder (zipped for you; package.json or
requirements.txt dependencies install at build) or a .zip. Functions are named
by id (fn_…) or by name.

Secrets every function gets, changed without a deploy:
  pantech functions secrets set STRIPE_KEY=sk_live_...`,
	}
	cmd.AddCommand(newFunctionsListCmd(a), newFunctionsGetCmd(a), newFunctionsCreateCmd(a), newFunctionsUpdateCmd(a),
		newFunctionsDeleteCmd(a), newFunctionsDeployCmd(a), newFunctionsVersionsCmd(a), newFunctionsRollbackCmd(a),
		newFunctionsInvokeCmd(a), newFunctionsAsyncCmd(a), newFunctionsLogsCmd(a), newFunctionsMetricsCmd(a), newFunctionsKeysCmd(a),
		newFunctionsSchedulesCmd(a), newFunctionsSecretsCmd(a))
	return cmd
}

// functionError adds what to run next to the API's function errors.
func functionError(err error) error {
	switch {
	case api.IsCode(err, "FUNCTIONS_UNAVAILABLE"):
		return fmt.Errorf("%w\nServerless functions are switched off for this organization", err)
	case api.IsCode(err, "FUNCTION_NOT_FOUND"):
		return fmt.Errorf("%w\nSee: pantech functions list", err)
	case api.IsCode(err, "FUNCTION_NOT_SERVING"):
		return fmt.Errorf("%w\nDeploy code first: pantech functions deploy <function> <path> --runtime nodejs24", err)
	case api.IsCode(err, "FUNCTION_NOTHING_TO_REUSE"):
		return fmt.Errorf("%w\nDeploy code first: pantech functions deploy <function> <path> --runtime nodejs24", err)
	case api.IsCode(err, "FUNCTION_SECRETS_LIMIT_REACHED"):
		return fmt.Errorf("%w\nRemove one first: pantech functions secrets unset <NAME>", err)
	case api.IsCode(err, "FUNCTION_LIMIT_REACHED"):
		return fmt.Errorf("%w\nDelete one first: pantech functions delete <function>", err)
	case api.IsCode(err, "ACCOUNT_NOT_ACTIVE"), api.IsCode(err, "ACCOUNT_SUSPENDED"):
		return fmt.Errorf("%w\nSee: pantech billing", err)
	}
	return err
}

func resolveFunction(cmd *cobra.Command, c *api.Client, ref string) (string, error) {
	return resolve[api.Function](cmd, c, functionKind, ref, func(f api.Function) (string, string) { return f.ID, f.Name })
}

func functionPath(id string) string { return "/functions/" + url.PathEscape(id) }

func functionDetail(f *api.Function) output.Detail {
	access := "callers send a key"
	if f.Auth == "public" {
		access = "anyone with the URL"
	}
	serving := "nothing yet"
	if f.ActiveVersion > 0 {
		serving = "version " + strconv.Itoa(f.ActiveVersion)
	}
	return output.Detail{
		Title:    f.Name,
		Subtitle: f.ID,
		Sections: [][]output.Pair{
			urlPairs(f, access),
			{{"Serving", serving}, {"Latest version", strconv.Itoa(f.LatestVersion)}, {"Concurrency", strconv.Itoa(f.MaxConcurrency)}},
		},
		Next: [][2]string{{"Deploy", "pantech functions deploy " + f.Name + " <path> --runtime nodejs24"}, {"Call", "curl " + f.URL}},
	}
}

// urlPairs is the URL, the default URL when it differs, access and zone.
func urlPairs(f *api.Function, access string) []output.Pair {
	pairs := []output.Pair{{"URL", f.URL}}
	if f.DefaultURL != "" && f.DefaultURL != f.URL {
		pairs = append(pairs, output.Pair{"Default URL", f.DefaultURL})
	}
	return append(pairs, output.Pair{"Access", access}, output.Pair{"Zone", f.ZoneID})
}

func (a *app) printFunction(f *api.Function, raw []byte) {
	switch {
	case a.out.JSON:
		a.out.RawJSON(raw)
	case a.out.Quiet:
		a.out.Line("%s", output.Clean(f.ID))
	default:
		a.out.Print(functionDetail(f))
	}
}

func newFunctionsListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List functions", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			fns, raw, err := listItems[api.Function](cmd, c, "/functions", nil)
			if err != nil {
				return functionError(err)
			}
			if printList(a, fns, raw, func(f api.Function) string { return f.ID }, "No functions yet.", "pantech functions create hello") {
				return nil
			}
			rows := make([][]string, len(fns))
			for i, f := range fns {
				serving := "-"
				if f.ActiveVersion > 0 {
					serving = "v" + strconv.Itoa(f.ActiveVersion)
				}
				rows[i] = []string{a.out.Dim(f.ID), f.Name, f.URL, f.Auth, serving}
			}
			a.out.Table([]string{"id", "name", "url", "access", "serving"}, rows)
			a.out.Summary(count(len(fns), "function"))
			return nil
		},
	}
}

func newFunctionsGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "get <function>", Short: "Show a function", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			var f api.Function
			body, err := api.Get(ctx(cmd), c, functionPath(id), &f)
			if err != nil {
				return functionError(err)
			}
			a.printFunction(&f, body)
			return nil
		},
	}
}

func newFunctionsCreateCmd(a *app) *cobra.Command {
	var zone string
	var public bool
	var concurrency int
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a function and get its URL",
		Long: `Create a function: 1 to 63 lower-case letters, digits and hyphens. It answers on
its own URL once its first deploy builds. Callers need one of its keys unless
--public.`,
		Example: `  pantech functions create orders-webhook
  pantech functions create hello --public --max-concurrency 20`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"name": args[0], "zone_id": zone}
			if public {
				body["auth"] = "public"
			}
			if concurrency != 0 {
				body["max_concurrency"] = concurrency
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			var f api.Function
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: "/functions", Body: body}, &f)
			if err != nil {
				return functionError(api.AsFlags(err, map[string]string{"name": "<name>", "zone_id": "--zone", "max_concurrency": "--max-concurrency"}))
			}
			if !a.out.JSON && !a.out.Quiet {
				a.out.Success("Created %s at %s.", f.Name, f.URL)
				a.out.Next("Deploy code", "pantech functions deploy "+f.Name+" <file, folder or zip> --runtime nodejs24")
				return nil
			}
			a.printFunction(&f, res.Body)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&zone, "zone", "af-abj-1", "the zone it runs in")
	f.BoolVar(&public, "public", false, "anyone with the URL may call it (default: callers need a key)")
	f.IntVar(&concurrency, "max-concurrency", 0, "the most calls at once, 1 to 50 (default 10)")
	return cmd
}

func newFunctionsUpdateCmd(a *app) *cobra.Command {
	var access string
	var concurrency int
	cmd := &cobra.Command{
		Use:     "update <function>",
		Short:   "Change who may call a function, or its concurrency",
		Example: "  pantech functions update hello --access public\n  pantech functions update hello --max-concurrency 25",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{}
			switch access {
			case "":
			case "key", "public":
				body["auth"] = access
			default:
				return &usageError{errors.New("--access must be key or public"), cmd}
			}
			if concurrency != 0 {
				body["max_concurrency"] = concurrency
			}
			if len(body) == 0 {
				return &usageError{errors.New("give --access, --max-concurrency or both"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if access == "public" {
				if err := a.confirm(fmt.Sprintf("Make %s public? Anyone with its URL can call it, with no key.", args[0])); err != nil {
					return err
				}
			}
			var f api.Function
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: functionPath(id), Body: body}, &f)
			if err != nil {
				return functionError(api.AsFlags(err, map[string]string{"auth": "--access", "max_concurrency": "--max-concurrency"}))
			}
			a.printFunction(&f, res.Body)
			return nil
		},
	}
	cmd.Flags().StringVar(&access, "access", "", "key (callers send a key) or public (anyone with the URL)")
	cmd.Flags().IntVar(&concurrency, "max-concurrency", 0, "the most calls at once, 1 to 50")
	return cmd
}

func newFunctionsDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "delete <function>", Aliases: []string{"rm"}, Short: "Delete a function and every version of it", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if err := a.confirm(fmt.Sprintf("Delete function %s and every version of it? Its URL stops answering. This cannot be undone.", args[0])); err != nil {
				return err
			}
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: functionPath(id)}, nil)
			if err != nil {
				return functionError(err)
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case !a.out.Quiet:
				a.out.Success("Deleting %s.", args[0])
			}
			return nil
		},
	}
}

// parseEnv reads NAME=VALUE pairs into variables.
func parseEnv(pairs []string, secret bool) ([]api.FunctionEnvVar, error) {
	out := make([]api.FunctionEnvVar, 0, len(pairs))
	for i, p := range pairs {
		name, value, ok := strings.Cut(p, "=")
		if !ok || name == "" {
			if secret {
				// Never echo what may be a secret value.
				return nil, fmt.Errorf("number %d must be NAME=VALUE (not shown, as it may hold a secret)", i+1)
			}
			return nil, fmt.Errorf("%q must be NAME=VALUE", p)
		}
		out = append(out, api.FunctionEnvVar{Name: name, Value: value, Secret: secret})
	}
	return out, nil
}

// readEnvFile reads a .env file: NAME=VALUE lines, with blank lines and
// # comments skipped, an optional "export " prefix, and a value in matching
// single or double quotes taken as it is inside them.
func readEnvFile(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pairs []string
	for i, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		name, value, ok := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("%s line %d must be NAME=VALUE", path, i+1)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		pairs = append(pairs, name+"="+value)
	}
	return pairs, nil
}

// skipInZip are folders a build makes or a repository keeps: never uploaded.
var skipInZip = map[string]bool{".git": true, "node_modules": true, "__pycache__": true, ".venv": true, "venv": true, ".DS_Store": true}

// zipFolder zips a folder's files (not the folder itself), leaving out
// skipInZip and anything that is not a regular file or folder.
func zipFolder(dir string) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if skipInZip[d.Name()] && path != dir {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		f, err := w.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		_, err = io.Copy(f, src)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func newFunctionsDeployCmd(a *app) *cobra.Command {
	var runtime, handler string
	var memory, timeout int
	var envs, secrets, keep []string
	var envFile string
	var noWait, reuse bool
	cmd := &cobra.Command{
		Use:   "deploy <function> [file, folder or .zip]",
		Short: "Deploy code as a new version, and wait for it to serve",
		Long: `Deploy a new version. <path> is one source file (up to 256 KiB), a folder
(zipped for you, leaving out .git, node_modules, __pycache__ and virtualenvs)
or a .zip (up to 25 MiB, 250 MiB unpacked). With a package.json,
requirements.txt, go.mod, Gemfile or composer.json the dependencies install
when it builds; Go code is compiled then.

Runtimes: nodejs22, nodejs24, python3.12, python3.13, python3.14, bun1.3
(TypeScript and JavaScript), go1.27, ruby3.3 and php8.4. go1.25 still
deploys but is deprecated: move Go functions to go1.27. The version serving
keeps serving until the new one is ready, and if its build fails.

Every deploy carries its whole environment: pass each variable again, or
keep a secret from the serving version with --keep-secret NAME. --secret
values are stored encrypted and never shown again. Secrets every function
shares belong in "pantech functions secrets", which needs no deploy.

--reuse-code deploys the serving version's code again with new settings
(variables, memory, timeout, handler): leave out <path>.`,
		Example: `  pantech functions deploy hello index.mjs --runtime nodejs24
  pantech functions deploy api ./api --runtime python3.14 --handler app.handler --memory 512
  pantech functions deploy hooks hooks.zip --runtime nodejs22 --env API_URL=https://x.example --secret TOKEN="$TOKEN"
  pantech functions deploy edge ./edge --runtime bun1.3            # index.ts
  pantech functions deploy worker ./worker --runtime go1.27        # func Handler in package main
  pantech functions deploy site ./site --runtime php8.4 --handler index.handler
  pantech functions deploy api --reuse-code --runtime python3.14 --env-file .env --keep-secret DB_PASSWORD --memory 1024`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !slices.Contains(functionRuntimes, runtime) {
				return &usageError{fmt.Errorf("--runtime must be one of %s", strings.Join(functionRuntimes, ", ")), cmd}
			}
			switch {
			case reuse && len(args) == 2:
				return &usageError{errors.New("leave out <path> with --reuse-code: the serving version's code is deployed again"), cmd}
			case !reuse && len(args) == 1:
				return &usageError{errors.New("give the code to deploy (a file, folder or .zip), or pass --reuse-code to change only settings"), cmd}
			}
			if envFile != "" {
				fromFile, err := readEnvFile(envFile)
				if err != nil {
					return &usageError{fmt.Errorf("--env-file: %w", err), cmd}
				}
				envs = append(fromFile, envs...)
			}
			env, err := parseEnv(envs, false)
			if err != nil {
				return &usageError{fmt.Errorf("--env %w", err), cmd}
			}
			sec, err := parseEnv(secrets, true)
			if err != nil {
				return &usageError{fmt.Errorf("--secret %w", err), cmd}
			}
			env = append(env, sec...)
			for _, name := range keep {
				if name == "" || strings.Contains(name, "=") {
					return &usageError{fmt.Errorf("--keep-secret takes a NAME only, not %q", name), cmd}
				}
				env = append(env, api.FunctionEnvVar{Name: name, Secret: true, Keep: true})
			}
			// A later variable of the same name replaces an earlier one, so a
			// flag wins over the file.
			seen := map[string]int{}
			deduped := env[:0]
			for _, e := range env {
				if i, ok := seen[e.Name]; ok {
					deduped[i] = e
					continue
				}
				seen[e.Name] = len(deduped)
				deduped = append(deduped, e)
			}
			env = deduped
			spec := map[string]any{"runtime": runtime}
			if handler != "" {
				spec["handler"] = handler
			}
			if memory != 0 {
				spec["memory_mib"] = memory
			}
			if timeout != 0 {
				spec["timeout_seconds"] = timeout
			}
			if len(env) > 0 {
				spec["environment"] = env
			}
			var req api.Request
			if reuse {
				spec["reuse_code"] = true
				req = api.Request{Body: spec}
			} else if req, err = deployRequest(args[1], spec); err != nil {
				return &usageError{err, cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			req.Method, req.Path = http.MethodPost, functionPath(id)+"/deploy"
			var d api.FunctionDeployment
			res, err := c.Do(ctx(cmd), req, &d)
			if err != nil {
				return functionError(api.AsFlags(err, map[string]string{"runtime": "--runtime", "handler": "--handler",
					"memory_mib": "--memory", "timeout_seconds": "--timeout", "environment": "--env/--secret/--keep-secret", "source": "<path>", "code": "<path>",
					"reuse_code": "--reuse-code"}))
			}
			if n := d.Version.RuntimeNotice; n != nil && *n != "" {
				a.out.Warn("%s", *n)
			}
			if noWait {
				if a.out.JSON {
					a.out.RawJSON(res.Body)
				} else if !a.out.Quiet {
					a.out.Success("Version %d is building.", d.Version.Number)
					a.out.Next("Follow it", "pantech functions versions "+args[0])
				} else {
					a.out.Line("%d", d.Version.Number)
				}
				return nil
			}
			return a.waitForVersion(cmd, c, id, args[0], d.Version.Number)
		},
	}
	f := cmd.Flags()
	f.StringVar(&runtime, "runtime", "", "the language and version (required): "+strings.Join(functionRuntimes, ", "))
	f.StringVar(&handler, "handler", "", "file.export for Node.js, Bun and PHP (default index.handler) and Ruby (default handler.handler); module.function for Python (default main.handler); main.Name for Go (default main.Handler)")
	f.IntVar(&memory, "memory", 0, "MiB per instance: 128, 256, 512, 1024 or 2048 (default 128)")
	f.IntVar(&timeout, "timeout", 0, "seconds one request may run, 1 to 900 (default 30)")
	f.StringArrayVar(&envs, "env", nil, "an environment variable, NAME=VALUE; repeat for more")
	f.StringArrayVar(&secrets, "secret", nil, "a secret variable, NAME=VALUE, stored encrypted and never shown again; repeat for more")
	f.StringArrayVar(&keep, "keep-secret", nil, "keep this secret variable's value from the serving version, NAME; repeat for more")
	f.StringVar(&envFile, "env-file", "", "read environment variables from a .env file (NAME=VALUE lines); --env wins over it")
	f.BoolVar(&reuse, "reuse-code", false, "deploy the serving version's code again with these settings; leave out <path>")
	f.BoolVar(&noWait, "no-wait", false, "return once the build starts")
	_ = cmd.MarkFlagRequired("runtime")
	return cmd
}

// functionRuntimes are the runtimes a deploy may name: a language and its version.
var functionRuntimes = []string{"nodejs22", "nodejs24", "python3.12", "python3.13", "python3.14", "bun1.3", "go1.27", "go1.25", "ruby3.3", "php8.4"}

// deployRequest is the body for <path>: one file inline as JSON, a folder
// or a .zip as multipart (spec, then code).
func deployRequest(path string, spec map[string]any) (api.Request, error) {
	info, err := os.Stat(path)
	if err != nil {
		return api.Request{}, err
	}
	var zipBytes []byte
	switch {
	case info.IsDir():
		if zipBytes, err = zipFolder(path); err != nil {
			return api.Request{}, fmt.Errorf("zipping %s: %w", path, err)
		}
	case strings.HasSuffix(strings.ToLower(path), ".zip"):
		if info.Size() > functionZipMax {
			return api.Request{}, fmt.Errorf("%s is %s; a zip may be at most 25 MiB", path, bytesText(info.Size()))
		}
		if zipBytes, err = os.ReadFile(path); err != nil {
			return api.Request{}, err
		}
	default:
		if info.Size() > functionInlineMax {
			return api.Request{}, fmt.Errorf("%s is %s; one file may be at most 256 KiB: deploy its folder or a zip instead", path, bytesText(info.Size()))
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return api.Request{}, err
		}
		body := map[string]any{}
		for k, v := range spec {
			body[k] = v
		}
		body["source"] = map[string]string{"filename": filepath.Base(path), "content": string(content)}
		return api.Request{Body: body}, nil
	}
	if len(zipBytes) == 0 || len(zipBytes) > functionZipMax {
		return api.Request{}, fmt.Errorf("the zip of %s is %s; it must be 1 byte to 25 MiB", path, bytesText(int64(len(zipBytes))))
	}
	specJSON, err := json.Marshal(spec)
	if err != nil {
		return api.Request{}, err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("spec", string(specJSON)); err != nil {
		return api.Request{}, err
	}
	part, err := w.CreateFormFile("code", "code.zip")
	if err != nil {
		return api.Request{}, err
	}
	if _, err := part.Write(zipBytes); err != nil {
		return api.Request{}, err
	}
	if err := w.Close(); err != nil {
		return api.Request{}, err
	}
	return api.Request{RawBody: buf.Bytes(), ContentType: w.FormDataContentType()}, nil
}

// waitForVersion polls the versions until number is ready or failed.
func (a *app) waitForVersion(cmd *cobra.Command, c *api.Client, id, ref string, number int) error {
	steps := a.out.Steps()
	label := fmt.Sprintf("Building version %d", number)
	steps.Start(label)
	deadline := time.Now().Add(10 * time.Minute)
	for {
		var out struct {
			Data []api.FunctionVersion `json:"data"`
		}
		body, err := api.Get(ctx(cmd), c, functionPath(id)+"/versions", &out)
		if err != nil {
			steps.Fail(label, "")
			return functionError(err)
		}
		for _, v := range out.Data {
			if v.Number != number || v.State == "building" {
				continue
			}
			if v.State == "failed" {
				reason := "no reason given"
				if v.FailureReason != nil {
					reason = *v.FailureReason
				}
				steps.Fail(label, "")
				return fmt.Errorf("version %d failed to build: %s\nThe version serving before it still serves", number, output.Clean(reason))
			}
			steps.Done(label, "")
			switch {
			case a.out.JSON:
				a.out.RawJSON(body)
			case a.out.Quiet:
				a.out.Line("%d", number)
			default:
				a.out.Success("Version %d of %s is serving.", number, ref)
			}
			return nil
		}
		if time.Now().After(deadline) {
			steps.Fail(label, "")
			return fmt.Errorf("version %d is still building after 10 minutes\nSee: pantech functions versions %s", number, ref)
		}
		select {
		case <-ctx(cmd).Done():
			return ctx(cmd).Err()
		case <-time.After(2 * time.Second):
		}
	}
}

func newFunctionsVersionsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "versions <function>", Short: "List a function's versions, newest first", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			vs, raw, err := listItems[api.FunctionVersion](cmd, c, functionPath(id)+"/versions", nil)
			if err != nil {
				return functionError(err)
			}
			if printList(a, vs, raw, func(v api.FunctionVersion) string { return strconv.Itoa(v.Number) }, "No versions yet.", "pantech functions deploy "+args[0]+" <path> --runtime nodejs24") {
				return nil
			}
			rows := make([][]string, len(vs))
			for i, v := range vs {
				state := a.out.State(v.State)
				if v.Active {
					state += " (serving)"
				}
				if v.FailureReason != nil {
					state += ": " + output.Clean(*v.FailureReason)
				}
				rows[i] = []string{strconv.Itoa(v.Number), v.Runtime, v.Handler, strconv.Itoa(v.MemoryMiB) + " MiB", state, output.Ago(v.CreatedAt)}
			}
			a.out.Table([]string{"version", "runtime", "handler", "memory", "state", "deployed"}, rows)
			return nil
		},
	}
}

func newFunctionsRollbackCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use: "rollback <function> <version>", Aliases: []string{"activate"},
		Short: "Serve an earlier ready version at once, rebuilding nothing", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			n, err := strconv.Atoi(strings.TrimPrefix(args[1], "v"))
			if err != nil || n < 1 {
				return &usageError{errors.New("<version> must be a version number, such as 3"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if err := a.confirm(fmt.Sprintf("Serve version %d of %s in place of the current one, at once?", n, args[0])); err != nil {
				return err
			}
			var f api.Function
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: functionPath(id) + "/versions/" + strconv.Itoa(n) + "/activate"}, &f)
			if err != nil {
				return functionError(err)
			}
			a.printFunction(&f, res.Body)
			return nil
		},
	}
}

func newFunctionsInvokeCmd(a *app) *cobra.Command {
	var data string
	var async bool
	var maxRetries int
	var maxAge time.Duration
	cmd := &cobra.Command{
		Use:   "invoke <function>",
		Short: "Run a function once with an event and print what it returned",
		Long: `Run a function once and wait for its handler, up to 60 seconds. The event is
--data (JSON, or @file), else stdin when it is not a terminal, else {}. Billed
and logged like a call to its URL; it is sent once, never retried.

With --async the event (at most 256 KiB) is handed over and the command returns
at once with the invocation's id: the function runs it shortly, a failed
handler is tried again --max-retries times (0 to 2, default 2, after 1 and 2
minutes), and it expires after --max-age (1m to 6h, default 6h). A failure is
the function.async_invocation_failed webhook event. Follow it with
pantech functions async get.`,
		Example: `  pantech functions invoke hello --data '{"query":{"name":"Ada"}}'
  pantech functions invoke hello --data @event.json
  echo '{"ping":true}' | pantech functions invoke hello
  pantech functions invoke worker --async --data '{"order":42}' --max-retries 1 --max-age 30m`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			event, err := readEvent(data)
			if err != nil {
				return &usageError{err, cmd}
			}
			if !async && (cmd.Flags().Changed("max-retries") || cmd.Flags().Changed("max-age")) {
				return &usageError{errors.New("--max-retries and --max-age go with --async"), cmd}
			}
			q := url.Values{}
			if async {
				if len(event) > 256<<10 {
					return &usageError{errors.New("an --async event is at most 256 KiB"), cmd}
				}
				if cmd.Flags().Changed("max-retries") {
					if maxRetries < 0 || maxRetries > 2 {
						return &usageError{errors.New("--max-retries must be 0, 1 or 2"), cmd}
					}
					q.Set("max_retries", strconv.Itoa(maxRetries))
				}
				if cmd.Flags().Changed("max-age") {
					if maxAge < time.Minute || maxAge > 6*time.Hour || maxAge%time.Second != 0 {
						return &usageError{errors.New("--max-age must be whole seconds from 1m to 6h"), cmd}
					}
					q.Set("max_event_age_seconds", strconv.Itoa(int(maxAge/time.Second)))
				}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if async {
				var inv api.FunctionAsyncInvocation
				res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: functionPath(id) + "/async-invocations", Query: q, Body: event}, &inv)
				if err != nil {
					return functionError(err)
				}
				switch {
				case a.out.JSON:
					a.out.RawJSON(res.Body)
				case a.out.Quiet:
					a.out.Line("%s", inv.ID)
				default:
					a.out.Success("Queued %s: %s runs it shortly.", inv.ID, args[0])
					a.out.Next("Follow it", "pantech functions async get "+args[0]+" "+inv.ID)
				}
				return nil
			}
			var r api.FunctionInvokeResult
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: functionPath(id) + "/invocations", Body: event, NoRetry: true}, &r)
			if err != nil {
				return functionError(err)
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			a.out.Line("%s", string(r.Response))
			if !a.out.Quiet {
				a.out.Note("%s in %.0f ms on version %d (request %s)", r.Outcome, r.DurationMS, r.Version, r.RequestID)
			}
			if r.Outcome != "ok" {
				return fmt.Errorf("the call ended %s\nSee its output: pantech functions logs %s --request %s", r.Outcome, args[0], r.RequestID)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&data, "data", "", "the event: JSON, or @file to read it from a file")
	cmd.Flags().BoolVar(&async, "async", false, "hand the event over and return at once; the function runs it shortly, with retries")
	cmd.Flags().IntVar(&maxRetries, "max-retries", 2, "with --async: how often a failed handler is tried again, 0 to 2")
	cmd.Flags().DurationVar(&maxAge, "max-age", 6*time.Hour, "with --async: how long it may wait for a successful run, 1m to 6h")
	return cmd
}

// newFunctionsAsyncCmd reads async invocations back.
func newFunctionsAsyncCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "async", Short: "Follow events handed to a function with invoke --async"}
	var status string
	list := &cobra.Command{
		Use: "list <function>", Aliases: []string{"ls"}, Short: "List a function's async invocations, newest first", Args: cobra.ExactArgs(1),
		Example: `  pantech functions async list worker
  pantech functions async list worker --status failed`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if status != "" && !slices.Contains([]string{"queued", "succeeded", "failed", "expired"}, status) {
				return &usageError{errors.New("--status must be queued, succeeded, failed or expired"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			var q url.Values
			if status != "" {
				q = url.Values{"status": {status}}
			}
			items, raw, err := listItems[api.FunctionAsyncInvocation](cmd, c, functionPath(id)+"/async-invocations", q)
			if err != nil {
				return functionError(err)
			}
			if printList(a, items, raw, func(i api.FunctionAsyncInvocation) string { return i.ID }, "No async invocations.", "") {
				return nil
			}
			rows := make([][]string, len(items))
			for i, it := range items {
				last := "-"
				if it.LastOutcome != nil {
					last = *it.LastOutcome
				}
				rows[i] = []string{a.out.Dim(it.ID), a.out.State(it.Status), strconv.Itoa(it.Attempts), last, output.Ago(&it.CreatedAt)}
			}
			a.out.Table([]string{"id", "status", "attempts", "last outcome", "accepted"}, rows)
			return nil
		},
	}
	list.Flags().StringVar(&status, "status", "", "only queued, succeeded, failed or expired")
	get := &cobra.Command{
		Use: "get <function> <invocation>", Short: "Show one async invocation", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			var inv api.FunctionAsyncInvocation
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: functionPath(id) + "/async-invocations/" + url.PathEscape(args[1])}, &inv)
			if err != nil {
				return functionError(err)
			}
			if a.out.JSON {
				a.out.RawJSON(res.Body)
				return nil
			}
			last, request := "-", "-"
			if inv.LastOutcome != nil {
				last = *inv.LastOutcome
			}
			if inv.LastRequestID != nil {
				request = *inv.LastRequestID
			}
			d := output.Detail{
				Title: inv.ID, State: a.out.State(inv.Status), Subtitle: args[0],
				Sections: [][]output.Pair{
					{{"Attempts", strconv.Itoa(inv.Attempts) + " of " + strconv.Itoa(inv.MaxRetries+1)}, {"Last outcome", last}, {"Last request", request}},
					{{"Accepted", output.When(&inv.CreatedAt)}, {"Next attempt", output.When(inv.NextAttemptAt)}, {"Finished", output.When(inv.FinishedAt)}},
				},
			}
			if inv.LastRequestID != nil {
				d.Next = [][2]string{{"Its output", "pantech functions logs " + args[0] + " --request " + *inv.LastRequestID}}
			}
			a.out.Print(d)
			return nil
		},
	}
	cmd.AddCommand(list, get)
	return cmd
}

func readEvent(data string) (json.RawMessage, error) {
	var raw []byte
	var err error
	switch {
	case strings.HasPrefix(data, "@"):
		raw, err = os.ReadFile(strings.TrimPrefix(data, "@"))
	case data != "":
		raw = []byte(data)
	default:
		// Piped stdin is the event; a terminal is never waited on.
		if f, ok := stdin.(*os.File); !ok || !term.IsTerminal(int(f.Fd())) {
			raw, err = io.ReadAll(io.LimitReader(stdin, 6<<20+1))
		}
	}
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if len(raw) > 6<<20 || !json.Valid(raw) {
		return nil, errors.New("the event must be JSON of at most 6 MiB")
	}
	return json.RawMessage(raw), nil
}

func newFunctionsLogsCmd(a *app) *cobra.Command {
	var outcome, search, request string
	var limit int
	var follow bool
	cmd := &cobra.Command{
		Use:   "logs <function>",
		Short: "Show a function's calls and what they printed (last 7 days)",
		Example: `  pantech functions logs hello
  pantech functions logs hello --outcome error --search timeout
  pantech functions logs hello --follow`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if request != "" {
				var inv api.FunctionInvocation
				body, err := api.Get(ctx(cmd), c, functionPath(id)+"/invocations/"+url.PathEscape(request), &inv)
				if err != nil {
					return functionError(err)
				}
				if a.out.JSON {
					a.out.RawJSON(body)
					return nil
				}
				a.printInvocation(&inv, true)
				return nil
			}
			q := url.Values{"limit": {strconv.Itoa(limit)}}
			if outcome != "" {
				q.Set("outcome", outcome)
			}
			if search != "" {
				q.Set("q", search)
			}
			seen := map[string]bool{}
			for first := true; ; first = false {
				var page struct {
					Data []api.FunctionInvocation `json:"data"`
				}
				res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: functionPath(id) + "/invocations", Query: q}, &page)
				if err != nil {
					return functionError(err)
				}
				body := res.Body
				if a.out.JSON && !follow {
					a.out.RawJSON(body)
					return nil
				}
				// Newest first from the API; printed oldest first, as a log reads.
				for i := len(page.Data) - 1; i >= 0; i-- {
					inv := page.Data[i]
					if seen[inv.RequestID] {
						continue
					}
					seen[inv.RequestID] = true
					if a.out.JSON {
						line, _ := json.Marshal(inv)
						a.out.Line("%s", line)
						continue
					}
					a.printInvocation(&inv, false)
				}
				if first && len(page.Data) == 0 && !a.out.JSON {
					a.out.Note("No calls in the last 7 days%s.", map[bool]string{true: " that match", false: ""}[outcome != "" || search != ""])
				}
				if !follow {
					return nil
				}
				select {
				case <-ctx(cmd).Done():
					return nil
				case <-time.After(2 * time.Second):
				}
			}
		},
	}
	f := cmd.Flags()
	f.StringVar(&outcome, "outcome", "", "only ok, error, timeout or crashed calls")
	f.StringVar(&search, "search", "", "only calls that printed this text (case-sensitive)")
	f.StringVar(&request, "request", "", "show one call, by its request id, with every line it printed")
	f.IntVar(&limit, "limit", 20, "how many recent calls")
	f.BoolVarP(&follow, "follow", "f", false, "keep printing new calls until Ctrl-C")
	return cmd
}

func (a *app) printInvocation(inv *api.FunctionInvocation, withLines bool) {
	if a.out.Quiet {
		a.out.Line("%s", output.Clean(inv.RequestID))
		return
	}
	a.out.Line("%s  %s  %d  %.0f ms  v%d  %s", output.Clean(inv.StartedAt), a.out.State(inv.Outcome), inv.Status, inv.DurationMS, inv.Version, a.out.Dim(inv.RequestID))
	for _, l := range inv.Lines {
		a.out.Line("    %s", output.Clean(l.Text))
	}
	if !withLines && inv.LineCount > 0 {
		a.out.Line("    %s", a.out.Dim(fmt.Sprintf("%d lines: --request %s", inv.LineCount, inv.RequestID)))
	}
}

func newFunctionsMetricsCmd(a *app) *cobra.Command {
	var period string
	cmd := &cobra.Command{
		Use: "metrics <function>", Short: "Show calls, errors, durations and cold starts", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch period {
			case "1h", "6h", "24h", "7d", "14d":
			default:
				return &usageError{errors.New("--period must be 1h, 6h, 24h, 7d or 14d"), cmd}
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			var m api.FunctionMetrics
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodGet, Path: functionPath(id) + "/metrics", Query: url.Values{"period": {period}}}, &m)
			if err != nil {
				return functionError(err)
			}
			body := res.Body
			if a.out.JSON {
				a.out.RawJSON(body)
				return nil
			}
			ms := func(v *float64) string {
				if v == nil {
					return "-"
				}
				return fmt.Sprintf("%.0f ms", *v)
			}
			t := m.Total
			a.out.Print(output.Detail{
				Title:    args[0],
				Subtitle: "last " + m.Period,
				Sections: [][]output.Pair{
					{{"Calls", strconv.Itoa(t.Requests)}, {"Errors", strconv.Itoa(t.Errors)}, {"Timeouts", strconv.Itoa(t.Timeouts)}, {"Crashes", strconv.Itoa(t.Crashes)}},
					{{"Throttled (429)", strconv.Itoa(t.Throttled)}, {"Busy (503)", strconv.Itoa(t.Busy)}, {"Cold starts", strconv.Itoa(t.ColdStarts)}},
					{{"p50", ms(t.P50MS)}, {"p95", ms(t.P95MS)}, {"p99", ms(t.P99MS)}},
					{{"This month", fmt.Sprintf("%d requests, %.2f GiB-seconds", m.Month.Requests, m.Month.GiBSeconds)}},
				},
			})
			return nil
		},
	}
	cmd.Flags().StringVar(&period, "period", "24h", "1h, 6h, 24h, 7d or 14d")
	return cmd
}

func newFunctionsKeysCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "keys", Aliases: []string{"key"}, Short: "Keys callers send to a function: list, create, revoke"}
	list := &cobra.Command{
		Use: "list <function>", Aliases: []string{"ls"}, Short: "List keys (never the keys themselves)", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			keys, raw, err := listItems[api.FunctionKey](cmd, c, functionPath(id)+"/keys", nil)
			if err != nil {
				return functionError(err)
			}
			if printList(a, keys, raw, func(k api.FunctionKey) string { return k.ID }, "No keys yet.", "pantech functions keys create "+args[0]+" --name ci") {
				return nil
			}
			rows := make([][]string, len(keys))
			for i, k := range keys {
				state := "active"
				if k.RevokedAt != nil {
					state = "revoked " + output.Ago(k.RevokedAt)
				}
				rows[i] = []string{a.out.Dim(k.ID), k.Name, "…" + k.Hint, state, output.Ago(k.CreatedAt)}
			}
			a.out.Table([]string{"id", "name", "ends", "state", "created"}, rows)
			return nil
		},
	}
	var name string
	create := &cobra.Command{
		Use:   "create <function> --name NAME",
		Short: "Create a key; prints it once",
		Long: `Create a key. It is printed once, alone on stdout, and never shown again: store
it now. Callers send it as "Authorization: Bearer <key>" or "X-Function-Key: <key>".`,
		Example: "  (umask 077; pantech functions keys create orders-webhook --name stripe > key.txt)   # only you can read the file",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			var k api.FunctionKey
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: functionPath(id) + "/keys", Body: map[string]string{"name": name}}, &k)
			if err != nil {
				return functionError(api.AsFlags(err, map[string]string{"name": "--name"}))
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
				return nil
			case k.Key == "":
				return fmt.Errorf("the API returned no key for %s: revoke it (pantech functions keys revoke %s %s) and create another", k.ID, args[0], k.ID)
			}
			if !a.out.Quiet {
				a.out.Success("Created key %s (%s).", k.Name, k.ID)
				a.out.Note("The key, shown once and never again. Store it now:")
			}
			a.out.Line("%s", k.Key)
			return nil
		},
	}
	create.Flags().StringVar(&name, "name", "", "a name saying who uses it, such as stripe or ci (required)")
	_ = create.MarkFlagRequired("name")
	revoke := &cobra.Command{
		Use: "revoke <function> <key id>", Aliases: []string{"rm", "delete"}, Short: "Revoke a key; callers using it are refused at once", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if err := a.confirm(fmt.Sprintf("Revoke key %s of %s? Callers using it are refused at once.", args[1], args[0])); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: functionPath(id) + "/keys/" + url.PathEscape(args[1])}, nil); err != nil {
				return functionError(err)
			}
			if !a.out.JSON && !a.out.Quiet {
				a.out.Success("Revoked %s.", args[1])
			}
			return nil
		},
	}
	cmd.AddCommand(list, create, revoke)
	return cmd
}

func newFunctionsSchedulesCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "schedules", Aliases: []string{"schedule", "cron"}, Short: "Call a function on a cron or rate schedule"}
	list := &cobra.Command{
		Use: "list <function>", Aliases: []string{"ls"}, Short: "List a function's schedules", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			ss, raw, err := listItems[api.FunctionSchedule](cmd, c, functionPath(id)+"/schedules", nil)
			if err != nil {
				return functionError(err)
			}
			if printList(a, ss, raw, func(s api.FunctionSchedule) string { return s.ID }, "No schedules.", "pantech functions schedules create "+args[0]+" --cron \"0 6 * * *\"") {
				return nil
			}
			rows := make([][]string, len(ss))
			for i, s := range ss {
				last := "-"
				if s.LastOutcome != nil {
					last = *s.LastOutcome + " " + output.Ago(s.LastRunAt)
				}
				rows[i] = []string{a.out.Dim(s.ID), s.Expression, s.TimeZone, a.out.State(s.State), output.When(s.NextRunAt), last}
			}
			a.out.Table([]string{"id", "expression", "time zone", "state", "next run", "last run"}, rows)
			return nil
		},
	}
	var cron, tz, input, description string
	create := &cobra.Command{
		Use:   "create <function> --cron EXPRESSION",
		Short: "Add a schedule (at most 10 per function)",
		Long: `Add a schedule. --cron is five-field cron (0 6 * * 1-5), @hourly, @daily,
@weekly or @monthly, or rate(N minutes|hours|days). It is read in --tz (UTC by
default). Runs arrive at least once, each with a stable event_id.`,
		Example: `  pantech functions schedules create report --cron "0 6 * * 1-5" --tz Africa/Lagos
  pantech functions schedules create sync --cron "rate(15 minutes)" --input '{"full":false}'`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"expression": cron}
			if tz != "" {
				body["time_zone"] = tz
			}
			if description != "" {
				body["description"] = description
			}
			if input != "" {
				if !json.Valid([]byte(input)) {
					return &usageError{errors.New("--input must be JSON"), cmd}
				}
				body["input"] = json.RawMessage(input)
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			var s api.FunctionSchedule
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPost, Path: functionPath(id) + "/schedules", Body: body}, &s)
			if err != nil {
				return functionError(api.AsFlags(err, map[string]string{"expression": "--cron", "time_zone": "--tz", "input": "--input"}))
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case a.out.Quiet:
				a.out.Line("%s", output.Clean(s.ID))
			default:
				a.out.Success("Scheduled %s (%s, %s). Next run %s.", s.ID, s.Expression, s.TimeZone, output.When(s.NextRunAt))
			}
			return nil
		},
	}
	cf := create.Flags()
	cf.StringVar(&cron, "cron", "", "cron, @daily-style or rate(...) expression (required)")
	cf.StringVar(&tz, "tz", "", "IANA time zone, such as Africa/Lagos (default UTC)")
	cf.StringVar(&input, "input", "", "JSON handed to the function as the event's input")
	cf.StringVar(&description, "description", "", "a note for the team")
	_ = create.MarkFlagRequired("cron")
	setState := func(use, state, short string) *cobra.Command {
		return &cobra.Command{
			Use: use + " <function> <schedule id>", Short: short, Args: cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				c, err := a.client()
				if err != nil {
					return err
				}
				id, err := resolveFunction(cmd, c, args[0])
				if err != nil {
					return functionError(err)
				}
				var s api.FunctionSchedule
				res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPatch, Path: functionPath(id) + "/schedules/" + url.PathEscape(args[1]), Body: map[string]string{"state": state}}, &s)
				if err != nil {
					return functionError(err)
				}
				switch {
				case a.out.JSON:
					a.out.RawJSON(res.Body)
				case !a.out.Quiet:
					a.out.Success("Schedule %s is %s.", s.ID, s.State)
				}
				return nil
			},
		}
	}
	del := &cobra.Command{
		Use: "delete <function> <schedule id>", Aliases: []string{"rm"}, Short: "Delete a schedule", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			id, err := resolveFunction(cmd, c, args[0])
			if err != nil {
				return functionError(err)
			}
			if err := a.confirm(fmt.Sprintf("Delete schedule %s of %s? It stops calling the function (pause keeps it instead).", args[1], args[0])); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: functionPath(id) + "/schedules/" + url.PathEscape(args[1])}, nil); err != nil {
				return functionError(err)
			}
			if !a.out.JSON && !a.out.Quiet {
				a.out.Success("Deleted %s.", args[1])
			}
			return nil
		},
	}
	cmd.AddCommand(list, create, setState("pause", "paused", "Pause a schedule"), setState("resume", "active", "Resume a paused schedule"), del)
	return cmd
}

func newFunctionsSecretsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use: "secrets", Aliases: []string{"secret"}, Short: "Secrets every function gets as environment variables: list, set, unset",
		Long: `Secrets every function of the organization gets as environment variables,
changed without a deploy: running copies restart with the new values within
about a minute. A function's own variable of the same name wins. Values are
stored encrypted and never shown again; list shows names and when they
changed. At most 100 secrets, 4 KiB each and 32 KiB in all.`,
	}
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List secrets by name (never their values)", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			secrets, raw, err := listItems[api.FunctionSecret](cmd, c, "/function-secrets", nil)
			if err != nil {
				return functionError(err)
			}
			if printList(a, secrets, raw, func(s api.FunctionSecret) string { return s.Name }, "No secrets yet.", "pantech functions secrets set NAME=VALUE") {
				return nil
			}
			rows := make([][]string, len(secrets))
			for i, s := range secrets {
				digest := s.Digest
				if len(digest) > 12 {
					digest = digest[:12]
				}
				changed := s.UpdatedAt
				rows[i] = []string{s.Name, a.out.Dim(digest), output.Ago(&changed)}
			}
			a.out.Table([]string{"name", "digest", "changed"}, rows)
			return nil
		},
	}
	var envFile string
	var fromStdin bool
	set := &cobra.Command{
		Use:   "set [NAME=VALUE ...]",
		Short: "Add or replace secrets; every function gets them within about a minute",
		Long: `Add or replace secrets, all or none; secrets not named stay as they are.
Names are letters, digits and underscores, not starting with a digit or
PANTECH_ (the built-in variables). To keep a value out of your shell history,
read it from stdin with --stdin, or from a .env file with --env-file.`,
		Example: `  pantech functions secrets set STRIPE_KEY=sk_live_... SENTRY_DSN=https://...
  pantech functions secrets set --env-file .env.production
  printf %s "$DB_PASSWORD" | pantech functions secrets set DB_PASSWORD --stdin`,
		RunE: func(cmd *cobra.Command, args []string) error {
			pairs := args
			if fromStdin {
				if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.Contains(args[0], "=") {
					return &usageError{errors.New("--stdin takes exactly one NAME, whose value is read from stdin"), cmd}
				}
				raw, err := io.ReadAll(io.LimitReader(stdin, 4<<10+1))
				if err != nil {
					return err
				}
				if len(raw) > 4<<10 {
					return &usageError{errors.New("a secret may be at most 4 KiB"), cmd}
				}
				pairs = []string{args[0] + "=" + strings.TrimRight(string(raw), "\r\n")}
			}
			if envFile != "" {
				fromFile, err := readEnvFile(envFile)
				if err != nil {
					return &usageError{fmt.Errorf("--env-file: %w", err), cmd}
				}
				pairs = append(fromFile, pairs...)
			}
			if len(pairs) == 0 {
				return &usageError{errors.New("name at least one secret: NAME=VALUE, --env-file or NAME --stdin"), cmd}
			}
			byName := map[string]int{}
			var body []map[string]string
			for i, p := range pairs {
				name, value, ok := strings.Cut(p, "=")
				if !ok || name == "" {
					// Never echo what may be a secret value.
					return &usageError{fmt.Errorf("secret number %d must be NAME=VALUE (not shown, as it may hold a secret)", i+1), cmd}
				}
				if i, ok := byName[name]; ok {
					body[i]["value"] = value
					continue
				}
				byName[name] = len(body)
				body = append(body, map[string]string{"name": name, "value": value})
			}
			c, err := a.client()
			if err != nil {
				return err
			}
			res, err := c.Do(ctx(cmd), api.Request{Method: http.MethodPut, Path: "/function-secrets", Body: map[string]any{"secrets": body}}, nil)
			if err != nil {
				return functionError(api.AsFlags(err, map[string]string{"secrets": "NAME=VALUE"}))
			}
			switch {
			case a.out.JSON:
				a.out.RawJSON(res.Body)
			case !a.out.Quiet:
				a.out.Success("Set %d secret(s). Functions get them within about a minute.", len(body))
			}
			return nil
		},
	}
	set.Flags().StringVar(&envFile, "env-file", "", "read NAME=VALUE lines from a .env file")
	set.Flags().BoolVar(&fromStdin, "stdin", false, "read the value of the one NAME given from stdin")
	unset := &cobra.Command{
		Use: "unset <NAME>", Aliases: []string{"rm", "delete"}, Short: "Remove a secret; functions stop getting it within about a minute", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := a.client()
			if err != nil {
				return err
			}
			if err := a.confirm(fmt.Sprintf("Remove secret %s? Every function stops getting it within about a minute.", args[0])); err != nil {
				return err
			}
			if _, err := c.Do(ctx(cmd), api.Request{Method: http.MethodDelete, Path: "/function-secrets/" + url.PathEscape(args[0])}, nil); err != nil {
				if api.IsCode(err, "FUNCTION_SECRET_NOT_FOUND") {
					return fmt.Errorf("%w\nSee: pantech functions secrets list", err)
				}
				return functionError(err)
			}
			if !a.out.JSON && !a.out.Quiet {
				a.out.Success("Removed %s.", args[0])
			}
			return nil
		},
	}
	cmd.AddCommand(list, set, unset)
	return cmd
}
