# Changelog

What changed in each version of the Pantech CLI. `pantech upgrade` installs the
latest.

Every pull request that changes what the CLI does adds a line under
**Unreleased**. Releasing turns that heading into the version and its date; the
release workflow refuses a tag that has no section here.

## Unreleased

- Databases: `pantech db get` shows a MySQL or MariaDB database's fallback port beside its endpoint while it is reached by its host name on 3306, and its connect command now works there: `mysql … --ssl-mode=REQUIRED --tls-sni-servername=<host>` for MySQL (the mysql command line before 8.1 has no such option: use the fallback port), and the `mariadb` command line for MariaDB.
- Functions: `--runtime go1.27` (Go 1.27). `go1.25` still deploys but is deprecated; a deploy to it prints the API's notice saying to move to `go1.27`.

## v0.21.0 — 2026-12-27

- Custom images: `pantech images create --name <name> --from-instance <stopped vm>` (or `--from-snapshot`) makes an image of a VM's main disk, `--wait` waits until it is available; `pantech images list [--visibility all|public|private] | get | update | delete` manage them. `pantech images` on its own still lists images, with a new type column. Launch from one with `pantech vm create --image-id <image>` (by id or name). Billed per GiB-month at the snapshot rate, so creating one asks first. Enabled per organization.
- `pantech vm create --user-data @cloud-init.yaml` (or `@-`, or the text itself) runs cloud-init on first boot. It is sent as written, never base64, checked before anything is ordered (at most 10 KiB of UTF-8 in a format cloud-init recognises), and never printed; `pantech vm get` shows only that the VM has user data.
- `pantech vm rebuild <vm> [--image <slug> | --image-id <image>] [--user-data @file]` erases a VM's main disk and reinstalls it, after asking.
- One-click apps: `pantech apps list | get`, `pantech vm create --app <slug>` with `--app-admin-email`, `--app-domain`, `--app-admin-cidr` and `--app-public-ip`, and `pantech vm app show | password | open-admin <vm>`. `vm app password` shows a preseeded app's generated password once, never retries the request, and refuses to print it when stdout is not a terminal unless `--yes`.
- Managed Valkey: `pantech db create --engine valkey [--eviction-policy …]`, `pantech db update <db> --eviction-policy …`; `pantech db get` shows the connection URI, memory used against the limit, evictions and clients, and a `valkey-cli` command to connect over TLS.
- Pantech Tunnel: `pantech tunnel list | get | create | update | delete | summary | run`, `pantech tunnel domains list | add | attach-certificate | detach-certificate | verify | remove`, and `pantech tunnel credentials list | create [--code] | revoke`. `tunnel run` prints how to install the `pantech-tunnel` client, log it in and serve a port; a credential's secret or one-time code is printed once, alone on stdout, and its request is never retried. Creating a billed tunnel asks first.
- Load balancer security: `pantech lb security show | set <lb>` (`--waf off|detect|block`, `--paranoia`, `--fail-closed`, `--body-limit-kb`, `--disable-rule`, `--exclude PATH=IDS`, `--rate-limit`, `--allow`, `--deny`, `--block-countries`, `--allow-countries`, `--trust-cloudflare`, `--trusted-proxy`, `--proxy-header`, `--only-cloudflare`, `--from-file`), changing only what is passed and asking first; `pantech lb waf-events <lb> [--action --rule --ip --since --until]`; `pantech lb create --waf detect|block`; `pantech lb get` shows the WAF's mode and state.
- `pantech security-groups rules add|remove --source-preset cloudflare --rule ingress:tcp:443` admits Cloudflare's ranges, kept current by the platform; `pantech ip-presets get cloudflare` lists them.
- Prices: `pantech pricing rate-card [--currency NGN|USD] [--product …]` lists every published price before VAT, and `pantech pricing estimate` estimates a month for VMs, databases, Kubernetes, load balancers, object storage, functions, public IPs, DNS zones, volumes, snapshots and networks, from flags or `--file`, with `--include-vat`.
- `pantech iam actions` has a destructive column, and shell completion offers Pantech's managed policy ids, including the new `pol_pantech_tunnel_manager`, `pol_pantech_registry_admin` and `pol_pantech_webhook_manager`. Flags with fixed values (`--waf`, `--eviction-policy`, `--visibility`, `--currency`, `--source-preset`, …) complete in the shell.
- One-click apps in a VPC subnet: `pantech vm app subnet-rules <vm> --acknowledge-subnet-wide` adds the subnet rules the app still needs, after showing them and asking, because a subnet rule admits traffic to every server in the subnet. The flag is required and never assumed, even with `--yes`. `pantech vm app show` lists the required rules, which are present or missing (with a suggested rule number), the subnet's access state and the rules Pantech added. `pantech vm delete` of a VPC app VM with a public IP waits for the address release and then for the VM, which the platform deletes about a minute later.
- `pantech tunnel domains verify` explains `TUNNEL_DOMAIN_TAKEN` (the host name is verified on another tunnel).
- Errors for the new products say what to do next, such as stopping a VM before imaging it or asking for a product to be enabled.
- Deletes keep sending an Idempotency-Key, which the API now accepts but no longer requires.
- Built with Go 1.27.5.
- `pantech db create` no longer has `--storage-tier` or `--iops`: the provisioned-IOPS storage tier is no longer offered. Databases that already have it keep it.

## v0.20.0 — 2026-12-21

