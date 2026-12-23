package db

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"modernc.org/sqlite"

	"myflow/internal/apperr"
)

// NewID membuat UUID v4 baru (identitas entity MyFlow).
func NewID() string {
	return uuid.NewString()
}

// WithTx menjalankan fn di dalam transaksi. Transaksi di-rollback bila fn
// mengembalikan error atau panic (panic diteruskan kembali setelah rollback).
func (d *DB) WithTx(ctx context.Context, fn func(tx *sql.Tx) error) (err error) {
	if d == nil || d.DB == nil {
		return apperr.New(apperr.CodeDBError, "database belum dibuka")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal memulai transaksi", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback()
			panic(p)
		}
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal commit transaksi", err)
	}
	return nil
}

// Kode hasil SQLite (lihat https://www.sqlite.org/rescode.html).
const (
	sqliteBusy                 = 5
	sqliteLocked               = 6
	sqliteConstraint           = 19
	sqliteConstraintCheck      = 275
	sqliteConstraintFK         = 787
	sqliteConstraintNotNull    = 1299
	sqliteConstraintPrimaryKey = 1555
	sqliteConstraintUnique     = 2067
)

// MapError memetakan error database menjadi *apperr.Error yang jelas.
//
//   - unique/primary key, CHECK, trigger constraint → MF-DB-409 (CodeDBConflict)
//   - foreign key                                   → MF-DB-422 (CodeDBForeignKey)
//   - not null                                      → MF-DB-400 (CodeDBRequired)
//   - busy/locked                                   → MF-DB-503 (CodeDBBusy)
//   - error database lainnya                        → MF-DB-500 (CodeDBError)
//
// *apperr.Error yang sudah ada dikembalikan apa adanya; nil → nil.
// Detail "sqlite_code" berisi extended result code SQLite.
func MapError(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		code := se.Code()
		switch code & 0xff {
		case sqliteConstraint:
			switch code {
			case sqliteConstraintUnique, sqliteConstraintPrimaryKey:
				return apperr.Wrap(apperr.CodeDBConflict, "data duplikat atau melanggar keunikan", err).
					WithDetail("sqlite_code", code)
			case sqliteConstraintFK:
				return apperr.Wrap(apperr.CodeDBForeignKey, "referensi data tidak valid", err).
					WithDetail("sqlite_code", code)
			case sqliteConstraintNotNull:
				return apperr.Wrap(apperr.CodeDBRequired, "nilai wajib belum diisi", err).
					WithDetail("sqlite_code", code)
			case sqliteConstraintCheck:
				return apperr.Wrap(apperr.CodeDBConflict, "nilai tidak memenuhi aturan database", err).
					WithDetail("sqlite_code", code)
			default:
				return apperr.Wrap(apperr.CodeDBConflict, "data melanggar aturan database", err).
					WithDetail("sqlite_code", code)
			}
		case sqliteBusy, sqliteLocked:
			return apperr.Wrap(apperr.CodeDBBusy, "database sedang sibuk, coba lagi", err).
				WithDetail("sqlite_code", code)
		}
	}
	return apperr.Wrap(apperr.CodeDBError, "terjadi kesalahan database", err)
}
