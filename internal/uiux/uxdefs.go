package uiux

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

type nodeRef struct {
	id        string
	projectID string
	nodeKey   string
}

func getNodeRef(ctx context.Context, q rowQuerier, projectID, nodeID string) (nodeRef, error) {
	var n nodeRef
	err := q.QueryRowContext(ctx,
		`SELECT id, project_id, node_key FROM ui_nodes WHERE id = ? AND project_id = ?`,
		nodeID, projectID).Scan(&n.id, &n.projectID, &n.nodeKey)
	if errors.Is(err, sql.ErrNoRows) {
		return nodeRef{}, errNotFound("Node")
	}
	if err != nil {
		return nodeRef{}, db.MapError(err)
	}
	return n, nil
}

func normalizeStateInput(input StateInput) (StateInput, error) {
	state := strings.ToLower(strings.TrimSpace(input.State))
	if !validStates[state] {
		return StateInput{}, errInvalidField("state",
			"State tidak valid (default|hover|focus|active|disabled|loading|empty|success|error).")
	}
	spec, err := normalizeJSONObject(input.SpecJSON, "specJson", maxSpecLen)
	if err != nil {
		return StateInput{}, err
	}
	return StateInput{State: state, SpecJSON: spec}, nil
}

func normalizeInteractionInput(input InteractionInput) (InteractionInput, error) {
	event := strings.ToLower(strings.TrimSpace(input.Event))
	if event == "" {
		return InteractionInput{}, errInvalidField("event", "Event wajib diisi.")
	}
	if len(event) > maxEventLen || !eventRe.MatchString(event) {
		return InteractionInput{}, errInvalidField("event", "Event tidak valid (contoh: click, submit, change, load).")
	}
	effect := strings.ToLower(strings.TrimSpace(input.EffectType))
	if effect == "" {
		return InteractionInput{}, errInvalidField("effectType", "Effect type wajib diisi.")
	}
	if len(effect) > maxEffectTypeLen || !effectRe.MatchString(effect) {
		return InteractionInput{}, errInvalidField("effectType", "Effect type tidak valid (contoh: navigate, api_call, show_modal, validate).")
	}
	target, err := trimField(input.Target, "target", maxInteractionTargetLen)
	if err != nil {
		return InteractionInput{}, err
	}
	spec, err := normalizeJSONObject(input.SpecJSON, "specJson", maxSpecLen)
	if err != nil {
		return InteractionInput{}, err
	}
	return InteractionInput{Event: event, EffectType: effect, Target: target, SpecJSON: spec}, nil
}

const stateSelect = `
	SELECT id, project_id, node_id, state, spec_json, created_at, updated_at
	FROM ui_states`

func scanState(row scanner) (NodeState, error) {
	var st NodeState
	err := row.Scan(&st.ID, &st.ProjectID, &st.NodeID, &st.State, &st.SpecJSON, &st.CreatedAt, &st.UpdatedAt)
	return st, err
}

