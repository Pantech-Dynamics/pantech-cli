package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const valkeyBody = `{"id":"db_9","name":"cache","engine":"valkey","version":"8.1","port":6379,"zone_id":"af-abj-1","hostname":"db-9.example.test","admin_username":"dbadmin",
"desired_state":"running","observed_state":"running","access_rules":[],"tls_required":true,"eviction_policy":"noeviction",
"connection_uri":"rediss://dbadmin@db-9.example.test:6379/0",
"engine_metrics_json":"{\"used_memory\":1000000000,\"maxmemory\":1073741824,\"evicted_keys\":0,\"connected_clients\":4,\"maxclients\":10000,\"keys\":1200}"}`

func TestDBCreateValkeyWithAnEvictionPolicy(t *testing.T) {
	create := []string{"db", "create", "--name", "cache", "--engine", "valkey", "--version", "8.1", "--plan", "starter", "--zone", "af-abj-1", "--yes", "--no-wait"}
	accepted := strings.Replace(strings.Replace(dbAccepted, "%s", "false", 1), "%s", "null", 1)
	f, srv := newFakeAPI(t)
	f.on("GET /plans", 200, plansBody).on("POST /databases", 202, accepted)
	if r := run(t, srv, "", append(create, "--eviction-policy", "allkeys-lru")...); r.err != nil {
		t.Fatal(r.err)
	}
	got := f.sentJSON("POST", "/databases")
	if got["engine"] != "valkey" || got["eviction_policy"] != "allkeys-lru" {
		t.Fatalf("body = %v", got)
	}
	for _, args := range [][]string{
		{"db", "create", "--name", "app", "--engine", "postgresql", "--version", "18", "--plan", "starter", "--zone", "af-abj-1", "--eviction-policy", "allkeys-lru", "--yes"},
		append(create, "--eviction-policy", "random"),
	} {
		if r := run(t, srv, "", args...); !IsUsage(r.err) {
			t.Fatalf("%v: err = %v, want a usage error", args, r.err)
		}
	}
}

func TestDBUpdateEvictionPolicy(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("PATCH /databases/db_9", 200, valkeyBody)
	r := run(t, srv, "", "db", "update", "db_9", "--eviction-policy", "volatile-ttl")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if got := f.sentJSON("PATCH", "/databases/db_9"); !reflect.DeepEqual(got, map[string]any{"eviction_policy": "volatile-ttl"}) {
		t.Fatalf("body = %v", got)
	}
	f.routes = map[string][]reply{}
	f.on("PATCH /databases/db_9", 422, `{"status":422,"code":"ENGINE_FEATURE_UNSUPPORTED","detail":"Not for this engine."}`)
	if r := run(t, srv, "", "db", "update", "db_9", "--eviction-policy", "noeviction"); r.err == nil || !strings.Contains(r.err.Error(), "which settings each engine takes") {
		t.Fatalf("err = %v", r.err)
	}
}

func TestDBGetValkeyShowsTheURIAndMemory(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /databases/db_9", 200, valkeyBody)
	r := run(t, srv, "", "db", "get", "db_9")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"rediss://dbadmin@db-9.example.test:6379/0", "noeviction", "953.7 MiB of 1.0 GiB (93%)", "nearly full", "Evicted keys", "4 of 10000", "valkey-cli -u rediss://"} {
		if !strings.Contains(r.stdout+r.stderr, want) {
			t.Fatalf("output lacks %q:\n%s%s", want, r.stdout, r.stderr)
		}
	}
}

func TestSecurityGroupRulesAddFromCloudflare(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /security-groups/sg_1", 200, `{"id":"sg_1","name":"web","rules":[{"direction":"ingress","protocol":"tcp","port_range":"22","cidr":"203.0.113.4/32"}]}`).
		on("PUT /security-groups/sg_1/rules", 202, `{"operation_id":"op_1","resource_id":"sg_1"}`).
		on("GET /operations/op_1", 200, `{"id":"op_1","status":"succeeded"}`)
	r := run(t, srv, "", "sg", "rules", "add", "sg_1", "--source-preset", "cloudflare", "--rule", "ingress:tcp:443")
	if r.err != nil {
		t.Fatal(r.err)
	}
	want := map[string]any{"rules": []any{
		map[string]any{"direction": "ingress", "protocol": "tcp", "port_range": "22", "cidr": "203.0.113.4/32"},
		map[string]any{"direction": "ingress", "protocol": "tcp", "port_range": "443", "cidr": "", "source_preset": "cloudflare"},
	}}
	if got := f.sentJSON("PUT", "/security-groups/sg_1/rules"); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v", got)
	}
	for _, args := range [][]string{
		{"--source-preset", "cloudflare", "--rule", "egress:tcp:443"},
		{"--source-preset", "cloudflare", "--rule", "ingress:tcp:443:0.0.0.0/0"},
		{"--source-preset", "akamai", "--rule", "ingress:tcp:443"},
	} {
		if r := run(t, srv, "", append([]string{"sg", "rules", "add", "sg_1"}, args...)...); !IsUsage(r.err) {
			t.Fatalf("%v: err = %v, want a usage error", args, r.err)
		}
	}
}