- `pantech db export` and `pantech db exports --download` use the link that works over the internet when the platform offers one; `--private-network` picks the link for servers on the private network.
- `pantech db alerts list` shows whether each rule is firing and what the last check read. Alert rules are now checked every 5 minutes, and email the organization's owners and admins when one fires and when it recovers.
- `pantech db create` accepts `--encrypted` (the data disk is encrypted at rest, where `pantech db engines --json` shows `encryption_available`), `--pitr`, `--restore-from` / `--restore-time`, `--audit-logging` and `--auto-pause-minutes`.
- `pantech db create` sets up the new server with `--port`, `--charset`, `--collation`, `--timezone` and `--initial-db`, and takes `--iops` where `pantech db engines --json` lists `provisioned_iops` amounts. `pantech db update` changes `--audit-logging` and `--auto-pause-minutes`, and `pantech db logs --type audit` reads the audit log.
- Point-in-time recovery: `pantech db update --pitr` keeps a database's transaction log (with backups on), `pantech db get` shows its restore window, and `pantech db create --restore-from <database> --restore-time <RFC 3339>` makes a copy as it was at that second. A bad or missing `--restore-time` is refused before anything is ordered.
- `pantech db replicas list|create`, `pantech db promote`: read replicas on another server, and making one a standalone database. `--delay-seconds` keeps a replica up to 24 hours behind on purpose, so a mistake on the primary can be left out by promoting it in time.
- `pantech db update --public-access` and `pantech db create --public-access`: reach a database in a VPC from the internet at its own public hostname, from the addresses in its access rules. The public address is billed while it is held.
- `pantech db create --pooling` (with `--pool-mode` and `--pool-size`) creates the database with connection pooling on.
- `pantech db create --standby` and `pantech db failover`: a standby on another server host, billed as a second database, and moving the database onto it.
- `pantech db keys list|create|enable|disable|delete`: your own encryption keys for databases, used with `pantech db create --encrypted --encryption-key <key>`. While a key is disabled no database that uses it can start; one that is running keeps running.
- `pantech db private-endpoints list|create|delete`: reach a database from another of your VPCs at a private address. Billed by the hour as a server of the smallest plan.
- `pantech db blue-green list|create|switchover|cancel`: build a green copy of a database with a newer engine version (`--engine-version`), a new plan or a parameter group, test it on its own hostname, and switch over with one short pause; the old server is kept 24 hours.
- `pantech db iam-token <db> --user <name>` makes a 15-minute login that acts
  as one of the database's users; `pantech db update --temporary-logins`
  turns them on.
- `pantech db update` sets automated daily backups (`--backup-retention`,
  `--backup-hour`), automatic engine updates in the weekly maintenance window
  (`--auto-minor-upgrade`, `--maintenance-day`, `--maintenance-hour`) and
  storage autoscaling (`--storage-autoscale`, `--max-storage-gb`).
- Managed Databases lifecycle & TLS controls: `pantech db ca-certificate`,
  `pantech db reboot`, `pantech db update` (display name, `--deletion-protection`,
  `--tag`), `pantech db resize` (in-place vertical compute plan scaling),
  `pantech db metrics` (disk usage visibility), `--from-snapshot` on
  `pantech db create`, and `--final-snapshot` on `pantech db delete`.
- Managed Databases inside the server: `pantech db users create|delete`
  (`--password-stdin`, `--database` to grant one logical database),
  `pantech db dbs create|delete`, `pantech db extensions set` (PostgreSQL),
  `pantech db param-groups list|create|delete` (applied in the engine once
  attached with `pantech db update`), `pantech db logs` (`error` or `slow`,
  live from the server), `pantech db insights` (top queries),
  `pantech db maintenance list|apply` (engine updates found on the server) and
  `pantech db alerts list|set|delete`.
- Connection pooling: `pantech db pooling on <db>` (`--mode transaction|session`,
  `--size`) starts the pooler on the database's server, port 6432 on PostgreSQL
  and 6033 on MySQL and MariaDB, and asks first since it is billed while it
  runs; `pantech db pooling off <db>` stops it. `pantech db get` shows the
  pooler's endpoint. `--pooling`, `--pool-mode` and `--pool-size` on
  `pantech db create` are deprecated: pooling is turned on once the database
  runs.
