---
status: in_progress
---

# Plan 21: Optional AI, switched per function

**Goal:** Without AI everything works as before. With AI, people decide per function whether, when
and how often it helps.

## Step 1: Ship what is finished (no AI needed)

- Branch `feat/merchant-categories`: brand catalog, merchants without a category, privacy fix for
  personal names
- Pull request, green CI, merge; then update the own instance after a snapshot and a database copy,
  AI stays off there

## Step 2: AI settings (branch `feat/ai-check`)

- The admin picks provider and model, as today
- Rough recommendation: Qwen 3.5 9B, or 4B on weaker hardware. Any other model stays usable
- Note next to it: "Recommendation without warranty, AI can be wrong"
- Switch per function and workspace: **off**, **on click** (default) or **suggest automatically**
- "Suggest automatically" runs after a sync, for at most 20 new merchants or contracts per run
- Suggestions are marked "AI" and count only after a person confirmed them
- Privacy level **strict** is mandatory for the built-in cloud providers. **Balanced** and **full**
  work with own servers, checked again on every connection. If an address is also public, a warning
  asks the admin to confirm it
- No model test for users; the made-up cases stay internal and back the recommendations

## Step 3: Ask Omerta (web; off or on click)

- The model only turns the question into a query from a fixed, read-only list (`ai.PlanQuestion`).
  Omerta computes the answer (`intel.AnswerQuery`). Bookings and balances are not sent to the model
- Omerta reads years and month names from the question itself; models often get them wrong
- In strict mode names of people known from the bookings are replaced in the question before it is
  sent, and put back locally
- "Show what is sent" displays the exact text before sending; people can switch it off
- Every answer shows how the question was understood and links the bookings behind it
- If Omerta does not understand a question, it says so

## Step 4: Later, one branch each

- Hint "Is this really a contract?" for doubtful detections
- Monthly review in words. It would send monthly totals to the model, so it is off by default
- [x] Clean merchant names with rules instead of AI
- [x] Merchants without a category and Ask Omerta in the app

## Not planned

- AI that changes anything without confirmation
- AI for duplicates, totals, budgets or forecasts; financial advice

## Checks and approvals

- Every step: all tests, access and privacy tests, a click test in the browser with demo data
- Security review before the own instance is updated; a public release is asked for separately

## Measured (local, made-up cases)

| Task | Qwen 3.5 4B | Qwen 3.5 9B | Gemma 4 E2B | Without AI |
|---|---|---|---|---|
| Questions | 66/70, 4.8 s | 69/70, 7.9 s | 20/50 (older version) | - |
| Questions, final prompt, 6 with people | 69/76, 6.4 s | 72/76, 8.2 s | - | - |
| - 20 unseen questions | 19 | 20 | - | - |
| Contracts | 17/20 | 16/20 | 18/20 | - |
| Merchant names | 12/20 | 15/20 | 10/20 | 14/20 |
| Categories | 24/24 | 19/24 | 20/24 | - |

- Made-up merchants are too easy: Qwen 3.5 4B is right for 62 % of its answers on real ones (Plan 20).
  Recommendations for categories must therefore rest on real merchants.
- With people Qwen 3.5 4B is right 3 of 6 times: it takes money sent to somebody for income. The answer
  shows "Income" then, so people can notice it.
- End to end on the demo data (Qwen 3.5 9B): 7 of 7 questions translated as intended; "subscriptions" lists
  all contracts, rent included.
- The first ten cases alone rated models too well (contracts 10/10, then 17/20).

## Progress

- [x] Prototype and measurement (queries, answers, internal cases)
- [x] Step 1
- [x] Step 2
- [x] Step 3
