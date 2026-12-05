package content_test

import (
	"strings"
	"testing"

	"github.com/MIcQo/jetstream-tycoon/sim/content"
)

// withRules is valid() plus one valid event (a decision) and one mission template.
func withRules() (content.Content, content.Refs) {
	c := valid()
	c.Events = []content.Event{{
		ID: "strike", Kind: content.EventIncident, Weight: 1, CooldownDays: 30, ExpiresDays: 3, Target: content.TargetRoute,
		Choices: []content.Choice{
			{ID: "pay", MinCostCents: 100, Outcomes: []content.Outcome{{ID: "ok", Chance: 1, MessageKey: "m.ok"}}},
			{ID: "wait", Default: true, RevealAfterDays: 2, Outcomes: []content.Outcome{
				{ID: "a", Chance: 0.25, MessageKey: "m.ok", Effects: []content.EffectSpec{{Scope: "target", Stat: "demand", Op: "mul", Value: 0.9, Days: 5}}},
				{ID: "b", Chance: 0.75, MessageKey: "m.ok", Actions: []content.ActionSpec{{Action: "reputation", Formula: "-1"}}},
			}},
		},
	}}
	c.Missions = []content.MissionTemplate{{
		ID: "connect", Weight: 1, DeadlineDays: 30, Goal: "hasRoute(params.from, params.to)",
		Params: []content.ParamSpec{
			{Name: "from", Pick: content.PickNetworkAirport},
			{Name: "to", Pick: content.PickAirportNear, Of: "from", MinKm: 100, MaxKm: 2000},
			{Name: "route", Pick: content.PickRoute},
			{Name: "country", Pick: content.PickCountryNear, MaxKm: 1000},
			{Name: "target", Pick: content.PickFormula, Formula: "1"},
		},
		Reward:  []content.ActionSpec{{Action: "cash", Formula: "100"}},
		Penalty: []content.ActionSpec{{Action: "reputation", Formula: "-1"}},
	}}
	c.Milestones = []content.Milestone{{ID: "first", Condition: "airline.routes >= 1", Reward: []content.ActionSpec{{Action: "cash", Formula: "5"}}}}
	c.Tutorial = []content.TutorialStep{{ID: "hello", Highlight: "tab-finance"}, {ID: "route", CompleteWhen: "airline.routes >= 1"}}
	r := refs()
	for _, k := range []string{"tutorial.hello.title", "tutorial.hello.body", "tutorial.route.title", "tutorial.route.body", "milestones.first.title", "milestones.first.body", "events.strike.title", "events.strike.body", "events.strike.choice.pay", "events.strike.choice.wait", "m.ok",
		"missions.connect.title", "missions.connect.body"} {
		r.I18nKeys[k] = true
	}
	return c, r
}

func check(t *testing.T, name, want string, change func(*content.Content)) {
	t.Helper()
	c, r := withRules()
	change(&c)
	err := content.Validate(c, r)
	switch {
	case want == "" && err != nil:
		t.Errorf("%s: rejected: %v", name, err)
	case want != "" && (err == nil || !strings.Contains(err.Error(), want)):
		t.Errorf("%s: want error containing %q, got %v", name, want, err)
	}
}

