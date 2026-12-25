package design

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// ComponentSpec adalah metadata komponen untuk Inspector (spec_json).
type ComponentSpec struct {
	Dimensions    string   `json:"dimensions"`
	States        []string `json:"states"`
	Events        []string `json:"events"`
	Accessibility string   `json:"accessibility"`
}

// Component adalah komponen design system proyek (tabel design_components).
// ComponentKey stabil (ditetapkan backend, tidak berubah saat edit).
type Component struct {
	ID              string        `json:"id"`
	ProjectID       string        `json:"projectId"`
	ComponentKey    string        `json:"componentKey"`
	Name            string        `json:"name"`
	Category        string        `json:"category"`
	Description     string        `json:"description"`
	HTMLTemplate    string        `json:"htmlTemplate"`
	CSS             string        `json:"css"`
	TailwindClasses string        `json:"tailwindClasses"`
	Spec            ComponentSpec `json:"spec"`
	Version         int           `json:"version"`
	CreatedAt       string        `json:"createdAt"`
	UpdatedAt       string        `json:"updatedAt"`
}

// ComponentInput adalah input pembuatan komponen. Variant opsional; bila
// kosong diturunkan dari Name. ComponentKey selalu ditetapkan backend.
type ComponentInput struct {
	Name            string        `json:"name"`
	Category        string        `json:"category"`
	Variant         string        `json:"variant"`
	Description     string        `json:"description"`
	HTMLTemplate    string        `json:"htmlTemplate"`
	CSS             string        `json:"css"`
	TailwindClasses string        `json:"tailwindClasses"`
	Spec            ComponentSpec `json:"spec"`
	Note            string        `json:"note"`
}

// ComponentUpdateInput adalah input perubahan komponen (key & variant tetap).
type ComponentUpdateInput struct {
	Name            string        `json:"name"`
	Category        string        `json:"category"`
	Description     string        `json:"description"`
	HTMLTemplate    string        `json:"htmlTemplate"`
	CSS             string        `json:"css"`
	TailwindClasses string        `json:"tailwindClasses"`
	Spec            ComponentSpec `json:"spec"`
	Note            string        `json:"note"`
}

// ComponentSnapshot adalah isi component_versions.snapshot_json.
type ComponentSnapshot struct {
	ComponentKey    string        `json:"componentKey"`
	Name            string        `json:"name"`
	Category        string        `json:"category"`
	Description     string        `json:"description"`
	HTMLTemplate    string        `json:"htmlTemplate"`
	CSS             string        `json:"css"`
	TailwindClasses string        `json:"tailwindClasses"`
	Spec            ComponentSpec `json:"spec"`
}

// ComponentVersion adalah satu baris riwayat versi komponen.
type ComponentVersion struct {
	ID          string            `json:"id"`
	ComponentID string            `json:"componentId"`
	Version     int               `json:"version"`
	Note        string            `json:"note"`
	Author      string            `json:"author"`
	CreatedAt   string            `json:"createdAt"`
	Snapshot    ComponentSnapshot `json:"snapshot"`
}

var componentKeyRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+){1,6}$`)

func normalizeComponentCategory(category string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(category))
	if !componentCategories[c] {
		return "", errInvalidField("category", "Kategori komponen tidak valid.")
	}
	return c, nil
}

func normalizeSpecList(field string, input []string, maxItems, maxItemLen int) ([]string, error) {
	out := make([]string, 0, len(input))
	seen := map[string]bool{}
	for _, raw := range input {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		if len([]rune(v)) > maxItemLen {
			return nil, errInvalidField(field, "Item terlalu panjang.")
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) > maxItems {
		return nil, errInvalidField(field, "Terlalu banyak item.")
	}
	return out, nil
}

func normalizeSpec(spec ComponentSpec) (ComponentSpec, error) {
	var out ComponentSpec
	var err error
	if out.Dimensions, err = trimField(spec.Dimensions, "spec.dimensions", maxSpecDimensionLen); err != nil {
		return ComponentSpec{}, err
	}
	if out.States, err = normalizeSpecList("spec.states", spec.States, maxSpecListItems, maxSpecItemLen); err != nil {
		return ComponentSpec{}, err
	}
	if out.Events, err = normalizeSpecList("spec.events", spec.Events, maxSpecListItems, maxSpecItemLen); err != nil {
		return ComponentSpec{}, err
	}
	if out.Accessibility, err = trimField(spec.Accessibility, "spec.accessibility", maxSpecAccessLen); err != nil {
		return ComponentSpec{}, err
	}
	return out, nil
}

type normalizedComponent struct {
	name            string
	category        string
	description     string
	htmlTemplate    string
	css             string
	tailwindClasses string
	spec            ComponentSpec
	note            string
}

func normalizeComponentFields(name, category, description, htmlTemplate, css, tailwind string, spec ComponentSpec, note string) (normalizedComponent, error) {
	var out normalizedComponent
	var err error
	if out.category, err = normalizeComponentCategory(category); err != nil {
		return normalizedComponent{}, err
	}
	if out.name, err = requireField(name, "name", maxComponentNameLen); err != nil {
		return normalizedComponent{}, err
	}
	if out.description, err = trimField(description, "description", maxComponentDescLen); err != nil {
		return normalizedComponent{}, err
	}
	if out.htmlTemplate, err = requireField(htmlTemplate, "htmlTemplate", maxTemplateLen); err != nil {
		return normalizedComponent{}, err
	}
	if out.css, err = trimField(css, "css", maxCSSTextLen); err != nil {
		return normalizedComponent{}, err
	}
	if out.tailwindClasses, err = trimField(tailwind, "tailwindClasses", maxTailwindLen); err != nil {
		return normalizedComponent{}, err
	}
	if out.spec, err = normalizeSpec(spec); err != nil {
		return normalizedComponent{}, err
	}
	if out.note, err = trimField(note, "note", maxVersionNoteLen); err != nil {
		return normalizedComponent{}, err
	}
	return out, nil
}

// slugVariant mengubah variant/nama menjadi 1–4 segmen [a-z0-9-] agar
// component_key tetap memenuhi pola §6 (maks 7 segmen).
func slugVariant(input, fallback string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(input)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	parts := strings.Split(out, "-")
	if len(parts) > 4 {
		parts = parts[:4]
	}
	out = strings.Join(parts, "-")
	if len(out) > maxVariantLen {
		out = strings.Trim(out[:maxVariantLen], "-")
	}
	if out == "" {
		return fallback
	}
	return out
}

func componentVariant(input ComponentInput) string {
	variant := strings.TrimSpace(input.Variant)
	if variant == "" {
		variant = input.Name
	}
	return slugVariant(variant, "default")
}

const componentSelect = `
	SELECT id, project_id, component_key, name, category, description, html_template,
	       css, tailwind_classes, spec_json, version, created_at, updated_at
	FROM design_components`

func unmarshalSpec(raw string) ComponentSpec {
	spec := ComponentSpec{States: []string{}, Events: []string{}}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &spec)
	}
	if spec.States == nil {
		spec.States = []string{}
	}
	if spec.Events == nil {
		spec.Events = []string{}
	}
	return spec
}

func scanComponent(row scanner) (Component, error) {
	var c Component
	var specJSON string
	err := row.Scan(&c.ID, &c.ProjectID, &c.ComponentKey, &c.Name, &c.Category, &c.Description,
		&c.HTMLTemplate, &c.CSS, &c.TailwindClasses, &specJSON, &c.Version, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return Component{}, err
	}
	c.Spec = unmarshalSpec(specJSON)
	return c, nil
}

func snapshotOf(c Component) ComponentSnapshot {
	return ComponentSnapshot{
		ComponentKey: c.ComponentKey, Name: c.Name, Category: c.Category,
		Description: c.Description, HTMLTemplate: c.HTMLTemplate, CSS: c.CSS,
		TailwindClasses: c.TailwindClasses, Spec: c.Spec,
	}
}

func marshalSpec(spec ComponentSpec) string {
	raw, err := json.Marshal(spec)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func insertComponentVersion(ctx context.Context, tx *sql.Tx, projectID, componentID string, version int, snapshot ComponentSnapshot, note, now string) error {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "snapshot komponen gagal disusun", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO component_versions(id, project_id, component_id, version, snapshot_json, note, author, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		db.NewID(), projectID, componentID, version, string(raw), note, "user", now)
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

func nextComponentKey(ctx context.Context, q interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, projectID, category, variant string) (string, error) {
	prefix := fmt.Sprintf("ds-%s-%s-", category, variant)
	rows, err := q.QueryContext(ctx,
		`SELECT component_key FROM design_components WHERE project_id = ? AND component_key LIKE ?`,
		projectID, prefix+"%")
	if err != nil {
		return "", db.MapError(err)
	}
	maxNum := 0
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			_ = rows.Close()
			return "", db.MapError(err)
		}
		suffix := strings.TrimPrefix(key, prefix)
		if n, err := strconv.Atoi(suffix); err == nil && n > maxNum {
			maxNum = n
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return "", db.MapError(err)
	}
	_ = rows.Close()
	key := fmt.Sprintf("%s%03d", prefix, maxNum+1)
	if len(key) > 64 || !componentKeyRe.MatchString(key) {
		return "", apperr.Wrap(apperr.CodeAppInternal, "component_key tidak memenuhi format §6", nil)
	}
	return key, nil
}

// ListComponents mengembalikan komponen proyek urut kategori lalu component_key.
func (s *Service) ListComponents(ctx context.Context, projectID string) ([]Component, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		componentSelect+` WHERE project_id = ? ORDER BY category ASC, component_key ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Component, 0)
	for rows.Next() {
		c, err := scanComponent(rows)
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

// CreateComponent membuat komponen proyek baru (version 1 + snapshot versi 1).
func (s *Service) CreateComponent(ctx context.Context, projectID string, input ComponentInput) (Component, error) {
	return s.createComponent(ctx, projectID, input, "design.component.create", "")
}

func (s *Service) createComponent(ctx context.Context, projectID string, input ComponentInput, auditAction, builtinKey string) (Component, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Component{}, err
	}
	in, err := normalizeComponentFields(input.Name, input.Category, input.Description,
		input.HTMLTemplate, input.CSS, input.TailwindClasses, input.Spec, input.Note)
	if err != nil {
		return Component{}, err
	}
	variant := componentVariant(input)

	id := db.NewID()
	now := db.NowUTC()
	var created Component
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		key, err := nextComponentKey(ctx, tx, projectID, in.category, variant)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO design_components(id, project_id, component_key, name, category, description,
				html_template, css, tailwind_classes, spec_json, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, key, in.name, in.category, in.description,
			in.htmlTemplate, in.css, in.tailwindClasses, marshalSpec(in.spec), now, now); err != nil {
			return db.MapError(err)
		}
		created = Component{
			ID: id, ProjectID: projectID, ComponentKey: key, Name: in.name, Category: in.category,
			Description: in.description, HTMLTemplate: in.htmlTemplate, CSS: in.css,
			TailwindClasses: in.tailwindClasses, Spec: in.spec, Version: 1,
			CreatedAt: now, UpdatedAt: now,
		}
		if err := insertComponentVersion(ctx, tx, projectID, id, 1, snapshotOf(created), in.note, now); err != nil {
			return err
		}
		details := map[string]any{"componentKey": key, "name": in.name, "category": in.category}
		if builtinKey != "" {
			details["builtinKey"] = builtinKey
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     auditAction,
			EntityType: "design_component",
			EntityID:   id,
			Details:    details,
		})
	})
	if err != nil {
		return Component{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignComponent, id)
	return created, nil
}

