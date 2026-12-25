package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

const (
	maxMappingColumns = 100
	maxDBMappingLen   = 50000
)

// Binding adalah satu binding node UI ke endpoint & backend (backend_bindings)
// beserta info node/endpoint hasil join.
type Binding struct {
	ID                 string `json:"id"`
	ProjectID          string `json:"projectId"`
	NodeID             string `json:"nodeId"`
	NodeKey            string `json:"nodeKey"`
	NodeTag            string `json:"nodeTag"`
	NodeLabel          string `json:"nodeLabel"`
	PageID             string `json:"pageId"`
	PageName           string `json:"pageName"`
	EndpointID         string `json:"endpointId"`
	EndpointMethod     string `json:"endpointMethod"`
	EndpointRoute      string `json:"endpointRoute"`
	EndpointStatus     string `json:"endpointStatus"`
	RequestSchemaJSON  string `json:"requestSchemaJson"`
	ResponseSchemaJSON string `json:"responseSchemaJson"`
	DBMappingJSON      string `json:"dbMappingJson"`
	ValidationJSON     string `json:"validationJson"`
	ErrorHandlingJSON  string `json:"errorHandlingJson"`
	Status             string `json:"status"`
	Version            int    `json:"version"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
}

// BindingInput adalah input pembuatan/perubahan binding backend.
type BindingInput struct {
	NodeID             string `json:"nodeId"`
	EndpointID         string `json:"endpointId"`
	RequestSchemaJSON  string `json:"requestSchemaJson"`
	ResponseSchemaJSON string `json:"responseSchemaJson"`
	DBMappingJSON      string `json:"dbMappingJson"`
	ValidationJSON     string `json:"validationJson"`
	ErrorHandlingJSON  string `json:"errorHandlingJson"`
	Status             string `json:"status"`
}

// BindingDetail adalah binding + aturan validasi & response schema terkait.
type BindingDetail struct {
	Binding         Binding          `json:"binding"`
	ValidationRules []ValidationRule `json:"validationRules"`
	ResponseSchemas []ResponseSchema `json:"responseSchemas"`
}

type normalizedBinding struct {
	nodeID             string
	endpointID         string
	requestSchemaJSON  string
	responseSchemaJSON string
	validationJSON     string
	errorHandlingJSON  string
	status             string
}

func normalizeBindingScalars(input BindingInput) (normalizedBinding, error) {
	var out normalizedBinding
	var err error
	out.nodeID = strings.TrimSpace(input.NodeID)
	if out.nodeID == "" {
		return normalizedBinding{}, errInvalidField("nodeId", "Node wajib dipilih.")
	}
	out.endpointID = strings.TrimSpace(input.EndpointID)
	if out.requestSchemaJSON, err = validateSchemaDefinition(input.RequestSchemaJSON, "requestSchemaJson", maxJSONLen); err != nil {
		return normalizedBinding{}, err
	}
	if out.responseSchemaJSON, err = validateSchemaDefinition(input.ResponseSchemaJSON, "responseSchemaJson", maxJSONLen); err != nil {
		return normalizedBinding{}, err
	}
	if out.validationJSON, err = normalizeJSONArray(input.ValidationJSON, "validationJson", maxRulesJSONLen); err != nil {
		return normalizedBinding{}, err
	}
	if out.errorHandlingJSON, err = normalizeJSONObject(input.ErrorHandlingJSON, "errorHandlingJson", maxRulesJSONLen); err != nil {
		return normalizedBinding{}, err
	}
	if out.status, err = normalizeStatus(input.Status); err != nil {
		return normalizedBinding{}, err
	}
	return out, nil
}

type mappingColumnInput struct {
	Name     string `json:"name"`
	Type     string `json:"type,omitempty"`
	Nullable *bool  `json:"nullable,omitempty"`
	Locked   *bool  `json:"locked,omitempty"`
}

type mappingInput struct {
	Table   string               `json:"table"`
	Columns []mappingColumnInput `json:"columns"`
}

type mappingColumnOut struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Locked   bool   `json:"locked"`
}

type mappingOut struct {
	Table   string             `json:"table"`
	Columns []mappingColumnOut `json:"columns"`
}

// normalizeDBMapping memvalidasi & menormalkan db_mapping_json: tabel &
// kolom yang direferensikan harus ada di database_schemas/database_columns,
// dan nilai type/nullable/locked harus sesuai skema (otoritatif dari skema).
func normalizeDBMapping(ctx context.Context, q rowQueryer, projectID, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "{}", nil
	}
	if len(v) > maxDBMappingLen {
		return "", errInvalidField("dbMappingJson", "Database mapping terlalu besar.")
	}
	dec := json.NewDecoder(strings.NewReader(v))
	dec.DisallowUnknownFields()
	var in mappingInput
	if err := dec.Decode(&in); err != nil {
		return "", errInvalidField("dbMappingJson", "Format database mapping tidak valid.")
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return "", errInvalidField("dbMappingJson", "Format database mapping tidak valid.")
	}
	table := strings.TrimSpace(in.Table)
	if table == "" {
		if len(in.Columns) > 0 {
			return "", errInvalidField("dbMappingJson", "table wajib diisi bila columns diisi.")
		}
		return "{}", nil
	}
	if len(in.Columns) > maxMappingColumns {
		return "", errInvalidField("dbMappingJson", "Terlalu banyak kolom (maksimal 100).")
	}
	st, err := loadSchemaTable(ctx, q, projectID, table)
	if err != nil {
		return "", err
	}
	if st == nil {
		return "", errInvalidField("dbMappingJson",
			fmt.Sprintf("Tabel '%s' tidak ditemukan di skema database.", table))
	}
	out := mappingOut{Table: st.Name, Columns: make([]mappingColumnOut, 0, len(in.Columns))}
	seen := map[string]bool{}
	for i, c := range in.Columns {
		name := strings.TrimSpace(c.Name)
		if name == "" {
			return "", errInvalidField("dbMappingJson", "Nama kolom wajib diisi.").WithDetail("index", i)
		}
		lower := strings.ToLower(name)
		if seen[lower] {
			return "", errInvalidField("dbMappingJson", "Kolom duplikat pada mapping: "+name).WithDetail("index", i)
		}
		seen[lower] = true
		col, ok := st.Columns[lower]
		if !ok {
			return "", errInvalidField("dbMappingJson",
				fmt.Sprintf("Kolom '%s' tidak ditemukan pada tabel '%s'.", name, st.Name)).
				WithDetail("index", i)
		}
		if c.Type != "" && c.Type != col.DataType {
			return "", errInvalidField("dbMappingJson",
				fmt.Sprintf("Tipe kolom '%s' tidak sesuai skema (%s).", name, col.DataType)).
				WithDetail("index", i)
		}
		if c.Nullable != nil && *c.Nullable != col.Nullable {
			return "", errInvalidField("dbMappingJson",
				fmt.Sprintf("Nullable kolom '%s' tidak sesuai skema.", name)).WithDetail("index", i)
		}
		if c.Locked != nil && *c.Locked != col.Locked {
			return "", errInvalidField("dbMappingJson",
				fmt.Sprintf("Status locked kolom '%s' tidak sesuai skema.", name)).WithDetail("index", i)
		}
		out.Columns = append(out.Columns, mappingColumnOut{
			Name: col.Name, Type: col.DataType, Nullable: col.Nullable, Locked: col.Locked,
		})
	}
	raw2, err := json.Marshal(out)
	if err != nil {
		return "", errInvalidField("dbMappingJson", "Database mapping tidak dapat disimpan.")
	}
	return string(raw2), nil
}

func validateBindingRefs(ctx context.Context, q rowQuerier, projectID string, in normalizedBinding) error {
	var one int
	qerr := q.QueryRowContext(ctx,
		`SELECT 1 FROM ui_nodes WHERE id = ? AND project_id = ?`, in.nodeID, projectID).Scan(&one)
	if errors.Is(qerr, sql.ErrNoRows) {
		return errInvalidField("nodeId", "Node tidak ditemukan di proyek.")
	}
	if qerr != nil {
		return db.MapError(qerr)
	}
	if in.endpointID != "" {
		qerr = q.QueryRowContext(ctx,
			`SELECT 1 FROM api_endpoints WHERE id = ? AND project_id = ?`, in.endpointID, projectID).Scan(&one)
		if errors.Is(qerr, sql.ErrNoRows) {
			return errInvalidField("endpointId", "Endpoint tidak ditemukan di proyek.")
		}
		if qerr != nil {
			return db.MapError(qerr)
		}
	}
	return nil
}

const bindingSelect = `
	SELECT b.id, b.project_id, b.node_id, n.node_key, n.tag, n.label,
	       COALESCE(n.page_id, ''), COALESCE(p.name, ''),
	       COALESCE(b.endpoint_id, ''), COALESCE(e.method, ''), COALESCE(e.route, ''),
	       COALESCE(e.status, ''),
	       b.request_schema_json, b.response_schema_json, b.db_mapping_json,
	       b.validation_json, b.error_handling_json, b.status, b.version,
	       b.created_at, b.updated_at
	FROM backend_bindings b
	JOIN ui_nodes n ON n.id = b.node_id
	LEFT JOIN ui_pages p ON p.id = n.page_id
	LEFT JOIN api_endpoints e ON e.id = b.endpoint_id`

func scanBinding(row scanner) (Binding, error) {
	var b Binding
	err := row.Scan(&b.ID, &b.ProjectID, &b.NodeID, &b.NodeKey, &b.NodeTag, &b.NodeLabel,
		&b.PageID, &b.PageName, &b.EndpointID, &b.EndpointMethod, &b.EndpointRoute,
		&b.EndpointStatus, &b.RequestSchemaJSON, &b.ResponseSchemaJSON, &b.DBMappingJSON,
		&b.ValidationJSON, &b.ErrorHandlingJSON, &b.Status, &b.Version, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

func getBindingRow(ctx context.Context, q rowQuerier, projectID, id string) (Binding, error) {
	b, err := scanBinding(q.QueryRowContext(ctx,
		bindingSelect+` WHERE b.id = ? AND b.project_id = ?`, id, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return Binding{}, errNotFound("Binding backend")
	}
	if err != nil {
		return Binding{}, db.MapError(err)
	}
	return b, nil
}

// ListBindings mengembalikan binding proyek; nodeID kosong = semua binding.
func (s *Service) ListBindings(ctx context.Context, projectID, nodeID string) ([]Binding, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	query := bindingSelect + ` WHERE b.project_id = ?`
	args := []any{projectID}
	if trimmed := strings.TrimSpace(nodeID); trimmed != "" {
		query += ` AND b.node_id = ?`
		args = append(args, trimmed)
	}
	query += ` ORDER BY b.created_at ASC, b.rowid ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Binding, 0)
	for rows.Next() {
		b, err := scanBinding(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, b)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// GetBinding mengembalikan binding lengkap dengan aturan validasi & response
// schema terkait.
func (s *Service) GetBinding(ctx context.Context, projectID, id string) (BindingDetail, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return BindingDetail{}, err
	}
	b, err := getBindingRow(ctx, s.db, projectID, id)
	if err != nil {
		return BindingDetail{}, err
	}
	rules, err := s.ListValidationRules(ctx, projectID, id, "")
	if err != nil {
		return BindingDetail{}, err
	}
	schemas, err := s.ListResponseSchemas(ctx, projectID, id, "")
	if err != nil {
		return BindingDetail{}, err
	}
	return BindingDetail{Binding: b, ValidationRules: rules, ResponseSchemas: schemas}, nil
}

