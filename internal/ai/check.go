package ai

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
)

// Task is something Omerta may use a model for.
type Task string

const (
	TaskCategories Task = "categories"
	TaskNames      Task = "names"
	TaskContracts  Task = "contracts"
	TaskQuestions  Task = "questions"
)

// Tasks in the order they are checked.
var Tasks = []Task{TaskQuestions, TaskCategories, TaskNames, TaskContracts}

// Outcome of one test case. Abstaining is better than a wrong answer.
type Outcome struct {
	Case      string
	Got       string
	Right     bool
	Abstained bool
	Err       error
	Took      time.Duration
}

// checkToday makes questions with relative dates repeatable.
var checkToday = time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)

var checkCategories = []string{"Income", "Housing", "Utilities", "Groceries", "Dining", "Transport", "Subscriptions",
	"Insurance", "Telecom", "Health", "Shopping", "Taxes & Fees", "Transfer"}

// checkPeople are in some questions, so the check covers placeholders.
var checkPeople = privacy.NewNames([]string{"Erika Mustermann", "Max Beispiel"})

// RunCheck asks the model the built-in cases of a task, at most limit (0: all). The cases are
// made up, so nothing private is sent.
func (c *Client) RunCheck(ctx context.Context, task Task, limit int) ([]Outcome, error) {
	var run []func() Outcome
	timed := func(name string, f func(o *Outcome)) {
		run = append(run, func() Outcome {
			o, start := Outcome{Case: name}, time.Now()
			f(&o)
			o.Took = time.Since(start)
			return o
		})
	}
	switch task {
	case TaskCategories:
		cats := make([]domain.Category, len(checkCategories))
		for i, n := range checkCategories {
			cats[i].Name = n
		}
		for _, k := range categoryCases {
			timed(k.name, func(o *Outcome) {
				s, err := c.SuggestMerchantCategory(ctx, k.name, k.in, cats, nil)
				if o.Err = err; err == nil {
					o.Got, o.Right, o.Abstained = s.CategoryName, s.CategoryName == k.want, s.CategoryName == ""
				}
			})
		}
	case TaskNames:
		for _, k := range nameCases {
			timed(k.raw, func(o *Outcome) {
				o.Got, o.Err = c.CleanMerchantName(ctx, k.raw)
				if o.Err == nil {
					o.Right = SameName(o.Got, k.want)
					o.Abstained = !o.Right && o.Got == ""
				}
			})
		}
	case TaskContracts:
		for _, k := range contractCases {
			timed(k.r.Merchant, func(o *Outcome) {
				got, err := c.IsContract(ctx, k.r)
				if o.Err = err; err == nil {
					o.Right, o.Got = got == k.want, map[bool]string{true: "contract", false: "habit"}[got]
				}
			})
		}
	case TaskQuestions:
		for _, k := range questionCases {
			timed(k.text, func(o *Outcome) {
				q, err := c.PlanQuestion(ctx, c.PrepareQuestion(k.text, checkCategories, checkPeople, checkToday))
				if o.Err = err; err != nil {
					return
				}
				o.Got = strings.Join([]string{q.Kind, q.Period, q.Category, q.Merchant, q.GroupBy}, "|")
				o.Right = sameQuery(q, k.want)
				o.Abstained = !o.Right && q.Kind == "none"
			})
		}
	default:
		return nil, errors.New("unknown task")
	}
	if limit > 0 && limit < len(run) {
		run = run[:limit]
	}
	out := make([]Outcome, 0, len(run))
	for _, f := range run {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		out = append(out, f())
	}
	return out, nil
}

// SameName compares names by their letters and digits.
func SameName(a, b string) bool {
	plain := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	return plain(a) == plain(b)
}

func sameQuery(a, b Query) bool {
	if a.Kind == "none" || b.Kind == "none" {
		return a.Kind == b.Kind
	}
	return a.Kind == b.Kind && a.Period == b.Period && a.Category == b.Category && a.GroupBy == b.GroupBy && SameName(a.Merchant, b.Merchant)
}
