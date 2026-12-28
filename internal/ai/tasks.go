package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/privacy"
)

// ask sends one question with a JSON payload and decodes the JSON answer.
func (c *Client) ask(ctx context.Context, system string, payload, out any) error {
	if c.cfg.PIIMode == privacy.ModeDisabled {
		return privacy.ErrAIDisabled
	}
	raw, _ := json.Marshal(payload)
	content, err := c.complete(ctx, system, string(raw))
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(extractJSON(content)), out); err != nil {
		return fmt.Errorf("parse AI answer: %w", err)
	}
	return nil
}

const cleanNamePrompt = `You clean merchant names from bank statements, often German. Return the name people know the business by: without legal form, branch number, city, order number, terminal or payment service (PayPal, SumUp, Zettle) in front. Keep the spelling of the brand. Never translate and never guess a business that is not in the text. If the text names no business, answer with an empty name.
Respond ONLY with valid JSON: {"name":"..."}`

// CleanMerchantName returns a readable merchant name, or "" if the text names none.
func (c *Client) CleanMerchantName(ctx context.Context, raw string) (string, error) {
	if c.cfg.PIIMode == privacy.ModeStrict && privacy.PossiblePerson(raw) {
		return "", ErrPossiblePerson
	}
	var out struct {
		Name string `json:"name"`
	}
	err := c.ask(ctx, cleanNamePrompt, map[string]string{"text": privacy.SanitizeText(c.cfg.PIIMode, raw)}, &out)
	return strings.TrimSpace(out.Name), err
}

// Recurring describes regular payments without their exact amounts.
type Recurring struct {
	Merchant string `json:"merchant"`
	Interval string `json:"interval"`
	Payments int    `json:"payments"`
	Amounts  string `json:"amounts"` // "always the same", "changed once", "different every time"
}

const recurringPrompt = `Payments to a merchant repeat regularly. Decide whether there is a contract, subscription, membership, insurance, loan, rent or fee behind them that somebody could cancel or that is owed regularly. Regular shopping, eating out, refuelling, parking, cash withdrawals and money moved between own accounts are habits, not contracts, even if they happen every month.
Respond ONLY with valid JSON: {"is_contract":true or false}`

// IsContract decides whether regular payments belong to a contract.
func (c *Client) IsContract(ctx context.Context, r Recurring) (bool, error) {
	if c.cfg.PIIMode == privacy.ModeStrict && privacy.PossiblePerson(r.Merchant) {
		return false, ErrPossiblePerson
	}
	r.Merchant = privacy.SanitizeText(c.cfg.PIIMode, r.Merchant)
	var out struct {
		IsContract *bool `json:"is_contract"`
	}
	if err := c.ask(ctx, recurringPrompt, r, &out); err != nil {
		return false, err
	}
	if out.IsContract == nil {
		return false, fmt.Errorf("parse AI answer: is_contract is missing")
	}
	return *out.IsContract, nil
}

// Query is what a question asks for. The model only fills it in; Omerta computes the answer,
// so no booking, balance or result is sent to the model.
type Query struct {
	Kind     string `json:"kind"`     // see queryKinds; "none" if Omerta cannot answer
	Period   string `json:"period"`   // see queryPeriods, or "2026", or "2026-03"
	Category string `json:"category"` // name of a workspace category
	Merchant string `json:"merchant"`
	GroupBy  string `json:"group_by"` // "", category, merchant, month
}

var (
	queryKinds   = []string{"spending", "income", "count", "largest", "balance", "contracts", "budget", "none"}
	queryPeriods = []string{"this_month", "last_month", "this_year", "last_year", "last_30_days", "last_12_months", "all"}
	queryGroups  = []string{"", "category", "merchant", "month"}
	reQueryDate  = regexp.MustCompile(`^20\d\d(-(0[1-9]|1[0-2]))?$`)
)

const queryPrompt = `You translate a question about personal finances, often German, into one query. You do not answer the question and never compute anything.

Fields:
- kind: "spending" (how much was spent), "income" (how much was received), "count" (how many payments), "largest" (the biggest single payment), "balance" (money in the accounts now), "contracts" (list or cost of subscriptions and contracts), "budget" (how much of a budget is left), "none"
- period: use the values in periods. "this_month", "last_month", "this_year", "last_year", "last_30_days", "last_12_months", "all", a year like "2025" or a month like "2025-03". Without a period in the question use "this_month" for spending, income and budget, else "all". For balance and contracts always "all".
- category: one of available_categories if the question is about such a group of expenses, else ""
- merchant: a business or person named in the question, also a placeholder such as PERSON_1, exactly as written there, else ""
- group_by: "category", "merchant" or "month" if the question wants a breakdown, a ranking or a development, else ""

Use kind "none" if the question needs anything else: advice, predictions, the finances of other people, facts about the world, changing data, or comparisons that one query cannot express. A wrong query is worse than "none".
Respond ONLY with valid JSON: {"kind":"...","period":"...","category":"...","merchant":"...","group_by":"..."}`

