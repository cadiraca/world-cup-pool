package migrations

import (
	"encoding/json"

	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"

	"github.com/oyvhov/world-cup-pool/internal/seed"
)

// 0029 enables penalty-aware Tendency on the default scoring config:
// Tendency splits into 2pts advancer + 1pt correct decision mode (REG vs
// PENS), and accuracy components zero out on mode-mismatch in KO. Per-league
// custom configs are untouched — leagues can opt in by editing their config
// to set `match.penaltyAwareTendency: true`. The new shape stays backward
// compatible: omitted/false flag = legacy flat-3 Tendency.
func init() {
	m.Register(func(app core.App) error {
		rec, err := app.FindFirstRecordByFilter("scoring_configs", "isDefault = true")
		if err != nil {
			return nil // not seeded yet; seed will write the v3 shape
		}
		// Parse current config, set the flag, write back. Preserves any other
		// tuning the admin may have done (Forecast weights etc).
		var cfg map[string]any
		if err := json.Unmarshal([]byte(rec.GetString("config")), &cfg); err != nil {
			// unparseable — overwrite with the canonical default
			rec.Set("config", seed.DefaultScoringConfig)
			return app.Save(rec)
		}
		match, _ := cfg["match"].(map[string]any)
		if match == nil {
			match = map[string]any{}
			cfg["match"] = match
		}
		match["penaltyAwareTendency"] = true
		b, _ := json.Marshal(cfg)
		rec.Set("config", string(b))
		return app.Save(rec)
	}, func(app core.App) error {
		// Down: flip the flag back to false on the default config.
		rec, err := app.FindFirstRecordByFilter("scoring_configs", "isDefault = true")
		if err != nil {
			return nil
		}
		var cfg map[string]any
		if err := json.Unmarshal([]byte(rec.GetString("config")), &cfg); err != nil {
			return nil
		}
		if match, ok := cfg["match"].(map[string]any); ok {
			match["penaltyAwareTendency"] = false
			b, _ := json.Marshal(cfg)
			rec.Set("config", string(b))
			return app.Save(rec)
		}
		return nil
	})
}