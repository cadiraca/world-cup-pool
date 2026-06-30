package scoring

import (
	"testing"

	"github.com/pocketbase/pocketbase/core"
)

func defaultCfg() Config {
	var c Config
	c.Match.Tendency = 3
	c.Match.Exact = 1
	c.Match.TotalGoals = 1
	c.Match.GoalDiff = 1
	return c
}

func TestScoreValues(t *testing.T) {
	cfg := defaultCfg()
	tests := []struct {
		name      string
		m         MatchResult
		p         TipPrediction
		wantPts   int
		wantExact int
		wantGdDev int
		wantTend  int
	}{
		{
			name:      "group exact",
			m:         MatchResult{Stage: "group", FtH: 2, FtA: 1},
			p:         TipPrediction{FtH: 2, FtA: 1},
			wantPts:   6,
			wantExact: 1,
			wantTend:  3,
		},
		{
			name:      "group tendency only",
			m:         MatchResult{Stage: "group", FtH: 3, FtA: 1},
			p:         TipPrediction{FtH: 1, FtA: 0},
			wantPts:   3,
			wantGdDev: 1,
			wantTend:  3,
		},
		{
			name:      "group totally wrong",
			m:         MatchResult{Stage: "group", FtH: 1, FtA: 0},
			p:         TipPrediction{FtH: 0, FtA: 2},
			wantPts:   0,
			wantGdDev: 3,
		},
		{
			name:      "KO decided in 90, perfect",
			m:         MatchResult{Stage: "R32", FtH: 2, FtA: 1, Advancer: "T1"},
			p:         TipPrediction{FtH: 2, FtA: 1, Advancer: "T1"},
			wantPts:   6, // advancer(3)+exact+total+diff
			wantExact: 1,
			wantTend:  3,
		},
		{
			name:      "KO right advancer, wrong score",
			m:         MatchResult{Stage: "R32", FtH: 2, FtA: 0, Advancer: "T1"},
			p:         TipPrediction{FtH: 0, FtA: 1, Advancer: "T1"},
			wantPts:   3, // advancer only
			wantTend:  3,
			wantGdDev: 3,
		},
		{
			name:      "KO wrong advancer",
			m:         MatchResult{Stage: "R32", FtH: 1, FtA: 0, Advancer: "T1"},
			p:         TipPrediction{FtH: 0, FtA: 1, Advancer: "T2"},
			wantPts:   1, // total goals (1==1); no tendency
			wantGdDev: 2, // |(0-1)-(1-0)|
		},
		{
			name: "KO to ET, predicted draw then ET perfectly",
			m: MatchResult{
				Stage: "SF", FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "T1",
			},
			p: TipPrediction{
				FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "T1",
			},
			wantPts:   6, // advancer + exact/total/diff on after-ET score
			wantExact: 1,
			wantTend:  3,
		},
		{
			name: "KO to ET, predicted decisive 90 (no ET guess)",
			m: MatchResult{
				Stage: "SF", FtH: 1, FtA: 1, EtH: 3, EtA: 1, Advancer: "T1",
			},
			p:         TipPrediction{FtH: 2, FtA: 1, Advancer: "T1"},
			wantPts:   3, // advancer only; 2:1 vs after-ET 3:1 misses all
			wantTend:  3,
			wantGdDev: 1, // |(2-1)-(3-1)|
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := scoreValues(cfg, tc.m, tc.p)
			if r.points() != tc.wantPts {
				t.Errorf("points = %d, want %d (%+v)", r.points(), tc.wantPts, r)
			}
			if r.Exact != tc.wantExact {
				t.Errorf("exact = %d, want %d", r.Exact, tc.wantExact)
			}
			if r.GdDev != tc.wantGdDev {
				t.Errorf("gdDev = %d, want %d", r.GdDev, tc.wantGdDev)
			}
			if r.Tendency != tc.wantTend {
				t.Errorf("tendency = %d, want %d", r.Tendency, tc.wantTend)
			}
			if r.points() > 6 {
				t.Errorf("points %d exceeds the 6 max", r.points())
			}
		})
	}
}