func specEqual(a, b ComponentSpec) bool {
	return a.Dimensions == b.Dimensions && a.Accessibility == b.Accessibility &&
		slices.Equal(a.States, b.States) && slices.Equal(a.Events, b.Events)
}

// UpdateComponent mengubah komponen non-identik menjadi versi baru; component_key
// stabil. Update tanpa perubahan konten tidak membuat versi/audit baru.
func (s *Service) UpdateComponent(ctx context.Context, projectID, id string, input ComponentUpdateInput) (Component, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Component{}, err
	}
	in, err := normalizeComponentFields(input.Name, input.Category, input.Description,
		input.HTMLTemplate, input.CSS, input.TailwindClasses, input.Spec, input.Note)
	if err != nil {
		return Component{}, err
	}

	var result Component
	changed := false
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanComponent(tx.QueryRowContext(ctx,
			componentSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Komponen")
		}
		if err != nil {
			return db.MapError(err)
		}
		contentChanged := cur.Name != in.name || cur.Category != in.category ||
			cur.Description != in.description || cur.HTMLTemplate != in.htmlTemplate ||
			cur.CSS != in.css || cur.TailwindClasses != in.tailwindClasses || !specEqual(cur.Spec, in.spec)
		if !contentChanged {
			result = cur
			return nil
		}
		changed = true
		now := db.NowUTC()
		newVersion := cur.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE design_components SET name = ?, category = ?, description = ?, html_template = ?,
				css = ?, tailwind_classes = ?, spec_json = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.name, in.category, in.description, in.htmlTemplate, in.css, in.tailwindClasses,
			marshalSpec(in.spec), newVersion, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		result = cur
		result.Name = in.name
		result.Category = in.category
		result.Description = in.description
		result.HTMLTemplate = in.htmlTemplate
		result.CSS = in.css
		result.TailwindClasses = in.tailwindClasses
		result.Spec = in.spec
		result.Version = newVersion
		result.UpdatedAt = now
		if err := insertComponentVersion(ctx, tx, projectID, id, newVersion, snapshotOf(result), in.note, now); err != nil {
			return err
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "design.component.update",
			EntityType: "design_component",
			EntityID:   id,
			Details:    map[string]any{"componentKey": cur.ComponentKey, "version": newVersion},
		})
	})
	if err != nil {
		return Component{}, err
	}
	if changed {
		s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignComponent, id)
	}
	return result, nil
}

