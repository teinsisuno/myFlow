package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

const (
	maxTableNameLen   = 64
	maxColumnTypeLen  = 60
	maxColumnNotesLen = 500
)

var (
	tableNameRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	columnTypeRe = regexp.MustCompile(`^[A-Za-z0-9_ (),]+$`)
)

// Column adalah satu kolom tabel database proyek (tabel database_columns).
type Column struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	SchemaID  string `json:"schemaId"`
	Name      string `json:"name"`
	DataType  string `json:"dataType"`
	Nullable  bool   `json:"nullable"`
	Locked    bool   `json:"locked"`
	Notes     string `json:"notes"`
	Position  int    `json:"position"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// ColumnInput adalah input kolom pada SchemaInput.
type ColumnInput struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable bool   `json:"nullable"`
	Locked   bool   `json:"locked"`
	Notes    string `json:"notes"`
}

// Schema adalah tabel database proyek beserta kolomnya.
type Schema struct {
	ID          string   `json:"id"`
	ProjectID   string   `json:"projectId"`
	TableName   string   `json:"tableName"`
	Description string   `json:"description"`
	Columns     []Column `json:"columns"`
	CreatedAt   string   `json:"createdAt"`
	UpdatedAt   string   `json:"updatedAt"`
}

// SchemaInput adalah input pembuatan/perubahan skema database (ID kosong = baru).
type SchemaInput struct {
	ID          string        `json:"id"`
	TableName   string        `json:"tableName"`
	Description string        `json:"description"`
	Columns     []ColumnInput `json:"columns"`
}

func normalizeSchemaInput(input SchemaInput) (SchemaInput, error) {
	var out SchemaInput
	var err error
	out.ID = strings.TrimSpace(input.ID)
	tableName, err := requireField(input.TableName, "tableName", maxTableNameLen)
	if err != nil {
		return SchemaInput{}, err
	}
	if !tableNameRe.MatchString(tableName) {
		return SchemaInput{}, errInvalidField("tableName",
			"Nama tabel harus dimulai huruf/garis bawah dan hanya berisi huruf, angka, atau garis bawah.")
	}
	out.TableName = tableName
	if out.Description, err = trimField(input.Description, "description", maxDescriptionLen); err != nil {
		return SchemaInput{}, err
	}
	if len(input.Columns) > maxColumnsPerSchema {
		return SchemaInput{}, errInvalidField("columns", "Terlalu banyak kolom (maksimal 100).")
	}
	out.Columns = make([]ColumnInput, 0, len(input.Columns))
	seen := map[string]bool{}
	for i, col := range input.Columns {
		name := strings.TrimSpace(col.Name)
		if name == "" {
			return SchemaInput{}, errInvalidField("columns", "Nama kolom wajib diisi.").WithDetail("index", i)
		}
		if !tableNameRe.MatchString(name) || len(name) > maxTableNameLen {
			return SchemaInput{}, errInvalidField("columns",
				"Nama kolom harus dimulai huruf/garis bawah dan hanya berisi huruf, angka, atau garis bawah.").
				WithDetail("index", i)
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			return SchemaInput{}, errInvalidField("columns", "Nama kolom duplikat: "+name).WithDetail("index", i)
		}
		seen[lower] = true
		dataType := strings.TrimSpace(col.DataType)
		if dataType == "" {
			return SchemaInput{}, errInvalidField("columns", "Tipe data kolom wajib diisi.").WithDetail("index", i)
		}
		if len(dataType) > maxColumnTypeLen || !columnTypeRe.MatchString(dataType) {
			return SchemaInput{}, errInvalidField("columns",
				"Tipe data kolom hanya boleh huruf, angka, spasi, garis bawah, koma, dan tanda kurung.").
				WithDetail("index", i)
		}
		notes, err := trimField(col.Notes, "columns", maxColumnNotesLen)
		if err != nil {
			return SchemaInput{}, err
		}
		out.Columns = append(out.Columns, ColumnInput{
			Name: name, DataType: dataType, Nullable: col.Nullable, Locked: col.Locked, Notes: notes,
		})
	}
	return out, nil
}

const schemaSelect = `
	SELECT id, project_id, table_name, description, created_at, updated_at
	FROM database_schemas`

const columnSelect = `
	SELECT id, project_id, schema_id, column_name, data_type, nullable, is_locked, notes,
	       position, created_at, updated_at
	FROM database_columns`

func scanColumn(row scanner) (Column, error) {
	var c Column
	var nullable, locked int
	err := row.Scan(&c.ID, &c.ProjectID, &c.SchemaID, &c.Name, &c.DataType, &nullable, &locked,
		&c.Notes, &c.Position, &c.CreatedAt, &c.UpdatedAt)
	c.Nullable = nullable == 1
	c.Locked = locked == 1
	return c, err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func loadColumns(ctx context.Context, q queryer, projectID, schemaID string) ([]Column, error) {
	rows, err := q.QueryContext(ctx,
		columnSelect+` WHERE project_id = ? AND schema_id = ? ORDER BY position ASC, column_name ASC`,
		projectID, schemaID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Column, 0)
	for rows.Next() {
		c, err := scanColumn(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func loadSchema(ctx context.Context, q rowQuerier, projectID, schemaID string) (Schema, error) {
	var sc Schema
	err := q.QueryRowContext(ctx, schemaSelect+` WHERE id = ? AND project_id = ?`, schemaID, projectID).
		Scan(&sc.ID, &sc.ProjectID, &sc.TableName, &sc.Description, &sc.CreatedAt, &sc.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Schema{}, errNotFound("Skema database")
	}
	if err != nil {
		return Schema{}, db.MapError(err)
	}
	return sc, nil
}

// ListSchemas mengembalikan seluruh skema database proyek beserta kolomnya.
func (s *Service) ListSchemas(ctx context.Context, projectID string) ([]Schema, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		schemaSelect+` WHERE project_id = ? ORDER BY table_name ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	schemas := make([]Schema, 0)
	for rows.Next() {
		var sc Schema
		if err := rows.Scan(&sc.ID, &sc.ProjectID, &sc.TableName, &sc.Description, &sc.CreatedAt, &sc.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, db.MapError(err)
		}
		sc.Columns = make([]Column, 0)
		schemas = append(schemas, sc)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, db.MapError(err)
	}
	_ = rows.Close()
	for i := range schemas {
		cols, err := loadColumns(ctx, s.db, projectID, schemas[i].ID)
		if err != nil {
			return nil, err
		}
		schemas[i].Columns = cols
	}
	return schemas, nil
}