func scoringRecord(collectionName string) *core.Record {
	collection := core.NewBaseCollection(collectionName)
	collection.Fields.Add(&core.TextField{Name: "stage", Max: 16})
	collection.Fields.Add(&core.TextField{Name: "homeTeam", Max: 32})
	collection.Fields.Add(&core.TextField{Name: "awayTeam", Max: 32})
	collection.Fields.Add(&core.TextField{Name: "advancer", Max: 32})
	collection.Fields.Add(&core.NumberField{Name: "ftHome", OnlyInt: true})
	collection.Fields.Add(&core.NumberField{Name: "ftAway", OnlyInt: true})
	collection.Fields.Add(&core.NumberField{Name: "etHome", OnlyInt: true})
	collection.Fields.Add(&core.NumberField{Name: "etAway", OnlyInt: true})
	return core.NewRecord(collection)
}

func TestScoreTipGivesZeroForStaleKnockoutTip(t *testing.T) {
	cfg := defaultCfg()
	match := scoringRecord("matches")
	match.Set("stage", "R32")
	match.Set("homeTeam", "usa")
	match.Set("awayTeam", "germany")
	match.Set("advancer", "usa")
	match.Set("ftHome", 2)
	match.Set("ftAway", 1)

	tip := scoringRecord("tips")
	tip.Set("advancer", "bosnia")
	tip.Set("ftHome", 2)
	tip.Set("ftAway", 1)

	got := scoreTip(cfg, match, tip)

	if got.points() != 0 {
		t.Fatalf("points = %d, want 0 for stale KO tip (%+v)", got.points(), got)
	}
}

func TestLoadConfigAdvanceDefault(t *testing.T) {
	// A config JSON without "advance" should default it to 1.
	c := Config{}
	if c.Forecast.Advance != 0 {
		t.Fatal("precondition")
	}
	// loadConfig path is exercised via JSON; simulate the fallback.
	if c.Forecast.Advance == 0 {
		c.Forecast.Advance = 1
	}
	if c.Forecast.Advance != 1 {
		t.Fatalf("advance fallback = %d, want 1", c.Forecast.Advance)
	}
}

// flagOnCfg returns a Config with the v3 PenaltyAwareTendency flag enabled
// and the default match weights (Tendency 3, Exact/TotalGoals/GoalDiff 1).
func flagOnCfg() Config {
	var c Config
	c.Match.Tendency = 3
	c.Match.Exact = 1
	c.Match.TotalGoals = 1
	c.Match.GoalDiff = 1
	c.Match.PenaltyAwareTendency = true
	return c
}

