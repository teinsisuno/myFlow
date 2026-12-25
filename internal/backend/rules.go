package backend

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"myflow/internal/audit"
	"myflow/internal/db"
)

var (
	ruleFieldRe   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\[\]]*$`)
	validRuleKind = map[string]bool{
		"required": true, "string": true, "numeric": true, "integer": true,
		"min": true, "max": true, "regex": true, "enum": true,
	}
)

// ValidationRule adalah satu aturan validasi field (tabel validation_rules).
type ValidationRule struct {
	ID         string `json:"id"`
	ProjectID  string `json:"projectId"`
	BindingID  string `json:"bindingId"`
	EndpointID string `json:"endpointId"`
	Field      string `json:"field"`
	Rule       string `json:"rule"`
	Value      string `json:"value"`
	Message    string `json:"message"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// RuleInput adalah input pembuatan/perubahan aturan validasi (ID kosong = baru).
type RuleInput struct {
	ID         string `json:"id"`
	BindingID  string `json:"bindingId"`
	EndpointID string `json:"endpointId"`
	Field      string `json:"field"`
	Rule       string `json:"rule"`
	Value      string `json:"value"`
	Message    string `json:"message"`
}

func normalizeRuleInput(input RuleInput) (RuleInput, error) {
	var out RuleInput
	var err error
	out.ID = strings.TrimSpace(input.ID)
	out.BindingID = strings.TrimSpace(input.BindingID)
	out.EndpointID = strings.TrimSpace(input.EndpointID)
	if out.BindingID == "" && out.EndpointID == "" {
		return RuleInput{}, errInvalidField("bindingId", "Aturan validasi harus terkait binding atau endpoint.")
	}
	if len(out.BindingID) > maxIDLen || len(out.EndpointID) > maxIDLen {
		return RuleInput{}, errInvalidField("bindingId", "ID target tidak valid.")
	}
	if out.Field, err = requireField(input.Field, "field", maxRuleFieldLen); err != nil {
		return RuleInput{}, err
	}
	if !ruleFieldRe.MatchString(out.Field) {
		return RuleInput{}, errInvalidField("field",
			"Field harus diawali huruf/garis bawah dan berisi huruf, angka, titik, garis bawah, atau kurung siku.")
	}
	out.Rule = strings.ToLower(strings.TrimSpace(input.Rule))
	if !validRuleKind[out.Rule] {
		return RuleInput{}, errInvalidField("rule",
			"Rule harus required, string, numeric, integer, min, max, regex, atau enum.")
	}
	if out.Value, err = trimField(input.Value, "value", maxRuleValueLen); err != nil {
		return RuleInput{}, err
	}
	if out.Message, err = trimField(input.Message, "message", maxRuleMessageLen); err != nil {
		return RuleInput{}, err
	}
	switch out.Rule {
	case "min", "max":
		if out.Value == "" {
			return RuleInput{}, errInvalidField("value", "Rule min/max membutuhkan nilai angka.")
		}
		if _, perr := strconv.ParseFloat(out.Value, 64); perr != nil {
			return RuleInput{}, errInvalidField("value", "Nilai rule min/max harus berupa angka.")
		}
	case "regex":
		if out.Value == "" {
			return RuleInput{}, errInvalidField("value", "Rule regex membutuhkan pola regex.")
		}
		if _, cerr := regexp.Compile(out.Value); cerr != nil {
			return RuleInput{}, errInvalidField("value", "Pola regex tidak valid.")
		}
	case "enum":
		parts := 0
		for _, part := range strings.Split(out.Value, ",") {
			if strings.TrimSpace(part) != "" {
				parts++
			}
		}
		if parts == 0 {
			return RuleInput{}, errInvalidField("value", "Rule enum membutuhkan daftar nilai dipisah koma.")
		}
	}
	return out, nil
}

func validateRuleTargets(ctx context.Context, q rowQuerier, projectID string, in RuleInput) error {
	var one int
	if in.BindingID != "" {
		err := q.QueryRowContext(ctx,
			`SELECT 1 FROM backend_bindings WHERE id = ? AND project_id = ?`, in.BindingID, projectID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvalidField("bindingId", "Binding tidak ditemukan di proyek.")
		}
		if err != nil {
			return db.MapError(err)
		}
	}
	if in.EndpointID != "" {
		err := q.QueryRowContext(ctx,
			`SELECT 1 FROM api_endpoints WHERE id = ? AND project_id = ?`, in.EndpointID, projectID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvalidField("endpointId", "Endpoint tidak ditemukan di proyek.")
		}
		if err != nil {
			return db.MapError(err)
		}
	}
	return nil
}

const ruleSelect = `
	SELECT id, project_id, COALESCE(binding_id, ''), COALESCE(endpoint_id, ''),
	       field, rule, value, message, created_at, updated_at
	FROM validation_rules`