// CreateBinding membuat binding backend untuk node UI proyek.
func (s *Service) CreateBinding(ctx context.Context, projectID string, input BindingInput) (Binding, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Binding{}, err
	}
	in, err := normalizeBindingScalars(input)
	if err != nil {
		return Binding{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	var created Binding
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := validateBindingRefs(ctx, tx, projectID, in); err != nil {
			return err
		}
		dbMapping, err := normalizeDBMapping(ctx, tx, projectID, input.DBMappingJSON)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id,
				request_schema_json, response_schema_json, db_mapping_json, validation_json,
				error_handling_json, status, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, in.nodeID, nullableString(in.endpointID),
			in.requestSchemaJSON, in.responseSchemaJSON, dbMapping, in.validationJSON,
			in.errorHandlingJSON, in.status, now, now); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.binding.create",
			EntityType: "backend_binding",
			EntityID:   id,
			Details: map[string]any{
				"nodeId": in.nodeID, "endpointId": in.endpointID, "status": in.status, "version": 1,
			},
		}); err != nil {
			return err
		}
		created, err = getBindingRow(ctx, tx, projectID, id)
		return err
	})
	if err != nil {
		return Binding{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityBackendBinding, id)
	return created, nil
}

// UpdateBinding mengubah binding draft; binding locked harus di-unlock
// eksplisit lebih dulu. Versi bertambah setiap update sukses.
func (s *Service) UpdateBinding(ctx context.Context, projectID, id string, input BindingInput) (Binding, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Binding{}, err
	}
	in, err := normalizeBindingScalars(input)
	if err != nil {
		return Binding{}, err
	}
	var updated Binding
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getBindingRow(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		if cur.Status == StatusLocked {
			return errLocked("Binding", "terkunci")
		}
		if err := validateBindingRefs(ctx, tx, projectID, in); err != nil {
			return err
		}
		dbMapping, err := normalizeDBMapping(ctx, tx, projectID, input.DBMappingJSON)
		if err != nil {
			return err
		}
		now := db.NowUTC()
		newVersion := cur.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE backend_bindings SET node_id = ?, endpoint_id = ?, request_schema_json = ?,
				response_schema_json = ?, db_mapping_json = ?, validation_json = ?,
				error_handling_json = ?, status = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.nodeID, nullableString(in.endpointID), in.requestSchemaJSON, in.responseSchemaJSON,
			dbMapping, in.validationJSON, in.errorHandlingJSON, in.status, newVersion, now,
			id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.binding.update",
			EntityType: "backend_binding",
			EntityID:   id,
			Details: map[string]any{
				"nodeId": in.nodeID, "endpointId": in.endpointID, "status": in.status,
				"previousStatus": cur.Status, "version": newVersion,
			},
		}); err != nil {
			return err
		}
		updated, err = getBindingRow(ctx, tx, projectID, id)
		return err
	})
	if err != nil {
		return Binding{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityBackendBinding, id)
	return updated, nil
}

