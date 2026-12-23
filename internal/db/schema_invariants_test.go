package db_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"myflow/internal/db/dbtest"
)

// TestEveryForeignKeyColumnIsIndexed memastikan PRD §11.1 terpenuhi: setiap
// kolom FK memiliki index yang diawali kolom tersebut (mencegah full scan saat
// cascade/update parent dan mempercepat query filter project_id).
func TestEveryForeignKeyColumnIsIndexed(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()

	rows, err := d.QueryContext(ctx, `
		SELECT name FROM sqlite_master
		WHERE type = 'table'
		  AND name NOT LIKE 'sqlite_%'
		  AND name <> 'knowledge_fts'
		  AND name NOT LIKE 'knowledge_fts_%'
		ORDER BY name`)
	if err != nil {
		t.Fatalf("query tabel: %v", err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan tabel: %v", err)
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows tabel: %v", err)
	}
	_ = rows.Close()

	var violations []string
	for _, table := range tables {
		// Kolom FK → on_delete.
		fkRows, err := d.QueryContext(ctx, fmt.Sprintf(`PRAGMA foreign_key_list(%q)`, table))
		if err != nil {
			t.Fatalf("foreign_key_list(%s): %v", table, err)
		}
		type fk struct {
			from, onDelete string
		}
		var fks []fk
		for fkRows.Next() {
			var (
				id, seq                                       int
				refTable, from, to, onUpdate, onDelete, match string
			)
			if err := fkRows.Scan(&id, &seq, &refTable, &from, &to, &onUpdate, &onDelete, &match); err != nil {
				t.Fatalf("scan fk %s: %v", table, err)
			}
			fks = append(fks, fk{from: from, onDelete: onDelete})
		}
		if err := fkRows.Err(); err != nil {
			t.Fatalf("rows fk %s: %v", table, err)
		}
		_ = fkRows.Close()
		if len(fks) == 0 {
			continue
		}

		// Kolom leading setiap index tabel ini.
		idxRows, err := d.QueryContext(ctx, fmt.Sprintf(`PRAGMA index_list(%q)`, table))
		if err != nil {
			t.Fatalf("index_list(%s): %v", table, err)
		}
		var indexNames []string
		for idxRows.Next() {
			var (
				seq    int
				name   string
				unique int
				origin string
				part   int
			)
			if err := idxRows.Scan(&seq, &name, &unique, &origin, &part); err != nil {
				t.Fatalf("scan index_list %s: %v", table, err)
			}
			indexNames = append(indexNames, name)
		}
		if err := idxRows.Err(); err != nil {
			t.Fatalf("rows index_list %s: %v", table, err)
		}
		if err := idxRows.Err(); err != nil {
			t.Fatalf("rows index_list %s: %v", table, err)
		}
		_ = idxRows.Close()

		leading := map[string]bool{}
		for _, idx := range indexNames {
			infoRows, err := d.QueryContext(ctx, fmt.Sprintf(`PRAGMA index_info(%q)`, idx))
			if err != nil {
				t.Fatalf("index_info(%s): %v", idx, err)
			}
			for infoRows.Next() {
				var (
					seqno, cid int
					colName    string
				)
				if err := infoRows.Scan(&seqno, &cid, &colName); err != nil {
					t.Fatalf("scan index_info %s: %v", idx, err)
				}
				if seqno == 0 {
					leading[colName] = true
				}
			}
			if err := infoRows.Err(); err != nil {
				t.Fatalf("rows index_info %s: %v", idx, err)
			}
			_ = infoRows.Close()
		}

		for _, f := range fks {
			if !leading[f.from] {
				violations = append(violations, fmt.Sprintf("%s.%s (FK, on_delete=%s) tidak memiliki index yang diawali kolom tersebut", table, f.from, f.onDelete))
			}
		}
	}

	if len(violations) > 0 {
		t.Fatalf("PRD §11.1: kolom FK wajib ber-index. %d pelanggaran:\n- %s", len(violations), strings.Join(violations, "\n- "))
	}
}
