// Package guests owns admitted external extension invocation policy. Go owns
// source identity, loading deadline, error/fallback projection and lifecycle.
package guests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
	"strings"
)

const DefaultLoadTimeoutMS = 250
const DefaultEventTimeoutMS = 50 // Source constant; never an invocation deadline.

type Graph = json.RawMessage

var Undefined = Graph(`{"schema":"aios.external-guest.graph.v1","root":{"tag":"undefined"},"nodes":[]}`)
var EmptyArguments = Graph(`{"schema":"aios.external-guest.graph.v1","root":{"ref":0},"nodes":[{"id":0,"tag":"array","length":0,"fields":[]}]}`)

// Source originates from an admitted external extension or caller-owned hook.
// Builtin AIOS source modules must never be passed through this interface.
type Source struct {
	Owner, Program, SHA256 string
}

func AdmitExternal(owner, program string) (Source, error) {
	if strings.TrimSpace(owner) == "" {
		return Source{}, fmt.Errorf("external guest owner is required")
	}
	hash := sha256.Sum256([]byte(program))
	return Source{Owner: owner, Program: program, SHA256: hex.EncodeToString(hash[:])}, nil
}

type Request struct {
	Source        Source
	Hook          string
	Arguments     Graph
	LoadTimeoutMS *int
}
type PrimitiveRequest struct {
	Operation     string `json:"operation,omitempty"`
	Source        string `json:"source"`
	Hook          string `json:"hook"`
	Arguments     Graph  `json:"arguments"`
	LoadTimeoutMS int    `json:"loadTimeoutMs"`
}
type PrimitiveResult struct {
	Phase        string `json:"phase"`
	Value        Graph  `json:"value,omitempty"`
	ErrorName    string `json:"errorName,omitempty"`
	ErrorMessage string `json:"errorMessage,omitempty"`
}
type Lifecycle struct {
	State                                     string
	ReadersJoined, InputJoined, OwnedTreeGone bool
	Proof                                     json.RawMessage
}
type Interpreter interface {
	Execute(context.Context, PrimitiveRequest) (PrimitiveResult, Lifecycle, error)
}
type Result struct {
	OK        bool      `json:"ok"`
	Value     Graph     `json:"value,omitempty"`
	Error     string    `json:"error,omitempty"`
	Lifecycle Lifecycle `json:"-"`
	Failure   *Failure  `json:"-"`
}

// Failure retains the primitive phase for Go consumers while Result.Error keeps
// the unchanged historical fail-open message used by existing public wrappers.
type Failure struct{ Phase, Name, Message string }

func (e *Failure) Error() string { return e.Message }

type Host struct {
	Interpreter Interpreter
	Caller      ViewInterpreter
}

func (h Host) Invoke(ctx context.Context, request Request) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if text16.TrimSpace(request.Source.Program) == "" {
		return Result{OK: true, Value: append(Graph(nil), Undefined...)}, nil
	}
	admitted, err := AdmitExternal(request.Source.Owner, request.Source.Program)
	if err != nil || admitted.SHA256 != request.Source.SHA256 {
		return Result{}, fmt.Errorf("external guest source identity changed")
	}
	if h.Interpreter == nil {
		return Result{}, fmt.Errorf("external guest interpreter unavailable")
	}
	deadline := DefaultLoadTimeoutMS
	if request.LoadTimeoutMS != nil {
		deadline = *request.LoadTimeoutMS
	}
	args := request.Arguments
	if len(args) == 0 {
		args = EmptyArguments
	}
	primitive, life, err := h.Interpreter.Execute(ctx, PrimitiveRequest{Source: admitted.Program, Hook: request.Hook, Arguments: args, LoadTimeoutMS: deadline})
	if err != nil {
		return Result{Lifecycle: life}, err
	}
	if !life.ReadersJoined || !life.InputJoined || !life.OwnedTreeGone {
		return Result{Lifecycle: life}, fmt.Errorf("external guest lifetime unproven")
	}
	result, err := projectPrimitive(primitive, request.Hook)
	result.Lifecycle = life
	if err == nil && result.OK {
		if !json.Valid(primitive.Value) {
			return result, fmt.Errorf("external guest returned invalid graph")
		}
		result.Value = primitive.Value
	}
	return result, err
}

func projectPrimitive(primitive PrimitiveResult, hook string) (Result, error) {
	result := Result{}
	if primitive.Phase != "complete" {
		result.Failure = &Failure{Phase: primitive.Phase, Name: primitive.ErrorName, Message: primitive.ErrorMessage}
	}
	switch primitive.Phase {
	case "complete":
		result.OK = true
	case "context":
		result.Error = "failed to create sandbox context"
	case "compile":
		result.Error = "plugin source is not valid JS"
	case "load":
		result.Error = "plugin hook failed to load"
	case "clone-arguments", "clone-result":
		result.Error = "hook result is not cloneable"
	case "invoke":
		result.Error = "hook " + hook + " threw"
	default:
		return result, fmt.Errorf("unknown external guest interpreter phase %q", primitive.Phase)
	}
	return result, nil
}

type FallbackResult struct {
	Value  Graph  `json:"value"`
	Failed bool   `json:"failed"`
	Reason string `json:"reason,omitempty"`
}

func FailOpen(result Result, fallback Graph) FallbackResult {
	if !result.OK {
		return FallbackResult{Value: fallback, Failed: true, Reason: result.Error}
	}
	var graph struct {
		Root struct {
			Tag string `json:"tag"`
		} `json:"root"`
	}
	_ = json.Unmarshal(result.Value, &graph)
	if graph.Root.Tag == "undefined" {
		return FallbackResult{Value: fallback}
	}
	return FallbackResult{Value: result.Value}
}