- Database export: `pantech db export <db>` exports the database's data as a
  gzip-compressed SQL file and prints a link to download it, valid for 24
  hours. It asks first, since it is billed once it succeeds (USD 0.011 per GB
  of the database's data). `--output` also downloads the file, resuming after a
  dropped connection and checking its SHA-256. `pantech db exports <db>` lists
  exports; `--download <id>` downloads one. `--bucket`, `--prefix` and
  `--format` are gone: the export is a download link, SQL only.
- `pantech db get` connection strings now target `dbname=defaultdb` with
  verified TLS flags against the managed database host URL.

## v0.19.0 — 2026-12-16

### Added

- Domain privacy priced on its own: `pantech domains tlds` shows privacy's price a year (or "included" / "always
  on"); `register` and `transfer` ask with privacy's price included for every year (`--no-privacy` leaves it out);
  `renew` includes it while privacy is on. `pantech domains set --privacy=on` buys a year of privacy where it is
  priced: it asks first with the price, then places the order, paid from credit before privacy is turned on.
  `--privacy=off` stays free.
- Dynamic IP kill switch and schedule pause: `pantech vm dynamic-ip set` accepts
  `--fallback static|block` (fail-closed kill switch, requires Pantech agent
  0.5.3+) and `--pause` / `--resume` to hold the current dynamic IP without
  turning it off; `pantech vm dynamic-ip get` displays both fields.
- Dynamic IP history export: `pantech vm dynamic-ip history <vm> [--format
  table|csv|json]` exports recent rotation events for auditing and scripting.

### Changed

- `pantech vm private-network detach` now hints to turn off dynamic IP first
  (`pantech vm dynamic-ip off <vm>`) when the API refuses with
  `INSTANCE_HAS_DYNAMIC_IP`.

## v0.18.0 — 2026-12-06

### Added

- `pantech map` (`pantech resource-map`): everything your organization runs, grouped by kind, with what each has cost
  this month so far (before VAT) and the connections between them, configured or measured (traffic between your own
  VMs over the last 24 hours, with the bytes each way). `--kind` shows one kind and its connections. When a kind could
  not be read in time, the map shows the rest and warns which kinds are missing.
- `pantech goals list | get | create | update | delete | draft`: say what you want (stop VMs on a schedule,
  right-size, stop idle VMs, remove old storage) and Pantech proposes the changes. `draft` turns one sentence into a
  goal and creates nothing (it prints the create command, or creates it with `--create`). Letting a goal run changes
  without asking (`--approval-mode allow_low_risk | allow_all`) asks first unless `--yes`. A goal Pantech paused says so,
  and only Pantech support resumes it.
- `pantech goals proposals list | approve | reject`: see a goal's proposed changes with their monthly effect and risk,
  and decide on them one at a time. `approve` reads the proposal's version unless `--version` is given, shows the
  change and asks before it runs unless `--yes`; advice (`new_instance`) is dismissed with `reject`. A monthly effect
  you may not see (no `billing:Read`) shows as **hidden**, never as zero. Approving a proposal of a goal Pantech paused
  (`GOAL_PAUSED_BY_PANTECH`) or one that changed meanwhile (`CONFLICT`) says what to do next.
- `pantech vm sizing` shows the **idle** verdict (almost nothing done for a week; nothing is stopped for you) and
  marks advice our sizing partner's recommendation produced or agreed with as **partner recommendation**.

### Changed

- When `PANTECH_API_URL` is set, every command prints "Warning: PANTECH_API_URL is ignored. The pantech CLI always
  uses the Pantech platform." on stderr (even with `--json` or `--quiet`). The CLI still always calls the production
  API, so a key is never sent elsewhere; the variable has not been read since v0.1.3.
- A plan's estimate shows no public list price for the source cloud when Pantech's estimate for the same servers is
  not lower (`source_list_hidden_reason`), and no bill for it when Pantech's estimate in the bill's currency is not
  lower (`source_bill_hidden_reason`).
- `pantech goals draft` past the organization's bound (5 drafts a minute, 100 a day) says "too many goal drafts" and
  when to try again. A 429 whose `Retry-After` is longer than a minute is no longer waited out: the error says how
  long to wait instead of the CLI sleeping for hours.
- A confirmation question is cleaned of control characters before it is shown, like every other line that carries
  names from the API.

## v0.17.0 — 2026-12-04

### Added

- `pantech vm sizing <vm>` (`pantech instances sizing`): what a VM costs a month and so far this billing period, how much of its
  plan it uses, and whether the plan is the right size, too small or too big, with a better-fitting plan, its price
  and how to get there.
- `pantech vm activity <vm>` (`pantech instances activity`): what uses a VM right now: CPU, memory, disk, network and
  the busiest programs by name.
- `pantech images` has an **agent** column, the zones where a VM from the image can have the Pantech agent, and a
  **dynamic ip** column, the zones where it can also have a dynamic IP (`--dynamic-ip`). Windows Server lists only the
  zones where it sets the agent up on first boot. Fewer images offer a dynamic IP than run the agent: Ubuntu 24.04 and
  26.04, Debian 12, Rocky Linux 9 and Windows Server. `--json` has `agent_supported`, `agent_zones` and `dynamic_ip_zones`.

### Changed

- `pantech vm create --dynamic-ip` refuses an image that cannot have a dynamic IP in the VM's zone before it orders
  anything, and says where to find one that can.

## v0.16.0 — 2026-12-01

### Added

- `pantech billing focus --month YYYY-MM [--format csv|json] [--output FILE]`: a month's billed charges as FinOps
  FOCUS 1.2 rows (CSV by default), to stdout or a file that is never overwritten without `--force`.
- `pantech vm access <vm>` (`pantech instances access`): the addresses that connected to a VM's SSH and RDP ports
  over the last seven days, with counts, first and last seen, country and network.
- `pantech migrate proposals create | list | get | apply`: ask the AI planner which items of a plan to move, onto
  which plans, in which waves, and which to leave behind; `create` waits for the proposal (`--no-wait` to return
  its id), and `apply` writes its choices to the plan.
- `pantech migrate show` and `plans` show the plan's risk level, what asked for a review, and its review status.
- `pantech migrate scan-show --inventory` shows each server's CPU and network use over the last 14 days, and the
  scan shows the source cloud's own security findings; their warnings say why when either could not be read.

### Changed

- A plan's estimate (`pantech migrate plan`, `show` and `item`) shows two figures: **Now on** the source cloud (its
  bill when Pantech can read it, otherwise "about USD X a month for N servers" at that cloud's public on-demand prices)
  and **Same size on Pantech**. The **Difference** line (less or more a month on Pantech) is gone.
- A move refused because Pantech is reviewing its plan (`MIGRATION_REVIEW_REQUIRED`) or did not approve it
  (`MIGRATION_REVIEW_REJECTED`), a proposal held for review (`MIGRATION_PROPOSAL_HELD`) and an unavailable planner
  (`MIGRATE_PLANNER_UNAVAILABLE`) now say what that means and what to run next.

## v0.15.1 — 2026-11-30

### Fixed

- `pantech functions secrets set` and `pantech functions deploy --secret` no longer repeat a malformed `NAME=VALUE`
  in their error, which could show a secret value; `secrets set "" --stdin` is refused before stdin is read.

## v0.15.0 — 2026-11-30

### Added

- `pantech functions secrets list | set | unset`: secrets every function of the organization gets as environment
  variables, changed without a deploy. `set` takes `NAME=VALUE`, `--env-file` or one `NAME --stdin`; values are
  never printed, and `unset` asks first (`--yes` to skip).
- `pantech functions deploy --reuse-code` deploys the serving code again with new settings (no `<path>`);
  `--keep-secret NAME` keeps a secret from the serving version; `--env-file` reads variables from a `.env` file.
- `pantech functions get` shows the readable URL (`https://<name>-<project code>.fn.pantechdynamics.com`) and the
  default URL.

## v0.14.0 — 2026-11-29

### Added

- `pantech functions invoke --async` hands a function an event to run later (`--max-retries`, `--max-age`) and
  prints the invocation's id; `pantech functions async list` (with `--status`) and `pantech functions async get`
  follow it, with a pointer to the last attempt's logs.

## v0.13.0 — 2026-11-29

### Added

- `pantech functions deploy --runtime` takes every serverless runtime: `nodejs22`, `nodejs24`,
  `python3.12`, `python3.13`, `python3.14`, `bun1.3` (TypeScript and JavaScript), `go1.25`,
  `ruby3.3` and `php8.4`. The help lists them, with each language's handler form.

## v0.12.0 — 2026-11-29

### Added

- `pantech functions` (alias `fn`): serverless functions.
  - `list`, `get`, `create <name> [--public] [--max-concurrency N]`, `update --access key|public`, `delete`.
  - `deploy <function> <file, folder or .zip> --runtime nodejs22|python3.13` sends one file inline, or a
    folder (zipped for you without .git, node_modules, __pycache__ or virtualenvs) or a zip as multipart.
    It takes `--handler`, `--memory`, `--timeout`, repeatable `--env NAME=VALUE` and
    `--secret NAME=VALUE` (stored encrypted, never shown), and waits until the version serves or prints
    why its build failed (`--no-wait` to return at once).
  - `versions` and `rollback <function> <version>`.
  - `invoke` with `--data JSON|@file` or piped stdin, sent once, never retried.
  - `logs` with `--outcome`, `--search`, `--request <id>` for one call's lines, and `--follow`.
  - `metrics --period 1h|6h|24h|7d|14d`.
  - `keys list|create|revoke`; a new key is printed once, alone on stdout.
  - `schedules list|create --cron … [--tz] [--input]|pause|resume|delete`.
  - Deleting, revoking, rolling back and making a function public ask first (`--yes` to skip).

## v0.11.0 — 2026-11-28

### Added

- Object storage organization settings: `pantech object-storage status` now
  shows `Block public access`, and `pantech object-storage settings
  --block-public-access=true|false` toggles organization-wide Block All Public
  Access (asking first when turning it on, since public objects stop being
  served anonymously at once).
- Scoped and expiring object storage access keys: `pantech object-storage keys
  create` adds `--permissions read_write|read_only|write_only`, repeatable
  `--prefix`, `--expires-at` (RFC 3339) and `--expires-in` (duration such as
  `24h` or `90d`), while keeping `--read-only` backward-compatible; `keys list`
  now shows permissions, prefixes and expiration, and `--bucket` help notes it
  takes bucket names rather than `bkt_` ids.
- Default server-side encryption on buckets: `pantech buckets create` and
  `update` accept `--encryption none|sse_s3`, and `buckets list` and `get`
  display each bucket's encryption setting.
- Browser upload forms and version restoration: `pantech buckets objects
  upload-form <bucket>` mints signed HTML POST policies (`--key` or
  `--key-prefix`, `--min-bytes`, `--max-bytes`, `--content-type`,
  `--expires-in`); `pantech buckets objects restore-version <bucket> <key>
  [--version-id ...]` restores a historical version or removes the latest
  delete marker when `--version-id` is omitted.
- Cross-organization bucket sharing: `pantech buckets shared` lists buckets
  shared with your organization, and `pantech buckets shares list | create |
  revoke` manages cross-account shares (`--grantee-org`, `--permissions`,
  `--prefix`, `--expires-at`; `revoke` asks first).
- Bucket event notifications: `pantech buckets notifications list | create |
  update | delete` subscribes webhooks or functions to `object.created` and
  `object.removed` events with optional `--prefix` / `--suffix` filters
  (`delete` asks first).
- Bucket custom domains and static website hosting: `pantech buckets domains
  list | create | update | delete` attaches custom hostnames with Certificate
  Manager TLS certificates (`--hostname`, `--certificate`, `--index-document`,
  `--error-document`, `--spa-mode`/`--no-spa-mode`, `--cache-ttl`; `delete`
  asks first).

## v0.10.1 — 2026-11-25

### Changed

- `pantech migrate agent enroll` works on every connection. AWS, Google Cloud, Azure and Huawei
  Cloud connections can have an agent too, for server copies, database imports and Kubernetes
  moves (Pantech still scans those clouds itself), and Pantech no longer refuses enrollment with
  `CLOUD_CONNECTION_NOT_AGENT`, so the CLI's special message for it ("This cloud needs no agent")
  is gone. The help says a connection has one agent at a time, and the command now points to
  `run --server-copy` for copying a server.
- `pantech migrate servers start` with the agent prints the command to run on the server,
  `pantech-migrate-agent run --server-copy <copy id>`, and the help explains that only an agent
  started that way copies the server, reading only its own disks.
- `pantech migrate databases` help shows how to name a source in the agent's configuration file
  (`database_sources`, with `dsn_env` or `dsn_file`), `pantech-migrate-agent check`, and that
  imports need the agent program on a host with `pg_dump` or `mysqldump`, not the container image.
- `pantech migrate kubernetes` help says copy pods run only Pantech's copier image, which the
  source cluster must be able to pull.
- `pantech migrate agent revoke` says revoking also ends the agent's server copy uploads.

## v0.10.0 — 2026-11-25

### Added

- `pantech db snapshots schedule get` and `set`: take a database's snapshots automatically.
- Pantech Migrate for every supported cloud: `pantech migrate providers`; `connect --provider`
  (aws, gcp, azure, huawei, digitalocean, hetzner, linode, vultr, contabo, openstack) saves the
  provider's setup and its further files; `set-federation` sends what a Google Cloud
  (`--gcp-*`), Azure (`--azure-*`) or Huawei Cloud (`--huawei-*`) setup printed (`--wait`);
  `agent enroll` prints the Pantech Migrate agent's one-time command alone on stdout (never
  retried), and `agent revoke` asks first. Connections show their provider, account and agent;
  scans and plans count Kubernetes clusters.