// SaveSchema membuat (ID kosong) atau mengubah skema database beserta kolomnya.
// Kolom yang terkunci (is_locked=1) tidak dapat diubah, dilonggarkan, dihapus,
// atau dibatalkan kuncinya lewat Save.
func (s *Service) SaveSchema(ctx context.Context, projectID string, input SchemaInput) (Schema, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Schema{}, err
	}
	in, err := normalizeSchemaInput(input)
	if err != nil {
		return Schema{}, err
	}
	var saved Schema
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		// Nama tabel unik per proyek (case-insensitive terhadap existing).
		var dupID string
		qerr := tx.QueryRowContext(ctx,
			`SELECT id FROM database_schemas WHERE project_id = ? AND lower(table_name) = lower(?) AND id <> ?`,
			projectID, in.TableName, in.ID).Scan(&dupID)
		if qerr == nil {
			return apperr.New(apperr.CodeDBConflict, "Nama tabel sudah digunakan di proyek ini.").
				WithDetail("field", "tableName")
		}
		if !errors.Is(qerr, sql.ErrNoRows) {
			return db.MapError(qerr)
		}

		if in.ID == "" {
			id := db.NewID()
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO database_schemas(id, project_id, table_name, description, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?)`,
				id, projectID, in.TableName, in.Description, now, now); err != nil {
				return db.MapError(err)
			}
			cols := make([]Column, 0, len(in.Columns))
			for i, ci := range in.Columns {
				cid := db.NewID()
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable,
						is_locked, notes, position, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
					cid, projectID, id, ci.Name, ci.DataType, boolInt(ci.Nullable), boolInt(ci.Locked),
					ci.Notes, i, now, now); err != nil {
					return db.MapError(err)
				}
				cols = append(cols, Column{
					ID: cid, ProjectID: projectID, SchemaID: id, Name: ci.Name, DataType: ci.DataType,
					Nullable: ci.Nullable, Locked: ci.Locked, Notes: ci.Notes, Position: i,
					CreatedAt: now, UpdatedAt: now,
				})
			}
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "backend.schema.create",
				EntityType: "database_schema",
				EntityID:   id,
				Details:    map[string]any{"tableName": in.TableName, "columns": len(cols)},
			}); err != nil {
				return err
			}
			saved = Schema{
				ID: id, ProjectID: projectID, TableName: in.TableName, Description: in.Description,
				Columns: cols, CreatedAt: now, UpdatedAt: now,
			}
			return nil
		}

		cur, err := loadSchema(ctx, tx, projectID, in.ID)
		if err != nil {
			return err
		}
		existingCols, err := loadColumns(ctx, tx, projectID, in.ID)
		if err != nil {
			return err
		}
		existingByName := make(map[string]Column, len(existingCols))
		for _, c := range existingCols {
			existingByName[strings.ToLower(c.Name)] = c
		}
		inputByName := make(map[string]ColumnInput, len(in.Columns))
		for _, ci := range in.Columns {
			inputByName[strings.ToLower(ci.Name)] = ci
		}
		// Validasi kolom terkunci tidak boleh berubah/batal kunci/dihapus.
		for _, old := range existingCols {
			if !old.Locked {
				continue
			}
			ci, ok := inputByName[strings.ToLower(old.Name)]
			if !ok || !ci.Locked || ci.Name != old.Name || ci.DataType != old.DataType ||
				ci.Nullable != old.Nullable || ci.Notes != old.Notes {
				return errInvalidField("columns",
					fmt.Sprintf("Kolom '%s' terkunci dan tidak dapat diubah, dibuka kuncinya, atau dihapus.", old.Name)).
					WithDetail("column", old.Name)
			}
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE database_schemas SET table_name = ?, description = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.TableName, in.Description, now, in.ID, projectID); err != nil {
			return db.MapError(err)
		}

		cols := make([]Column, 0, len(in.Columns))
		seen := map[string]bool{}
		for i, ci := range in.Columns {
			lower := strings.ToLower(ci.Name)
			seen[lower] = true
			if old, ok := existingByName[lower]; ok {
				if _, err := tx.ExecContext(ctx, `
					UPDATE database_columns SET column_name = ?, data_type = ?, nullable = ?, is_locked = ?,
						notes = ?, position = ?, updated_at = ?
					WHERE id = ? AND project_id = ?`,
					ci.Name, ci.DataType, boolInt(ci.Nullable), boolInt(ci.Locked), ci.Notes, i, now,
					old.ID, projectID); err != nil {
					return db.MapError(err)
				}
				old.Name = ci.Name
				old.DataType = ci.DataType
				old.Nullable = ci.Nullable
				old.Locked = ci.Locked
				old.Notes = ci.Notes
				old.Position = i
				old.UpdatedAt = now
				cols = append(cols, old)
				continue
			}
			cid := db.NewID()
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable,
					is_locked, notes, position, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				cid, projectID, in.ID, ci.Name, ci.DataType, boolInt(ci.Nullable), boolInt(ci.Locked),
				ci.Notes, i, now, now); err != nil {
				return db.MapError(err)
			}
			cols = append(cols, Column{
				ID: cid, ProjectID: projectID, SchemaID: in.ID, Name: ci.Name, DataType: ci.DataType,
				Nullable: ci.Nullable, Locked: ci.Locked, Notes: ci.Notes, Position: i,
				CreatedAt: now, UpdatedAt: now,
			})
		}
		for _, old := range existingCols {
			if old.Locked {
				continue
			}
			if seen[strings.ToLower(old.Name)] {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM database_columns WHERE id = ? AND project_id = ?`, old.ID, projectID); err != nil {
				return db.MapError(err)
			}
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.schema.update",
			EntityType: "database_schema",
			EntityID:   in.ID,
			Details:    map[string]any{"tableName": in.TableName, "columns": len(cols)},
		}); err != nil {
			return err
		}
		saved = Schema{
			ID: in.ID, ProjectID: projectID, TableName: in.TableName, Description: in.Description,
			Columns: cols, CreatedAt: cur.CreatedAt, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return Schema{}, err
	}
	return saved, nil
}