func TestSecurityGroupPresetRulesAreMatchedByPort(t *testing.T) {
	f, srv := newFakeAPI(t)
	expanded := `{"id":"sg_1","name":"web","rules":[{"direction":"ingress","protocol":"tcp","port_range":"443","cidr":"173.245.48.0/20","source_preset":"cloudflare"},
{"direction":"ingress","protocol":"tcp","port_range":"443","cidr":"103.21.244.0/22","source_preset":"cloudflare"},
{"direction":"ingress","protocol":"tcp","port_range":"22","cidr":"203.0.113.4/32","source_preset":null}]}`
	f.on("GET /security-groups/sg_1", 200, expanded).
		on("PUT /security-groups/sg_1/rules", 202, `{"operation_id":"op_1","resource_id":"sg_1"}`).
		on("GET /operations/op_1", 200, `{"id":"op_1","status":"succeeded"}`).
		on("GET /security-groups", 200, `{"data":[{"id":"sg_1","name":"web"}],"next_cursor":null}`)
	r := run(t, srv, "", "sg", "rules", "add", "sg_1", "--source-preset", "cloudflare", "--rule", "ingress:tcp:443")
	if r.err != nil || !strings.Contains(r.stderr, "already has these rules") || len(f.sent("PUT", "/security-groups/sg_1/rules")) != 0 {
		t.Fatalf("stderr %q err %v", r.stderr, r.err)
	}
	if r := run(t, srv, "", "sg", "rules", "remove", "sg_1", "--source-preset", "cloudflare", "--rule", "ingress:tcp:443", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	want := map[string]any{"rules": []any{map[string]any{"direction": "ingress", "protocol": "tcp", "port_range": "22", "cidr": "203.0.113.4/32"}}}
	if got := f.sentJSON("PUT", "/security-groups/sg_1/rules"); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v", got)
	}
	r = run(t, srv, "", "sg", "get", "sg_1")
	if r.err != nil || !strings.Contains(r.stdout, "tcp 443 from cloudflare (173.245.48.0/20)") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
}

func TestIAMActionsShowDestructive(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /iam/actions", 200, `{"data":[{"action":"tunnels:Delete","service":"tunnels","description":"Delete a tunnel.","resource_types":["tunnel"],"read":false,"destructive":true},
{"action":"tunnels:Read","service":"tunnels","description":"Read tunnels.","resource_types":["tunnel"],"read":true,"destructive":false}]}`)
	r := run(t, srv, "", "iam", "actions", "--service", "tunnels")
	if r.err != nil || !strings.Contains(r.stdout, "DESTRUCTIVE") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	for _, line := range strings.Split(r.stdout, "\n") {
		if strings.HasPrefix(line, "tunnels:Delete") && !strings.Contains(line, "yes") {
			t.Fatalf("delete not marked: %q", line)
		}
		if strings.HasPrefix(line, "tunnels:Read") && strings.Contains(line, " yes ") {
			t.Fatalf("read marked destructive: %q", line)
		}
	}
}

func TestIAMPolicyCompletionOffersManagedPolicies(t *testing.T) {
	root := newRoot(&app{})
	get, _, err := root.Find([]string{"iam", "policies", "attach"})
	if err != nil || get.ValidArgsFunction == nil {
		t.Fatalf("no completion on attach: %v", err)
	}
	got, dir := get.ValidArgsFunction(get, nil, "pol_pantech_t")
	if !reflect.DeepEqual(got, []string{"pol_pantech_tunnel_manager"}) || dir != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("completion = %v %v", got, dir)
	}
	for _, id := range []string{"pol_pantech_tunnel_manager", "pol_pantech_registry_admin", "pol_pantech_webhook_manager"} {
		got, _ := get.ValidArgsFunction(get, nil, id)
		if len(got) != 1 {
			t.Fatalf("%s not offered", id)
		}
	}
	if got, _ := get.ValidArgsFunction(get, []string{"pol_pantech_support"}, ""); got != nil {
		t.Fatalf("completed a second argument: %v", got)
	}
}

func TestDeletesStillSendAnIdempotencyKey(t *testing.T) {
	// The API no longer requires one on DELETE; sending one is harmless and
	// keeps a retried delete from acting twice.
	f, srv := newFakeAPI(t)
	f.on("DELETE /tunnels/tun_1", 204, "")
	if r := run(t, srv, "", "tunnel", "delete", "tun_1", "--yes"); r.err != nil {
		t.Fatal(r.err)
	}
	if calls := f.sent("DELETE", "/tunnels/tun_1"); len(calls) != 1 || calls[0].IdempotencyKey == "" {
		t.Fatalf("calls = %+v", calls)
	}
}