- `pantech migrate invite <migration> --key …` invites a plan's people with their roles (asks
  first), and `item --allow-version-downgrade` consents to a lower Kubernetes version.
- `pantech migrate buckets access | list | show | start | resync | cancel`: copy access (saves
  the copy role's template), bucket imports (`start` asks first; `resync --mirror-deletes` asks
  first).
- `pantech migrate servers list | show | start | template | sync | cutover | cancel`: server
  copies through the agent or AWS snapshots (`template` saves the copy role's template;
  `cutover` and `cancel` ask first).
- `pantech migrate databases list | show | start | check | cutover | cancel | revoke-access`:
  database imports through the agent (`--mode dump|replicate`).
- `pantech migrate kubernetes source-access | list | show | start | preview | apply |
  sync-volumes | cutover | cancel | manifests` (alias `k8s`): Kubernetes moves (`apply`,
  `cutover` and `cancel` ask first).
- `show --wait` on every move follows it until it settles; a failed one exits with 5.

### Changed

- `pantech migrate scan` says the USD 0.01 for reading spend is AWS's, and that an agent
  connection's scan is run by your agent.

## v0.9.0 — 2026-11-24

### Added

- Dynamic IP: `pantech vm dynamic-ip` (aliases `dip`, `rotation`,
  `address-rotation`) manages scheduled outbound IPv4 rotation on standard VMs:
  `get` shows status and recent rotations (with a friendly note when off),
  `set` (`--schedule every_12_hours|daily|weekly|monthly`,
  `--connections keep|move`, `--on-demand`, `--no-wait`) asks first with the
  plan surcharge and waits until active (exiting with 5 on failure), `rotate`
  triggers an immediate on-demand change without automatic retries and prints
  the new IP and 24-hour quota, and `off` asks first and waits until off.
  `pantech vm create` also takes `--dynamic-ip` and `--dynamic-ip-connections`
  (requiring `--security-group` and refusing `--subnet`).
