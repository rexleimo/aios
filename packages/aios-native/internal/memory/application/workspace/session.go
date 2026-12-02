package workspace

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
)

const DefaultSpace = "default"
const Agent = "workspace-memory"
const SessionPrefix = "workspace-memory--"

func NormalizeSpace(value any) string {
	if !jsTruthy(value) {
		return DefaultSpace
	}
	return store.NormalizeSpace(jsString(value))
}
func SessionID(input any) string {
	space := input
	switch input.(type) {
	case map[string]any, store.Event:
		space = store.Fields(input)["space"]
	}
	return SessionPrefix + store.SanitizeSpace(NormalizeSpace(space))
}
func StatePath(s *store.Store) string {
	return filepath.Join(s.ContextRoot(false), ".workspace-memory.json")
}
func SessionDir(s *store.Store, id string) string {
	return filepath.Join(s.ContextRoot(false), "sessions", id)
}
func MetaPath(s *store.Store, id string) string { return filepath.Join(SessionDir(s, id), "meta.json") }
func PinnedPath(s *store.Store, id string) string {
	return filepath.Join(SessionDir(s, id), "pinned.md")
}
func EventsPath(s *store.Store, id string) string {
	return filepath.Join(SessionDir(s, id), "l2-events.jsonl")
}
func writeJSON(file string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return files.WriteText(file, string(data)+"\n")
}

type Session struct {
	Created   *bool  `json:"created,omitempty"`
	SessionID string `json:"sessionId"`
	Dir       string `json:"dir"`
}
type Style uint8

const (
	Care Style = iota
	CLI
)

func Ensure(s *store.Store, input any, style Style) (Session, error) {
	space := input
	switch input.(type) {
	case map[string]any, store.Event:
		space = store.Fields(input)["space"]
	}
	normalized := NormalizeSpace(space)
	id := SessionID(normalized)
	dir := SessionDir(s, id)
	result := Session{SessionID: id, Dir: dir}
	if style == Care {
		created := false
		result.Created = &created
	}
	if files.Exists(MetaPath(s, id)) {
		return result, nil
	}
	now := store.FormatISO(time.Now())
	project, goal, tags := Agent, "Workspace memory for space: "+normalized, []string{}
	if style == CLI {
		project = filepath.Base(s.WorkspaceRoot)
		if project == "" || project == string(filepath.Separator) {
			project = "workspace"
		}
		goal = `Workspace memory space "` + normalized + `"`
		tags = []string{"space:" + normalized}
	}
	meta := struct {
		SchemaVersion int      `json:"schemaVersion"`
		SessionID     string   `json:"sessionId"`
		Agent         string   `json:"agent"`
		Project       string   `json:"project"`
		Goal          string   `json:"goal"`
		Tags          []string `json:"tags"`
		Status        string   `json:"status"`
		CreatedAt     string   `json:"createdAt"`
		UpdatedAt     string   `json:"updatedAt"`
	}{1, id, Agent, project, goal, tags, "running", now, now}
	if err := writeJSON(MetaPath(s, id), meta); err != nil {
		return Session{}, err
	}
	state := filepath.Join(dir, "state.json")
	if !files.Exists(state) {
		initState := struct {
			SessionID         string `json:"sessionId"`
			LastEventAt       any    `json:"lastEventAt"`
			LastEventSeq      int    `json:"lastEventSeq"`
			LastCheckpointAt  any    `json:"lastCheckpointAt"`
			LastCheckpointSeq int    `json:"lastCheckpointSeq"`
			Status            string `json:"status"`
			NextActions       []any  `json:"nextActions"`
		}{id, nil, 0, nil, 0, "running", []any{}}
		if err := writeJSON(state, initState); err != nil {
			return Session{}, err
		}
	}
	for _, file := range []string{PinnedPath(s, id), EventsPath(s, id)} {
		if !files.Exists(file) {
			if err := files.WriteText(file, ""); err != nil {
				return Session{}, err
			}
		}
	}
	if style == Care {
		created := true
		result.Created = &created
	}
	return result, nil
}
func ReadActiveSpace(s *store.Store) (string, error) {
	raw, err := files.ReadText(StatePath(s))
	if err != nil {
		return "", err
	}
	if trimSpace(raw) == "" {
		return "", nil
	}
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return "", nil
	}
	if space, ok := store.Fields(value)["activeSpace"].(string); ok {
		return trimSpace(space), nil
	}
	return "", nil
}
func WriteActiveSpace(s *store.Store, space any) error {
	return writeJSON(StatePath(s), map[string]any{"activeSpace": space})
}
func ActiveSpace(s *store.Store) (string, error) {
	if value := trimSpace(s.LookupEnv("WORKSPACE_MEMORY_SPACE")); value != "" {
		return NormalizeSpace(value), nil
	}
	space, err := ReadActiveSpace(s)
	if err != nil {
		return "", err
	}
	return NormalizeSpace(space), nil
}
func ReadPinned(s *store.Store, id string) (string, error) { return files.ReadText(PinnedPath(s, id)) }
func WritePinned(s *store.Store, id string, content any) error {
	value := ""
	if content != nil {
		value = strings.TrimRightFunc(jsString(content), isSpace)
	}
	if value != "" {
		value += "\n"
	}
	return files.WriteText(PinnedPath(s, id), value)
}
func CreateTurnID(space string) (string, error) {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 36)
	suffix := strconv.FormatUint(binary.LittleEndian.Uint64(random[:])%2176782336, 36)
	return "memo:" + store.SanitizeSpace(space) + ":" + stamp + "-" + suffix, nil
}
func Turn(id string) map[string]any {
	return map[string]any{
		"turnId":          id,
		"turnType":        "side",
		"environment":     "memo",
		"hindsightStatus": "na",
		"outcome":         "success",
	}
}
