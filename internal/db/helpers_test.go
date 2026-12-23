package db_test

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

var uuidV4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNewIDReturnsUniqueUUIDv4(t *testing.T) {
	seen := make(map[string]struct{}, 200)
	for i := 0; i < 200; i++ {
		id := db.NewID()
		if !uuidV4Re.MatchString(id) {
			t.Fatalf("NewID() = %q bukan UUID v4", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("NewID() duplikat: %q", id)
		}
		seen[id] = struct{}{}
	}
}

func TestWithTxCommitsOnSuccess(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()

	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO app_settings(key, value_json, updated_at) VALUES ('tx.commit', '"ok"', ?)`, db.NowUTC())
		return err
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	var value string
	if err := d.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = 'tx.commit'`).Scan(&value); err != nil {
		t.Fatalf("baris hasil commit tidak ada: %v", err)
	}
	if value != `"ok"` {
		t.Errorf("value = %q", value)
	}
}

func TestWithTxRollsBackOnError(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	sentinel := errors.New("gagal di tengah")

	err := d.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO app_settings(key, value_json, updated_at) VALUES ('tx.rollback', '"x"', ?)`, db.NowUTC()); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx error = %v, want sentinel", err)
	}

	var count int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_settings WHERE key = 'tx.rollback'`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("baris tidak ter-rollback: count=%d", count)
	}
}

func TestWithTxRollsBackAndRepanicsOnPanic(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		_ = d.WithTx(ctx, func(tx *sql.Tx) error {
			_, err := tx.ExecContext(ctx,
				`INSERT INTO app_settings(key, value_json, updated_at) VALUES ('tx.panic', '"x"', ?)`, db.NowUTC())
			if err != nil {
				return err
			}
			panic("boom")
		})
	}()

	if recovered != "boom" {
		t.Fatalf("panic tidak diteruskan: %v", recovered)
	}
	var count int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM app_settings WHERE key = 'tx.panic'`).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatalf("baris tidak ter-rollback setelah panic: count=%d", count)
	}
}

func mustAppErr(t *testing.T, err error) *apperr.Error {
	t.Helper()
	if err == nil {
		t.Fatal("MapError mengembalikan nil untuk error nyata")
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("MapError tidak menghasilkan *apperr.Error: %T %v", err, err)
	}
	return ae
}

func TestMapErrorUniqueViolation(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()
	_, err := d.ExecContext(ctx,
		`INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, 'tengku', 'h', ?, ?)`,
		db.NewID(), now, now)
	if err != nil {
		t.Fatalf("insert pertama: %v", err)
	}
	// Username unik tanpa membedakan huruf besar/kecil.
	_, err = d.ExecContext(ctx,
		`INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, 'TENGKU', 'h', ?, ?)`,
		db.NewID(), now, now)
	ae := mustAppErr(t, db.MapError(err))
	if ae.Code != apperr.CodeDBConflict {
		t.Errorf("code = %q, want %q", ae.Code, apperr.CodeDBConflict)
	}
}

func TestMapErrorForeignKeyViolation(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	_, err := d.ExecContext(ctx,
		`INSERT INTO projects(id, user_id, name, created_at, updated_at) VALUES (?, 'user-tidak-ada', 'P', ?, ?)`,
		db.NewID(), db.NowUTC(), db.NowUTC())
	ae := mustAppErr(t, db.MapError(err))
	if ae.Code != apperr.CodeDBForeignKey {
		t.Errorf("code = %q, want %q", ae.Code, apperr.CodeDBForeignKey)
	}
}

func TestMapErrorNotNullViolation(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	_, err := d.ExecContext(ctx,
		`INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, NULL, 'h', ?, ?)`,
		db.NewID(), db.NowUTC(), db.NowUTC())
	ae := mustAppErr(t, db.MapError(err))
	if ae.Code != apperr.CodeDBRequired {
		t.Errorf("code = %q, want %q", ae.Code, apperr.CodeDBRequired)
	}
}

func TestMapErrorCheckConstraintViolation(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()
	_, err := d.ExecContext(ctx,
		`INSERT INTO projects(id, name, status, created_at, updated_at) VALUES (?, 'P', 'bogus', ?, ?)`,
		db.NewID(), now, now)
	ae := mustAppErr(t, db.MapError(err))
	if ae.Code != apperr.CodeDBConflict {
		t.Errorf("CHECK violation code = %q, want %q", ae.Code, apperr.CodeDBConflict)
	}
	if ae.Details["sqlite_code"] != 275 {
		t.Errorf("sqlite_code detail = %v, want 275", ae.Details["sqlite_code"])
	}
}

func TestMapErrorPassesThroughAppErrorAndNil(t *testing.T) {
	if db.MapError(nil) != nil {
		t.Fatal("MapError(nil) harus nil")
	}
	orig := apperr.New(apperr.CodeValInvalid, "x")
	if got := db.MapError(orig); got != orig {
		t.Fatalf("MapError mengubah *apperr.Error: %v", got)
	}
	foreign := errors.New("bukan sqlite")
	got := db.MapError(foreign)
	var ae *apperr.Error
	if !errors.As(got, &ae) || ae.Code != apperr.CodeDBError {
		t.Fatalf("error asing harus dibungkus %s, dapat %v", apperr.CodeDBError, got)
	}
	if !errors.Is(got, foreign) {
		t.Error("cause harus dapat di-unwrap")
	}
}

func TestWithTxNilDBReturnsError(t *testing.T) {
	var d *db.DB
	err := d.WithTx(context.Background(), func(tx *sql.Tx) error { return nil })
	if err == nil {
		t.Fatal("WithTx pada DB nil harus error")
	}
}