- Object storage (closed beta): `pantech object-storage [status]` (alias `s3`)
  shows whether it is on, the S3 endpoint, direct-upload availability and
  account limits; `pantech object-storage usage [--range 24h|7d|30d]` reports
  hourly transfer and request counts; `pantech object-storage keys list |
  create | revoke` manages S3 access keys (`create` prints the secret once;
  `--read-only`, `--bucket`).
- Object storage buckets and objects: `pantech buckets list | get | create |
  update | stats | empty | delete` (with `--quota`, `--quota-gb`/`--no-quota`,
  `--versioning`/`--no-versioning`, `--object-lock`,
  `--public-prefix`/`--clear-public-prefixes`, `--force`); bucket rules
  `pantech buckets cors get|set`, `lifecycle get|set`, `tags get|set` and
  `object-lock get|set`; and `pantech buckets objects` (alias `obj`) with
  `list` (`--prefix`, `--delimiter`, `--search`, `--versions`, `--limit`),
  `meta`, `upload` (automatic multipart upload above 20 MiB), `download`,
  `presign-download`, `presign-upload`, `folder`, `copy`, `delete`,
  `visibility` (`--public`/`--private`, printing the public URL), `tags` and
  `lock`.

### Changed

- `domains register` and `domains transfer` name the Domain Registration Agreement and
  link it (https://pantechdynamics.com/legal/domain-registration) in the `--accept-terms` help and in the error
  when the flag is missing.

### Fixed

- `pantech vm ssh` logs in as `cloud-user` on CentOS Stream and `opensuse` on
  openSUSE. It used `root`, which those images refuse.

## v0.8.0 — 2026-11-10

### Added

- `pantech dns` manages zones on Pantech DNS: `zones list | create | get |
  update | delete | verify` (`create` prints the name servers to set at your
  registrar; `delete` asks first), `records list | create | get | update |
  delete` (`--value` repeatable, `--ttl`, `--allow-private`, `--comment`,
  `--wait` until the change is live, `--if-match <version>`; `delete` asks
  first), `import <zone> --file f.zone [--replace]` (`--replace` asks first;
  `-` reads stdin) and `export <zone>`, which prints the BIND zone file.
- `pantech domains`: `tlds`, `search`, `transfer-check`, `list`, `get`;
  `register` and `transfer` (`--years`, `--contact-file`, `--auto-renew`,
  `--no-privacy`, `--accept-terms`, `--wait`; `transfer` takes the auth code
  with `--auth-code-stdin` or `--auth-code`) and `renew --years`, which show
  the price charged to your credit and ask first; `set --auto-renew --lock
  --privacy` (on/off), `nameservers --pantech [--zone] | --ns …`, `contact
  [--set file]`, `auth-code` (asks first, prints the code once) and `orders`.
  Zones and domains are named by id or by name. A domain order or a DNS record
  change that fails exits with 5.
- `pantech registry` (alias `cr`) manages the private container registry:
  `namespace [get | set <name>] [--create-on-push]`; `repos list | create |
  get | update | delete` (`--description`, `--visibility`, `--immutable-tags`,
  `--keep-last`, `--untagged-after-days`, `--keep-pattern`, `--no-retention`;
  making one public and deleting ask first); `tags list | get | delete <repo>
  <tag>`; `tokens list | create | revoke` (`--permission pull|push`, `--repo`,
  `--expires`; `create` prints the secret once, alone on stdout). Repositories
  are named by id or by name. `registry login` runs `docker login` (or podman,
  `--engine podman`) with the API key or a registry token (`--token-stdin`,
  `--token`) on stdin, never on the command line; `--registry` picks another
  host.
- `pantech iam` manages teams and access policies: `actions [--service]`;
  `members [--q]`;
  `settings [get | set --member-baseline read|none]` (`none` asks first);
  `teams list | create | get | update | delete` and `teams members <team>
  [add | remove <member>]`; `policies list [--managed | --custom] | create
  --file | get | update --file [--if-match] | delete | attachments | attach |
  detach` (`--member` or `--team`); `access <member>` for a member's effective
  access; `simulate --user --action [--resource] [--resource-name] [--ip]
  [--mfa]`. Teams and policies are named by id or name, members by id or
  email. Attaching, detaching, replacing or deleting a policy, deleting a team
  and adding or removing a team member ask first.
- `pantech certificates` (alias `certs`): `list [--q --status --kind]`,
  `request <name>... [--key-type] [--exportable] [--wait]` (prints the CNAME
  records to add for names not in a Pantech DNS zone), `import` and `reimport`
  (`--cert`, `--chain`, `--key`), `get`, `update --description`, `verify
  [--wait]`, `export [--out-dir] [--force] [--stdout]` (writes cert, chain,
  full chain and key files with mode 0600; prints the key only with
  `--stdout`), `revoke [--reason]` and `delete`. Export, revoke and delete ask
  first. A certificate that fails while waited for exits with 5.
- `dns zones get` shows when a zone awaiting delegation is removed, and
  policies show `mfa: false` conditions as "without MFA".
- `pantech dns zones quote`: five zones are free; it shows what further zones
  cost a month in your currency.
- Payment for domain orders: when credit falls short, the order waits an hour
  for the rest. In US dollars your saved card is charged the difference, and
  `domains register`, `transfer` and `renew` print a link only if your bank
  asks you to confirm the payment (with `--quiet`, the link alone on stderr);
  in naira they say to add credit. `--wait` follows the order through the
  payment until it finishes, or fails `insufficient_credit` with nothing
  charged. Prices are shown before VAT.
- `pantech domains retry-payment <order> [--wait]` tries a waiting order's
  payment again now (the saved card once more, or credit just added) and gives
  it another hour; it asks first and never charges twice. `domains orders`
  says what to do for an order that is `awaiting_payment`.
- .ng domains: `domains tlds` shows privacy as "always on" for TLDs whose
  registry hides every registrant's contact details, and `--no-privacy` or
  `domains set --privacy=off` is refused for them.
- HTTPS on appliance load balancers: `load-balancers create --protocol https
  --certificate cert_… [--tls-policy modern|tls13] [--redirect-http]`, the same
  TLS flags on `update`, and `get` shows the certificate, the fingerprint being
  served, the TLS policy and the redirect.

### Changed

- Pantech DNS runs on Pantech's own name servers: a zone gets two name
  servers, and records added while it awaits delegation stay `pending` until it
  is active. The help and README say so.

## v0.7.1 — 2026-11-06

### Changed

- `pantech kubernetes resize` says what a node plan change does: nodes are
  resized one at a time and restart, the cluster's API is briefly unavailable
  while the control node restarts, a smaller plan keeps the nodes' disk (disks
  only grow), and the cluster is billed at the new plan only once every node
  runs it.

