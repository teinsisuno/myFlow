package backend

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

const (
	StatusDraft  = "draft"
	StatusLocked = "locked"
)

var routeRe = regexp.MustCompile(`^/[A-Za-z0-9/_\-.{}:]*$`)

// Endpoint adalah satu endpoint API proyek (tabel api_endpoints).
type Endpoint struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	Method        string `json:"method"`
	Route         string `json:"route"`
	Summary       string `json:"summary"`
	Description   string `json:"description"`
	AuthRulesJSON string `json:"authRulesJson"`
	Status        string `json:"status"`
	Version       int    `json:"version"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// EndpointInput adalah input pembuatan/perubahan endpoint.
type EndpointInput struct {
	Method        string `json:"method"`
	Route         string `json:"route"`
	Summary       string `json:"summary"`
	Description   string `json:"description"`
	AuthRulesJSON string `json:"authRulesJson"`
	Status        string `json:"status"`
}

func normalizeStatus(raw string) (string, error) {
	status := strings.ToLower(strings.TrimSpace(raw))
	if status == "" {
		return StatusDraft, nil
	}
	if status != StatusDraft && status != StatusLocked {
		return "", errInvalidField("status", "Status harus draft atau locked.")
	}
	return status, nil
}

func normalizeEndpointInput(input EndpointInput) (EndpointInput, error) {
	var out EndpointInput
	var err error
	out.Method = strings.ToUpper(strings.TrimSpace(input.Method))
	if !validMethods[out.Method] {
		return EndpointInput{}, errInvalidField("method", "Method harus GET, POST, PUT, PATCH, atau DELETE.")
	}
	out.Route, err = requireField(input.Route, "route", maxRouteLen)
	if err != nil {
		return EndpointInput{}, err
	}
	if !routeRe.MatchString(out.Route) {
		return EndpointInput{}, errInvalidField("route",
			"Route harus diawali '/' dan hanya berisi huruf, angka, /, _, -, ., {, }, :.")
	}
	if out.Summary, err = trimField(input.Summary, "summary", maxSummaryLen); err != nil {
		return EndpointInput{}, err
	}
	if out.Description, err = trimField(input.Description, "description", maxDescriptionLen); err != nil {
		return EndpointInput{}, err
	}
	if out.AuthRulesJSON, err = normalizeJSONObject(input.AuthRulesJSON, "authRulesJson", maxRulesJSONLen); err != nil {
		return EndpointInput{}, err
	}
	if out.Status, err = normalizeStatus(input.Status); err != nil {
		return EndpointInput{}, err
	}
	if err := validateEndpointStatus(out.Status); err != nil {
		return EndpointInput{}, err
	}
	return out, nil
}

func validateEndpointStatus(status string) error {
	if status != StatusDraft && status != StatusLocked {
		return errInvalidField("status", "Status harus draft atau locked.")
	}
	return nil
}

const endpointSelect = `
	SELECT id, project_id, method, route, summary, description, auth_rules_json, status,
	       version, created_at, updated_at
	FROM api_endpoints`

func scanEndpoint(row scanner) (Endpoint, error) {
	var e Endpoint
	err := row.Scan(&e.ID, &e.ProjectID, &e.Method, &e.Route, &e.Summary, &e.Description,
		&e.AuthRulesJSON, &e.Status, &e.Version, &e.CreatedAt, &e.UpdatedAt)
	return e, err
}

func getEndpointRow(ctx context.Context, q rowQuerier, projectID, id string) (Endpoint, error) {
	e, err := scanEndpoint(q.QueryRowContext(ctx,
		endpointSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return Endpoint{}, errNotFound("Endpoint")
	}
	if err != nil {
		return Endpoint{}, db.MapError(err)
	}
	return e, nil
}

func checkEndpointUnique(ctx context.Context, q rowQuerier, projectID, method, route, excludeID string) error {
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM api_endpoints WHERE project_id = ? AND method = ? AND route = ? AND id <> ?`,
		projectID, method, route, excludeID).Scan(&one)
	if err == nil {
		return apperr.New(apperr.CodeDBConflict, "Method dan route sudah digunakan di proyek ini.").
			WithDetail("field", "route")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return db.MapError(err)
	}
	return nil
}

