package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const rateCardBody = `{"nominal_month_hours":730,"vat_rate_basis_points":750,"prices_include_vat":false,
"meters":[{"meter":"object_storage_gb_hours","product":"object_storage","name":"Object storage","kind":"charge","reference_quantity":1,"reference_unit":"GB-month",
"prices":[{"currency":"NGN","priced":true,"unit_price_micros":1,"reference_amount_micros":1,"reference_amount_minor":3000},{"currency":"USD","priced":false,"unit_price_micros":null,"reference_amount_micros":null,"reference_amount_minor":null}]},
{"meter":"load_balancer_waf_hours","product":"networking","name":"WAF add-on","kind":"charge","reference_quantity":730,"reference_unit":"hours",
"prices":[{"currency":"NGN","priced":true,"reference_amount_minor":1200000},{"currency":"USD","priced":true,"reference_amount_minor":1000}]}],
"plans":[{"slug":"starter","name":"Starter","vcpu":1,"memory_mb":1024,"disk_gb":25,"prices":[{"currency":"NGN","server":{"priced":true,"amount_minor":1500000,"unpriced_reason":null},"server_without_public_address":{"priced":true,"amount_minor":1200000,"unpriced_reason":null},"kubernetes_node":{"priced":true,"amount_minor":1200000,"unpriced_reason":null}},{"currency":"USD","server":{"priced":true,"amount_minor":1200,"unpriced_reason":null},"server_without_public_address":{"priced":true,"amount_minor":1000,"unpriced_reason":null},"kubernetes_node":{"priced":true,"amount_minor":1000,"unpriced_reason":null}}]}],
"appliance_load_balancer":[],"dns_free_zones":5,"kubernetes_control_plane_minor":0,"object_storage_monthly_minimum":[]}`

