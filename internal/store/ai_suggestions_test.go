package store

import (
	"context"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
)

func runAIFunctionsParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u := &domain.User{Email: "ai-functions@example.test", PasswordHash: "x"}
	must(st.CreateUser(ctx, u))
	ws := &domain.Workspace{Name: "AI"}
	must(st.CreateWorkspace(ctx, ws, u.ID))
	got, err := st.GetWorkspace(ctx, ws.ID)
	must(err)
	if got.AICategories != domain.AIClick || got.AIQuestions != domain.AIClick {
		t.Errorf("defaults: %+v", got)
	}
	got.AICategories, got.AIQuestions = domain.AIAuto, domain.AIOff
	must(st.UpdateWorkspace(ctx, got))
	list, err := st.ListWorkspacesForUser(ctx, u.ID)
	must(err)
	if len(list) != 1 || list[0].AICategories != domain.AIAuto || list[0].AIQuestions != domain.AIOff {
		t.Errorf("after the update: %+v", list)
	}

	cat := &domain.Category{WorkspaceID: ws.ID, Name: "A"}
	must(st.CreateCategory(ctx, cat))
	must(st.SaveAISuggestion(ctx, ws.ID, "-shop", ""))
	must(st.SaveAISuggestion(ctx, ws.ID, "-shop", cat.ID)) // a later answer replaces it
	must(st.SaveAISuggestion(ctx, ws.ID, "-unclear", ""))
	m, err := st.ListAISuggestions(ctx, ws.ID)
	must(err)
	if len(m) != 2 || m["-shop"] != cat.ID || m["-unclear"] != "" {
		t.Errorf("suggestions: %v", m)
	}
	if names, err := st.ListCounterpartyNames(ctx, ws.ID); err != nil || len(names) != 0 {
		t.Errorf("names: %v, %v", names, err)
	}
	must(st.DeleteWorkspace(ctx, ws.ID))
	if m, err = st.ListAISuggestions(ctx, ws.ID); err != nil || len(m) != 0 {
		t.Errorf("after deleting the workspace: %v, %v", m, err)
	}
}