## v0.7.0 — 2026-10-28

### Added

- `pantech migrate` (alias `mig`) plans a move from AWS to Pantech, through the
  public API's Migrate endpoints. `connect --name` starts a connection, saves
  the read-only role's CloudFormation template to
  `./pantech-migrate-<id>.json` (`--template-out`), and prints and opens AWS's
  one-click create-stack link (`--no-browser`); `set-role <id> --role-arn ARN
  [--wait]` sends the stack's RoleArn and follows the check; `connections`,
  `connection <id> [--watch]`, `retry [--wait]`, `rename-connection --name` and
  `disconnect` (asks first)
  manage connections. `scan <connection> [--wait]` (asks first: reading spend
  costs USD 0.01 on your AWS bill) reads the account and shows
  what it found, the regions, warnings and the monthly bill; `scans` and
  `scan-show [--inventory] [--wait]` list and show scans. `plan <scan> --name
  [--region]` builds a plan with a monthly price comparison; `plans`, `show`
  (items grouped by kind, with status and flags), `item --key` (`--exclude`,
  `--include`, `--plan`, `--storage-gb`, `--cidr`, `--role`, `--email`),
  `rename` and `delete` (asks first) manage it, and `terraform [--out DIR]
  [--force]` writes `main.tf` and `variables.tf`, never overwriting a file
  without `--force`. A connection check or scan that fails exits with 5.
