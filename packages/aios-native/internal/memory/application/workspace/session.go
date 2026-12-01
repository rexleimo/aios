package workspace

import (
	"crypto/rand"
	"encoding/binary"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store"
	"github.com/rexleimo/aios/packages/aios-native/internal/memory/store/files"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const DefaultSpace = "default"
const Agent = "workspace-memory"
const SessionPrefix = "workspace-memory--"

func NormalizeSpace(value any) string {
	if !text16.JSTruthy(value) {
		return DefaultSpace
	}
	return store.NormalizeSpace(text16.JSString(value))
}
func SessionID(input any) string {
	space := input
	switch input.(type) {
	case *text16.Object, map[string]any, store.Event:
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
	data, err := text16.MarshalIndent(value, "", "  ")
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
	case *text16.Object, map[string]any, store.Event:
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
	meta := text16.Ordered(text16.Field{Key: "schemaVersion", Value: 1}, text16.Field{Key: "sessionId", Value: id}, text16.Field{Key: "agent", Value: Agent}, text16.Field{Key: "project", Value: project}, text16.Field{Key: "goal", Value: goal}, text16.Field{Key: "tags", Value: tags}, text16.Field{Key: "status", Value: "running"}, text16.Field{Key: "createdAt", Value: now}, text16.Field{Key: "updatedAt", Value: now})
	if err := writeJSON(MetaPath(s, id), meta); err != nil {
		return Session{}, err
	}
	state := filepath.Join(dir, "state.json")
	if !files.Exists(state) {
		if err := writeJSON(state, text16.Ordered(text16.Field{Key: "sessionId", Value: id}, text16.Field{Key: "lastEventAt", Value: nil}, text16.Field{Key: "lastEventSeq", Value: 0}, text16.Field{Key: "lastCheckpointAt", Value: nil}, text16.Field{Key: "lastCheckpointSeq", Value: 0}, text16.Field{Key: "status", Value: "running"}, text16.Field{Key: "nextActions", Value: []any{}})); err != nil {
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
	if text16.TrimSpace(raw) == "" {
		return "", nil
	}
	value, err := text16.DecodeOrdered([]byte(raw))
	if err != nil {
		return "", nil
	}
	if space, ok := store.Fields(value)["activeSpace"].(string); ok {
		return text16.TrimSpace(space), nil
	}
	return "", nil
}
func WriteActiveSpace(s *store.Store, space any) error {
	return writeJSON(StatePath(s), text16.Ordered(text16.Field{Key: "activeSpace", Value: space}))
}
func ActiveSpace(s *store.Store) (string, error) {
	if value := text16.TrimSpace(s.LookupEnv("WORKSPACE_MEMORY_SPACE")); value != "" {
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
	if !text16.Nullish(content) {
		value = strings.TrimRightFunc(text16.JSString(content), text16.IsSpace)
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
func Turn(id string) *text16.Object {
	return text16.Ordered(text16.Field{Key: "turnId", Value: id}, text16.Field{Key: "turnType", Value: "side"}, text16.Field{Key: "environment", Value: "memo"}, text16.Field{Key: "hindsightStatus", Value: "na"}, text16.Field{Key: "outcome", Value: "success"})
}
