// Package entropy owns dispatch-artifact retention, archival and maintenance evidence.
// It depends on lifecycle-owned records rather than Team or a storage implementation.
package entropy

import (
	"context"
	"time"
)

const EventKind = "maintenance.entropy-gc"

type Options struct {
	SessionID       string
	Mode            string
	Retain          int
	MinAgeHours     int
	PersistEvidence bool
}

type Config struct {
	Workspace     string
	ContextDBRoot string
	Now           func() time.Time
	// Compare must implement the host's locale comparison for equal-mtime names.
	Compare  func(string, string) int
	Evidence EvidencePort
}

type Candidate struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"sizeBytes"`
	MtimeMS   int64  `json:"mtimeMs"`
}
type Archived struct {
	From      string `json:"from"`
	To        string `json:"to"`
	SizeBytes int64  `json:"sizeBytes"`
	MtimeMS   int64  `json:"mtimeMs"`
}
type Evidence struct {
	Persisted        bool   `json:"persisted"`
	Reason           string `json:"reason,omitempty"`
	Error            string `json:"error,omitempty"`
	FailureCategory  string `json:"failureCategory,omitempty"`
	EventID          string `json:"eventId,omitempty"`
	CheckpointID     string `json:"checkpointId,omitempty"`
	CheckpointStatus string `json:"checkpointStatus,omitempty"`
}
type Report struct {
	OK                bool        `json:"ok"`
	SessionID         string      `json:"sessionId"`
	Mode              string      `json:"mode"`
	Retain            int         `json:"retain"`
	MinAgeHours       int         `json:"minAgeHours"`
	ScannedCount      *int        `json:"scannedCount,omitempty"`
	CandidateCount    int         `json:"candidateCount"`
	ArchivedCount     int         `json:"archivedCount"`
	Candidates        []Candidate `json:"candidates"`
	Archived          []Archived  `json:"archived"`
	Keep              []string    `json:"keep"`
	SkippedReferenced []Candidate `json:"skippedReferenced"`
	SkippedFresh      []Candidate `json:"skippedFresh"`
	ManifestPath      string      `json:"manifestPath"`
	ArchiveRoot       string      `json:"archiveRoot"`
	Evidence          Evidence    `json:"evidence"`
}
type Manifest struct {
	SchemaVersion     int         `json:"schemaVersion"`
	Kind              string      `json:"kind"`
	SessionID         string      `json:"sessionId"`
	CreatedAt         string      `json:"createdAt"`
	Mode              string      `json:"mode"`
	Retain            int         `json:"retain"`
	MinAgeHours       int         `json:"minAgeHours"`
	ScannedCount      int         `json:"scannedCount"`
	CandidateCount    int         `json:"candidateCount"`
	ArchivedCount     int         `json:"archivedCount"`
	Archived          []Archived  `json:"archived"`
	Keep              []string    `json:"keep"`
	SkippedReferenced []Candidate `json:"skippedReferenced"`
	SkippedFresh      []Candidate `json:"skippedFresh"`
}

type Event struct {
	SessionID, Role, Kind, Text, TurnID string
	Refs, NextStateRefs                 []string
}
type Checkpoint struct {
	SessionID, Summary, Status, VerificationResult, VerificationEvidence string
	NextActions, Artifacts                                               []string
}

// EvidencePort returns committed canonical sequence numbers. Implementations must
// not acknowledge records before the canonical writer persists them.
type EvidencePort interface {
	AppendEvent(context.Context, Event) (int64, error)
	WriteCheckpoint(context.Context, Checkpoint) (int64, error)
}