// DeleteComponent menghapus komponen proyek beserta riwayat versinya.
func (s *Service) DeleteComponent(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanComponent(tx.QueryRowContext(ctx,
			componentSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Komponen")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM design_components WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "design.component.delete",
			EntityType: "design_component",
			EntityID:   id,
			Details:    map[string]any{"componentKey": cur.ComponentKey, "name": cur.Name},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignComponent, id)
	return nil
}

// ListComponentVersions mengembalikan riwayat versi komponen (terbaru dulu)
// beserta snapshot lengkap untuk ditampilkan/dipulihkan.
func (s *Service) ListComponentVersions(ctx context.Context, projectID, componentID string) ([]ComponentVersion, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM design_components WHERE id = ? AND project_id = ?`, componentID, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound("Komponen")
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, component_id, version, note, author, created_at, snapshot_json
		FROM component_versions WHERE project_id = ? AND component_id = ?
		ORDER BY version DESC`, projectID, componentID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]ComponentVersion, 0)
	for rows.Next() {
		var v ComponentVersion
		var snapshotJSON string
		if err := rows.Scan(&v.ID, &v.ComponentID, &v.Version, &v.Note, &v.Author, &v.CreatedAt, &snapshotJSON); err != nil {
			return nil, db.MapError(err)
		}
		v.Snapshot = ComponentSnapshot{Spec: ComponentSpec{States: []string{}, Events: []string{}}}
		_ = json.Unmarshal([]byte(snapshotJSON), &v.Snapshot)
		if v.Snapshot.Spec.States == nil {
			v.Snapshot.Spec.States = []string{}
		}
		if v.Snapshot.Spec.Events == nil {
			v.Snapshot.Spec.Events = []string{}
		}
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// RestoreComponentVersion membuat versi baru dari snapshot versi lama.
func (s *Service) RestoreComponentVersion(ctx context.Context, projectID, componentID string, version int) (Component, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Component{}, err
	}
	if version < 1 {
		return Component{}, errInvalidField("version", "Versi tidak valid.")
	}

	var result Component
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanComponent(tx.QueryRowContext(ctx,
			componentSelect+` WHERE id = ? AND project_id = ?`, componentID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Komponen")
		}
		if err != nil {
			return db.MapError(err)
		}
		var snapshotJSON string
		err = tx.QueryRowContext(ctx, `
			SELECT snapshot_json FROM component_versions
			WHERE project_id = ? AND component_id = ? AND version = ?`,
			projectID, componentID, version).Scan(&snapshotJSON)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Versi komponen")
		}
		if err != nil {
			return db.MapError(err)
		}
		var snap ComponentSnapshot
		if err := json.Unmarshal([]byte(snapshotJSON), &snap); err != nil {
			return apperr.Wrap(apperr.CodeDBError, "snapshot versi komponen tidak valid", err)
		}
		in, err := normalizeComponentFields(snap.Name, snap.Category, snap.Description,
			snap.HTMLTemplate, snap.CSS, snap.TailwindClasses, snap.Spec, "")
		if err != nil {
			return apperr.Wrap(apperr.CodeDBError, "snapshot versi komponen tidak valid", err)
		}
		now := db.NowUTC()
		newVersion := cur.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE design_components SET name = ?, category = ?, description = ?, html_template = ?,
				css = ?, tailwind_classes = ?, spec_json = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.name, in.category, in.description, in.htmlTemplate, in.css, in.tailwindClasses,
			marshalSpec(in.spec), newVersion, now, componentID, projectID); err != nil {
			return db.MapError(err)
		}
		result = cur
		result.Name = in.name
		result.Category = in.category
		result.Description = in.description
		result.HTMLTemplate = in.htmlTemplate
		result.CSS = in.css
		result.TailwindClasses = in.tailwindClasses
		result.Spec = in.spec
		result.Version = newVersion
		result.UpdatedAt = now
		note := fmt.Sprintf("Dipulihkan dari versi %d", version)
		if err := insertComponentVersion(ctx, tx, projectID, componentID, newVersion, snapshotOf(result), note, now); err != nil {
			return err
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "design.component.restore",
			EntityType: "design_component",
			EntityID:   componentID,
			Details:    map[string]any{"componentKey": cur.ComponentKey, "fromVersion": version, "version": newVersion},
		})
	})
	if err != nil {
		return Component{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignComponent, componentID)
	return result, nil
}

