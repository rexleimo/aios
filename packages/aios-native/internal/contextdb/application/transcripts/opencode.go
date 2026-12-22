package transcripts

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const openCodeBatchLimit = 500

func openReadOnlyDB(ctx context.Context, path string) (*sql.DB, error) {
	dsn := "file:" + filepath.ToSlash(path) + "?mode=ro"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA busy_timeout = 3000"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func tableColumns(ctx context.Context, db *sql.DB, table string) map[string]bool {
	columns := map[string]bool{}
	rows, err := db.QueryContext(ctx, "PRAGMA table_info("+table+")")
	if err != nil {
		return columns
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notNull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &pk); err != nil {
			return map[string]bool{}
		}
		columns[strings.ToLower(name)] = true
	}
	return columns
}

func openCodeWorkspaceCondition(ctx context.Context, db *sql.DB, workspaceRoot string) (string, []any) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return "", nil
	}
	sessionCols := tableColumns(ctx, db, "session")
	if !sessionCols["id"] {
		// Older OpenCode schemas (and minimal fixtures) carry no session project metadata.
		return "", nil
	}
	expected := slashPath(cleanPath(workspaceRoot))
	pathExpr := func(column string) string {
		return "RTRIM(REPLACE(" + column + ", char(92), '/'), '/')"
	}
	match := func(column string) string { return pathExpr(column) + " = ? COLLATE NOCASE" }
	if sessionCols["directory"] {
		return "p.session_id IN (SELECT id FROM session WHERE " + match("directory") + ")", []any{expected}
	}
	if sessionCols["cwd"] {
		return "p.session_id IN (SELECT id FROM session WHERE " + match("cwd") + ")", []any{expected}
	}
	if !sessionCols["project_id"] {
		return "", nil
	}
	projectDirCols := tableColumns(ctx, db, "project_directory")
	if projectDirCols["project_id"] && projectDirCols["directory"] {
		clause := "p.session_id IN (SELECT id FROM session WHERE project_id IN (SELECT project_id FROM project_directory WHERE " + match("directory") + "))"
		return clause, []any{expected}
	}
	projectCols := tableColumns(ctx, db, "project")
	for _, column := range []string{"worktree", "directory", "cwd"} {
		if projectCols["id"] && projectCols[column] {
			clause := "p.session_id IN (SELECT id FROM session WHERE project_id IN (SELECT id FROM project WHERE " + match(column) + "))"
			return clause, []any{expected}
		}
	}
	return "", nil
}

func syncOpenCode(ctx context.Context, client, path string, prev Cursor, maxBytes int, now func() time.Time) ([]Record, []Loss, Cursor, error) {
	return syncOpenCodeScoped(ctx, client, path, "", prev, maxBytes, now, openCodeBatchLimit)
}

// syncOpenCodeScoped reads OpenCode's SQLite store strictly read-only, scoped
// to the workspace session directory when metadata exists, and processes at
// most batchLimit rows so cursor advancement bounds memory per sync.
func syncOpenCodeScoped(ctx context.Context, client, path, workspaceRoot string, prev Cursor, maxBytes int, now func() time.Time, batchLimit int) ([]Record, []Loss, Cursor, error) {
	if batchLimit <= 0 {
		batchLimit = openCodeBatchLimit
	}
	db, err := openReadOnlyDB(ctx, path)
	if err != nil {
		return nil, nil, prev, err
	}
	defer db.Close()
	source := filepath.ToSlash(path)
	var records []Record
	var losses []Loss
	seq := prev.Seq
	line := prev.Line
	if prev.Kind != "sqlite" {
		seq = 0
		line = 0
	}
	where := "p.rowid > ?"
	queryArgs := []any{seq}
	if workspaceRoot != "" {
		clause, clauseArgs := openCodeWorkspaceCondition(ctx, db, workspaceRoot)
		if clause != "" {
			where += " AND " + clause
			queryArgs = append(queryArgs, clauseArgs...)
		}
	}
	queryArgs = append(queryArgs, batchLimit)
	rows, err := db.QueryContext(ctx, `
		SELECT p.rowid, p.id, p.session_id, p.time_created, p.data, m.data
		FROM part p JOIN message m ON m.id = p.message_id
		WHERE `+where+` ORDER BY p.rowid ASC LIMIT ?`, queryArgs...)
	if err != nil {
		return nil, nil, prev, err
	}
	defer rows.Close()
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return records, losses, prev, err
		}
		var rowid int64
		var partID, sessionID string
		var created int64
		var partRaw, messageRaw any
		if err := rows.Scan(&rowid, &partID, &sessionID, &created, &partRaw, &messageRaw); err != nil {
			return records, losses, prev, err
		}
		seq = rowid
		line++
		partData := decodeJSONObject(partRaw)
		messageData := decodeJSONObject(messageRaw)
		if partData == nil || messageData == nil {
			losses = append(losses, Loss{Client: client, Source: source, Reason: "parse_error", Line: line, Recorded: now().UTC().Format(time.RFC3339)})
			continue
		}
		if stringField(partData, "type") != "text" {
			continue
		}
		text := strings.TrimSpace(stringField(partData, "text"))
		role := strings.TrimSpace(stringField(messageData, "role"))
		if text == "" || (role != "user" && role != "assistant") {
			continue
		}
		if maxBytes > 0 && len(text) > maxBytes {
			losses = append(losses, Loss{Client: client, Source: source, Reason: "record_too_large", Line: line, Bytes: len(text), Recorded: now().UTC().Format(time.RFC3339)})
			continue
		}
		records = append(records, Record{
			EventID: eventID("opencode", sessionID, partID, role), Client: client, SessionID: sessionID,
			Role: role, Text: text, Timestamp: time.UnixMilli(created).UTC().Format(time.RFC3339Nano),
			Source: source, Line: line,
		})
	}
	if err := rows.Err(); err != nil {
		return records, losses, prev, err
	}
	next := prev
	next.Seq = seq
	next.Line = line
	next.Offset = 0
	next.Kind = "sqlite"
	return records, losses, next, nil
}

func decodeJSONObject(value any) map[string]any {
	switch typed := value.(type) {
	case []byte:
		var out map[string]any
		if json.Unmarshal(typed, &out) == nil {
			return out
		}
	case string:
		var out map[string]any
		if json.Unmarshal([]byte(typed), &out) == nil {
			return out
		}
	}
	return nil
}