// ListEndpoints mengembalikan seluruh endpoint proyek urut method lalu route.
func (s *Service) ListEndpoints(ctx context.Context, projectID string) ([]Endpoint, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		endpointSelect+` WHERE project_id = ? ORDER BY method ASC, route ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Endpoint, 0)
	for rows.Next() {
		e, err := scanEndpoint(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateEndpoint membuat endpoint API baru proyek.
func (s *Service) CreateEndpoint(ctx context.Context, projectID string, input EndpointInput) (Endpoint, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Endpoint{}, err
	}
	in, err := normalizeEndpointInput(input)
	if err != nil {
		return Endpoint{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := checkEndpointUnique(ctx, tx, projectID, in.Method, in.Route, ""); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO api_endpoints(id, project_id, method, route, summary, description,
				auth_rules_json, status, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, in.Method, in.Route, in.Summary, in.Description,
			in.AuthRulesJSON, in.Status, now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.endpoint.create",
			EntityType: "api_endpoint",
			EntityID:   id,
			Details:    map[string]any{"method": in.Method, "route": in.Route, "status": in.Status},
		})
	})
	if err != nil {
		return Endpoint{}, err
	}
	return Endpoint{
		ID: id, ProjectID: projectID, Method: in.Method, Route: in.Route, Summary: in.Summary,
		Description: in.Description, AuthRulesJSON: in.AuthRulesJSON, Status: in.Status,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// UpdateEndpoint mengubah endpoint draft (method/route/summary/description/auth
// rules/status). Endpoint berstatus locked harus di-unlock eksplisit dahulu.
func (s *Service) UpdateEndpoint(ctx context.Context, projectID, id string, input EndpointInput) (Endpoint, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Endpoint{}, err
	}
	in, err := normalizeEndpointInput(input)
	if err != nil {
		return Endpoint{}, err
	}
	var updated Endpoint
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getEndpointRow(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		if cur.Status == StatusLocked {
			return errLocked("Endpoint", "terkunci")
		}
		if err := checkEndpointUnique(ctx, tx, projectID, in.Method, in.Route, id); err != nil {
			return err
		}
		now := db.NowUTC()
		newVersion := cur.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE api_endpoints SET method = ?, route = ?, summary = ?, description = ?,
				auth_rules_json = ?, status = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.Method, in.Route, in.Summary, in.Description, in.AuthRulesJSON, in.Status,
			newVersion, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.endpoint.update",
			EntityType: "api_endpoint",
			EntityID:   id,
			Details: map[string]any{
				"method": in.Method, "route": in.Route, "status": in.Status,
				"previousStatus": cur.Status, "version": newVersion,
			},
		}); err != nil {
			return err
		}
		updated = cur
		updated.Method = in.Method
		updated.Route = in.Route
		updated.Summary = in.Summary
		updated.Description = in.Description
		updated.AuthRulesJSON = in.AuthRulesJSON
		updated.Status = in.Status
		updated.Version = newVersion
		updated.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Endpoint{}, err
	}
	return updated, nil
}

// UnlockEndpoint membuka kunci endpoint secara eksplisit (locked → draft) dan
// mencatat audit. Endpoint yang sudah draft dikembalikan tanpa audit.
func (s *Service) UnlockEndpoint(ctx context.Context, projectID, id string) (Endpoint, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Endpoint{}, err
	}
	var updated Endpoint
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getEndpointRow(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		if cur.Status != StatusLocked {
			updated = cur
			return nil
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE api_endpoints SET status = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
			StatusDraft, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.endpoint.unlock",
			EntityType: "api_endpoint",
			EntityID:   id,
			Details:    map[string]any{"method": cur.Method, "route": cur.Route},
		}); err != nil {
			return err
		}
		cur.Status = StatusDraft
		cur.UpdatedAt = now
		updated = cur
		return nil
	})
	if err != nil {
		return Endpoint{}, err
	}
	return updated, nil
}

// DeleteEndpoint menghapus endpoint draft (endpoint locked harus di-unlock
// dahulu). Binding yang menunjuk endpoint ini kehilangan endpoint_id (SET NULL).
func (s *Service) DeleteEndpoint(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getEndpointRow(ctx, tx, projectID, id)
		if err != nil {
			return err
		}
		if cur.Status == StatusLocked {
			return errLocked("Endpoint", "terkunci")
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM api_endpoints WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.endpoint.delete",
			EntityType: "api_endpoint",
			EntityID:   id,
			Details:    map[string]any{"method": cur.Method, "route": cur.Route},
		})
	})
}
