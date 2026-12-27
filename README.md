# pantech

The Pantech Dynamics CLI: virtual machines, managed databases, managed
Kubernetes, volumes, snapshots, networks, public IPs, load balancers, security
groups, SSH keys, webhooks, DNS zones and domains, a private container registry,
object storage (beta),
teams and access policies, TLS certificates, migrations from other clouds and the catalogue from your terminal, through the [public API](https://docs.pantechdynamics.com/api).

```sh
curl -fsSL https://pantechdynamics.com/install | bash
pantech auth login
pantech vm create --name web-1 --plan starter --image ubuntu-24-04 --ssh-key deploy
pantech vm ssh web-1
```

macOS (Apple silicon and Intel) and Linux (x86-64 and arm64).

## Signing in

`pantech auth login` opens the console in your browser. You approve the CLI there,
and the console creates an API key for it, named for your machine, which you can
revoke any time under Organization › API keys. The key goes to the CLI by a
one-time code and a PKCE check; it never appears in a URL. It is stored in the
macOS Keychain or the Linux Secret Service, or, with no keychain (a headless
server), in `~/.config/pantech/credentials.json`, readable only by you.

Creating a key needs an owner or admin with two-factor authentication on.

If the console does not offer CLI sign-in yet, `pantech auth login` says so at
once: sign in with a key instead (below).

Without a browser:

```sh
pantech auth login --with-token < key.txt   # a key made in the console
export PANTECH_API_KEY=PAN_…                 # or nothing stored at all (CI)
```

Profiles keep more than one sign-in: `pantech --profile work auth login`, then
`--profile work` (or `PANTECH_PROFILE=work`) on any command. Every profile uses
the production console and API. There is no way to point the CLI at another API,
so your key is never sent anywhere else: `PANTECH_API_URL` is not read, and when
it is set every command prints a warning on stderr that it is ignored.

`pantech auth logout` forgets the profile's key on this machine and revokes it,
so it stops working everywhere. `--keep-key` only forgets it. A key in
`PANTECH_API_KEY` is never touched.

## Commands

```
pantech auth login | logout | status
pantech vm list | get | create | start | stop | reboot | rebuild | delete | ssh | change-ssh-key | access | sizing | activity    (alias: instances)
pantech vm app show | password | open-admin | subnet-rules (a one-click app on a VM)
pantech vm private-network attach | detach
pantech vm dynamic-ip get | set | rotate | off
pantech vm orders list | get
pantech db engines | list | get | create | start | stop | reboot | update | resize | delete          (alias: database)
pantech db ca-certificate | metrics | access-rules set | add | remove | security-groups set | password set | password reset | orders list | get
pantech db storage resize | snapshots list | get | create | delete
pantech db users create | delete | dbs create | delete | extensions set | param-groups list | create | delete
pantech db logs | insights | maintenance list | apply | alerts list | set | delete
pantech db pooling on | off
pantech db keys list | create | enable | disable | delete          (your own encryption keys)
pantech db private-endpoints list | create | delete                (reach a database from another VPC)
pantech db export | exports
pantech volumes list | get | create | attach | detach | delete
pantech snapshots list | get | create | delete
pantech networks list | get | create | delete | subnets list | create | delete
pantech public-ips list | get | create | attach | detach | delete     (alias: ips)
pantech load-balancers list | get | create | update | delete | waf-events   (alias: lb)
pantech load-balancers security show | set
pantech ip-presets get cloudflare
pantech kubernetes versions | list | get | create | configure | upgrade | start | stop | delete | kubeconfig   (alias: k8s)
pantech security-groups list | get | create | delete | rules set | add | remove
pantech ssh-keys list | add | delete
pantech webhooks list | get | create | update | delete | test | rotate-secret | event-types
pantech webhooks deliveries list | get | redeliver
pantech migrate providers | connect | connections | connection | set-role | set-federation | retry | rename-connection | disconnect   (alias: mig)
pantech migrate agent enroll | revoke
pantech migrate scan | scans | scan-show | plan | plans | show | item | rename | delete | terraform | invite
pantech migrate proposals create | list | get | apply
pantech migrate buckets access | list | show | start | resync | cancel
pantech migrate servers list | show | start | template | sync | cutover | cancel
pantech migrate databases list | show | start | check | cutover | cancel | revoke-access   (alias: dbs)
pantech migrate kubernetes source-access | list | show | start | preview | apply | sync-volumes | cutover | cancel | manifests   (alias: k8s)
pantech dns zones list | create | get | update | delete | verify
pantech dns records list | create | get | update | delete
pantech dns import <zone> --file f.zone [--replace] | export <zone>
pantech domains tlds | search | transfer-check | list | get | register | transfer | renew
pantech domains set | nameservers | contact | auth-code | orders
pantech registry namespace [get | set <name>] | login                (alias: cr)
pantech registry repos list | create | get | update | delete
pantech registry tags list | get | delete
pantech registry tokens list | create | revoke
pantech functions list | get | create | update | delete | deploy | versions | rollback | invoke | logs | metrics   (alias: fn)
pantech functions keys list | create | revoke
pantech functions schedules list | create | pause | resume | delete
pantech functions secrets list | set | unset
pantech object-storage [status] | settings --block-public-access=true|false | usage [--range 24h|7d|30d] | keys list | create | revoke   (alias: s3)
pantech buckets list | shared | get | create | update | stats | empty | delete
pantech buckets cors get|set | lifecycle get|set | tags get|set | object-lock get|set
pantech buckets shares list | create | revoke
pantech buckets notifications list | create | update | delete
pantech buckets domains list | create | update | delete
pantech buckets objects list | meta | upload | download | presign-download | presign-upload | upload-form | folder | copy | delete | restore-version | visibility | tags | lock   (alias: obj)
pantech iam actions | members [--q] | settings [get | set] | access <member> | simulate
pantech iam teams list | create | get | update | delete | members <team> [add | remove <member>]
pantech iam policies list | create | get | update | delete | attachments | attach | detach
pantech certificates list | request | import | get | update | verify | reimport | export | revoke | delete   (alias: certs)
pantech map [--kind KIND]                                 (alias: resource-map)
pantech goals list | get | create | update | delete | draft   (alias: goal)
pantech goals proposals list | approve | reject
pantech billing focus --month YYYY-MM [--format csv|json] [--output FILE]
pantech plans | regions
pantech images [list] | get | create | update | delete      (catalogue and custom images)
pantech apps list | get                                    (one-click apps)
pantech tunnel list | get | create | update | delete | summary | run   (alias: tunnels)
pantech tunnel domains list | add | attach-certificate | detach-certificate | verify | remove
pantech tunnel credentials list | create | revoke
pantech pricing rate-card | estimate
pantech completion bash | zsh | fish | powershell
pantech operations get | wait
pantech upgrade [version] [--check]                       (alias: update)
pantech api <METHOD> <path> [--data JSON] [-f key=value]   anything else in the API
pantech mcp install <client> [--local] [--print] | status | list-clients
```

`pantech upgrade` replaces the CLI with the latest release, after checking the
download against the release's `SHA256SUMS`. When a newer version is out, the
CLI says so after a command, checking at most once a day; not in CI, not when
stderr is not a terminal, not with `--json` or `--quiet`, and never with
`PANTECH_NO_UPDATE_NOTIFIER=1`.

Every command takes `--json` (the API's own JSON), `--quiet` (ids only) and `--yes`
(no question before something that deletes or costs money; required when there
is no terminal to ask in). Writes wait for their operation to finish unless you
pass `--no-wait`; a few long ones, such as `pantech images create`, wait only
with `--wait`.

### Encrypted VMs

An encrypted VM keeps its disk, its snapshots and backups encrypted at rest,
each VM with its own key. `pantech images` marks the encrypted images in its
`encrypted` column; they are listed only once encrypted VMs are enabled for
your organization (on request), and only in the zones that carry them. Create
one with the encrypted image's slug, or with `--encrypted`, which picks the
encrypted variant of `--image`:

```sh
pantech vm create --name vault-1 --plan starter --image ubuntu-24-04 --encrypted --ssh-key deploy
pantech vm create --name vault-1 --plan starter --image ubuntu-24-04-encrypted --ssh-key deploy   # the same
```

`--encrypted` fails, before ordering anything, when the image has no encrypted
variant available to your organization. `pantech vm get` shows an encrypted
VM's image as `ubuntu-24-04-encrypted (encrypted)`. See
[Encrypted VMs](https://docs.pantechdynamics.com/compute/encrypted-vms) for how
they boot and how to encrypt data volumes.

`pantech vm change-ssh-key <vm> <key>` gives a running VM another of your SSH
keys, for example after losing the private key. The VM restarts to take it
(about two minutes); afterwards only the new key logs in, and keys added to
`~/.ssh/authorized_keys` by hand keep working.

`pantech vm ssh` opens port 22 to your address for 15 minutes through the API
(SSH access is closed by default), then runs your own `ssh`; `--revoke` closes it
again when the session ends, even one ended with Ctrl+C. When the platform will
not open access (the VM shares its security group with another, or the key is
read-only), it says why and connects to the VM's address directly, which works
if the security group already allows port 22 from you.

`rules set` and `access-rules set` replace the whole list; `add` and `remove`
change only the rules given and keep the rest.

Database passwords are never taken as an argument: `--password-stdin` reads one
from a hidden prompt or a pipe. A password the platform generates (on `db create`
without `--password-stdin`, or `db password reset`) is printed once, alone on
stdout, and can never be read again.

Every secret the CLI prints once (passwords, tokens, keys, signing secrets,
tunnel credentials, auth codes) is best sent straight to your secret store (your
CI's secrets, a password manager). If you do save one to a file, create the file
readable only by you: a plain `> file.txt` usually makes it readable by every user
of the machine. Wrap the command in a subshell with `umask 077`, and delete the
file once the secret is stored:

```sh
(umask 077; pantech tunnel credentials create ci-runner > ptc.txt)
```

A database's data disk is sized with `db create --storage-gb` (default: the
plan's disk) and only ever grows: `db storage resize <db> --storage-gb N` refuses
a size that is not larger, waits for the resize, and `db get` shows the size a
resize in flight is growing to. Both check the size against the zone's limits
(minimum, maximum and step, which `db engines` lists with the price per GB)
before anything is sent; when those cannot be read, the API decides. `db snapshots schedule` takes them automatically. `db snapshots` takes crash-consistent snapshots
of the data disk, billed until deleted.

`pantech db update` sets automated daily backups (`--backup-retention` days,
0 turns them off; backups up to the database's own storage size are free),
automatic engine updates in the weekly maintenance window
(`--auto-minor-upgrade --maintenance-day sun --maintenance-hour 3`) and storage
autoscaling (`--storage-autoscale`, growing by 10 GB or 10% when less than 10%
is free, up to `--max-storage-gb`).

`pantech db create` sets up the new server with `--port`, `--charset` and
`--collation`, `--timezone` and `--initial-db`; none of them can be changed
later. `--audit-logging` keeps an audit log, read with
`pantech db logs <db> --type audit`, `--public-access` makes a VPC database
reachable from the internet from its access rules (the address is billed), and
`--auto-pause-minutes 60` pauses a
database an hour after its last connection closes; it starts again by itself
when someone connects. `pantech db update` changes all three.

With backups on, `pantech db update <db> --pitr` keeps the database's
transaction log too, and `pantech db get` shows its restore window.
`pantech db create ... --restore-from <db> --restore-time 2026-12-15T03:46:30Z`
then makes a new database as the source was at that second (same engine,
version and zone; its own new password).

`pantech db iam-token <db> --user app` makes a login that acts as the database
user `app` and stops working 15 minutes later: connect over TLS with the
printed login as the user name and the token as the password. It needs
temporary logins on (`pantech db update <db> --temporary-logins`). The token is
shown once; `-q` prints it alone, for a password variable. Each call makes a
new login and is never retried.

`pantech vm private-network attach <vm>` gives a standard VM an interface on
its zone's private database network and prints the address to allow on a
database as a `/32` access rule. The VM's security group must allow nothing
from that network's range (the zone's `private network` in `pantech regions`); when it does, the CLI prints the API's message,
naming the rules to narrow, and how to change them with
`pantech security-groups rules remove` and `rules add`. `vm get` shows the
interface and its address; allow it on a database with
`pantech db access-rules add`.

### Dynamic IP

Dynamic IP rotates a standard VM's outbound IPv4 address on a schedule
(`every_12_hours` +60%, `daily` +50%, `weekly` +40%, `monthly` +30% on the VM's
plan price), with optional on-demand changes (`--on-demand`, +95%, up to 10 per
24 hours):

```sh
pantech vm create --name edge-1 --plan starter --image ubuntu-24-04 --ssh-key deploy --security-group locked --dynamic-ip weekly
pantech vm dynamic-ip get edge-1
pantech vm dynamic-ip set edge-1 --schedule daily --connections move --on-demand
pantech vm dynamic-ip rotate edge-1
pantech vm dynamic-ip off edge-1
```

The image decides where a VM can have one: the `dynamic ip` column of `pantech
images` lists the zones, and the `agent` column those for the Pantech agent. Some
images take the agent but no dynamic IP; `vm create` refuses those before it
orders anything.

A VM using dynamic IP must be a standard VM (not in a VPC subnet) with the
private network attached, a security group that allows nothing from the private
network's range, and the Pantech agent 0.5.0 or newer. `set` and `off` ask first
(`--yes` to skip) and wait until ready unless `--no-wait`; a setup that finishes
in `failed` exits with 5. `rotate` is never retried automatically so a lost
answer cannot spend an extra on-demand change.

A static_nat public IP keeps its address across VMs: `public-ips create --network
<net>` without `--vm` reserves one detached, `public-ips attach <ip> --vm <vm>`
points it at a VM (moving it if it is attached elsewhere), and
`public-ips detach <ip>` unmaps it. A held address is billed once, attached or
not, until `public-ips delete` releases it. `list` and `get` show `detached` and
`(applying)` while an attach or detach is still reaching the address. A VM with
a static_nat address cannot be deleted until it is detached or released.

`pantech load-balancers create --name web --public-ip <ip> --subnet <subnet>
--port 443 [--private-port 8443] [--algorithm roundrobin|leastconn|source]
[--allow CIDR…] [--target VM…]` spreads a port of a `load_balancer` public IP
across VMs; `update` renames it, changes the algorithm, or replaces its targets
(`--targets`, or `--no-targets`).

An appliance load balancer (`--zone` in a standard zone) can end HTTPS:
`--protocol https --certificate cert_…` serves an issued certificate from
`pantech certificates` (renewals reach it by themselves) and speaks plain HTTP to
your VMs; `--tls-policy modern|tls13` (default `modern`) and `--redirect-http`
(port 80 answers with a redirect to HTTPS). `update` takes the same three flags.
A certificate in use cannot be revoked or deleted; vpc_native load balancers
pass TLS through as `tcp`.

`pantech kubernetes create --name prod --zone <zone> --version 1.31.2
--node-plan <plan> [--subnet <subnet>] [--control-nodes 1|3] (--workers N |
--autoscale MIN:MAX) [--api-allow CIDR…]` creates a cluster; every node is
billed as a VM of the plan. `configure` (alias `scale`) sets `--workers`,
`--autoscale MIN:MAX` or `--no-autoscale`, and `--api-allow` or
`--api-allow-any`; `upgrade --version` takes one of the versions `get` lists as
available. `pantech kubernetes kubeconfig <cluster> -o FILE` writes the admin
kubeconfig readable only by you (mode 0600); `--stdout` prints it instead, and
one of the two is required. It is a cluster-admin credential: keep it like a
password.

`pantech webhooks create --url https://… --event 'instance.*' [--event …]
[--description …]` sends your organization's events to an https URL as signed
JSON POSTs; `pantech webhooks event-types` lists what can be subscribed to
(an exact type, `<resource>.*` or `*`). The signing secret (`whsec_…`) is
printed once, alone on stdout, and never again; `rotate-secret` makes a new one
the same way, and the old one keeps signing for 24 hours. `update` changes only
the flags given (`--event` replaces the whole list; `--enable` / `--disable`).
`test` queues a `webhook.test` event, `deliveries list` shows one page at a time
(`--limit`, `--cursor`, or `--all`), `deliveries get` shows the exact payload
sent, and `deliveries redeliver` sends one again with the same event id.

### Instance access

`pantech vm access <vm>` (or `pantech instances access <id>`) lists the
addresses that connected to a VM's SSH (22) and RDP (3389) ports over the last
seven days, one row per address and port, the most frequent first, with each
address's country and network when known. It is recorded from connection
metadata on the host (addresses, ports and counts), never what a connection
carried.

### Custom images and user data

Bake your software and settings into an image once, then launch identical VMs
from it in seconds instead of installing on each one.

```sh
pantech vm stop web-1                     # a stopped VM gives a consistent copy
pantech images create --name web-base --from-instance web-1 --description "nginx + app deps" --wait
pantech images list --visibility private
pantech vm create --name web-2 --plan starter --image-id web-base --ssh-key deploy
pantech vm rebuild web-3 --image-id web-base      # erase and reinstall an existing VM
```

Before imaging, remove what should not be in every copy: SSH host keys, API
keys and tokens, `.env` files, shell history and logs. An image can also be
made from a snapshot (`--from-snapshot`). It launches VMs only in its own
region, on plans whose disk is at least its minimum, and is billed per
GiB-month of its size at the snapshot rate until deleted, so `images create`
asks first. Encrypted, Windows and copied VMs cannot be imaged. Custom images
are enabled per organization.

`--user-data` on `vm create` and `vm rebuild` runs cloud-init on first boot:

```sh
cat > cloud-init.yaml <<'YAML'
#cloud-config
packages: [nginx]
runcmd:
  - systemctl enable --now nginx
YAML
pantech vm create --name web-1 --plan starter --image ubuntu-24-04 --ssh-key deploy --user-data @cloud-init.yaml
```

Give `@file`, `@-` for stdin, or the text itself; it is sent exactly as written
(never base64), at most 10 KiB, starting with `#cloud-config`, `#!`,
`#cloud-boothook`, `## template: jinja` or `Content-Type: multipart/mixed`.
Prefer `@file`: text on the command line stays in your shell history. User data
may hold secrets, so the CLI never prints it, and the platform keeps it
encrypted until the VM is set up and never returns it (`vm get` shows only
whether there was some). Linux images only.

### One-click apps

Install an open-source app on a new VM at first boot, at a pinned and tested
version. The app is free; you pay for the VM.

```sh
pantech apps list
pantech apps get wordpress                         # minimum plan, ports, licence
pantech vm create --name blog --plan standard --app wordpress \
  --app-admin-email ada@example.com --app-domain blog.example.com --ssh-key deploy
pantech vm app show blog                           # URL, administrator, firewall
pantech vm app password blog                       # preseeded apps: shown once
pantech vm app open-admin blog                     # first_visitor apps, once your account exists
pantech vm app subnet-rules blog --acknowledge-subnet-wide   # VPC only, see below
```

A *preseeded* app has an administrator with a generated password, shown once
by `vm app password` and then deleted: store it in your password manager and
change it in the app. It refuses to print when stdout is not a terminal unless
you pass `--yes`, so it does not land in a log by accident. A *first_visitor*
app makes whoever opens it first its administrator, so its admin page (and
SSH) answers only your address (`--app-admin-cidr`, default: the address you
run the CLI from) until you create your account and run `vm app open-admin`.
`--app` uses the app's own image and cannot be combined with `--user-data`.
One-click apps are enabled per organization.

**Apps in a VPC subnet.** Outside a VPC the VM gets a firewall of its own that
opens only the app's ports. In a VPC subnet the firewall rules belong to the
subnet, and a subnet rule admits traffic to *every* server in the subnet, not
only the app's. So Pantech never changes them by itself, and the app is not
reachable from the internet until they exist, even with `--app-public-ip`.
`pantech vm app show blog` lists the rules the app needs, which ones the subnet
already admits, and a suggested rule number for each missing one. Safest first:
put the app in a subnet of its own; or add narrower rules yourself
(`pantech api POST /subnets/<subnet>/firewall-rules`); or let Pantech add
exactly the missing ones:

```sh
pantech vm app show blog                                    # review "Required rules"
pantech vm app subnet-rules blog --acknowledge-subnet-wide  # shows them and asks first
```

`--acknowledge-subnet-wide` is required and never assumed (`--yes` skips only
the question). Rules already in place are left alone, your own rules are never
changed, and the rules Pantech added are removed when the VM is deleted.
Deleting such a VM with a public IP takes two steps: `pantech vm delete`
releases the address first, and the platform deletes the VM about a minute
later; the command waits for both.

### Cost, size and activity

`pantech vm sizing <vm>` (or `pantech instances sizing <id>`) shows what a VM
costs a month and so far this billing period (before VAT), how much of its CPU,
memory and disk it uses, and whether its plan is the right size, too small or
too big. When another plan fits better it shows that plan, its price and how to
get there: resize the VM, or, for a smaller plan, create a new VM and move to
it, because a VM's disk cannot shrink. `not enough data yet` means it cannot be
judged: it has run for less than a day, or its memory is not measured. `idle`
means it has done almost nothing for a week: no plan is suggested, and nothing
is ever stopped for you. **Advice: partner recommendation** marks advice our
sizing partner's recommendation produced or agreed with; it only ever names
Pantech plans.

`pantech vm activity <vm>` shows what uses a VM right now: CPU, memory, disk,
network, and the busiest programs of the last half hour by name. Start there
when a VM is slow.

```sh
pantech vm sizing web-1
pantech vm activity web-1
# every VM that is on the wrong plan
for id in $(pantech vm list -q); do echo "$id $(pantech vm sizing "$id" -q)"; done | grep too_
```

Both only read, with `--json` for the API's answer.

### Resource map

`pantech map` shows everything your organization runs, grouped by kind (VMs,
volumes, databases, Kubernetes clusters, load balancers, functions, buckets,
public IPs, networks and subnets), with what each has cost this calendar month
so far, before VAT, and the connections between them: a volume attached to a
VM, a VM in a subnet, a public IP on a load balancer, a load balancer's
targets (**configured**), and the traffic between two of your own VMs over the
last 24 hours, with the bytes sent each way (**measured**).

```sh
pantech map
pantech map --kind instance     # only VMs, and their connections
pantech map --json              # the API's answer
```

Each kind is on the map only where you may read it, and costs need billing
access. When a kind could not be read in time the map still shows the rest and
warns which kinds are missing: run it again for them.

### Goals

A goal says what you want, and Pantech proposes the changes, each with what it
does to the monthly bill and a risk: stop VMs on a schedule
(`stop_on_schedule`), right-size (`rightsize`), stop idle VMs (`stop_idle`) or
remove old storage (`cleanup_storage`). **Nothing changes until a person
approves a proposal**, unless the goal's `--approval-mode` lets it run low-risk
changes (`allow_low_risk`) or all but deletes (`allow_all`) without asking; you
are asked before choosing either. A delete always needs a person.

```sh
pantech goals draft "stop my dev VMs at 7pm on weekdays"   # creates nothing; prints the create command
pantech goals create --name "Dev VMs at night" --kind stop_on_schedule --tag env=dev \
  --stop-at 19:00 --start-at 07:00 --days mon,tue,wed,thu,fri
pantech goals create --name "Old storage" --kind cleanup_storage --volumes --snapshots
pantech goals list
pantech goals update "Dev VMs at night" --pause
pantech goals proposals list "Dev VMs at night" --state open
pantech goals proposals approve gprop_123     # shows the change and asks; runs it at once, as you
pantech goals proposals reject gprop_456      # dismisses it, and advice (new_instance)
```

`approve` reads the proposal's version unless you pass `--version`, shows the
change and asks before it runs (`--yes` skips the question). It needs
`goals:Approve` and the change's own permission, such as `instances:Stop`. A
proposal is decided once and expires after 24 hours; if the resource changed
since it was read, approve again after `pantech goals proposals list`. A
change's monthly effect shows as **hidden** when it cannot be priced or you may
not read billing (`billing:Read`); it is never shown as zero. A goal Pantech
paused says "paused by Pantech": nothing of it runs and only Pantech support
resumes it, though you can still reject its proposals or delete it. An
organization may draft 5 goals a minute and 100 a day; past that `draft` says
when to try again. Access
policies use `goals:Read`, `goals:Create`, `goals:Update`, `goals:Delete` and
`goals:Approve`.

### Billing export

`pantech billing focus --month 2026-11` writes your organization's billed
charges for a calendar month as [FinOps FOCUS 1.2](https://focus.finops.org)
rows, ready for any FOCUS-aware cost tool: CSV by default, or `--format json`
(or `--json`). It goes to stdout, or to `--output FILE` (never overwritten
without `--force`). Amounts are exactly what was billed, in your billing
currency; the current month holds what has been billed so far.

### Migrating from another cloud

`pantech migrate` reads an account in another cloud and plans its move to
Pantech, then moves it item by item if you want. A plan creates nothing on
Pantech and changes nothing in the other cloud. `pantech migrate providers`
lists the clouds it reads: AWS, Google Cloud, Azure and Huawei Cloud through
short-lived tokens Pantech signs and your cloud trusts, and DigitalOcean,
Hetzner, Linode, Vultr, Contabo and OpenStack through the Pantech Migrate agent,
which you run with a read-only token that never leaves your machine. Any
connection, AWS, Google Cloud, Azure and Huawei Cloud included, can have one agent
for the copy steps that read from inside your network: server copies (the agent
runs on the server with `pantech-migrate-agent run --server-copy sco_…`),
database imports and Kubernetes moves (`pantech migrate agent enroll`).

```sh
pantech migrate connect --name "Production AWS"      # saves ./pantech-migrate-<id>.json
pantech migrate set-role ccn_… --role-arn arn:aws:iam::123456789012:role/… --wait
pantech migrate scan ccn_… --wait                     # what it runs and what it costs
pantech migrate plan csn_… --name "Move to Pantech" [--region <region>]
pantech migrate show mig_…                            # every item, its flags, the cost estimate
pantech migrate item mig_… --key <key> --exclude      # or --include, --plan, --storage-gb, --cidr, --role, --email
pantech migrate terraform mig_… [--out DIR] [--force] # main.tf and variables.tf
```

`connect` saves a CloudFormation template that creates, in your account, a
read-only role only Pantech can assume, with short-lived tokens; no access keys
are ever sent to Pantech. It prints AWS's one-click create-stack link and opens
it in your browser (`--no-browser` to only print it; a link to anywhere but
`console.aws.amazon.com` is never shown or opened). `--template-out PATH` saves
the template elsewhere; a file already there is kept unless you pass `--force`,
and a symbolic link is never written through. Create the stack, then send its `RoleArn` output
with `set-role`; `--wait` (or `connection <id> --watch`) follows the check, and
`retry` checks again after a failure, and `rename-connection --name` renames one. `disconnect` asks first and removes the
connection and its scans; delete the stack in AWS to revoke the role there too.

`scan --wait` checks every 3 seconds until the scan has succeeded or failed, then
shows what it found per kind, the regions read, anything it could not read, and
the account's monthly bill. Reading spend costs USD 0.01 on your AWS bill, so
`scan` asks first (`--yes` to skip).
`scans <connection>` lists them, and `scan-show <scan> [--inventory] [--wait]`
shows one, with every item it found.

`scan-show --inventory` also shows each server's CPU (average and 95th
percentile) and network use over the last 14 days, read from the source
cloud's own monitoring (nothing enters the server), and the source cloud's own
security findings on the scanned servers where it has them; a warning says
when either could not be read.

`plan` maps every item to its Pantech equivalent with a cost estimate of two
figures: **Now on** your current cloud (the account's average monthly bill when
Pantech can read it, otherwise the planned servers at that cloud's public
on-demand prices) and **Same size on Pantech** (the planned servers, disks and
networks). There is no savings line and no other cloud. Pantech reviews
the scanned resources of every plan automatically: `show` and `plans` print its
risk level (`safe`, `review` or `high`), what asked for a review, and the
review status. A `review` or `high` plan waits for a short review by Pantech
before anything moves from it (the plan's creator is emailed the decision);
until then a move is refused with `MIGRATION_REVIEW_REQUIRED`, and after a
rejection with `MIGRATION_REVIEW_REJECTED`. Planning, editing and exporting
work meanwhile. `show` lists the items grouped by kind, with
their status (`planned`, `excluded` or `unsupported`) and flags (`!` marks one
that makes the item unsupported); use an item's key with `item` to change it.
`plans` lists them, `rename --name` renames one, and `delete` asks first.
`terraform` writes the files to `./pantech-migrate-<id>/` and never overwrites
one without `--force` (nor writes through a symbolic link, even with it); every
file is checked before any is written, and each is written whole or not at all. A connection check or scan that fails exits with 5.

The AI planner proposes, item by item, which servers, databases and volumes
to move, onto which Pantech plan, in which wave, and which to leave behind,
with a safety summary, risks, questions to answer and the monthly saving at
list and plan prices. It reads only sizes, instance types, regions, prices and
Pantech's safety verdict, and a proposal changes nothing until you apply it:

```sh
pantech migrate proposals create mig_…       # waits for it (at most about 90 seconds); --no-wait returns its id
pantech migrate proposals list mig_…
pantech migrate proposals get mig_… mpr_… [--wait]
pantech migrate proposals apply mig_… mpr_…  # sets each moved item's plan, excludes what it leaves behind
```

A proposal ends `proposed`, `held` (the plan needs Pantech's review first, so
it cannot be applied: `MIGRATION_PROPOSAL_HELD`) or `failed` (exit 5). Where
the planner is not available (`MIGRATE_PLANNER_UNAVAILABLE`), plan by hand with
`show` and `item`.

Other clouds connect the same way, with `--provider`:

```sh
pantech migrate connect --provider gcp --name "Production GCP"   # saves the gcloud script
pantech migrate set-federation ccn_… --gcp-project-number … --gcp-pool-id … --gcp-provider-id … \
  --gcp-service-account … --gcp-project web --wait               # what the script printed
pantech migrate connect --provider azure --name Azure            # Azure CLI script; --azure-* flags
pantech migrate connect --provider huawei --name Huawei          # steps; --huawei-idp-id, --huawei-project REGION=ID
pantech migrate connect --provider hetzner --name Hetzner        # how to make a read-only token
pantech migrate agent enroll ccn_…                               # the agent's one-time command, alone on stdout
pantech migrate agent revoke ccn_…                               # asks first
```

`connect` saves the setup next to you (`./pantech-migrate-<id>.sh` or `.md`, and
its further files as `./pantech-migrate-<id>-<file>`), never overwriting one
without `--force`. `agent enroll` prints the command with its one-time code
once; the code works once, for an hour.

Moving what a plan lists (each move is free; what it creates bills as usual,
and the steps that create something billed or delete data ask first, `--yes`
to skip):

```sh
pantech migrate invite mig_… --key user:… [--key …]              # invite the plan's people, with their roles
pantech migrate buckets access ccn_… --bucket logs               # saves the copy role's template
pantech migrate buckets access ccn_… --role-arn <CopyRoleArn output>
pantech migrate buckets start --connection ccn_… --source logs --to-new acme-logs
pantech migrate buckets show bim_… --wait                        # then resync [--mirror-deletes]
pantech migrate servers start mig_… --key instance:… --security-group sg_…
pantech migrate servers show sco_… --wait                        # then sync, and cutover (builds the billed instance)
pantech migrate databases start mig_… --key database:… --into db_… --source-ref prod-db [--mode replicate]
pantech migrate databases show dbi_… --wait                      # then check, cutover, revoke-access
pantech migrate kubernetes source-access                         # manifests for the source cluster
pantech migrate kubernetes start mig_… --key kubernetes_cluster:… --cluster k8s_… [--copy-volumes]
pantech migrate kubernetes preview kmv_…                         # then apply, sync-volumes, cutover
pantech migrate kubernetes manifests kmv_…                       # the moved manifests, for GitOps (no Secret values)
```

Every `list` and `show` takes `--json`; `show --wait` follows a move until it
settles and exits with 5 if it failed. Database logins stay on your Migrate
agent: `--source-ref` only names one in its configuration.

Every API error is printed with the API's own message, each invalid field and
what it must be (on a `422`), and the error code and request id to quote to
support.

The CLI sends an `Idempotency-Key` with every write and retries network errors,
429s and 5xxs with the same key, so a retried change never happens twice.

### Load balancer security

An https appliance load balancer can stop attacks and abuse before they reach
your VMs.

```sh
# a new load balancer built for the web application firewall
pantech lb create --name web --zone af-abj-1 --port 443 --protocol https --certificate cert_01JD… --waf detect --target web-1,web-2
pantech lb waf-events web                          # what the rules matched
pantech lb security set web --disable-rule 942100 --exclude /api/upload=920420
pantech lb security set web --waf block            # once nothing legitimate is flagged
pantech lb security set web --rate-limit 'path=/login,requests=10,window=60'
pantech lb security set web --deny 203.0.113.0/24
pantech lb security show web
```

- **WAF**: the OWASP Core Rule Set. Start in `detect` (records, refuses
  nothing), tune with `waf-events`, `--disable-rule` and `--exclude`, then
  `block`. `--paranoia 1-4` and `--body-limit-kb` tune how much it inspects;
  `--fail-closed` refuses traffic when the engine is down instead of letting it
  through uninspected. A paid monthly add-on on a load balancer created with
  `--waf` (one created without it cannot turn it on later).
- **Rate limits** (up to 10): `path=` prefix, `requests=`, `window=` seconds,
  `key=ip|ip_path`, `action=429|deny`.
- **IP lists**: `--allow` is never refused by rate limits or country rules;
  `--deny` is always refused.
- **Countries**: `--block-countries` or `--allow-countries` (part of the WAF).
- **Behind Cloudflare**: `--trust-cloudflare` reads the real visitor address
  from `CF-Connecting-IP`, only from Cloudflare's ranges; `--only-cloudflare`
  refuses every connection that does not come through Cloudflare. Behind your
  own proxy: `--trusted-proxy` with `--proxy-header`.

`security set` reads the current settings and changes only what you pass; a
list flag replaces its list, and `none` clears it. `--from-file` starts from a
JSON file instead (unknown fields are refused). It asks first. For VMs behind
Cloudflare without a load balancer, admit only Cloudflare in a security group:

```sh
pantech security-groups rules add web --source-preset cloudflare --rule ingress:tcp:443
pantech ip-presets get cloudflare                  # the ranges, kept current by Pantech
```

### Pantech Tunnel

Give a service on your own machine (a laptop, a server behind NAT) a public
HTTPS address without opening a port. The `pantech-tunnel` client connects out
to Pantech's edges and serves your local port through them.

```sh
pantech tunnel create --name my-app
pantech tunnel credentials create laptop --code    # one-time login code, 15 minutes
pantech tunnel run my-app --port 3000              # prints: install, log in, serve
pantech tunnel get my-app                          # connected clients, traffic
pantech tunnel domains add my-app app.example.com  # prints the CNAME and TXT records
pantech tunnel domains verify my-app app.example.com
pantech tunnel domains attach-certificate my-app app.example.com --certificate cert_01JD…
pantech tunnel summary                             # this month against the free allowance
```

Anyone with the address can reach your service: share only what you mean to,
and keep its own login on. A credential reaches only your tunnels; make one per
machine so a lost laptop can be revoked alone. `--code` is recommended (the
long-lived secret never passes through your clipboard); without it the secret
(`ptc_…`) is printed once, for CI: keep it in your secret store and log in with
`printf '%s' "$PANTECH_TUNNEL_CREDENTIAL" | pantech-tunnel login --credential -`,
never with the secret on the command line. Your first tunnel is free; others are
billed per hour while they exist, and `tunnel create` asks first. Pantech
Tunnel is enabled per organization.

### Managed Valkey

`--engine valkey` on `pantech db create` makes an in-memory key-value store
that Redis clients speak to, for caches, sessions, queues and rate limits.

```sh
pantech db create --name cache --engine valkey --version 8.1 --plan starter --zone af-abj-1 \
  --eviction-policy allkeys-lru --access-rule 203.0.113.4/32
pantech db get cache            # connection URI, memory used against the limit, evictions
pantech db update cache --eviction-policy noeviction
```

It is reached over TLS only, at the connection URI `db get` shows
(`rediss://<user>@<host>:<port>/0`; add the password after the user name and
verify the server with `pantech db ca-certificate`). `--eviction-policy`
decides what happens when memory is full: `noeviction` (the default) refuses
writes and keeps every key, which queues such as BullMQ, Sidekiq and Celery
need; `allkeys-lru` removes the least recently used keys, right for a cache.

### Prices and estimates

```sh
pantech pricing rate-card --currency NGN           # every meter and plan, before VAT
pantech pricing estimate --machine plan=starter,count=2 --database plan=standard,storage-gb=50 \
  --object-storage storage-gb=100,egress-gb=20 --include-vat
pantech pricing estimate --file estimate.json --json
```

Each `estimate` line is a flag (repeat it for more lines) or a field of the
`--file` request; `pantech pricing estimate --help` lists them. A line that
cannot be priced is named and left out of the total, never guessed.

### DNS and domains

`pantech dns` hosts zones on Pantech DNS, on Pantech's own name servers, and manages
their records; `pantech domains` buys domains, paid from your organization's
credit. Zones and domains are named by id (`dnsz_…`, `dom_…`) or by name.

```sh
pantech dns zones create example.com                  # prints the 2 name servers to set at your registrar
pantech dns zones quote                               # 5 zones free; what further ones cost a month
pantech dns zones verify example.com                  # check the delegation now
pantech dns records create example.com --name www --type A --value 203.0.113.10 [--ttl 300] [--wait]
pantech dns records update example.com dnsr_… --value 203.0.113.20 [--if-match <version>]
pantech dns export example.com > example.com.zone
pantech dns import example.com --file example.com.zone [--replace]

pantech domains search example                        # availability and prices
pantech domains register example.com --years 1 --contact-file contact.json --accept-terms [--wait]
pantech domains transfer example.com --auth-code-stdin --contact-file contact.json --accept-terms < code.txt
pantech domains renew example.com --years 1
pantech domains set example.com --auto-renew=on --lock=on --privacy=on
pantech domains nameservers example.com --pantech     # or --ns ns1.example.net --ns ns2.example.net
pantech domains contact example.com [--set contact.json]
(umask 077; pantech domains auth-code example.com > code.txt)   # to move the domain elsewhere
pantech domains orders example.com
pantech domains retry-payment dor_… [--wait]          # an order waiting for its payment
```

A new zone is `awaiting_delegation` until the domain's registrar points at
exactly its two name servers (records added meanwhile stay `pending` until it
is active); one left undelegated for 14 days is removed. A
domain bought through Pantech gets an active zone at once. Record changes are
`pending` until live, within about a minute: `--wait` follows one, and a change
that is refused exits with 5. `--value` is repeated for each value (commas in a
value are kept). `--if-match` changes or deletes a record only if its version
is still the one you read. `import --replace` deletes the records not in the
file, so it asks first; `zones delete` and `records delete` ask too.

`register`, `transfer` and `renew` show the price (before VAT) and that it is
charged to your organization's credit, and ask first (`--yes` to skip); a
failed order returns it to credit, and `--wait` exits with 5 when the order
fails. When your credit falls short, the order waits an hour for the rest: in
US dollars your saved card is charged the difference, and the command prints a
link only if your bank asks you to confirm the payment (on stderr; with
`--quiet`, the link alone); in naira, add credit. `domains retry-payment
<order>` tries again at once (after a declined card, a new saved card or new
credit) and waits another hour; it never charges twice. `--wait` follows the
order until the payment lands and it finishes. Unpaid when the window ends, it
fails `insufficient_credit` and nothing is charged.
`--contact-file` is a JSON file with the registrant (`type`, `first_name`,
`last_name`, `organization_name` for a company, `email`, `phone` as
`+CC.NUMBER`, `address_line1`, `city`, `state`, `country_code`, `postal_code`);
it is sent to the API and never printed, and only `domains contact` shows it,
to owners and admins. `--accept-terms` accepts the
[Domain Registration Agreement](https://pantechdynamics.com/legal/domain-registration).
Privacy protection, auto-renew and the transfer lock are on by default
(`--no-privacy`, `--auto-renew=false`; `domains set --lock=off` before moving away).
Where a TLD prices privacy (`domains tlds` shows its price a year), it is added for
every year of a registration, transfer or renewal while it is on, and the price
`register` asks with includes it; `--no-privacy` leaves it out. `domains set
--privacy=off` is free; `--privacy=on` buys a year of it, paid from credit before
privacy is turned on.
The .ng registry hides every registrant's contact details, so privacy is always
on for .ng domains (`domains tlds` shows "always on") and `--no-privacy` or
`--privacy=off` is refused; .ng contacts need `state` and `postal_code`, and a
name.ng registrant must be a person. `auth-code` asks first, then prints the code once,
alone on stdout: anyone with it can move the domain away from Pantech.

### Container registry

`pantech registry` manages your organization's private registry at
`registry.pantechdynamics.com`. Repositories are named by id (`crr_…`) or by
name (`api/server`, `acme/api/server`, or the full image name).

```sh
pantech registry namespace set acme                   # claim your namespace (once)
pantech registry login                                # docker login with your API key, on stdin
docker push registry.pantechdynamics.com/acme/api/server:v1

pantech registry repos create api/server --keep-last 50 --keep-pattern "v*" [--immutable-tags]
pantech registry repos update api/server --visibility public
pantech registry tags list api/server
pantech registry tags delete api/server v1
(umask 077; pantech registry tokens create --name github-actions --permission push --repo api/server > token.txt)
pantech registry login --token-stdin < token.txt      # how CI logs in
pantech registry tokens revoke prt_…
```

`login` runs `docker login <registry> -u pantech --password-stdin` and gives it
the CLI's API key, or a registry token with `--token-stdin` (or `--token`), on
stdin: the credential is never on a command line. `--engine podman` uses
podman, and `--registry` (or `$PANTECH_REGISTRY`) another registry host. Without
docker or podman installed it says how to get one.

Registry tokens log in to the registry only, never to the API: `pull`, or `push`
(which includes pull), for every repository or those named with `--repo`, and
`--expires 90d` (or a date) to end one. `tokens create` prints the secret once,
alone on stdout. `repos delete`, `tags delete`, `tokens revoke` and making a
repository public ask first (`--yes` to skip). A retention flag of `0` (or
`--keep-pattern ""`) removes that rule, and `--no-retention` removes them all.

### Serverless functions

```sh
pantech functions create hello --public
pantech functions deploy hello ./hello --runtime nodejs24 --secret TOKEN="$TOKEN"   # waits until it serves
pantech functions deploy worker ./worker --runtime go1.27   # also python3.14, bun1.3, ruby3.3, php8.4… (go1.25 is deprecated)
pantech functions invoke worker --async --data '{"order":42}'   # runs later, retried; follow with: pantech functions async list worker
curl https://hello-<project code>.fn.pantechdynamics.com/?name=Ada   # the URL get and create print
pantech functions secrets set STRIPE_KEY="$STRIPE_KEY"   # every function gets it within a minute, no deploy
pantech functions deploy hello --reuse-code --runtime nodejs24 --env-file .env --keep-secret TOKEN   # new settings, same code
pantech functions invoke hello --data '{"query":{"name":"Ada"}}'
pantech functions logs hello --follow
pantech functions schedules create hello --cron "0 6 * * *" --tz Africa/Lagos
pantech functions rollback hello 1
```

`deploy` takes one file (up to 256 KiB), a folder, which it zips (leaving out `.git`, `node_modules`,
`__pycache__` and virtualenvs; `package.json` or `requirements.txt` dependencies install at build), or a
`.zip` up to 25 MiB. Each deploy carries its whole environment, so pass every `--env` and `--secret`
again, or keep a secret from the serving version with `--keep-secret NAME`; `--reuse-code` changes only
settings. Secrets every function shares go in `pantech functions secrets`, which needs no deploy. A protected function's callers send a key from `pantech functions keys create`. See the
[guide](https://docs.pantechdynamics.com/compute/serverless-functions).

### Object storage (beta)

S3-compatible buckets, in closed beta: `pantech object-storage` shows whether it
is on for your organization, the S3 endpoint, direct-upload availability,
block-public-access state and account limits; `pantech object-storage settings
--block-public-access=true|false` toggles organization-wide Block All Public
Access (turning it on asks first, since public objects stop being served at
once); `pantech object-storage usage [--range 24h|7d|30d]` reports hourly
transfer and request counts. Buckets are named by id (`bkt_…`) or by name;
names are shared by everyone.

```sh
pantech object-storage settings --block-public-access=true
pantech buckets create my-app-uploads [--quota 100] [--versioning] [--object-lock] [--encryption sse_s3]
pantech buckets update my-app-uploads --quota-gb 200 --encryption sse_s3 --public-prefix public/
pantech buckets shared
pantech buckets stats my-app-uploads
pantech buckets cors set my-app-uploads --file cors.json
pantech buckets lifecycle set my-app-uploads --file lifecycle.json
pantech buckets tags set my-app-uploads --tag env=prod
pantech buckets object-lock set my-app-uploads --mode governance --days 30
pantech buckets shares create my-app-uploads --grantee-org org_… --permissions read_only --prefix exports/
pantech buckets notifications create my-app-uploads --name thumbs --event object.created --prefix images/ --target-type function --target-id fn_…
pantech buckets domains create my-app-uploads --hostname assets.example.com --certificate cert_… --index-document index.html --spa-mode --cache-ttl 3600
pantech buckets objects upload my-app-uploads images/logo.png --file ./logo.png
pantech buckets objects list my-app-uploads --prefix images/
pantech buckets objects visibility my-app-uploads images/logo.png --public
pantech buckets objects download my-app-uploads images/logo.png --out ./logo.png
pantech buckets objects presign-download my-app-uploads images/logo.png --expires-in 3600
pantech buckets objects upload-form my-app-uploads --key-prefix incoming/ --max-bytes 10485760 --expires-in 900
pantech buckets objects restore-version my-app-uploads images/logo.png [--version-id v1]
pantech object-storage keys create --name app [--permissions read_write|read_only|write_only] [--bucket my-app-uploads] [--prefix uploads/] [--expires-in 90d]
aws s3 ls s3://my-app-uploads --endpoint-url https://s3.af-abj.pantechdynamics.com
pantech buckets empty my-app-uploads
pantech buckets delete my-app-uploads [--force]      # --force deletes its objects too
pantech object-storage keys revoke osk_…
```

Storage is billed at 500 naira per GiB a month, measured hourly; data out and
requests are free during the beta. `buckets create` asks first because it costs
money, and `object-storage settings --block-public-access=true`, `buckets empty`,
`buckets delete`, `buckets objects delete`, `buckets shares revoke`,
`buckets notifications delete`, `buckets domains delete` and `keys revoke` ask
too (`--yes` to skip). `buckets objects upload` automatically switches to
multipart upload for files larger than 20 MiB. `keys create` takes bucket names
(not `bkt_` ids) for `--bucket` and prints the secret once and never again.

### Teams and access policies

`pantech iam` decides who in your organization may do what. Owners are allowed
everything; a matching deny wins, for admins too; admins are otherwise allowed
everything; members get what their policies (attached to them or their teams)
allow, plus every Read action while the member baseline is `read`. Teams and
policies are named by id or by name, members by id (`usr_…`) or email.

```sh
pantech iam actions --service instances               # what policies are written in
pantech iam policies create --file staging-operators.json
pantech iam teams create Platform
pantech iam teams members Platform add ada@example.com
pantech iam policies attach staging-operators --team Platform
pantech iam access ada@example.com                    # role, teams, policies, baseline
pantech iam simulate --user ada@example.com --action instances:Delete --resource-name prod-api
pantech iam settings set --member-baseline none       # members get only what policies allow
```

A policy file is `{"name", "description", "statements": [...]}`, or a bare array
of statements with `--name`; `pantech iam policies --help` shows one, and a
field the CLI does not know is refused rather than ignored. `policies update`
replaces the statements and keeps the name and description unless given; it
sends `If-Match` with the version it just read (or `--if-match`), so a change
made meanwhile is never overwritten. Pantech's own policies (`pol_pantech_…`)
can be attached but not changed.

`pantech iam actions` marks the actions that delete or revoke something in its
destructive column. Shell completion offers Pantech's managed policy ids
(`pol_pantech_…`, including `pol_pantech_tunnel_manager`,
`pol_pantech_registry_admin` and `pol_pantech_webhook_manager`) wherever a
policy is named.

`attach`, `detach`, `policies update`, `policies delete`, `teams delete`, adding
and removing team members, and `settings set --member-baseline none` ask first
(`--yes` to skip): each changes what people may do within seconds. An email
must match exactly one member, ignoring case; `pantech iam members [--q]` lists
them.

### Certificates

`pantech certificates` gets TLS certificates issued free by a publicly trusted CA
and renewed automatically 30 days before they expire.

```sh
pantech certificates request example.com '*.example.com' api.example.org --exportable --wait
pantech certificates verify cert_…                  # check the CNAMEs now
pantech certificates export cert_… --out-dir /etc/ssl/example
pantech certificates import --cert cert.pem --chain chain.pem --key key.pem
pantech certificates reimport cert_… --cert new.pem --key new-key.pem
```

Names in an active Pantech DNS zone are validated automatically. For any other
name, `request` (and `get` and `verify`) print the CNAME record to add at its
DNS host, once (`_acme-challenge.<name> CNAME <token>.acme.pantechdynamics.com`):
it keeps every renewal automatic while it stays. `--wait` follows a request
until it is issued; one that fails exits with 5.

`export` works only for a certificate created with `--exportable`. It writes
`cert.pem`, `chain.pem`, `fullchain.pem` and `privkey.pem` to `--out-dir`
(default `./<certificate id>`) with mode 0600, never over a file without
`--force` nor through a symbolic link, and prints the key only with `--stdout`.
Every export emails your owners and admins. `export`, `revoke` and `delete`
ask first (`--yes` to skip).

### MCP

`pantech mcp install <client>` connects an AI app to Pantech through the Model
Context Protocol, so it can list, create and manage your cloud for you. The
clients are `claude-code`, `claude`, `cursor`, `vscode`, `windsurf`, `codex`,
`gemini`, `chatgpt` and `grok` (`pantech mcp list-clients`).

By default the app uses the hosted server, `https://mcp.pantechdynamics.com/mcp`:
the first time, it opens your browser and you approve it in the console, choosing
the organization, what it may do (read only, manage, or manage and delete) and
for how long. Revoke it there any time. `--local` runs
[`pantech-mcp`](https://pantechdynamics.com/mcp) on this machine instead
(`pantech-mcp stdio`), with your signed-in profile or `PANTECH_API_KEY`.

| Client | What `install` does |
| --- | --- |
| `claude-code` | `claude mcp add --scope user …`, or edits `~/.claude.json` |
| `claude` | Prints the connector steps; `--local` edits Claude Desktop's `claude_desktop_config.json` |
| `cursor` | Edits `~/.cursor/mcp.json` |
| `vscode` | Edits your user `mcp.json` (`~/Library/Application Support/Code/User`, `~/.config/Code/User`, `%APPDATA%\Code\User`) |
| `windsurf` | Edits `~/.codeium/windsurf/mcp_config.json` |
| `codex` | Edits `~/.codex/config.toml` (or `$CODEX_HOME`); then run `codex mcp login pantech` |
| `gemini` | `gemini mcp add --scope user …`, or edits `~/.gemini/settings.json` |
| `chatgpt` | Prints the connector steps |
| `grok` | Prints the xAI API tool to add, with a Pantech API key (read-only recommended) |

A config file keeps every other server and setting; the old one is saved as
`<file>.bak`, and the new one is readable only by you. A file the CLI cannot read
is left alone. `--print` shows what would be added and changes nothing.
`pantech mcp status` shows the hosted server, whether `pantech-mcp` is
installed, and which apps already have Pantech.

### Shell completion

```sh
pantech completion zsh > "${fpath[1]}/_pantech"    # zsh
pantech completion bash > /etc/bash_completion.d/pantech   # bash
pantech completion fish > ~/.config/fish/completions/pantech.fish
```

Commands, flags and fixed values (such as `--waf`, `--eviction-policy` and
managed policy ids) complete.

### Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Done |
| 1 | Anything else |
| 2 | The command was used wrongly |
| 3 | Not signed in, or the key was refused or lacks the scope |
| 4 | Not found |
| 5 | An operation, order (including a domain order), connection check, scan, migration proposal, DNS record change, certificate request or dynamic IP setup finished, but failed |
| 130 | Interrupted |

## Development

```sh
make build       # ./pantech
make test        # go vet and go test
make dist        # release archives for every platform, in dist/
```

The CLI always signs in through `https://console.pantechdynamics.com` and calls
`https://api.pantechdynamics.com`. `PANTECH_CONFIG_DIR` points the CLI at
another config directory, and `PANTECH_NO_KEYRING=1` keeps it out of your
keychain, for testing.

The sign-in protocol, both the CLI's half and pantech-console's, is described in
[`docs/cli-auth-protocol.md`](docs/cli-auth-protocol.md).

## Releasing

Pull requests that change what the CLI does add a line under **Unreleased** in
[`CHANGELOG.md`](CHANGELOG.md). To release, rename that heading to the version
and date (`## v0.3.0 — 2026-11-02`), keep an empty `## Unreleased` above it, and
merge to `main`. `.github/workflows/auto-release.yml` sees a version that has no
tag yet, tags it and runs the release; a push whose newest version is already
tagged releases nothing.

Tagging by hand still works, for a pre-release for example:

```sh
git tag v0.3.0-rc.1 && git push origin v0.3.0-rc.1
```

The release fails if `CHANGELOG.md` has no section for the tag (pre-releases
need none).

`.github/workflows/release.yml` tests and builds every platform on a GitHub
runner (`make dist`), then a runner on the website server, labelled
`pantech-downloads`, publishes the build with `scripts/publish-release.sh` into
`/srv/pantech-downloads/cli`. Nginx there serves that directory:

```
https://pantechdynamics.com/install              the install script
https://pantechdynamics.com/cli/latest.txt       the newest version (never cached)
https://pantechdynamics.com/cli/<version>/       pantech_<os>_<arch>.tar.gz, SHA256SUMS
```

A published version is never replaced: its files are cached for a year, so
fix forward with a new version. A tag with a hyphen (`v0.2.0-rc.1`) is
published at its own URL but does not become the latest. Every version
carries its own installer, so a pre-release can be tried end to end before
anything public changes:

```sh
curl -fsSL https://pantechdynamics.com/cli/v0.2.0-rc.1/install | bash -s -- v0.2.0-rc.1
```

The server side (the directory, the runner, the nginx locations) is set up
once; pantech-web-new's `deploy/README.md` covers it.
