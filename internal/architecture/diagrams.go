package architecture

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"myflow/internal/db"
)

// Diagram adalah source diagram arsitektur (mermaid atau JSON) proyek.
type Diagram struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	Source    string `json:"source"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// DiagramInput adalah input pembuatan/perubahan diagram.
type DiagramInput struct {
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
}

func normalizeDiagramInput(input DiagramInput) (DiagramInput, error) {
	title, err := requireField(input.Title, "title", maxDiagramTitleLen)
	if err != nil {
		return DiagramInput{}, err
	}
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	if kind == "" {
		kind = "mermaid"
	}
	if kind != "mermaid" && kind != "json" {
		return DiagramInput{}, errInvalidField("kind", "Jenis diagram tidak valid.")
	}
	source, err := requireField(input.Source, "source", maxDiagramSourceLen)
	if err != nil {
		return DiagramInput{}, err
	}
	return DiagramInput{Title: title, Kind: kind, Source: source}, nil
}

const diagramSelect = `SELECT id, project_id, title, kind, source, created_at, updated_at FROM architecture_diagrams`

func scanDiagram(row scanner) (Diagram, error) {
	var d Diagram
	err := row.Scan(&d.ID, &d.ProjectID, &d.Title, &d.Kind, &d.Source, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

// ListDiagrams mengembalikan diagram proyek (terlama dulu).
func (s *Service) ListDiagrams(ctx context.Context, projectID string) ([]Diagram, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		diagramSelect+` WHERE project_id = ? ORDER BY created_at ASC, rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Diagram, 0)
	for rows.Next() {
		d, err := scanDiagram(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateDiagram menyimpan source diagram baru.
func (s *Service) CreateDiagram(ctx context.Context, projectID string, input DiagramInput) (Diagram, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Diagram{}, err
	}
	in, err := normalizeDiagramInput(input)
	if err != nil {
		return Diagram{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO architecture_diagrams(id, project_id, title, kind, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, in.Title, in.Kind, in.Source, now, now); err != nil {
		return Diagram{}, db.MapError(err)
	}
	return Diagram{ID: id, ProjectID: projectID, Title: in.Title, Kind: in.Kind, Source: in.Source, CreatedAt: now, UpdatedAt: now}, nil
}

// UpdateDiagram mengubah diagram.
func (s *Service) UpdateDiagram(ctx context.Context, projectID, id string, input DiagramInput) (Diagram, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Diagram{}, err
	}
	in, err := normalizeDiagramInput(input)
	if err != nil {
		return Diagram{}, err
	}
	var result Diagram
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanDiagram(tx.QueryRowContext(ctx,
			diagramSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Diagram")
		}
		if err != nil {
			return db.MapError(err)
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_diagrams SET title = ?, kind = ?, source = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.Title, in.Kind, in.Source, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		result = cur
		result.Title = in.Title
		result.Kind = in.Kind
		result.Source = in.Source
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Diagram{}, err
	}
	return result, nil
}

// DeleteDiagram menghapus diagram.
func (s *Service) DeleteDiagram(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM architecture_diagrams WHERE id = ? AND project_id = ?`, id, projectID)
	if err != nil {
		return db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound("Diagram")
	}
	return nil
}