// UnlockBinding membuka kunci binding secara eksplisit (locked → draft) dengan
// audit log; binding draft dikembalikan apa adanya.
func (s *Service) UnlockBinding(ctx context.Context, projectID, id string) (Binding, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Binding{}, err
	}
	var updated Binding
	changed := false
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getBindingRow(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		if cur.Status != StatusLocked {
			updated = cur
			return nil
		}
		changed = true
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE backend_bindings SET status = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
			StatusDraft, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.binding.unlock",
			EntityType: "backend_binding",
			EntityID:   id,
			Details:    map[string]any{"nodeId": cur.NodeID, "endpointId": cur.EndpointID},
		}); err != nil {
			return err
		}
		updated, err = getBindingRow(ctx, tx, projectID, id)
		return err
	})
	if err != nil {
		return Binding{}, err
	}
	if changed {
		s.refreshKnowledge(ctx, projectID, knowledge.EntityBackendBinding, id)
	}
	return updated, nil
}

// DeleteBinding menghapus binding draft (binding locked harus di-unlock dulu).
func (s *Service) DeleteBinding(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getBindingRow(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		if cur.Status == StatusLocked {
			return errLocked("Binding", "terkunci")
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM backend_bindings WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.binding.delete",
			EntityType: "backend_binding",
			EntityID:   id,
			Details:    map[string]any{"nodeId": cur.NodeID, "endpointId": cur.EndpointID},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityBackendBinding, id)
	return nil
}
