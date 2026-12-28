package ai

import (
	"errors"
	"testing"
)

func TestCheckCasesAreValid(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range questionCases {
		if seen[k.text] {
			t.Errorf("duplicate question %q", k.text)
		}
		seen[k.text] = true
		if got := k.want.normalize(checkCategories, checkToday); !sameQuery(got, k.want) {
			t.Errorf("%q: expected query %+v normalizes to %+v", k.text, k.want, got)
		}
	}
	for name, q := range map[string]Query{"kind": {Kind: "delete", Period: "all"}, "period": {Kind: "spending", Period: "tomorrow"},
		"category": {Kind: "spending", Period: "all", Category: "Made up"}, "group": {Kind: "spending", Period: "all", GroupBy: "person"}} {
		if got := q.normalize(checkCategories, checkToday); got.Kind != "none" {
			t.Errorf("invalid %s passed: %+v", name, got)
		}
	}
}

func TestRate(t *testing.T) {
	mix := func(right, wrong, unsure, failed int) []Outcome {
		var out []Outcome
		for range right {
			out = append(out, Outcome{Right: true})
		}
		for range wrong {
			out = append(out, Outcome{})
		}
		for range unsure {
			out = append(out, Outcome{Abstained: true})
		}
		for range failed {
			out = append(out, Outcome{Err: errors.New("x")})
		}
		return out
	}
	for _, c := range []struct {
		task Task
		o    []Outcome
		want Level
	}{
		{TaskQuestions, mix(19, 1, 0, 0), LevelOn},
		{TaskQuestions, mix(17, 0, 3, 0), LevelSuggest},
		{TaskQuestions, mix(17, 3, 0, 0), LevelOff}, // the same hits, but wrong instead of unsure
		{TaskCategories, mix(10, 6, 4, 0), LevelSuggest},
		{TaskNames, mix(12, 7, 1, 0), LevelOff},
		{TaskContracts, mix(10, 0, 0, 10), LevelOff},
		{TaskContracts, mix(5, 0, 0, 0), LevelUnchecked},
	} {
		if got := Rate(c.task, c.o); got.Level != c.want {
			t.Errorf("%s %+v: want %s", c.task, got, c.want)
		}
	}
}

func TestPeriodIn(t *testing.T) {
	for q, want := range map[string]string{"im März 2025": "2025-03", "Was war im April?": "2026-04", "im Juni": "2025-06", "Kosten 2024?": "2024",
		"Maibaum und Marchtal": "", "2025 mehr als 2024": "several", "Januar oder Februar": "several"} {
		p, found, ok := periodIn(q, checkToday)
		if got := map[bool]string{true: p, false: "several"}[ok]; got != want || found != (want != "") {
			t.Errorf("%q: %q found %v, want %q", q, got, found, want)
		}
	}
}
