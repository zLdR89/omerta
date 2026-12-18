package web

import (
	"io/fs"
	"testing"
)

func TestDistFS(t *testing.T) {
	sub := DistFS()
	if sub == nil {
		t.Fatal("DistFS() returned nil")
	}
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		t.Fatalf("ReadDir(DistFS): %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("DistFS() is empty")
	}
}