func TestPricingRateCard(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /pricing/rate-card", 200, rateCardBody)
	r := run(t, srv, "", "pricing", "rate-card", "--currency", "usd")
	if r.err != nil {
		t.Fatal(r.err)
	}
	for _, want := range []string{"WAF add-on", "USD 10.00", "730 hours", "USD not priced", "starter", "USD 12.00"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	if strings.Contains(r.stdout, "NGN") {
		t.Fatalf("--currency USD showed NGN:\n%s", r.stdout)
	}
	r = run(t, srv, "", "pricing", "rate-card", "--product", "object_storage")
	if r.err != nil || strings.Contains(r.stdout, "WAF") || !strings.Contains(r.stdout, "NGN 30.00") || strings.Contains(r.stdout, "starter") {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "pricing", "rate-card", "--currency", "EUR"); !IsUsage(r.err) {
		t.Fatalf("err = %v", r.err)
	}
}

const estimateBody = `{"currency":"NGN","nominal_month_hours":730,
"machines":[{"plan_slug":"starter","quantity":2,"running_hours":730,"priced":true,"unpriced_reason":null,"unit_monthly_estimate_minor":1500000,"total_monthly_estimate_minor":3000000},
{"plan_slug":"mega","quantity":1,"running_hours":730,"priced":false,"unpriced_reason":"plan_not_found","unit_monthly_estimate_minor":null,"total_monthly_estimate_minor":null}],
"extra_storage_gb":{"requested":0,"priced":true},"networks":{"requested":0,"priced":true},"snapshot_gb":{"requested":0,"priced":true},
"pricing_complete":false,"priced_subtotal_minor":4000000,"object_storage":null,
"databases":[{"plan_slug":"standard","quantity":1,"running_hours":730,"storage_gb":50,"standby":false,"connection_pooler":false,"public_endpoint":false,"servers":{"priced":true,"amount_minor":1000000},"pooler":{"priced":true,"amount_minor":0},"endpoint_address":{"priced":true,"amount_minor":0},"total":{"priced":true,"amount_minor":1000000,"unpriced_reason":null}}],
"load_balancers":[],"public_ips":null,"dns_zones":{"count":8,"free_zones":5,"billable_zones":3,"total":{"priced":true,"amount_minor":0,"unpriced_reason":null}},"kubernetes_clusters":[],"functions":null,
"unpriced_lines":[{"line":"machines[1]","reason":"plan_not_found"}],"vat":{"rate_basis_points":750,"amount_minor":300000},"total_minor":4300000}`

func TestPricingEstimateFromFlags(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /pricing/estimate", 200, estimateBody)
	r := run(t, srv, "", "pricing", "estimate", "--machine", "plan=starter,count=2", "--machine", "plan=mega,placement=vpc,hours=100",
		"--database", "plan=standard,storage-gb=50,standby", "--kubernetes", "node-plan=starter,nodes=3,public", "--load-balancer", "kind=appliance",
		"--object-storage", "storage-gb=100,egress-gb=20", "--functions", "requests=1000000", "--dns-zones", "8", "--public-ips", "0", "--include-vat")
	if r.err != nil {
		t.Fatal(r.err)
	}
	want := map[string]any{
		"currency": "NGN", "include_vat": true, "dns_zone_count": float64(8), "public_ip_count": float64(0),
		"machines": []any{
			map[string]any{"plan_slug": "starter", "quantity": float64(2), "running_hours": float64(730)},
			map[string]any{"plan_slug": "mega", "quantity": float64(1), "running_hours": float64(100), "placement": "vpc"},
		},
		"databases":           []any{map[string]any{"plan_slug": "standard", "quantity": float64(1), "running_hours": float64(730), "storage_gb": float64(50), "standby": true}},
		"kubernetes_clusters": []any{map[string]any{"node_plan_slug": "starter", "node_count": float64(3), "running_hours": float64(730), "public_endpoint": true}},
		"load_balancers":      []any{map[string]any{"kind": "appliance", "count": float64(1)}},
		"object_storage":      map[string]any{"storage_gb": float64(100), "egress_gb": float64(20), "write_requests": float64(0), "read_requests": float64(0)},
		"functions":           map[string]any{"requests": float64(1000000), "gb_seconds": float64(0)},
	}
	if got := f.sentJSON("POST", "/pricing/estimate"); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v\nwant   %v", got, want)
	}
	for _, want := range []string{"VM starter", "NGN 30,000.00", "database standard, 50 GB", "DNS zones (5 free)", "Subtotal  NGN 40,000.00", "VAT       NGN 3,000.00  (7.5%)", "Total     NGN 43,000.00"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	if !strings.Contains(r.stderr, "machines[1] could not be priced (plan_not_found)") {
		t.Fatalf("stderr = %q", r.stderr)
	}
	if !strings.Contains(r.stdout, "not priced: plan_not_found") {
		t.Fatalf("stdout = %q", r.stdout)
	}
}

func TestPricingEstimateFromAFile(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("POST /pricing/estimate", 200, estimateBody)
	dir := t.TempDir()
	good := filepath.Join(dir, "est.json")
	_ = os.WriteFile(good, []byte(`{"currency":"USD","machines":[{"plan_slug":"starter","quantity":1,"running_hours":730}],"snapshot_gb":10}`), 0o600)
	r := run(t, srv, "", "pricing", "estimate", "--file", good, "--machine", "plan=standard", "--quiet")
	if r.err != nil || r.stdout != "4300000\n" {
		t.Fatalf("stdout %q err %v", r.stdout, r.err)
	}
	got := f.sentJSON("POST", "/pricing/estimate")
	if got["currency"] != "USD" || got["snapshot_gb"] != float64(10) || len(got["machines"].([]any)) != 2 {
		t.Fatalf("body = %v", got)
	}
	bad := filepath.Join(dir, "bad.json")
	_ = os.WriteFile(bad, []byte(`{"currency":"USD","machine":[{"plan_slug":"starter"}]}`), 0o600)
	if r := run(t, srv, "", "pricing", "estimate", "--file", bad); !IsUsage(r.err) || !strings.Contains(r.err.Error(), "machine") {
		t.Fatalf("err = %v, want the unknown field refused", r.err)
	}
}

func TestPricingEstimateRefusesBadLines(t *testing.T) {
	f, srv := newFakeAPI(t)
	for _, args := range [][]string{
		{},
		{"--machine", "count=2"},
		{"--machine", "plan=starter,hours=731"},
		{"--machine", "plan=starter,size=big"},
		{"--machine", "plan=starter,placement=moon"},
		{"--database", "plan=standard,standby=maybe"},
		{"--load-balancer", "kind=cloud"},
		{"--kubernetes", "nodes=3"},
		{"--dns-zones", "26"},
		{"--currency", "EUR", "--machine", "plan=starter"},
	} {
		if r := run(t, srv, "", append([]string{"pricing", "estimate"}, args...)...); !IsUsage(r.err) {
			t.Fatalf("%v: err = %v, want a usage error", args, r.err)
		}
	}
	if n := len(f.sent("POST", "/pricing/estimate")); n != 0 {
		t.Fatalf("%d estimates sent", n)
	}
}