func TestEventsValidate(t *testing.T) {
	ev := func(f func(e *content.Event)) func(*content.Content) {
		return func(c *content.Content) { f(&c.Events[0]) }
	}
	check(t, "valid", "", func(*content.Content) {})
	check(t, "bad id", "id must be unique", ev(func(e *content.Event) { e.ID = "Bad" }))
	check(t, "duplicate id", "id must be unique", func(c *content.Content) { c.Events = append(c.Events, c.Events[0]) })
	for _, k := range []string{content.EventNews, content.EventOffer} {
		check(t, "kind "+k, "", ev(func(e *content.Event) { e.Kind = k }))
	}
	check(t, "bad kind", `kind "x"`, ev(func(e *content.Event) { e.Kind = "x" }))
	for _, tg := range []string{content.TargetAirport, content.TargetPlane, content.TargetCountry} {
		check(t, "target "+tg, "", ev(func(e *content.Event) { e.Target = tg }))
	}
	check(t, "bad target", `target "x"`, ev(func(e *content.Event) { e.Target = "x" }))
	check(t, "weight", "weight", ev(func(e *content.Event) { e.Weight = 0 }))
	check(t, "cooldown", "cooldownDays", ev(func(e *content.Event) { e.CooldownDays = -1 }))
	check(t, "expires", "expiresDays", ev(func(e *content.Event) { e.ExpiresDays = 366 }))
	check(t, "no choices", "at least one choice", ev(func(e *content.Event) { e.Choices = nil }))
	check(t, "decision without expiry", "a decision needs expiresDays", ev(func(e *content.Event) { e.ExpiresDays = 0 }))
	check(t, "single choice without expiry", "", ev(func(e *content.Event) { e.ExpiresDays = 0; e.Choices = e.Choices[:1] }))
	check(t, "choice key", "events.strike.choice.pay", func(c *content.Content) {
		c.Events[0].Choices[0].ID = "pay2"
		c.Events[0].Choices = append(c.Events[0].Choices, content.Choice{ID: "pay"})
		c.Events[0].Choices[2].ID = "zzz"
	})
	check(t, "duplicate choice", "id must be unique", ev(func(e *content.Event) { e.Choices[1].ID = "pay" }))
	check(t, "two defaults", "at most one default", ev(func(e *content.Event) { e.Choices[0].Default = true }))
	check(t, "reveal", "revealAfterDays", ev(func(e *content.Event) { e.Choices[0].RevealAfterDays = 366 }))
	check(t, "min cost", "minCostCents", ev(func(e *content.Event) { e.Choices[0].MinCostCents = -1 }))
	check(t, "chance", "chance", ev(func(e *content.Event) { e.Choices[0].Outcomes[0].Chance = 1.5 }))
	check(t, "chances below 1", "sum to 0.9", ev(func(e *content.Event) { e.Choices[1].Outcomes[1].Chance = 0.65 }))
	check(t, "chances above 1", "sum to 1.1", ev(func(e *content.Event) { e.Choices[1].Outcomes[1].Chance = 0.85 }))
	check(t, "message key", `"m.zzz"`, ev(func(e *content.Event) { e.Choices[0].Outcomes[0].MessageKey = "m.zzz" }))
	check(t, "effect days", "days", ev(func(e *content.Event) { e.Choices[1].Outcomes[0].Effects[0].Days = -1 }))
	check(t, "target scope without target", "scope target needs an event target", ev(func(e *content.Event) { e.Target = "" }))
	check(t, "airline scope without target", "", ev(func(e *content.Event) { e.Target = ""; e.Choices[1].Outcomes[0].Effects[0].Scope = "airline" }))
	check(t, "condition needs plane", "a condition action needs target plane", ev(func(e *content.Event) {
		e.Choices[1].Outcomes[1].Actions[0].Action = "condition"
	}))
	check(t, "condition on plane", "", ev(func(e *content.Event) {
		e.Target = content.TargetPlane
		e.Choices[1].Outcomes[1].Actions[0].Action = "condition"
	}))
}

func TestMissionsValidate(t *testing.T) {
	mi := func(f func(m *content.MissionTemplate)) func(*content.Content) {
		return func(c *content.Content) { f(&c.Missions[0]) }
	}
	check(t, "bad id", "id must be unique", mi(func(m *content.MissionTemplate) { m.ID = "Bad" }))
	check(t, "duplicate", "id must be unique", func(c *content.Content) { c.Missions = append(c.Missions, c.Missions[0]) })
	check(t, "weight", "weight", mi(func(m *content.MissionTemplate) { m.Weight = 0 }))
	check(t, "deadline", "deadlineDays", mi(func(m *content.MissionTemplate) { m.DeadlineDays = 0 }))
	check(t, "deadline max", "", mi(func(m *content.MissionTemplate) { m.DeadlineDays = 3650 }))
	check(t, "text", "missions.zzz.title", mi(func(m *content.MissionTemplate) { m.ID = "zzz" }))
	check(t, "goal", "needs a goal", mi(func(m *content.MissionTemplate) { m.Goal = "" }))
	check(t, "reward", "needs a reward", mi(func(m *content.MissionTemplate) { m.Reward = nil }))
	check(t, "no penalty", "", mi(func(m *content.MissionTemplate) { m.Penalty = nil }))
	check(t, "param name", "name must be unique camelCase", mi(func(m *content.MissionTemplate) { m.Params[0].Name = "From_x" }))
	check(t, "param duplicate", "name must be unique camelCase", mi(func(m *content.MissionTemplate) { m.Params[4].Name = "from" }))
	check(t, "of unknown", "of must name an earlier param", mi(func(m *content.MissionTemplate) { m.Params[1].Of = "zzz" }))
	check(t, "of later", "of must name an earlier param", mi(func(m *content.MissionTemplate) { m.Params[1].Of = "route" }))
	check(t, "of route end", "", mi(func(m *content.MissionTemplate) {
		m.Params = append(m.Params, content.ParamSpec{Name: "near", Pick: content.PickAirportNear, Of: "to", MaxKm: 10})
	}))
	check(t, "route sets from", "", mi(func(m *content.MissionTemplate) {
		m.Params = []content.ParamSpec{{Name: "route", Pick: content.PickRoute}, {Name: "near", Pick: content.PickAirportNear, Of: "from", MaxKm: 10}}
	}))
	check(t, "maxKm ≤ minKm", "maxKm", mi(func(m *content.MissionTemplate) { m.Params[1].MaxKm = 100 }))
	check(t, "maxKm just above minKm", "", mi(func(m *content.MissionTemplate) { m.Params[1].MaxKm = 101 }))
	check(t, "country maxKm", "maxKm", mi(func(m *content.MissionTemplate) { m.Params[3].MaxKm = 0 }))
	check(t, "formula", "needs a formula", mi(func(m *content.MissionTemplate) { m.Params[4].Formula = "" }))
	check(t, "pick", `pick "x"`, mi(func(m *content.MissionTemplate) { m.Params[0].Pick = "x" }))
	check(t, "reward action", `action "condition"`, mi(func(m *content.MissionTemplate) { m.Reward[0].Action = "condition" }))
	check(t, "penalty action", `action "x"`, mi(func(m *content.MissionTemplate) { m.Penalty[0].Action = "x" }))
}

