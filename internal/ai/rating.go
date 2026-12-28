package ai

import "time"

// Level says what Omerta should do with a task after a check.
type Level string

const (
	LevelOn        Level = "on"        // reliable enough
	LevelSuggest   Level = "suggest"   // useful as long as a person confirms
	LevelOff       Level = "off"       // more wrong answers than help
	LevelUnchecked Level = "unchecked" // too few answers to judge
)

// Rating sums up the outcomes of a task.
type Rating struct {
	Task    Task    `json:"task"`
	Level   Level   `json:"level"`
	Cases   int     `json:"cases"`
	Right   int     `json:"right"`
	Wrong   int     `json:"wrong"`
	Unsure  int     `json:"unsure"`
	Errors  int     `json:"errors"`
	Slow    bool    `json:"slow"` // too slow to wait for
	Seconds float64 `json:"seconds_per_case"`
}

// limits in percent of all cases. A wrong answer to a question looks like a fact, a wrong
// suggestion costs one click, so they are not judged alike.
var limits = map[Task]struct{ onRight, onWrong, suggestRight, suggestWrong int }{
	TaskQuestions:  {90, 5, 80, 10},
	TaskCategories: {95, 3, 45, 35},
	TaskNames:      {95, 3, 80, 15},
	TaskContracts:  {95, 5, 80, 20},
}

const minCheckCases = 10

// Rate judges the outcomes of one task. Failed requests count against the model.
func Rate(task Task, outcomes []Outcome) Rating {
	r := Rating{Task: task, Cases: len(outcomes)}
	var took time.Duration
	for _, o := range outcomes {
		took += o.Took
		switch {
		case o.Err != nil:
			r.Errors++
		case o.Right:
			r.Right++
		case o.Abstained:
			r.Unsure++
		default:
			r.Wrong++
		}
	}
	if r.Cases > 0 {
		r.Seconds = took.Seconds() / float64(r.Cases)
	}
	r.Slow = r.Seconds > 10
	l, known := limits[task]
	reaches := func(right, wrong int) bool { return r.Right*100 >= right*r.Cases && r.Wrong*100 <= wrong*r.Cases }
	switch {
	case !known || r.Cases < minCheckCases:
		r.Level = LevelUnchecked
	case reaches(l.onRight, l.onWrong):
		r.Level = LevelOn
	case reaches(l.suggestRight, l.suggestWrong):
		r.Level = LevelSuggest
	default:
		r.Level = LevelOff
	}
	return r
}
