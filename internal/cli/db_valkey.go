package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/Pantech-Dynamics/pantech-cli/internal/api"
	"github.com/Pantech-Dynamics/pantech-cli/internal/output"
)

// Managed Valkey: an in-memory key-value store, engine "valkey".

var evictionPolicies = []string{"noeviction", "allkeys-lru", "volatile-lru", "allkeys-lfu", "volatile-lfu", "volatile-ttl"}

func checkEvictionPolicy(p string) error {
	if !slices.Contains(evictionPolicies, p) {
		return fmt.Errorf("--eviction-policy %q: use %s", p, strings.Join(evictionPolicies, ", "))
	}
	return nil
}

var dbEngineHints = map[string]string{
	"ENGINE_FEATURE_UNSUPPORTED":       "This engine does not have that feature: \"pantech db create --help\" says which settings each engine takes.",
	"INVALID_DATABASE_EVICTION_POLICY": "Use one of: " + strings.Join(evictionPolicies, ", ") + ".",
}

// valkeyMetrics are the figures a Valkey server last reported.
type valkeyMetrics struct {
	UsedMemory       *int64   `json:"used_memory"`
	MaxMemory        *int64   `json:"maxmemory"`
	EvictedKeys      *int64   `json:"evicted_keys"`
	ConnectedClients *int64   `json:"connected_clients"`
	MaxClients       *int64   `json:"maxclients"`
	Keys             *int64   `json:"keys"`
	OpsPerSec        *float64 `json:"instantaneous_ops_per_sec"`
}

// valkeyPairs are a Valkey database's eviction policy and, once reported,
// its memory against the limit, evictions and clients.
func valkeyPairs(d *api.Database) []output.Pair {
	pairs := []output.Pair{{"Eviction policy", output.Or(d.EvictionPolicy)}}
	if d.EngineMetricsJSON == nil || *d.EngineMetricsJSON == "" {
		return append(pairs, output.Pair{"Memory", "not reported yet"})
	}
	var m valkeyMetrics
	if json.Unmarshal([]byte(*d.EngineMetricsJSON), &m) != nil {
		return pairs
	}
	nonNeg := func(p *int64) bool { return p != nil && *p >= 0 }
	switch {
	case nonNeg(m.UsedMemory) && nonNeg(m.MaxMemory) && *m.MaxMemory > 0:
		pct := float64(*m.UsedMemory) * 100 / float64(*m.MaxMemory)
		mem := fmt.Sprintf("%s of %s (%.0f%%)", bytesText(*m.UsedMemory), bytesText(*m.MaxMemory), pct)
		if pct >= 90 && d.EvictionPolicy != nil && *d.EvictionPolicy == "noeviction" {
			mem += ": nearly full, and noeviction refuses writes when full"
		}
		pairs = append(pairs, output.Pair{"Memory", mem})
	case nonNeg(m.UsedMemory):
		pairs = append(pairs, output.Pair{"Memory", bytesText(*m.UsedMemory) + " used"})
	}
	if nonNeg(m.Keys) {
		pairs = append(pairs, output.Pair{"Keys", fmt.Sprint(*m.Keys)})
	}
	if nonNeg(m.EvictedKeys) {
		pairs = append(pairs, output.Pair{"Evicted keys", fmt.Sprint(*m.EvictedKeys)})
	}
	if nonNeg(m.ConnectedClients) {
		c := fmt.Sprint(*m.ConnectedClients)
		if nonNeg(m.MaxClients) {
			c += fmt.Sprintf(" of %d", *m.MaxClients)
		}
		pairs = append(pairs, output.Pair{"Clients", c})
	}
	return pairs
}