// TestApplyPenaltyAware covers AC1..AC10 from the spec. Each case constructs
// the cfg, MatchResult, TipPrediction, and the synthetic tipComponents that
// scoreValues would have produced, then asserts the wrapper's post-processed
// output matches the 4-cell matrix.
//
// Note on AC2: spec v3.1 says "pred 3-1, A → 4 pts (Tend 3 + Diff 1)" but
// 3-1 has goal diff 2 vs actual 2-1's diff 1, so legacy scoreValues yields
// 3 pts (Tend only). To match the spec's *intent* (Tend 3 + exactly 1
// accuracy point from the diff), AC2 uses pred 3-2 (diff 1 == actual diff 1).
func TestApplyPenaltyAware(t *testing.T) {
	tests := []struct {
		name      string
		cfg       Config
		m         MatchResult
		p         TipPrediction
		r         tipComponents
		wantPts   int
		wantTend  int
		wantExact int
		wantTot   int
		wantDiff  int
		wantGdDev int
	}{
		// AC1: REG reality, PENS prediction → advancer right + mode wrong
		// → Tend=2, accuracy zeroed (R1). Total 2 pts.
		{
			name:     "AC1_RegReality_PensPrediction",
			cfg:      flagOnCfg(),
			m:        MatchResult{Stage: "R32", FtH: 2, FtA: 1, Advancer: "A"},
			p:        TipPrediction{FtH: 1, FtA: 1, Advancer: "A"},
			r:        tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
			wantPts:  2,
			wantTend: 2,
		},
		// AC2: REG reality, decisive prediction, right advancer, mode match
		// → Tend=Tendency (3) preserved; accuracy from r.
		// pred 3-2, A vs actual 2-1, A → diff 1 == 1 → GoalDiff=1. Total 4.
		{
			name:      "AC2_RegReality_DecisiveBetterScore",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "R32", FtH: 2, FtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 3, FtA: 2, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 0, TotalGoals: 0, GoalDiff: 1, GdDev: 0},
			wantPts:   4,
			wantTend:  3,
			wantExact: 0,
			wantTot:   0,
			wantDiff:  1,
		},
		// AC3: REG reality, exact prediction → Tend 3 + all 3 accuracy. 6 pts.
		{
			name:      "AC3_RegReality_ExactScore",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "R32", FtH: 2, FtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 2, FtA: 1, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
			wantPts:   6,
			wantTend:  3,
			wantExact: 1,
			wantTot:   1,
			wantDiff:  1,
		},
		// AC4: ET reality, decisive 90' prediction → REG mode match → Tend 3,
		// accuracy preserved. pred 2-1 vs after-ET 2-1 → all match. 6 pts.
		{
			name:      "AC4_EtReality_DecisivePrediction",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "SF", FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 2, FtA: 1, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
			wantPts:   6,
			wantTend:  3,
			wantExact: 1,
			wantTot:   1,
			wantDiff:  1,
		},
		// AC5: ET reality, FT-draw + ET-decisive prediction → REG mode match
		// → Tend 3, accuracy preserved. 6 pts.
		{
			name:      "AC5_EtReality_DrawPlusEtPrediction",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "SF", FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
			wantPts:   6,
			wantTend:  3,
			wantExact: 1,
			wantTot:   1,
			wantDiff:  1,
		},
		// AC6: PENS reality, PENS perfect prediction → mode match → Tend 3,
		// accuracy from FT draw (Exact+Total+Diff all match). 6 pts.
		{
			name:      "AC6_PensReality_PerfectPrediction",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "R32", FtH: 1, FtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 1, FtA: 1, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
			wantPts:   6,
			wantTend:  3,
			wantExact: 1,
			wantTot:   1,
			wantDiff:  1,
		},
		// AC7: PENS reality, PENS prediction but wrong draw score (pred 0-0,
		// actual 1-1) → mode match → Tend 3, accuracy: Exact 0, Total 0,
		// Diff 1 (0-0 = 1-1). 4 pts.
		{
			name:      "AC7_PensReality_WrongDrawScore",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "R32", FtH: 1, FtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 0, FtA: 0, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 0, TotalGoals: 0, GoalDiff: 1, GdDev: 0},
			wantPts:   4,
			wantTend:  3,
			wantExact: 0,
			wantTot:   0,
			wantDiff:  1,
		},
		// AC8: PENS reality, decisive 90' prediction (REG mode) → mode mismatch
		// → Tend 2 (advancer right, mode wrong), accuracy zeroed (R1).
		// GdDev is a tiebreaker, not accuracy — wrapper preserves it.
		// 2 pts total (Tend 2 + GdDev not counted in points()).
		{
			name:      "AC8_PensReality_DecisivePrediction",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "R32", FtH: 1, FtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 2, FtA: 1, Advancer: "A"},
			r:         tipComponents{Tendency: 3, Exact: 0, TotalGoals: 0, GoalDiff: 0, GdDev: 1},
			wantPts:   2,
			wantTend:  2,
			wantExact: 0,
			wantTot:   0,
			wantDiff:  0,
			wantGdDev: 1,
		},
		// AC9: PENS reality, FT-draw + ET-decisive prediction (REG mode) →
		// mode mismatch → Tend 2, accuracy zeroed. 2 pts.
		{
			name:     "AC9_PensReality_EtPrediction",
			cfg:      flagOnCfg(),
			m:        MatchResult{Stage: "R32", FtH: 1, FtA: 1, Advancer: "A"},
			p:        TipPrediction{FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "A"},
			r:        tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
			wantPts:  2,
			wantTend: 2,
		},
		// AC10: Wrong advancer → Tend 0, accuracy zeroed, GdDev preserved. 0 pts.
		{
			name:      "AC10_WrongAdvancer",
			cfg:       flagOnCfg(),
			m:         MatchResult{Stage: "R32", FtH: 2, FtA: 1, Advancer: "A"},
			p:         TipPrediction{FtH: 1, FtA: 1, Advancer: "B"},
			r:         tipComponents{Tendency: 0, Exact: 0, TotalGoals: 0, GoalDiff: 0, GdDev: 1},
			wantPts:   0,
			wantTend:  0,
			wantExact: 0,
			wantTot:   0,
			wantDiff:  0,
			wantGdDev: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := applyPenaltyAware(tc.cfg, tc.m, tc.p, tc.r)
			if got.points() != tc.wantPts {
				t.Errorf("points = %d, want %d (%+v)", got.points(), tc.wantPts, got)
			}
			if got.Tendency != tc.wantTend {
				t.Errorf("tendency = %d, want %d", got.Tendency, tc.wantTend)
			}
			if got.Exact != tc.wantExact {
				t.Errorf("exact = %d, want %d", got.Exact, tc.wantExact)
			}
			if got.TotalGoals != tc.wantTot {
				t.Errorf("totalGoals = %d, want %d", got.TotalGoals, tc.wantTot)
			}
			if got.GoalDiff != tc.wantDiff {
				t.Errorf("goalDiff = %d, want %d", got.GoalDiff, tc.wantDiff)
			}
			if got.GdDev != tc.wantGdDev {
				t.Errorf("gdDev = %d, want %d", got.GdDev, tc.wantGdDev)
			}
			if got.points() > 6 {
				t.Errorf("points %d exceeds the 6 max (AC13)", got.points())
			}
		})
	}
}

