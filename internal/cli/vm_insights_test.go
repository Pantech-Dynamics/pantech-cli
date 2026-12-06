package cli

import (
	"strings"
	"testing"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
)

const (
	sizingTooBig = `{"instance_id":"vm_1","plan":{"id":"plan_4","name":"Business"},"monthly_price":{"amount_minor":3400000,"currency":"NGN"},"month_to_date":{"amount_minor":412345,"currency":"NGN"},
"usage":{"window_days":7,"cpu_avg_percent":4.2,"cpu_p95_percent":11.84,"memory_avg_percent":18.5,"memory_p95_percent":22.4,"disk_used_percent":31},
"verdict":"too_big","reason":"It uses at most 12% of its CPU.","suggestion":{"plan":{"id":"plan_2","name":"Starter"},"monthly_price":{"amount_minor":1700000,"currency":"NGN"},"monthly_difference":{"amount_minor":-1700000,"currency":"NGN"},"how":"new_instance"},
"source":"measured_in_vm","as_of":"2026-12-04T10:00:00Z"}`
	sizingTooSmall = `{"instance_id":"vm_2","plan":{"id":"plan_2","name":"Starter"},"monthly_price":{"amount_minor":1700000,"currency":"NGN"},"month_to_date":null,
"usage":{"window_days":7,"cpu_avg_percent":61,"cpu_p95_percent":97.2,"memory_avg_percent":88.1,"memory_p95_percent":96,"disk_used_percent":null},
"verdict":"too_small","reason":"Its memory is nearly full.","suggestion":{"plan":{"id":"plan_4","name":"Business"},"monthly_price":{"amount_minor":3400000,"currency":"NGN"},"monthly_difference":{"amount_minor":1700000,"currency":"NGN"},"how":"resize"},
"source":"measured_by_platform","as_of":"2026-12-04T10:00:00Z"}`
	sizingNew = `{"instance_id":"vm_3","plan":{"id":"plan_2","name":"Starter"},"monthly_price":{"amount_minor":1700000,"currency":"NGN"},"month_to_date":null,
"usage":{"window_days":0,"cpu_avg_percent":null,"cpu_p95_percent":null,"memory_avg_percent":null,"memory_p95_percent":null,"disk_used_percent":null},
"verdict":"not_enough_data","reason":"It has run for less than a day.","suggestion":null,"source":"measured_by_platform","as_of":"2026-12-04T10:00:00Z"}`
	activityBusy = `{"as_of":"2026-12-04T10:00:00Z","cpu_percent":93.4,"memory_percent":71,"disk_percent":null,"network_in_bps":1048576,"network_out_bps":2048,
"programs":[{"name":"postgres","cpu_percent":81.2,"memory_mb":912},{"name":"evil\u001b[2J","cpu_percent":3.1,"memory_mb":44}],"source":"measured_in_vm"}`
)

func wantAll(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Fatalf("output lacks %q:\n%s", w, text)
		}
	}
}