func scanRule(row scanner) (ValidationRule, error) {
	var r ValidationRule
	err := row.Scan(&r.ID, &r.ProjectID, &r.BindingID, &r.EndpointID, &r.Field, &r.Rule,
		&r.Value, &r.Message, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

// ListValidationRules mengembalikan aturan validasi proyek (filter opsional
// binding/endpoint; kosong keduanya = semua).
func (s *Service) ListValidationRules(ctx context.Context, projectID, bindingID, endpointID string) ([]ValidationRule, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	query := ruleSelect + ` WHERE project_id = ?`
	args := []any{projectID}
	if b := strings.TrimSpace(bindingID); b != "" {
		query += ` AND binding_id = ?`
		args = append(args, b)
	}
	if e := strings.TrimSpace(endpointID); e != "" {
		query += ` AND endpoint_id = ?`
		args = append(args, e)
	}
	query += ` ORDER BY created_at ASC, rowid ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]ValidationRule, 0)
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// SaveValidationRule membuat (ID kosong) atau mengubah aturan validasi.
func (s *Service) SaveValidationRule(ctx context.Context, projectID string, input RuleInput) (ValidationRule, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return ValidationRule{}, err
	}
	in, err := normalizeRuleInput(input)
	if err != nil {
		return ValidationRule{}, err
	}
	var saved ValidationRule
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := validateRuleTargets(ctx, tx, projectID, in); err != nil {
			return err
		}
		if in.ID == "" {
			id := db.NewID()
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO validation_rules(id, project_id, binding_id, endpoint_id, field, rule, value,
					message, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, projectID, nullableString(in.BindingID), nullableString(in.EndpointID),
				in.Field, in.Rule, in.Value, in.Message, now, now); err != nil {
				return db.MapError(err)
			}
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "backend.rule.create",
				EntityType: "validation_rule",
				EntityID:   id,
				Details: map[string]any{
					"bindingId": in.BindingID, "endpointId": in.EndpointID,
					"field": in.Field, "rule": in.Rule,
				},
			}); err != nil {
				return err
			}
			saved = ValidationRule{
				ID: id, ProjectID: projectID, BindingID: in.BindingID, EndpointID: in.EndpointID,
				Field: in.Field, Rule: in.Rule, Value: in.Value, Message: in.Message,
				CreatedAt: now, UpdatedAt: now,
			}
			return nil
		}
		cur, err := scanRule(tx.QueryRowContext(ctx,
			ruleSelect+` WHERE id = ? AND project_id = ?`, in.ID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Aturan validasi")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE validation_rules SET binding_id = ?, endpoint_id = ?, field = ?, rule = ?,
				value = ?, message = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			nullableString(in.BindingID), nullableString(in.EndpointID), in.Field, in.Rule,
			in.Value, in.Message, now, in.ID, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.rule.update",
			EntityType: "validation_rule",
			EntityID:   in.ID,
			Details: map[string]any{
				"bindingId": in.BindingID, "endpointId": in.EndpointID,
				"field": in.Field, "rule": in.Rule,
			},
		}); err != nil {
			return err
		}
		saved = cur
		saved.BindingID = in.BindingID
		saved.EndpointID = in.EndpointID
		saved.Field = in.Field
		saved.Rule = in.Rule
		saved.Value = in.Value
		saved.Message = in.Message
		saved.UpdatedAt = now
		return nil
	})
	if err != nil {
		return ValidationRule{}, err
	}
	return saved, nil
}

// DeleteValidationRule menghapus satu aturan validasi.
func (s *Service) DeleteValidationRule(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanRule(tx.QueryRowContext(ctx,
			ruleSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Aturan validasi")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM validation_rules WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.rule.delete",
			EntityType: "validation_rule",
			EntityID:   id,
			Details:    map[string]any{"bindingId": cur.BindingID, "field": cur.Field, "rule": cur.Rule},
		})
	})
}

// ResponseSchema adalah skema respons bernama (tabel response_schemas).
type ResponseSchema struct {
	ID         string `json:"id"`
	ProjectID  string `json:"projectId"`
	EndpointID string `json:"endpointId"`
	BindingID  string `json:"bindingId"`
	Name       string `json:"name"`
	SchemaJSON string `json:"schemaJson"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// ResponseSchemaInput adalah input pembuatan/perubahan response schema.
type ResponseSchemaInput struct {
	ID         string `json:"id"`
	EndpointID string `json:"endpointId"`
	BindingID  string `json:"bindingId"`
	Name       string `json:"name"`
	SchemaJSON string `json:"schemaJson"`
}

func normalizeResponseSchemaInput(input ResponseSchemaInput) (ResponseSchemaInput, error) {
	var out ResponseSchemaInput
	var err error
	out.ID = strings.TrimSpace(input.ID)
	out.EndpointID = strings.TrimSpace(input.EndpointID)
	out.BindingID = strings.TrimSpace(input.BindingID)
	if out.BindingID == "" && out.EndpointID == "" {
		return ResponseSchemaInput{}, errInvalidField("bindingId", "Response schema harus terkait binding atau endpoint.")
	}
	if len(out.BindingID) > maxIDLen || len(out.EndpointID) > maxIDLen {
		return ResponseSchemaInput{}, errInvalidField("bindingId", "ID target tidak valid.")
	}
	if out.Name, err = requireField(input.Name, "name", maxNameLen); err != nil {
		return ResponseSchemaInput{}, err
	}
	if out.SchemaJSON, err = validateSchemaDefinition(input.SchemaJSON, "schemaJson", maxJSONLen); err != nil {
		return ResponseSchemaInput{}, err
	}
	return out, nil
}

const responseSchemaSelect = `
	SELECT id, project_id, COALESCE(endpoint_id, ''), COALESCE(binding_id, ''),
	       name, schema_json, created_at, updated_at
	FROM response_schemas`

func scanResponseSchema(row scanner) (ResponseSchema, error) {
	var r ResponseSchema
	err := row.Scan(&r.ID, &r.ProjectID, &r.EndpointID, &r.BindingID, &r.Name,
		&r.SchemaJSON, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

func validateResponseSchemaTargets(ctx context.Context, q rowQuerier, projectID string, in ResponseSchemaInput) error {
	var one int
	if in.BindingID != "" {
		err := q.QueryRowContext(ctx,
			`SELECT 1 FROM backend_bindings WHERE id = ? AND project_id = ?`, in.BindingID, projectID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvalidField("bindingId", "Binding tidak ditemukan di proyek.")
		}
		if err != nil {
			return db.MapError(err)
		}
	}
	if in.EndpointID != "" {
		err := q.QueryRowContext(ctx,
			`SELECT 1 FROM api_endpoints WHERE id = ? AND project_id = ?`, in.EndpointID, projectID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvalidField("endpointId", "Endpoint tidak ditemukan di proyek.")
		}
		if err != nil {
			return db.MapError(err)
		}
	}
	return nil
}

// ListResponseSchemas mengembalikan response schema proyek (filter opsional
// binding/endpoint; kosong keduanya = semua).
func (s *Service) ListResponseSchemas(ctx context.Context, projectID, bindingID, endpointID string) ([]ResponseSchema, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	query := responseSchemaSelect + ` WHERE project_id = ?`
	args := []any{projectID}
	if b := strings.TrimSpace(bindingID); b != "" {
		query += ` AND binding_id = ?`
		args = append(args, b)
	}
	if e := strings.TrimSpace(endpointID); e != "" {
		query += ` AND endpoint_id = ?`
		args = append(args, e)
	}
	query += ` ORDER BY created_at ASC, rowid ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]ResponseSchema, 0)
	for rows.Next() {
		r, err := scanResponseSchema(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// SaveResponseSchema membuat (ID kosong) atau mengubah response schema.
func (s *Service) SaveResponseSchema(ctx context.Context, projectID string, input ResponseSchemaInput) (ResponseSchema, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return ResponseSchema{}, err
	}
	in, err := normalizeResponseSchemaInput(input)
	if err != nil {
		return ResponseSchema{}, err
	}
	var saved ResponseSchema
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := validateResponseSchemaTargets(ctx, tx, projectID, in); err != nil {
			return err
		}
		if in.ID == "" {
			id := db.NewID()
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO response_schemas(id, project_id, endpoint_id, binding_id, name, schema_json,
					created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				id, projectID, nullableString(in.EndpointID), nullableString(in.BindingID),
				in.Name, in.SchemaJSON, now, now); err != nil {
				return db.MapError(err)
			}
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "backend.response_schema.create",
				EntityType: "response_schema",
				EntityID:   id,
				Details: map[string]any{
					"bindingId": in.BindingID, "endpointId": in.EndpointID, "name": in.Name,
				},
			}); err != nil {
				return err
			}
			saved = ResponseSchema{
				ID: id, ProjectID: projectID, EndpointID: in.EndpointID, BindingID: in.BindingID,
				Name: in.Name, SchemaJSON: in.SchemaJSON, CreatedAt: now, UpdatedAt: now,
			}
			return nil
		}
		cur, err := scanResponseSchema(tx.QueryRowContext(ctx,
			responseSchemaSelect+` WHERE id = ? AND project_id = ?`, in.ID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Response schema")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE response_schemas SET endpoint_id = ?, binding_id = ?, name = ?, schema_json = ?,
				updated_at = ?
			WHERE id = ? AND project_id = ?`,
			nullableString(in.EndpointID), nullableString(in.BindingID), in.Name, in.SchemaJSON,
			now, in.ID, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.response_schema.update",
			EntityType: "response_schema",
			EntityID:   in.ID,
			Details: map[string]any{
				"bindingId": in.BindingID, "endpointId": in.EndpointID, "name": in.Name,
			},
		}); err != nil {
			return err
		}
		saved = cur
		saved.EndpointID = in.EndpointID
		saved.BindingID = in.BindingID
		saved.Name = in.Name
		saved.SchemaJSON = in.SchemaJSON
		saved.UpdatedAt = now
		return nil
	})
	if err != nil {
		return ResponseSchema{}, err
	}
	return saved, nil
}

// DeleteResponseSchema menghapus satu response schema.
func (s *Service) DeleteResponseSchema(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanResponseSchema(tx.QueryRowContext(ctx,
			responseSchemaSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Response schema")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM response_schemas WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.response_schema.delete",
			EntityType: "response_schema",
			EntityID:   id,
			Details:    map[string]any{"bindingId": cur.BindingID, "name": cur.Name},
		})
	})
}
