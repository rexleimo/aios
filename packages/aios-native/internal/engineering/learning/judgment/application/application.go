package application

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"

	d "github.com/rexleimo/aios/packages/aios-native/internal/engineering/learning/judgment"
)

type Options struct {
	Configuration d.Options
	Vendor, Risk  string
	HTTPClient    *http.Client
}

type Application struct {
	options Options
	session d.Session
	mu      sync.Mutex
}

// New allocates a call-scoped session owner. It performs no file access, network
// request, evidence submission or workflow advancement. Empty options retain the
// canonical disabled-by-default config and original path/credential resolution.
func New(options Options) *Application { return &Application{options: options} }

// Evaluate rechecks canonical configuration and credential availability before
// parsing provider data. The shared session enforces its configured call budget;
// concurrent callers serialize through the same application instance.
func (a *Application) Evaluate(ctx context.Context, raw json.RawMessage, output string) (Result, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return Evaluate(ctx, Input{Ask: d.AskInput{Options: a.options.Configuration, Vendor: a.options.Vendor, Session: &a.session, Transport: d.HTTPTransport(a.options.HTTPClient)}, Risk: a.options.Risk}, raw, output)
}