// DeleteSchema menghapus skema database draft yang tidak direferensikan
// binding mana pun (kolom ter-cascade).
func (s *Service) DeleteSchema(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := loadSchema(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		rows, qerr := tx.QueryContext(ctx,
			`SELECT COALESCE(db_mapping_json, '') FROM backend_bindings WHERE project_id = ?`, projectID)
		if qerr != nil {
			return db.MapError(qerr)
		}
		referenced := false
		for rows.Next() {
			var rawMapping string
			if err := rows.Scan(&rawMapping); err != nil {
				_ = rows.Close()
				return db.MapError(err)
			}
			var m mappingOut
			if err := json.Unmarshal([]byte(rawMapping), &m); err == nil &&
				strings.EqualFold(m.Table, cur.TableName) {
				referenced = true
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return db.MapError(err)
		}
		_ = rows.Close()
		if referenced {
			return apperr.New(apperr.CodeDBConflict, "Tabel masih direferensikan oleh binding backend.").
				WithDetail("field", "tableName")
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM database_schemas WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.schema.delete",
			EntityType: "database_schema",
			EntityID:   id,
			Details:    map[string]any{"tableName": cur.TableName},
		})
	})
}

// schemaColumnIndex memetakan nama kolom (lowercase) ke Column untuk validasi
// database mapping binding.
type schemaTable struct {
	ID      string
	Name    string
	Columns map[string]Column
}

type rowQueryer interface {
	rowQuerier
	queryer
}

func loadSchemaTable(ctx context.Context, q rowQueryer, projectID, tableName string) (*schemaTable, error) {
	var st schemaTable
	err := q.QueryRowContext(ctx,
		`SELECT id, table_name FROM database_schemas WHERE project_id = ? AND lower(table_name) = lower(?)`,
		projectID, tableName).Scan(&st.ID, &st.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	cols, err := loadColumns(ctx, q, projectID, st.ID)
	if err != nil {
		return nil, err
	}
	st.Columns = make(map[string]Column, len(cols))
	for _, c := range cols {
		st.Columns[strings.ToLower(c.Name)] = c
	}
	return &st, nil
}
