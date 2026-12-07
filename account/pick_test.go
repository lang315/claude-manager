package account

import (
	"errors"
	"testing"
	"time"
)

// claude-swap's _select_best_switchable: best moves only onto strictly more
// room than the account in use has, else stays and says why.
func TestPickBestComparesTheAccountInUse(t *testing.T) {
	for _, c := range []struct {
		alice, bob int
		to, stay   string
	}{
		{50, 10, "bob@example.com", ""},
		{10, 50, "", "already-best"},
		{30, 30, "", "already-best"}, // a tie stays
		{100, 100, "", "candidates-exhausted"},
		{-1, 10, "", "usage-unavailable"},
	} {
		b, _, _, f := switchBook(t)
		if c.alice >= 0 {
			f.usage["alice-at"] = c.alice
		} else {
			f.status["alice-at"] = 500
		}
		f.usage["bob-at"] = c.bob
		b.Refresh(ctx, true)
		got, err := b.Pick("best")
		var stay *Stay
		switch {
		case c.to != "" && (err != nil || got.Email != c.to):
			t.Errorf("%+v: %v %v", c, got.Email, err)
		case c.stay != "" && (!errors.As(err, &stay) || stay.Reason != c.stay):
			t.Errorf("%+v: got %q, %v", c, got.Email, err)
		}
	}
}

// --model's windows count in the comparison.
func TestHeadroomCountsModelWindows(t *testing.T) {
	a := Account{Limits: []Limit{{Kind: "session", Percent: 10}, {Kind: "weekly_scoped", Scope: "Fable", Percent: 95}}}
	if h, ok := headroom(a, Auto{}); !ok || h != 90 {
		t.Errorf("without a model: %v %v", h, ok)
	}
	if h, _ := headroom(a, Auto{Model: "fable"}); h != 5 {
		t.Errorf("with fable: %v", h)
	}
}

// claude-swap 9f2cfd9's account_availability: an account is usable, blocked
// until its last full window resets, or unknown with no window to judge.
func TestFreesUp(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	in := func(d time.Duration) time.Time { return now.Add(d) }
	five := func(p float64, at time.Time) Limit { return Limit{Kind: "session", Percent: p, ResetsAt: at} }
	week := func(p float64, at time.Time) Limit { return Limit{Kind: "weekly_all", Percent: p, ResetsAt: at} }
	fable := func(p float64, at time.Time) Limit {
		return Limit{Kind: "weekly_scoped", Scope: "Fable", Percent: p, ResetsAt: at}
	}
	for name, c := range map[string]struct {
		limits []Limit
		model  string
		want   Availability
	}{
		"nothing read":             {nil, "", Availability{State: Unknown}},
		"spend alone":              {[]Limit{{Kind: "extra_usage", Percent: 100, ResetsAt: in(time.Hour)}}, "", Availability{State: Unknown}},
		"room":                     {[]Limit{five(40, in(time.Hour)), week(80, in(time.Hour))}, "", Availability{State: Usable}},
		"5h full":                  {[]Limit{five(100, in(40*time.Minute)), week(50, in(48*time.Hour))}, "", Availability{Blocked, in(40 * time.Minute)}},
		"both full: the later":     {[]Limit{five(100, in(40*time.Minute)), week(100, in(48*time.Hour))}, "", Availability{Blocked, in(48 * time.Hour)}},
		"a full window has passed": {[]Limit{five(100, in(-time.Minute)), week(10, in(time.Hour))}, "", Availability{State: Usable}},
		"full, no reset":           {[]Limit{five(100, time.Time{}), week(100, in(time.Hour))}, "", Availability{State: Blocked}},
		"a model not counted":      {[]Limit{five(10, in(time.Hour)), fable(100, in(time.Hour))}, "", Availability{State: Usable}},
		"a model counted":          {[]Limit{five(10, in(time.Hour)), fable(100, in(2*time.Hour))}, "Fable", Availability{Blocked, in(2 * time.Hour)}},
		"refusal ended: unknown":   {[]Limit{{Kind: "session", Percent: 100, Refused: true, ResetsAt: in(-time.Minute)}}, "", Availability{State: Unknown}},
		"refusal ahead":            {[]Limit{{Kind: "session", Percent: 100, Refused: true, ResetsAt: in(time.Hour)}}, "", Availability{Blocked, in(time.Hour)}},
	} {
		if got := FreesUp(Account{Limits: c.limits}, Auto{Model: c.model}, now); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