- Names, messages and other text from the API or a scanned account are printed
  without control characters, so they cannot steer your terminal (`--json` is
  unchanged).

## v0.6.0 — 2026-10-24

### Added

- `pantech mcp install <client>` connects an AI app to Pantech through MCP:
  `claude-code`, `claude`, `cursor`, `vscode`, `windsurf`, `codex` and `gemini`
  get a `pantech` server in their own config (every other server kept, the old
  file saved as `<file>.bak`), or are set up with their own `claude mcp add` /
  `gemini mcp add`; `chatgpt`, `grok` and Claude's hosted connector get the
  steps to follow. The hosted server is the default; `--local` runs
  `pantech-mcp stdio`, `--print` only shows what would be added, and `--url`
  points at another hosted server.
- `pantech mcp status` shows the hosted server, whether `pantech-mcp` is
  installed and which apps already have Pantech; `pantech mcp list-clients`
  lists the apps. Client names complete in the shell.
- `pantech auth logout` now also revokes the key, so it stops working
  everywhere; `--keep-key` only forgets it on this machine.

## v0.5.1 — 2026-10-22

### Fixed

- Clearer errors: a gateway's HTML error page is never printed; a write that times out or loses its connection says the change may have gone through and to check before retrying; field errors name the flag you used (`--ssh-key`, not `ssh_key_id`) on `vm create` and `webhooks create`; and the request id is always shown.
- `pantech ssh-keys add` and `delete` are no longer retried automatically, since the API does not replay them: a retry could lose a generated private key.

## v0.5.0 — 2026-10-22

### Added

- `pantech vm change-ssh-key <vm> <key>` gives a running VM another of your
  SSH keys, by id or name. It asks first (`--yes` to skip), restarts the VM to
  take the key and follows the change; `--no-wait` prints the operation id
  instead. Afterwards only the new key logs in; keys added on the server by
  hand keep working.
- `pantech webhooks` sends your organization's events to an https URL:
  `create --url … --event 'instance.*'` (repeatable; prints the signing secret
  once, alone on stdout), `list`, `get`, `update` (`--url`, `--description`,
  `--event`, `--enable` / `--disable`), `delete`, `test`, `rotate-secret`
  (asks first; prints the new secret once) and `event-types`.
  `webhooks deliveries list | get | redeliver` shows what was sent, page by
  page (`--limit`, `--cursor`, `--all`), with the exact payload.

### Changed

- `pantech vm create` now requires `--ssh-key`. Images have no password login, and the platform refuses a VM without a key; before, the CLI only warned and the API answered `500`.

## v0.4.0 — 2026-10-20

### Added

- Load balancers in standard zones: `pantech load-balancers create --zone
  af-abj-1 --port 80 --target web-1` makes an appliance load balancer (a VM
  with its own public address, billed as that VM). `--kind vpc_native|appliance`
  picks the kind explicitly; it is otherwise worked out from `--subnet` /
  `--zone`. `list` and `get` show the kind and zone.
- `pantech kubernetes create --cni flannel|wireguard|calico --pod-cidr …
  --service-cidr …` chooses the cluster's pod network; `get` shows it and the
  endpoint access.
- `pantech kubernetes resize <cluster> --node-plan …` moves every node to
  another plan; `network` changes the CNI or address ranges;
  `endpoint-access <cluster> public|private|dual` sets where the API server
  is reachable.
- Live cluster commands: `nodes`, `workloads` (services and pods; `-A` for
  system namespaces), `apply <cluster> -f app.yaml` (server-side apply, `-f -`
  for stdin), `manifests` (export your objects as YAML), `expose <cluster>
  <service> --port 80` (route a public port to a service) and `sync-routing`.
- `pantech kubernetes node-pools` (list, create, scale, delete): groups of
  workers with their own plan, labels and taints; `list` shows how many have
  joined. `node-pools scale` keeps whatever it is not asked to change.
- `pantech kubernetes addons` (list, enable, disable): metrics-server,
  csi-driver (node-local volumes) and ingress-controller, with their status.

