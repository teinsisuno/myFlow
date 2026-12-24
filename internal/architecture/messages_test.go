package architecture

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestAppendAndListMessages(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	m1, err := env.svc.AppendMessage(env.ctx, projectA, "user", "  Bagaimana struktur modulnya?\n", map[string]any{"client": "ui"})
	if err != nil {
		t.Fatalf("AppendMessage user: %v", err)
	}
	if m1.ID == "" || m1.ProjectID != projectA || m1.Role != "user" || m1.Content != "Bagaimana struktur modulnya?" {
		t.Errorf("message user = %+v", m1)
	}
	if m1.Meta["client"] != "ui" || m1.SessionID != "" || m1.CreatedAt == "" {
		t.Errorf("meta/session/created = %+v", m1)
	}

	m2, err := env.svc.AppendMessage(env.ctx, projectA, "assistant", "Balasan asisten", nil)
	if err != nil || m2.Role != "assistant" {
		t.Fatalf("AppendMessage assistant = %+v, %v", m2, err)
	}
	if m2.Meta == nil || len(m2.Meta) != 0 {
		t.Errorf("meta nil harus jadi map kosong: %#v", m2.Meta)
	}
	if _, err := env.svc.AppendMessage(env.ctx, projectA, "system", "Sistem siap", map[string]any{}); err != nil {
		t.Fatalf("AppendMessage system: %v", err)
	}

	list, err := env.svc.ListMessages(env.ctx, projectA, "")
	if err != nil || len(list) != 3 {
		t.Fatalf("ListMessages = %+v, %v", list, err)
	}
	if list[0].ID != m1.ID || list[1].ID != m2.ID || list[2].Role != "system" {
		t.Errorf("urutan pesan = %+v", list)
	}

	// Filter session_id: baris dengan session_id tertentu saja.
	now := db.NowUTC()
	env.insertRaw(t, `INSERT INTO architecture_chats(id, project_id, session_id, role, content, meta_json, created_at)
		VALUES (?, ?, 's1', 'user', 'pesan sesi satu', '{}', ?)`, "chat-s1", projectA, now)
	all, err := env.svc.ListMessages(env.ctx, projectA, "")
	if err != nil || len(all) != 4 {
		t.Fatalf("ListMessages semua = %d, %v", len(all), err)
	}
	session, err := env.svc.ListMessages(env.ctx, projectA, "s1")
	if err != nil || len(session) != 1 || session[0].ID != "chat-s1" {
		t.Errorf("ListMessages s1 = %+v, %v", session, err)
	}

	// Isolasi proyek: pesan proyek A tidak terlihat di proyek B.
	other, err := env.svc.ListMessages(env.ctx, projectB, "")
	if err != nil || len(other) != 0 {
		t.Errorf("ListMessages proyek B = %+v, %v", other, err)
	}
}

func TestMessageValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.AppendMessage(env.ctx, "tidak-ada", "user", "halo", nil)
	requireCode(t, err, apperr.CodeDBNotFound)

	_, err = env.svc.AppendMessage(env.ctx, projectID, "user", "   ", nil)
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "content" {
		t.Errorf("field = %v, want content", ae.Details["field"])
	}
	_, err = env.svc.AppendMessage(env.ctx, projectID, "user", strings.Repeat("a", maxMessageLen+1), nil)
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "content" {
		t.Errorf("field = %v, want content", ae.Details["field"])
	}
	_, err = env.svc.AppendMessage(env.ctx, projectID, "robot", "halo", nil)
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "role" {
		t.Errorf("field = %v, want role", ae.Details["field"])
	}
	_, err = env.svc.AppendMessage(env.ctx, projectID, "user", "halo", map[string]any{"bad": make(chan int)})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "meta" {
		t.Errorf("field = %v, want meta", ae.Details["field"])
	}
	if n := env.countRows(t, "architecture_chats", "project_id = ?", projectID); n != 0 {
		t.Errorf("pesan tertulis saat validasi gagal = %d", n)
	}

	_, err = env.svc.ListMessages(env.ctx, "tidak-ada", "")
	requireCode(t, err, apperr.CodeDBNotFound)
}
