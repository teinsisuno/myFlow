package audit_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

func seedProject(t *testing.T, d *db.DB) string {
	t.Helper()
	id := db.NewID()
	now := db.NowUTC()
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO projects(id, name, created_at, updated_at) VALUES (?, 'Proyek Uji', ?, ?)`, id, now, now); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	return id
}

func TestLogAndListRoundTrip(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	projectID := seedProject(t, d)

	err := audit.Log(ctx, d, audit.Entry{
		ProjectID:  projectID,
		Actor:      "user",
		Action:     "decision.lock",
		EntityType: "architecture_decision",
		EntityID:   "dec-1",
		Details:    map[string]any{"code": "ADR-001", "from": "approved"},
	})
	if err != nil {
		t.Fatalf("Log: %v", err)
	}

	records, err := audit.List(ctx, d, audit.Filter{ProjectID: projectID})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("jumlah record = %d, want 1", len(records))
	}
	rec := records[0]
	if rec.ID == "" || rec.ProjectID != projectID || rec.Actor != "user" || rec.Action != "decision.lock" {
		t.Errorf("record tidak sesuai: %+v", rec)
	}
	if rec.EntityType != "architecture_decision" || rec.EntityID != "dec-1" {
		t.Errorf("entity tidak sesuai: %+v", rec)
	}
	if rec.Details["code"] != "ADR-001" || rec.Details["from"] != "approved" {
		t.Errorf("details = %v", rec.Details)
	}
	if rec.CreatedAt == "" {
		t.Error("created_at kosong")
	}
}

func TestLogDefaultsActorToUser(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()

	if err := audit.Log(ctx, d, audit.Entry{Action: "app.start"}); err != nil {
		t.Fatalf("Log: %v", err)
	}
	records, err := audit.List(ctx, d, audit.Filter{Action: "app.start"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(records) != 1 || records[0].Actor != "user" {
		t.Fatalf("actor default salah: %+v", records)
	}
	if records[0].ProjectID != "" {
		t.Errorf("ProjectID global harus kosong, dapat %q", records[0].ProjectID)
	}
}

func TestLogRejectsEmptyAction(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()

	err := audit.Log(ctx, d, audit.Entry{Action: "   "})
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error = %v, want *apperr.Error", err)
	}
	if ae.Code != apperr.CodeValInvalid {
		t.Errorf("code = %q, want %q", ae.Code, apperr.CodeValInvalid)
	}
}

func TestListFiltersByProjectAndActionAndOrder(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	p1 := seedProject(t, d)
	p2 := seedProject(t, d)

	entries := []audit.Entry{
		{ProjectID: p1, Action: "a.one"},
		{ProjectID: p2, Action: "a.one"},
		{ProjectID: p1, Action: "b.two"},
		{ProjectID: p1, Action: "a.one"},
	}
	for _, e := range entries {
		if err := audit.Log(ctx, d, e); err != nil {
			t.Fatalf("Log: %v", err)
		}
	}

	onlyP1, err := audit.List(ctx, d, audit.Filter{ProjectID: p1})
	if err != nil {
		t.Fatalf("List p1: %v", err)
	}
	if len(onlyP1) != 3 {
		t.Fatalf("p1 records = %d, want 3", len(onlyP1))
	}
	for _, r := range onlyP1 {
		if r.ProjectID != p1 {
			t.Errorf("bocor proyek lain: %+v", r)
		}
	}

	combined, err := audit.List(ctx, d, audit.Filter{ProjectID: p1, Action: "a.one"})
	if err != nil {
		t.Fatalf("List filter: %v", err)
	}
	if len(combined) != 2 {
		t.Fatalf("p1+a.one = %d, want 2", len(combined))
	}

	limited, err := audit.List(ctx, d, audit.Filter{ProjectID: p1, Limit: 1})
	if err != nil {
		t.Fatalf("List limit: %v", err)
	}
	if len(limited) != 1 {
		t.Fatalf("limit 1 = %d", len(limited))
	}
}

func TestLogInsideRolledBackTxIsNotPersisted(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	sentinel := errors.New("batal")

	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		if err := audit.Log(ctx, tx, audit.Entry{Action: "tx.audit"}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx: %v", err)
	}

	records, err := audit.List(ctx, d, audit.Filter{Action: "tx.audit"})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("audit dalam tx yang di-rollback tidak boleh tersimpan: %+v", records)
	}
}

func TestListRespectsMaxLimit(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := audit.Log(ctx, d, audit.Entry{Action: "bulk"}); err != nil {
			t.Fatalf("Log: %v", err)
		}
	}
	records, err := audit.List(ctx, d, audit.Filter{Action: "bulk", Limit: 1000})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(records) != 3 {
		t.Fatalf("records = %d, want 3", len(records))
	}
}