## v0.3.0 — 2026-10-11

### Added

- Encrypted VMs: `pantech images` has an `encrypted` column, `pantech vm create
  --encrypted` picks the encrypted variant of `--image` (or says why there is
  none), and `pantech vm get` marks an encrypted VM's image. An encrypted
  image's slug, such as `ubuntu-24-04-encrypted`, also works with `--image`.

## v0.2.0 — 2026-10-08

### Added

- `pantech kubernetes` (or `k8s`) runs managed Kubernetes clusters:
  `versions`, `list`, `get`, `create`, `configure`, `upgrade`, `start`, `stop`,
  `delete` and `kubeconfig`. `create` and `configure` take a fixed `--workers`
  count or `--autoscale MIN:MAX`, and `--api-allow` limits which addresses
  reach the API server (VPC zones only). `kubeconfig` downloads the cluster's
  admin kubeconfig.
- `pantech load-balancers` (or `lb`) spreads one TCP port of a
  `load_balancer` public IP across VMs in a VPC subnet: `list`, `get`,
  `create`, `update` (name, algorithm or the whole set of targets) and
  `delete`.
- `pantech public-ips attach` and `detach` move a static_nat address between
  VMs, or hold it without one, keeping the same address. A held address is
  billed once, attached or not, until `public-ips delete` releases it.
- `pantech public-ips create --purpose load_balancer` reserves an address for
  load balancers, and `--vm` can be left out to reserve a static_nat address
  detached.

### Changed

- `pantech public-ips list` and `get` show `detached` for an address held
  without a VM, and `applying` while an attach or detach is on its way.
- `pantech vm delete` refused because the VM still has a public IP says how
  to detach the address to keep it, or release it.
- A change that changes nothing now says so instead of waiting for an
  operation that never starts.

## v0.1.6 — 2026-10-06

### Fixed

- A profile signed in on a development API by v0.1.2 or older now says so,
  and how to sign in again, instead of failing with "the API key is not
  valid".

## v0.1.5 — 2026-10-05

### Added

- `pantech upgrade` (or `update`) installs the latest version, or the one
  given, after checking it against the release's checksums. `--check` only
  reports.
- After a command, the CLI says when a newer version is out. It checks at most
  once a day, never in CI, with `--json` or `--quiet`, or without a terminal,
  and `PANTECH_NO_UPDATE_NOTIFIER=1` turns it off.
- `pantech security-groups rules add | remove` and
  `pantech db access-rules add | remove` change some rules and keep the rest.
  `rules set` and `access-rules set` still replace the whole list.

### Changed

- `pantech vm private-network attach` suggests `access-rules add` and
  `rules remove | add`, not the `set` commands, which would have dropped every
  other rule.

### Fixed

- `pantech vm ssh` connects to the VM's address when the platform will not open
  SSH access (the VM shares its security group, or the key is read-only),
  instead of stopping.
- `pantech vm ssh --revoke` closes SSH access when the session is ended with
  Ctrl+C. It used to leave port 22 open until it expired, without a word.
- A subnet can be given by name, as the help said, to `vm create --subnet`,
  `db create --subnet` and `networks subnets delete`.
- `pantech db password reset --no-wait` no longer suggests following an
  operation with no id.

## v0.1.4 — 2026-10-05

### Added

- Managed databases: `pantech db engines | list | get | create | start | stop |
  delete`, `db access-rules set`, `db security-groups set`,
  `db password set | reset`, `db storage resize`, `db snapshots`, and
  `db orders`. Passwords are read only from stdin or a hidden prompt, and a
  generated one is printed once.
- `pantech volumes`, `pantech snapshots`, `pantech networks` (with
  `networks subnets`), `pantech public-ips` and `pantech security-groups`.
- `pantech vm private-network attach | detach`, to reach databases over the
  zone's private network, and `pantech vm orders list | get`.
- `pantech vm create --security-group` and `--tags`.
- A failed order exits with code 5, like a failed operation.

### Changed

- `pantech vm ssh` asks the platform to open port 22 to your address for 15
  minutes before connecting; SSH is closed by default. `--revoke` closes it when
  the session ends.

## v0.1.3 — 2026-10-05

### Removed

- `--console-url`, `--api-url`, `PANTECH_CONSOLE_URL` and `PANTECH_API_URL`.
  The CLI always uses the production console and API.

## v0.1.2 — 2026-10-04

### Fixed

- `pantech vm list` and `vm get` show a standard VM's address, and
  `pantech vm ssh` connects to it.

## v0.1.1 — 2026-10-04

### Changed

- `--console-url` and `--api-url` are no longer listed in `--help`.

## v0.1.0 — 2026-10-04

The first release, for macOS and Linux (x86-64 and arm64), installed with
`curl -fsSL https://pantechdynamics.com/install | bash`.

- `pantech auth login` signs in through the console in your browser, or takes a
  key with `--with-token`; `PANTECH_API_KEY` works with nothing stored.
  Profiles keep more than one sign-in.
- `pantech vm list | get | create | start | stop | reboot | delete | ssh`.
- `pantech ssh-keys list | add | delete`.
- `pantech plans`, `images` and `regions`.
- `pantech operations get | wait`.
- `pantech api` calls anything else in the API.
- `--json`, `--quiet`, `--yes` and `--no-wait` on every command; writes are
  retried safely with an `Idempotency-Key`.