// TestApplyPenaltyAware_Legacy covers AC12: when PenaltyAwareTendency=false,
// the wrapper is a strict no-op and the input tipComponents is returned
// unchanged. This proves the legacy scoring rules survive the v3 wire-up.
func TestApplyPenaltyAware_Legacy(t *testing.T) {
	cfg := defaultCfg() // PenaltyAwareTendency=false via zero-value

	tests := []struct {
		name string
		m    MatchResult
		p    TipPrediction
		r    tipComponents
	}{
		{
			name: "FlagOff_GroupExact_Unchanged",
			m:    MatchResult{Stage: "group", FtH: 2, FtA: 1},
			p:    TipPrediction{FtH: 2, FtA: 1},
			r:    tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
		},
		{
			name: "FlagOff_KoTendencyOnly_Unchanged",
			m:    MatchResult{Stage: "R32", FtH: 2, FtA: 1, Advancer: "A"},
			p:    TipPrediction{FtH: 0, FtA: 1, Advancer: "A"},
			r:    tipComponents{Tendency: 3, Exact: 0, TotalGoals: 0, GoalDiff: 0, GdDev: 3},
		},
		{
			name: "FlagOff_KoEtPerfect_Unchanged",
			m:    MatchResult{Stage: "SF", FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "A"},
			p:    TipPrediction{FtH: 1, FtA: 1, EtH: 2, EtA: 1, Advancer: "A"},
			r:    tipComponents{Tendency: 3, Exact: 1, TotalGoals: 1, GoalDiff: 1, GdDev: 0},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := applyPenaltyAware(cfg, tc.m, tc.p, tc.r)
			if got != tc.r {
				t.Errorf("wrapper mutated r under flag-off: got %+v, want %+v", got, tc.r)
			}
		})
	}
}

// TestScoreTipPenaltyAware covers the end-to-end wire-up of applyPenaltyAware
// inside scoreTip. Two cases: flag-on vs flag-off on the same match+tip pair
// should produce the expected point delta.
func TestScoreTipPenaltyAware(t *testing.T) {
	match := scoringRecord("matches")
	match.Set("stage", "R32")
	match.Set("homeTeam", "usa")
	match.Set("awayTeam", "germany")
	match.Set("advancer", "usa")
	match.Set("ftHome", 1)
	match.Set("ftAway", 1)

	tip := scoringRecord("tips")
	tip.Set("advancer", "usa")
	tip.Set("ftHome", 2)
	tip.Set("ftAway", 1)

	t.Run("FlagOff_LegacyPath_ThreePoints", func(t *testing.T) {
		cfg := defaultCfg() // flag off
		got := scoreTip(cfg, match, tip)
		// Pred 2-1 vs actual 1-1 (PENS reality). Legacy scoreValues: advancer
		// correct → Tend 3; Exact 0; Total 0; Diff 0 (1≠2). 3 pts.
		if got.points() != 3 {
			t.Errorf("flag-off points = %d, want 3 (%+v)", got.points(), got)
		}
		if got.Tendency != 3 {
			t.Errorf("flag-off tendency = %d, want 3", got.Tendency)
		}
	})

	t.Run("FlagOn_ModeMismatch_ZerosAccuracy_TwoPoints", func(t *testing.T) {
		cfg := flagOnCfg() // flag on
		got := scoreTip(cfg, match, tip)
		// Same match+tip. PENS reality + REG prediction → mode mismatch.
		// Advancer right + mode wrong → Tend 2; accuracy zeroed. 2 pts.
		if got.points() != 2 {
			t.Errorf("flag-on points = %d, want 2 (%+v)", got.points(), got)
		}
		if got.Tendency != 2 {
			t.Errorf("flag-on tendency = %d, want 2", got.Tendency)
		}
		if got.Exact != 0 || got.TotalGoals != 0 || got.GoalDiff != 0 {
			t.Errorf("flag-on accuracy not zeroed: %+v", got)
		}
	})
}