func TestVMSizingTooBigByName(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances", 200, `{"data":[{"id":"vm_1","name":"web-1","observed_state":"running"}],"next_cursor":null}`)
	f.on("GET /instances/vm_1/sizing", 200, sizingTooBig)

	r := run(t, srv, "", "instances", "sizing", "web-1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "too big", "It uses at most 12% of its CPU.", "Business", "NGN 34,000.00/month before VAT", "NGN 4,123.45",
		"4.2% on average, 11.8% at the 95th percentile", "31% full", "over 7 days, measured inside the VM",
		"Starter", "NGN 17,000.00/month before VAT, NGN 17,000.00 less", "create a new VM")
	wantAll(t, r.stderr, "https://docs.pantechdynamics.com/compute/right-size")

	if r := run(t, srv, "", "vm", "sizing", "vm_1", "-q"); r.err != nil || r.stdout != "too_big\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
	if r := run(t, srv, "", "vm", "sizing", "vm_1", "--json"); r.err != nil || !strings.Contains(r.stdout, `"amount_minor": -1700000`) {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestVMSizingTooSmall(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_2/sizing", 200, sizingTooSmall)
	r := run(t, srv, "", "vm", "sizing", "vm_2")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "too small", "measured by the platform", "NGN 17,000.00 more", "resize this VM")
	if strings.Contains(r.stdout, "so far") || strings.Contains(r.stdout, "Disk") {
		t.Fatalf("shows what was not measured:\n%s", r.stdout)
	}
}

// On the largest plan there is nothing bigger to suggest.
func TestVMSizingTooSmallWithoutSuggestion(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_4/sizing", 200, `{"instance_id":"vm_4","plan":{"id":"plan_9","name":"Largest"},"monthly_price":null,"month_to_date":null,
"usage":{"window_days":7,"cpu_avg_percent":91,"cpu_p95_percent":99,"memory_avg_percent":null,"memory_p95_percent":null,"disk_used_percent":null},
"verdict":"too_small","reason":"Its CPU is full.","suggestion":null,"source":"measured_by_platform","as_of":"2026-12-04T10:00:00Z"}`)
	r := run(t, srv, "", "vm", "sizing", "vm_4")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "too small", "91% on average")
	wantAll(t, r.stderr, "pantech vm activity vm_4")
	if strings.Contains(r.stdout, "Better fit") || strings.Contains(r.stdout, "Price") {
		t.Fatalf("shows what there is not:\n%s", r.stdout)
	}
}

func TestVMSizingNotEnoughData(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_3/sizing", 200, sizingNew)
	r := run(t, srv, "", "vm", "sizing", "vm_3")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "not enough data yet", "It has run for less than a day.", "NGN 17,000.00/month")
	if strings.Contains(r.stdout, "CPU") || strings.Contains(r.stdout, "Better fit") || strings.Contains(r.stderr, "right-size") {
		t.Fatalf("judges a VM it has not measured:\n%s%s", r.stdout, r.stderr)
	}
}

// A VM whose memory is not measured inside it cannot be judged, however long
// it has run; what was measured is still shown.
func TestVMSizingMemoryNotMeasured(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_5/sizing", 200, `{"instance_id":"vm_5","plan":{"id":"plan_2","name":"Starter"},"monthly_price":{"amount_minor":1700000,"currency":"NGN"},"month_to_date":null,
"usage":{"window_days":7,"cpu_avg_percent":12,"cpu_p95_percent":30,"memory_avg_percent":null,"memory_p95_percent":null,"disk_used_percent":null},
"verdict":"not_enough_data","reason":"Its memory use is not measured yet.","suggestion":null,"source":"measured_by_platform","as_of":"2026-12-04T10:00:00Z"}`)
	r := run(t, srv, "", "vm", "sizing", "vm_5")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "not enough data yet", "Its memory use is not measured yet.", "12% on average", "over 7 days")
	if strings.Contains(r.stdout, "Memory  ") {
		t.Fatalf("shows memory nobody measured:\n%s", r.stdout)
	}
}

func TestVMActivity(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/activity", 200, activityBusy)
	r := run(t, srv, "", "vm", "activity", "vm_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "93.4%", "71%", "—", "postgres", "81.2%", "912 MB", "evil[2J")
	if strings.Contains(r.stdout, "\x1b") {
		t.Fatalf("a program's name reached the terminal uncleaned: %q", r.stdout)
	}
	if r := run(t, srv, "", "vm", "activity", "vm_1", "-q"); r.err != nil || r.stdout != "postgres\nevil[2J\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestVMActivityWithoutPrograms(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/activity", 200, `{"as_of":"2026-12-04T10:00:00Z","cpu_percent":3,"memory_percent":null,"disk_percent":null,"network_in_bps":0,"network_out_bps":0,"programs":[],"source":"measured_by_platform"}`)
	r := run(t, srv, "", "vm", "activity", "vm_1")
	if r.err != nil || !strings.Contains(r.stderr, "No programs reported") {
		t.Fatalf("stdout %q stderr %q err %v", r.stdout, r.stderr, r.err)
	}
}

// Every figure the API does not know is null, and none of them is shown as 0.
func TestVMInsightsNothingKnown(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/activity", 200, `{"as_of":"2026-12-04T10:00:00Z","cpu_percent":null,"memory_percent":null,"disk_percent":null,"network_in_bps":null,"network_out_bps":null,"programs":[],"source":"measured_by_platform"}`)
	f.on("GET /instances/vm_1/sizing", 200, `{"instance_id":"vm_1","plan":{"id":"plan_2","name":"Starter"},"monthly_price":null,"month_to_date":null,
"usage":{"window_days":5,"cpu_avg_percent":null,"cpu_p95_percent":null,"memory_avg_percent":null,"memory_p95_percent":null,"disk_used_percent":null},
"verdict":"right_size","reason":"It fits.","suggestion":null,"source":"measured_by_platform","as_of":"2026-12-04T10:00:00Z"}`)
	for _, what := range []string{"activity", "sizing"} {
		r := run(t, srv, "", "vm", what, "vm_1")
		if r.err != nil {
			t.Fatal(r.err)
		}
		if strings.Contains(r.stdout, "0%") || strings.Contains(r.stdout, "0 B/s") || strings.Contains(r.stdout, "Price") {
			t.Errorf("%s shows a figure nobody measured:\n%s", what, r.stdout)
		}
	}
}

func TestVMInsightsErrors(t *testing.T) {
	f, srv := newFakeAPI(t)
	for _, what := range []string{"sizing", "activity"} {
		f.on("GET /instances/vm_403/"+what, 403, `{"status":403,"code":"FORBIDDEN","detail":"Your role does not allow this."}`)
		for id, code := range map[string]string{"vm_403": "FORBIDDEN", "vm_404": "RESOURCE_NOT_FOUND"} {
			r := run(t, srv, "", "vm", what, id)
			if !api.IsCode(r.err, code) || r.stdout != "" {
				t.Errorf("%s %s: stdout %q err %v", what, id, r.stdout, r.err)
			}
		}
	}
}

func TestVMSizingIdleWithPartnerRecommendation(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_5/sizing", 200, `{"instance_id":"vm_5","plan":{"id":"plan_2","name":"Starter"},"monthly_price":{"amount_minor":1700000,"currency":"NGN"},"month_to_date":null,
"usage":{"window_days":7,"cpu_avg_percent":0.4,"cpu_p95_percent":1.1,"memory_avg_percent":9,"memory_p95_percent":10,"disk_used_percent":12},
"verdict":"idle","reason":"It has done almost nothing for a week.","partner_recommendation":true,"suggestion":null,"source":"measured_in_vm","as_of":"2026-12-04T10:00:00Z"}`)
	r := run(t, srv, "", "vm", "sizing", "vm_5")
	if r.err != nil {
		t.Fatal(r.err)
	}
	wantAll(t, r.stdout, "idle", "It has done almost nothing for a week.", "Advice", "partner recommendation")
	wantAll(t, r.stderr, "pantech vm stop vm_5")
	if r := run(t, srv, "", "vm", "sizing", "vm_5", "-q"); r.err != nil || r.stdout != "idle\n" {
		t.Fatalf("stdout %q, err %v", r.stdout, r.err)
	}
}

func TestVMSizingWithoutPartnerRecommendation(t *testing.T) {
	f, srv := newFakeAPI(t)
	f.on("GET /instances/vm_1/sizing", 200, sizingTooBig)
	r := run(t, srv, "", "vm", "sizing", "vm_1")
	if r.err != nil {
		t.Fatal(r.err)
	}
	if strings.Contains(r.stdout, "partner") {
		t.Fatalf("shows a partner recommendation:\n%s", r.stdout)
	}
}