// Question is ready to be sent: System and Message are the exact texts the model gets.
type Question struct {
	System  string `json:"system"`
	Message string `json:"message"`
	Text    string `json:"question"` // the question as it appears in Message

	original         string
	categories, sent []string // the same categories, own names and as sent
	hidden           privacy.Hidden
	today            time.Time
}

// PrepareQuestion applies the privacy filter. people are the names to hide in strict mode.
func (c *Client) PrepareQuestion(question string, categories []string, people *privacy.Names, today time.Time) Question {
	p := Question{System: queryPrompt, original: question, categories: categories, hidden: privacy.Hidden{}, today: today}
	clean := func(s string) string {
		return people.Hide(c.cfg.PIIMode, privacy.SanitizeText(c.cfg.PIIMode, s), p.hidden)
	}
	p.Text = clean(question)
	for _, name := range categories {
		p.sent = append(p.sent, clean(name))
	}
	raw, _ := json.Marshal(map[string]any{"periods": periodHints(today), "available_categories": p.sent, "question": p.Text})
	p.Message = string(raw)
	return p
}

// PlanQuestion translates a question. An answer outside the allowed values becomes "none".
func (c *Client) PlanQuestion(ctx context.Context, p Question) (Query, error) {
	none := Query{Kind: "none"}
	period, found, ok := periodIn(p.original, p.today)
	if !ok {
		return none, nil // several periods: one query cannot compare them
	}
	var q Query
	if err := c.ask(ctx, p.System, json.RawMessage(p.Message), &q); err != nil {
		return none, err
	}
	if found && q.Kind != "none" {
		q.Period = period
	}
	if q = q.normalize(p.sent, p.today); q.Category != "" {
		q.Category = p.categories[slices.Index(p.sent, q.Category)]
	}
	if q.Merchant, ok = p.hidden.Restore(q.Merchant); !ok {
		return none, nil
	}
	return q, nil
}

// periodHints spells out what small models get wrong: which year "last year" and "in March" mean.
func periodHints(today time.Time) map[string]string {
	h := map[string]string{
		"current year " + today.Format("2006"):                    "this_year",
		"previous year " + today.AddDate(-1, 0, 0).Format("2006"): "last_year",
	}
	first := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := range 12 {
		m := first.AddDate(0, -i, 0)
		h[m.Month().String()] = m.Format("2006-01")
	}
	return h
}

var (
	reYear     = regexp.MustCompile(`\b20\d\d\b`)
	monthNames = []string{"januar|january|jänner", "februar|february", "märz|maerz|march", "april", "mai|may", "juni|june",
		"juli|july", "august", "september", "oktober|october", "november", "dezember|december"}
	reMonths = func() []*regexp.Regexp {
		out := make([]*regexp.Regexp, len(monthNames))
		for i, n := range monthNames {
			out[i] = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:` + n + `)(?:$|[^\pL])`)
		}
		return out
	}()
)

// periodIn reads a year or month that the question names itself; models often get these wrong.
// A month without a year is the latest one. ok is false if several are named.
func periodIn(question string, today time.Time) (period string, found, ok bool) {
	years := reYear.FindAllString(question, -1)
	slices.Sort(years)
	years = slices.Compact(years)
	month := 0
	for i, re := range reMonths {
		if re.MatchString(question) {
			if month != 0 {
				return "", true, false
			}
			month = i + 1
		}
	}
	switch {
	case len(years) > 1:
		return "", true, false
	case month != 0 && len(years) == 1:
		return fmt.Sprintf("%s-%02d", years[0], month), true, true
	case month != 0:
		y := today.Year()
		if month > int(today.Month()) {
			y--
		}
		return fmt.Sprintf("%d-%02d", y, month), true, true
	case len(years) == 1:
		return years[0], true, true
	}
	return "", false, true
}

func (q Query) normalize(categories []string, today time.Time) Query {
	none := Query{Kind: "none"}
	q.Merchant = strings.TrimSpace(q.Merchant)
	if q.Category != "" {
		i := slices.IndexFunc(categories, func(c string) bool { return strings.EqualFold(c, strings.TrimSpace(q.Category)) })
		if i < 0 {
			return none
		}
		q.Category = categories[i]
	}
	if !slices.Contains(queryKinds, q.Kind) || q.Kind == "none" || !slices.Contains(queryGroups, q.GroupBy) {
		return none
	}
	if q.Kind == "balance" || q.Kind == "contracts" {
		q.Period, q.Category, q.GroupBy = "all", "", ""
	}
	if q.Kind == "largest" && q.GroupBy != "" { // "where do I spend the most" is a ranking
		q.Kind = "spending"
	}
	if q.Merchant != "" || (q.Kind == "income" && q.Category == "Income") {
		q.Category = "" // says the same twice and would hide bookings without a category
	}
	// The same period has one spelling.
	switch q.Period {
	case today.Format("2006"):
		q.Period = "this_year"
	case today.AddDate(-1, 0, 0).Format("2006"):
		q.Period = "last_year"
	case today.Format("2006-01"):
		q.Period = "this_month"
	case today.AddDate(0, 0, -today.Day()).Format("2006-01"):
		q.Period = "last_month"
	}
	if !slices.Contains(queryPeriods, q.Period) && !reQueryDate.MatchString(q.Period) {
		return none
	}
	return q
}