// CloneBuiltin menyalin komponen bawaan menjadi komponen proyek baru yang
// dapat diedit (key baru ds-<type>-<variant>-<nnn>).
func (s *Service) CloneBuiltin(ctx context.Context, projectID, builtinKey string) (Component, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Component{}, err
	}
	key := strings.TrimSpace(builtinKey)
	defs := builtinDefs()
	var def *builtinDef
	for i := range defs {
		if defs[i].Key == key {
			def = &defs[i]
			break
		}
	}
	if def == nil {
		return Component{}, errNotFound("Komponen bawaan")
	}
	return s.createComponent(ctx, projectID, ComponentInput{
		Name:            def.Name,
		Category:        def.Category,
		Variant:         def.Variant,
		Description:     def.Description,
		HTMLTemplate:    def.html,
		CSS:             def.css,
		TailwindClasses: def.TailwindClasses,
		Spec:            def.Spec,
		Note:            "Disalin dari komponen bawaan " + def.Key,
	}, "design.component.clone", def.Key)
}

// ValidateComponentUpdateInput memeriksa input update komponen tanpa menulis
// ke DB (dipakai fitur AI untuk memeriksa seluruh patch sebelum menerapkan).
func ValidateComponentUpdateInput(input ComponentUpdateInput) error {
	_, err := normalizeComponentFields(input.Name, input.Category, input.Description,
		input.HTMLTemplate, input.CSS, input.TailwindClasses, input.Spec, input.Note)
	return err
}
