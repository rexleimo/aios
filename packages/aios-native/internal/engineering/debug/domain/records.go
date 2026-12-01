package domain

import "fmt"

// Exception retains source error class and optional caller-origin identity across
// the embedding transport. Standalone wire still observes the same message.
type Exception struct {
	Name, Message, Reference, Code, Path, Syscall string
	Errno                                         int
}

func (e *Exception) Error() string   { return e.Message }
func TypeError(message string) error { return &Exception{Name: "TypeError", Message: message} }

func panicError(message string) { panic(fmt.Errorf("%s", message)) }
func Session(input Value, id Value, now Value) Value {
	return O(F("sessionId", Coalesce(input.Get("sessionId"), id)), F("objective", input.Get("objective")), F("workspace", input.Get("workspace")), F("agent", input.Get("agent")), F("tags", input.Get("tags")), F("status", S("active")), F("startedAt", now), F("updatedAt", now))
}
func Event(input Value, id, now Value) Value {
	return O(F("eventId", Coalesce(input.Get("eventId"), id)), F("timestamp", Coalesce(input.Get("timestamp"), now)), F("kind", Coalesce(input.Get("kind"), S("note"))), F("level", Coalesce(input.Get("level"), S("info"))), F("message", input.Get("message")), F("sessionId", input.Get("sessionId")), F("runId", input.Get("runId")), F("hypothesisId", input.Get("hypothesisId")), F("trace", input.Get("trace")), F("source", input.Get("source")), F("payload", input.Get("payload")), F("tags", input.Get("tags")))
}