func TestMilestonesValidate(t *testing.T) {
	ms := func(f func(m *content.Milestone)) func(*content.Content) {
		return func(c *content.Content) { f(&c.Milestones[0]) }
	}
	check(t, "bad id", "id must be unique", ms(func(m *content.Milestone) { m.ID = "Bad" }))
	check(t, "duplicate", "id must be unique", func(c *content.Content) { c.Milestones = append(c.Milestones, c.Milestones[0]) })
	check(t, "text", "milestones.zzz.title", ms(func(m *content.Milestone) { m.ID = "zzz" }))
	check(t, "condition", "needs a condition", ms(func(m *content.Milestone) { m.Condition = "" }))
	check(t, "no reward", "", ms(func(m *content.Milestone) { m.Reward = nil }))
	check(t, "reputation", "", ms(func(m *content.Milestone) { m.Reward[0].Action = "reputation" }))
	check(t, "action", `action "condition"`, ms(func(m *content.Milestone) { m.Reward[0].Action = "condition" }))
}

func TestTutorialValidate(t *testing.T) {
	st := func(f func(s *content.TutorialStep)) func(*content.Content) {
		return func(c *content.Content) { f(&c.Tutorial[0]) }
	}
	check(t, "bad id", "id must be unique", st(func(s *content.TutorialStep) { s.ID = "Bad" }))
	check(t, "duplicate", "id must be unique", func(c *content.Content) { c.Tutorial[1].ID = "hello" })
	check(t, "text", "tutorial.zzz.title", st(func(s *content.TutorialStep) { s.ID = "zzz" }))
	check(t, "highlight", "must be kebab-case", st(func(s *content.TutorialStep) { s.Highlight = "Tab_x" }))
	check(t, "no highlight", "", st(func(s *content.TutorialStep) { s.Highlight = "" }))
}

func TestRuleBalance(t *testing.T) {
	check(t, "chance", "balance.events.dailyChance", func(c *content.Content) { c.Balance.Events.DailyChance = 1.1 })
	check(t, "pending", "balance.events.maxPending", func(c *content.Content) { c.Balance.Events.MaxPending = 0 })
	check(t, "news", "balance.events.newsKept", func(c *content.Content) { c.Balance.Events.NewsKept = 0 })
	check(t, "slots", "balance.missions.slots", func(c *content.Content) { c.Balance.Missions.Slots = 0 })
	check(t, "refresh", "balance.missions.refreshDays", func(c *content.Content) { c.Balance.Missions.RefreshDays = 0 })
	check(t, "active", "balance.missions.maxActive", func(c *content.Content) { c.Balance.Missions.MaxActive = 11 })
}

func TestLookupsAndExpressions(t *testing.T) {
	c, _ := withRules()
	if c.Event("strike") != &c.Events[0] || c.Event("x") != nil || c.Mission("connect") != &c.Missions[0] || c.Mission("x") != nil {
		t.Error("lookups")
	}
	c.Events[0].Conditions = []string{"airline.routes > 0"}
	c.Events[0].Choices[0].Cost = "airline.cash / 10"
	c.Missions[0].Requires = []string{"airline.planes > 0"}
	bools, nums := c.Expressions()
	wantB := []string{"airline.routes > 0", "airline.planes > 0", "hasRoute(params.from, params.to)", "airline.routes >= 1", "airline.routes >= 1"}
	wantN := []string{"airline.cash / 10", "-1", "1", "100", "-1", "5"}
	if strings.Join(bools, "|") != strings.Join(wantB, "|") || strings.Join(nums, "|") != strings.Join(wantN, "|") {
		t.Errorf("expressions %q %q", bools, nums)
	}
}
