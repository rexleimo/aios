package judgment

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	c "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/compatibility"
	j "github.com/rexleimo/aios/packages/aios-native/internal/interception/jsonvalue"
	"github.com/rexleimo/aios/packages/aios-native/internal/text16"
)

const Endpoint = "https://api.typesafe.ai/v1/systemone"

type Session struct{ Calls float64 }
type Request struct {
	Endpoint string
	Header   http.Header
	Body     []byte
}
type Response struct {
	Status int
	Header http.Header
	Body   io.ReadCloser
}
type Transport func(context.Context, Request) (Response, error)
type Sleep func(context.Context, time.Duration) error
type AskInput struct {
	Vendor                   string
	State, Questions, Config Value
	Session                  *Session
	Options                  Options
	Transport                Transport
	Sleep                    Sleep
	MaxRetries               *int
	ForceDisabled            bool
	TransportUnavailable     bool
}

func ResolveVendor(vendor string) (Value, error) {
	if vendor != "typesafe" {
		return Value{}, c.Fail("unknown-vendor", fmt.Sprintf("unknown judgment vendor \"%s\". Known: typesafe", vendor))
	}
	return c.O("id", "typesafe", "displayName", "TypeSafe System One (Jev)", "endpoint", Endpoint, "modelsEndpoint", "https://api.typesafe.ai/v1/models", "credentialEnvVar", "TYPESAFE_API_KEY", "modelAlias", "jev-latest"), nil
}
func HasCredential(o Options) bool { return Trim(o.Environment("TYPESAFE_API_KEY")) != "" }
func failure(reason, message string, extra ...Value) Value {
	v := c.O("ok", false, "reason", reason, "message", message)
	return c.Spread(append([]Value{v}, extra...)...)
}
func HTTPTransport(client *http.Client) Transport {
	if client == nil {
		client = &http.Client{}
	}
	return func(ctx context.Context, r Request) (Response, error) {
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, r.Endpoint, bytes.NewReader(r.Body))
		if e != nil {
			return Response{}, e
		}
		req.Header = r.Header.Clone()
		res, e := client.Do(req)
		if e != nil {
			return Response{}, e
		}
		return Response{Status: res.StatusCode, Header: res.Header, Body: res.Body}, nil
	}
}
func defaultSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func Ask(ctx context.Context, in AskInput) (Value, error) {
	vendor := in.Vendor
	if vendor == "" {
		vendor = "typesafe"
	}
	if _, e := ResolveVendor(vendor); e != nil {
		return Value{}, e
	}
	config := in.Config
	file := in.Options.ResolvePath()
	if !config.Truthy() {
		loaded := ReadConfig(in.Options)
		config = loaded.Config
		file = loaded.Path
	}
	vc := VendorConfig(config, vendor)
	if in.ForceDisabled || !vc.Get("enabled").Bool {
		return failure("judgment-disabled", fmt.Sprintf("judgment is disabled for %q (config: %s)", vendor, file)), nil
	}
	if !HasCredential(in.Options) {
		return failure("credential-missing", "TYPESAFE_API_KEY is not set in this process"), nil
	}
	stateText := j.Coalesce(in.State, c.V("")).JSString()
	if Trim(stateText) == "" && in.State.Kind != j.Object && in.State.Kind != j.Array {
		return failure("invalid-state", "state must be a non-empty string, object, or array"), nil
	}
	questions, errors := ValidateQuestions(in.Questions)
	if len(errors) > 0 {
		return failure("invalid-questions", "invalid questions: "+strings.Join(errors, "; ")), nil
	}
	body := c.O("state", in.State, "model", j.First(vc.Get("model"), c.V("jev-latest")), "questions", questions)
	serialized, e := j.Stringify(body, 0)
	if e != nil {
		return Value{}, e
	}
	session := in.Session
	if session == nil {
		session = &Session{}
	}
	if session.Calls >= vc.Get("maxCallsPerSession").Num {
		return failure("budget-calls-exceeded", fmt.Sprintf("session call budget exhausted (%s/%s)", j.NumberString(session.Calls), vc.Get("maxCallsPerSession").JSString())), nil
	}
	length := len(text16.Units(string(serialized)))
	if float64(length) > vc.Get("maxInputChars").Num {
		return failure("budget-input-exceeded", fmt.Sprintf("request is %d chars, over the %s char limit", length, vc.Get("maxInputChars").JSString())), nil
	}
	if in.TransportUnavailable {
		return failure("transport-unavailable", "no fetch implementation is available in this runtime"), nil
	}
	transport := in.Transport
	if transport == nil {
		transport = HTTPTransport(nil)
	}
	sleep := in.Sleep
	if sleep == nil {
		sleep = defaultSleep
	}
	session.Calls++
	retries := 2
	if in.MaxRetries != nil {
		retries = *in.MaxRetries
	}
	lastReason, lastMessage := "network-error", "request failed"
	requestID := c.V(nil)
	request := Request{Endpoint: Endpoint, Header: http.Header{"Authorization": []string{"Bearer " + in.Options.Environment("TYPESAFE_API_KEY")}, "Content-Type": []string{"application/json"}}, Body: serialized}
	for attempt := 0; attempt <= retries; attempt++ {
		if e := ctx.Err(); e != nil {
			return failure("network-error", e.Error(), c.O("requestId", requestID)), nil
		}
		if attempt > 0 {
			if e := sleep(ctx, time.Duration(500*math.Pow(2, float64(attempt-1)))*time.Millisecond); e != nil {
				return failure("network-error", e.Error(), c.O("requestId", requestID)), nil
			}
		}
		attemptCtx, cancel := context.WithTimeout(ctx, time.Duration(vc.Get("timeoutMs").Num)*time.Millisecond)
		response, e := transport(attemptCtx, request)
		if e != nil {
			if response.Body != nil {
				_ = response.Body.Close()
			}
			cancel()
			lastReason, lastMessage = "network-error", e.Error()
			continue
		}
		if id := response.Header.Get("x-typesafe-request-id"); id != "" {
			requestID = c.V(id)
		}
		if response.Status < 200 || response.Status >= 300 {
			if response.Body != nil {
				_ = response.Body.Close()
			}
			cancel()
			lastReason = fmt.Sprintf("http-%d", response.Status)
			lastMessage = fmt.Sprintf("judgment endpoint returned HTTP %d", response.Status)
			if response.Status == 429 || response.Status == 529 {
				continue
			}
			return failure(lastReason, lastMessage, c.O("status", response.Status, "requestId", requestID)), nil
		}
		var data []byte
		if response.Body == nil {
			e = fmt.Errorf("response has no body")
		} else {
			data, e = io.ReadAll(response.Body)
			closeError := response.Body.Close()
			if e == nil {
				e = closeError
			}
		}
		cancel()
		var payload Value
		if e == nil {
			payload, e = c.Parse(data)
		}
		if e != nil {
			return failure("invalid-response", fmt.Sprintf("response is not valid JSON (%s)", e), c.O("requestId", requestID)), nil
		}
		if payload.Kind != j.Object || payload.Get("answers").Kind != j.Object {
			return failure("invalid-response", "response is missing an answers map", c.O("requestId", requestID)), nil
		}
		answers := c.O()
		for _, id := range questions.Keys() {
			answer := payload.Get("answers").Get(id)
			if answer.Kind == j.Undefined {
				return failure("invalid-response", fmt.Sprintf("response is missing an answer for %q", id), c.O("requestId", requestID)), nil
			}
			checked, errors := ValidateAnswer(id, questions.Get(id), answer)
			if len(errors) > 0 {
				return failure("invalid-response", strings.Join(errors, "; "), c.O("requestId", requestID)), nil
			}
			answers.Set(id, checked)
		}
		usage := c.O("inputTokens", nil, "outputTokens", nil)
		for _, pair := range [][2]string{{"input_tokens", "inputTokens"}, {"output_tokens", "outputTokens"}} {
			v := payload.Get("usage").Get(pair[0])
			if c.Finite(v) {
				usage.Set(pair[1], v)
			}
		}
		model := body.Get("model")
		if nonempty(payload.Get("model")) {
			model = payload.Get("model")
		}
		return c.O("ok", true, "vendor", vendor, "model", model, "answers", answers, "usage", usage, "requestId", requestID, "attempts", attempt+1), nil
	}
	return failure(lastReason, lastMessage, c.O("requestId", requestID)), nil
}
