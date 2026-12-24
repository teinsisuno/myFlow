package idea

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type recordingIndexer struct {
	calls []string
	err   error
}

func (r *recordingIndexer) RefreshEntity(_ context.Context, projectID, entityType, entityID string) error {
	r.calls = append(r.calls, projectID+"|"+entityType+"|"+entityID)
	return r.err
}

func hasCall(calls []string, projectID, entityType, entityID string) bool {
	want := projectID + "|" + entityType + "|" + entityID
	for _, c := range calls {
		if c == want {
			return true
		}
	}
	return false
}

func TestKnowledgeHookCalledOnEveryMutation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)

	ideaSaved, err := env.svc.SaveIdea(env.ctx, projectID, IdeaInput{WhatToBuild: "Toko online"})
	if err != nil {
		t.Fatalf("SaveIdea: %v", err)
	}
	if !hasCall(rec.calls, projectID, "idea", ideaSaved.ID) {
		t.Errorf("hook idea tidak dipanggil: %v", rec.calls)
	}

	req, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Login", Kind: "functional"})
	if err != nil {
		t.Fatalf("CreateRequirement: %v", err)
	}
	if _, err := env.svc.UpdateRequirement(env.ctx, projectID, req.ID, RequirementUpdateInput{Title: "Login v2", Kind: "functional"}); err != nil {
		t.Fatalf("UpdateRequirement: %v", err)
	}
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, req.ID, StatusApproved); err != nil {
		t.Fatalf("SetRequirementStatus: %v", err)
	}
	if err := env.svc.DeleteRequirement(env.ctx, projectID, req.ID); err != nil {
		t.Fatalf("DeleteRequirement: %v", err)
	}
	if n := countCalls(rec.calls, "requirement", req.ID); n != 4 {
		t.Errorf("hook requirement = %d, want 4 (create/update/status/delete): %v", n, rec.calls)
	}

	story, err := env.svc.CreateUserStory(env.ctx, projectID, UserStoryInput{AsA: "pelanggan", IWant: "masuk", SoThat: "aman"})
	if err != nil {
		t.Fatalf("CreateUserStory: %v", err)
	}
	if _, err := env.svc.UpdateUserStory(env.ctx, projectID, story.ID, UserStoryUpdateInput{
		AsA: "pelanggan", IWant: "masuk cepat", SoThat: "aman",
	}); err != nil {
		t.Fatalf("UpdateUserStory: %v", err)
	}
	if err := env.svc.DeleteUserStory(env.ctx, projectID, story.ID); err != nil {
		t.Fatalf("DeleteUserStory: %v", err)
	}
	if n := countCalls(rec.calls, "user_story", story.ID); n != 3 {
		t.Errorf("hook user_story = %d, want 3: %v", n, rec.calls)
	}

	criterion, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{Given: "g", When: "w", Then: "t"})
	if err != nil {
		t.Fatalf("CreateAcceptanceCriterion: %v", err)
	}
	if _, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, criterion.ID, AcceptanceCriterionUpdateInput{
		Given: "g", When: "w", Then: "hasil",
	}); err != nil {
		t.Fatalf("UpdateAcceptanceCriterion: %v", err)
	}
	if err := env.svc.DeleteAcceptanceCriterion(env.ctx, projectID, criterion.ID); err != nil {
		t.Fatalf("DeleteAcceptanceCriterion: %v", err)
	}
	if n := countCalls(rec.calls, "acceptance_criterion", criterion.ID); n != 3 {
		t.Errorf("hook acceptance_criterion = %d, want 3: %v", n, rec.calls)
	}
}

func countCalls(calls []string, entityType, entityID string) int {
	suffix := "|" + entityType + "|" + entityID
	n := 0
	for _, c := range calls {
		if strings.HasSuffix(c, suffix) {
			n++
		}
	}
	return n
}

func TestKnowledgeHookFailureDoesNotFailMutation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	rec := &recordingIndexer{err: errors.New("indeks sibuk")}
	env.svc.SetIndexer(rec)

	if _, err := env.svc.SaveIdea(env.ctx, projectID, IdeaInput{WhatToBuild: "Tetap tersimpan"}); err != nil {
		t.Fatalf("SaveIdea harus tetap sukses saat hook gagal: %v", err)
	}
	if _, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Tetap ada", Kind: "functional"}); err != nil {
		t.Fatalf("CreateRequirement harus tetap sukses saat hook gagal: %v", err)
	}
	got, err := env.svc.GetIdea(env.ctx, projectID)
	if err != nil || got.WhatToBuild != "Tetap tersimpan" {
		t.Errorf("idea tidak tersimpan: %+v, %v", got, err)
	}
	if len(rec.calls) != 2 {
		t.Errorf("hook dipanggil %d kali, want 2", len(rec.calls))
	}
}