// ListStates mengembalikan state sebuah node (urut waktu dibuat).
func (s *Service) ListStates(ctx context.Context, projectID, nodeID string) ([]NodeState, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if _, err := getNodeRef(ctx, s.db, projectID, nodeID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, stateSelect+`
		WHERE project_id = ? AND node_id = ? ORDER BY created_at ASC, rowid ASC`, projectID, nodeID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]NodeState, 0)
	for rows.Next() {
		st, err := scanState(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, st)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateState menambah definisi state untuk sebuah node (state unik per node).
func (s *Service) CreateState(ctx context.Context, projectID, nodeID string, input StateInput) (NodeState, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return NodeState{}, err
	}
	in, err := normalizeStateInput(input)
	if err != nil {
		return NodeState{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	var created NodeState
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		node, err := getNodeRef(ctx, tx, projectID, nodeID)
		if err != nil {
			return err
		}
		var one int
		qerr := tx.QueryRowContext(ctx,
			`SELECT 1 FROM ui_states WHERE node_id = ? AND state = ?`, nodeID, in.State).Scan(&one)
		if qerr == nil {
			return apperr.New(apperr.CodeDBConflict, "State sudah didefinisikan untuk node ini.").WithDetail("field", "state")
		}
		if !errors.Is(qerr, sql.ErrNoRows) {
			return db.MapError(qerr)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ui_states(id, project_id, node_id, state, spec_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, nodeID, in.State, in.SpecJSON, now, now); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.state.create",
			EntityType: "ui_state",
			EntityID:   id,
			Details:    map[string]any{"nodeKey": node.nodeKey, "state": in.State},
		}); err != nil {
			return err
		}
		created = NodeState{
			ID: id, ProjectID: projectID, NodeID: nodeID, State: in.State,
			SpecJSON: in.SpecJSON, CreatedAt: now, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return NodeState{}, err
	}
	return created, nil
}

// UpdateState mengubah state/spec sebuah baris state node.
func (s *Service) UpdateState(ctx context.Context, projectID, nodeID, id string, input StateInput) (NodeState, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return NodeState{}, err
	}
	in, err := normalizeStateInput(input)
	if err != nil {
		return NodeState{}, err
	}
	var updated NodeState
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		node, err := getNodeRef(ctx, tx, projectID, nodeID)
		if err != nil {
			return err
		}
		cur, err := scanState(tx.QueryRowContext(ctx,
			stateSelect+` WHERE id = ? AND node_id = ? AND project_id = ?`, id, nodeID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("State")
		}
		if err != nil {
			return db.MapError(err)
		}
		var one int
		qerr := tx.QueryRowContext(ctx,
			`SELECT 1 FROM ui_states WHERE node_id = ? AND state = ? AND id <> ?`, nodeID, in.State, id).Scan(&one)
		if qerr == nil {
			return apperr.New(apperr.CodeDBConflict, "State sudah didefinisikan untuk node ini.").WithDetail("field", "state")
		}
		if !errors.Is(qerr, sql.ErrNoRows) {
			return db.MapError(qerr)
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE ui_states SET state = ?, spec_json = ?, updated_at = ?
			WHERE id = ? AND node_id = ? AND project_id = ?`,
			in.State, in.SpecJSON, now, id, nodeID, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.state.update",
			EntityType: "ui_state",
			EntityID:   id,
			Details:    map[string]any{"nodeKey": node.nodeKey, "state": in.State, "previousState": cur.State},
		}); err != nil {
			return err
		}
		updated = cur
		updated.State = in.State
		updated.SpecJSON = in.SpecJSON
		updated.UpdatedAt = now
		return nil
	})
	if err != nil {
		return NodeState{}, err
	}
	return updated, nil
}

// DeleteState menghapus satu baris state node.
func (s *Service) DeleteState(ctx context.Context, projectID, nodeID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		node, err := getNodeRef(ctx, tx, projectID, nodeID)
		if err != nil {
			return err
		}
		cur, err := scanState(tx.QueryRowContext(ctx,
			stateSelect+` WHERE id = ? AND node_id = ? AND project_id = ?`, id, nodeID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("State")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM ui_states WHERE id = ? AND node_id = ? AND project_id = ?`, id, nodeID, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.state.delete",
			EntityType: "ui_state",
			EntityID:   id,
			Details:    map[string]any{"nodeKey": node.nodeKey, "state": cur.State},
		})
	})
}

const interactionSelect = `
	SELECT id, project_id, node_id, event, effect_type, target, spec_json, created_at, updated_at
	FROM ui_interactions`

func scanInteraction(row scanner) (Interaction, error) {
	var ix Interaction
	err := row.Scan(&ix.ID, &ix.ProjectID, &ix.NodeID, &ix.Event, &ix.EffectType, &ix.Target,
		&ix.SpecJSON, &ix.CreatedAt, &ix.UpdatedAt)
	return ix, err
}

