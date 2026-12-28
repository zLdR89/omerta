package ai

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveModel asks a real model the made-up cases. It runs only by hand:
//
//	OMERTA_TEST_AI_URL=http://127.0.0.1:11434/v1 OMERTA_TEST_AI_MODEL=qwen3.5:4b go test ./internal/ai -run Live -v -timeout 30m
func TestLiveModel(t *testing.T) {
	url := os.Getenv("OMERTA_TEST_AI_URL")
	if url == "" {
		t.Skip("OMERTA_TEST_AI_URL is not set")
	}
	c, err := NewClient(Config{BaseURL: url, Model: os.Getenv("OMERTA_TEST_AI_MODEL")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tasks := Tasks
	if only := Task(os.Getenv("OMERTA_TEST_AI_TASK")); only != "" {
		tasks = []Task{only}
	}
	for _, task := range tasks {
		start := time.Now()
		out, err := c.RunCheck(context.Background(), task, 0)
		if err != nil {
			t.Fatal(err)
		}
		right := 0
		for _, o := range out {
			if o.Right {
				right++
			} else {
				t.Logf("%s: %q -> %q (%v)", task, o.Case, o.Got, o.Err)
			}
		}
		t.Logf("%s: %d of %d right, %.1f s each", task, right, len(out), time.Since(start).Seconds()/float64(len(out)))
	}
}
