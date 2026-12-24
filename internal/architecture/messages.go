package architecture

import (
	"context"
	"encoding/json"
	"strings"

	"myflow/internal/db"
)

// Message adalah satu pesan riwayat diskusi arsitektur (tabel architecture_chats).
type Message struct {
	ID        string         `json:"id"`
	ProjectID string         `json:"projectId"`
	SessionID string         `json:"sessionId"`
	Role      string         `json:"role"`
	Content   string         `json:"content"`
	Meta      map[string]any `json:"meta"`
	CreatedAt string         `json:"createdAt"`
}

var messageRoles = map[string]bool{"user": true, "assistant": true, "system": true}

// AppendMessage menyimpan satu pesan diskusi. Tanpa AI (sesi_12–14) UI hanya
// mengirim role "user"; role assistant/system disiapkan untuk balasan AI nanti.
func (s *Service) AppendMessage(ctx context.Context, projectID, role, content string, meta map[string]any) (Message, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Message{}, err
	}
	role = strings.ToLower(strings.TrimSpace(role))
	if !messageRoles[role] {
		return Message{}, errInvalidField("role", "Role pesan tidak valid.")
	}
	content, err := requireField(content, "content", maxMessageLen)
	if err != nil {
		return Message{}, err
	}
	if meta == nil {
		meta = map[string]any{}
	}
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		return Message{}, errInvalidField("meta", "Metadata pesan tidak valid.")
	}
	if len(rawMeta) > maxMessageMetaBytes {
		return Message{}, errInvalidField("meta", "Metadata pesan terlalu besar.")
	}

	id := db.NewID()
	now := db.NowUTC()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO architecture_chats(id, project_id, session_id, role, content, meta_json, created_at)
		VALUES (?, ?, '', ?, ?, ?, ?)`,
		id, projectID, role, content, string(rawMeta), now); err != nil {
		return Message{}, db.MapError(err)
	}
	return Message{
		ID: id, ProjectID: projectID, SessionID: "", Role: role,
		Content: content, Meta: meta, CreatedAt: now,
	}, nil
}

// ListMessages mengembalikan riwayat pesan proyek, terlama dulu. sessionID
// kosong berarti semua pesan proyek; non-kosong memfilter sesi tertentu.
func (s *Service) ListMessages(ctx context.Context, projectID, sessionID string) ([]Message, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	query := `SELECT id, project_id, session_id, role, content, meta_json, created_at
		FROM architecture_chats WHERE project_id = ?`
	args := []any{projectID}
	if sid := strings.TrimSpace(sessionID); sid != "" {
		query += ` AND session_id = ?`
		args = append(args, sid)
	}
	query += ` ORDER BY created_at ASC, rowid ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Message, 0)
	for rows.Next() {
		var m Message
		var rawMeta string
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.SessionID, &m.Role, &m.Content, &rawMeta, &m.CreatedAt); err != nil {
			return nil, db.MapError(err)
		}
		m.Meta = map[string]any{}
		if strings.TrimSpace(rawMeta) != "" {
			_ = json.Unmarshal([]byte(rawMeta), &m.Meta)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}