// ListInteractions mengembalikan interaksi sebuah node (urut waktu dibuat).
func (s *Service) ListInteractions(ctx context.Context, projectID, nodeID string) ([]Interaction, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if _, err := getNodeRef(ctx, s.db, projectID, nodeID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, interactionSelect+`
		WHERE project_id = ? AND node_id = ? ORDER BY created_at ASC, rowid ASC`, projectID, nodeID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Interaction, 0)
	for rows.Next() {
		ix, err := scanInteraction(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, ix)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateInteraction menambah definisi interaksi node.
func (s *Service) CreateInteraction(ctx context.Context, projectID, nodeID string, input InteractionInput) (Interaction, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Interaction{}, err
	}
	in, err := normalizeInteractionInput(input)
	if err != nil {
		return Interaction{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	var created Interaction
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		node, err := getNodeRef(ctx, tx, projectID, nodeID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ui_interactions(id, project_id, node_id, event, effect_type, target, spec_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, nodeID, in.Event, in.EffectType, in.Target, in.SpecJSON, now, now); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.interaction.create",
			EntityType: "ui_interaction",
			EntityID:   id,
			Details:    map[string]any{"nodeKey": node.nodeKey, "event": in.Event, "effectType": in.EffectType},
		}); err != nil {
			return err
		}
		created = Interaction{
			ID: id, ProjectID: projectID, NodeID: nodeID, Event: in.Event,
			EffectType: in.EffectType, Target: in.Target, SpecJSON: in.SpecJSON,
			CreatedAt: now, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return Interaction{}, err
	}
	return created, nil
}

// UpdateInteraction mengubah satu baris interaksi node.
func (s *Service) UpdateInteraction(ctx context.Context, projectID, nodeID, id string, input InteractionInput) (Interaction, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Interaction{}, err
	}
	in, err := normalizeInteractionInput(input)
	if err != nil {
		return Interaction{}, err
	}
	var updated Interaction
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		node, err := getNodeRef(ctx, tx, projectID, nodeID)
		if err != nil {
			return err
		}
		cur, err := scanInteraction(tx.QueryRowContext(ctx,
			interactionSelect+` WHERE id = ? AND node_id = ? AND project_id = ?`, id, nodeID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Interaksi")
		}
		if err != nil {
			return db.MapError(err)
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE ui_interactions SET event = ?, effect_type = ?, target = ?, spec_json = ?, updated_at = ?
			WHERE id = ? AND node_id = ? AND project_id = ?`,
			in.Event, in.EffectType, in.Target, in.SpecJSON, now, id, nodeID, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.interaction.update",
			EntityType: "ui_interaction",
			EntityID:   id,
			Details:    map[string]any{"nodeKey": node.nodeKey, "event": in.Event, "effectType": in.EffectType},
		}); err != nil {
			return err
		}
		updated = cur
		updated.Event = in.Event
		updated.EffectType = in.EffectType
		updated.Target = in.Target
		updated.SpecJSON = in.SpecJSON
		updated.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Interaction{}, err
	}
	return updated, nil
}

// DeleteInteraction menghapus satu baris interaksi node.
func (s *Service) DeleteInteraction(ctx context.Context, projectID, nodeID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		node, err := getNodeRef(ctx, tx, projectID, nodeID)
		if err != nil {
			return err
		}
		cur, err := scanInteraction(tx.QueryRowContext(ctx,
			interactionSelect+` WHERE id = ? AND node_id = ? AND project_id = ?`, id, nodeID, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Interaksi")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM ui_interactions WHERE id = ? AND node_id = ? AND project_id = ?`, id, nodeID, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.interaction.delete",
			EntityType: "ui_interaction",
			EntityID:   id,
			Details:    map[string]any{"nodeKey": node.nodeKey, "event": cur.Event, "effectType": cur.EffectType},
		})
	})
}

// ListNodeRelations mengembalikan relasi node (parent_child, triggers, dst.)
// dilihat dari sisi node tersebut, terfilter proyek pemilik node.
func (s *Service) ListNodeRelations(ctx context.Context, nodeID string) ([]NodeRelation, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return nil, errInvalidField("nodeId", "Node ID wajib diisi.")
	}
	var projectID string
	err := s.db.QueryRowContext(ctx, `
		SELECT n.project_id FROM ui_nodes n JOIN projects p ON p.id = n.project_id
		WHERE n.id = ? AND p.deleted_at IS NULL`, nodeID).Scan(&projectID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound("Node")
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.relation, r.from_node_id, fn.node_key, r.to_node_id, tn.node_key,
		       CASE WHEN r.from_node_id = ? THEN 'out' ELSE 'in' END
		FROM ui_node_relationships r
		JOIN ui_nodes fn ON fn.id = r.from_node_id
		JOIN ui_nodes tn ON tn.id = r.to_node_id
		WHERE r.project_id = ? AND (r.from_node_id = ? OR r.to_node_id = ?)
		ORDER BY r.relation ASC, r.created_at ASC, r.rowid ASC`, nodeID, projectID, nodeID, nodeID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]NodeRelation, 0)
	for rows.Next() {
		var rel NodeRelation
		if err := rows.Scan(&rel.ID, &rel.Relation, &rel.FromNodeID, &rel.FromNodeKey,
			&rel.ToNodeID, &rel.ToNodeKey, &rel.Direction); err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, rel)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}
