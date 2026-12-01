package browser

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

var (
	errNavigation = errors.New("Navigation failed.")
	errInjection  = errors.New("Credential injection failed.")
	errCleanup    = errors.New("Authentication cleanup failed.")
)

func Message(err error) string {
	for _, known := range []error{errNavigation, errInjection, errCleanup, cdp.ErrEndpoint, cdp.ErrTimeout} {
		if errors.Is(err, known) {
			return known.Error()
		}
	}
	return cdp.ErrCommand.Error()
}

type operation struct {
	client  *cdp.Client
	config  cdp.Config
	target  string
	session string
}

func open(ctx context.Context, config cdp.Config) (*operation, error) {
	client, err := cdp.Open(ctx, config)
	if err != nil {
		return nil, err
	}
	return &operation{client: client, config: config}, nil
}

func (o *operation) attach(ctx context.Context) error {
	data, err := o.client.Command(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "background": true})
	if err != nil {
		return err
	}
	var target struct {
		ID string `json:"targetId"`
	}
	if json.Unmarshal(data, &target) != nil || target.ID == "" {
		return cdp.ErrCommand
	}
	o.target = target.ID
	data, err = o.client.Command(ctx, "", "Target.attachToTarget", map[string]any{"targetId": o.target, "flatten": true})
	if err != nil {
		return err
	}
	var session struct {
		ID string `json:"sessionId"`
	}
	if json.Unmarshal(data, &session) != nil || session.ID == "" {
		return cdp.ErrCommand
	}
	o.session = session.ID
	return nil
}

// cleanup has one separate total budget, including any reconnect. It can act
// only on IDs acknowledged to this operation; it never enumerates user targets.
func (o *operation) cleanup() error {
	defer o.client.Close()
	if o.target == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	client := o.client
	detachFailed := false
	if o.session != "" {
		_, err := client.Command(ctx, "", "Target.detachFromTarget", map[string]any{"sessionId": o.session})
		detachFailed = err != nil
	}
	closeTarget := func(c *cdp.Client) bool {
		data, err := c.Command(ctx, "", "Target.closeTarget", map[string]any{"targetId": o.target})
		var result struct {
			Success bool `json:"success"`
		}
		return err == nil && json.Unmarshal(data, &result) == nil && result.Success
	}
	if closeTarget(client) {
		if detachFailed {
			return errCleanup
		}
		return nil
	}
	client.Close()
	reconnected, err := cdp.Open(ctx, o.config)
	if err != nil {
		return errCleanup
	}
	defer reconnected.Close()
	if !closeTarget(reconnected) || detachFailed {
		return errCleanup
	}
	return nil
}

func (o *operation) command(ctx context.Context, method string, params any) (json.RawMessage, error) {
	return o.client.Command(ctx, o.session, method, params)
}

func (o *operation) cookies(ctx context.Context, policy Policy) (string, error) {
	data, err := o.command(ctx, "Network.getCookies", map[string]any{"urls": []string{policy.CookieURL}})
	if err != nil {
		return "", err
	}
	var result struct {
		Cookies []struct {
			Name string `json:"name"`
		} `json:"cookies"`
	}
	if json.Unmarshal(data, &result) != nil || result.Cookies == nil {
		return "", cdp.ErrCommand
	}
	for _, cookie := range result.Cookies {
		if cookie.Name == policy.CookieName {
			return "authenticated", nil
		}
	}
	return "login_required", nil
}

func Check(ctx context.Context, config cdp.Config, policy Policy) string {
	o, err := open(ctx, config)
	if err != nil {
		return "unknown"
	}
	state := "unknown"
	if o.attach(ctx) == nil {
		if _, err := o.command(ctx, "Network.enable", nil); err == nil {
			if result, err := o.cookies(ctx, policy); err == nil {
				state = result
			}
		}
	}
	if o.cleanup() != nil {
		return "unknown"
	}
	return state
}

func Login(ctx context.Context, config cdp.Config, policy Policy, username, password string) (state string, err error) {
	o, err := open(ctx, config)
	if err != nil {
		return "", err
	}
	defer func() {
		if cleanup := o.cleanup(); cleanup != nil && ctx.Err() == nil {
			err = cleanup
		}
	}()
	if err = o.attach(ctx); err != nil {
		return "", err
	}
	for _, method := range []string{"Runtime.enable", "Page.enable"} {
		if _, err = o.command(ctx, method, nil); err != nil {
			return "", err
		}
	}
	data, err := o.command(ctx, "Page.navigate", map[string]any{"url": policy.LoginURL})
	if errors.Is(err, cdp.ErrTimeout) {
		return "", err
	}
	var navigation map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &navigation) != nil || nonempty(navigation["errorText"]) || nonempty(navigation["error"]) {
		return "", errNavigation
	}
	if err = wait(ctx, 2*time.Second); err != nil {
		return "", err
	}
	data, err = o.command(ctx, "Runtime.evaluate", map[string]any{"expression": expression(username, password)})
	if errors.Is(err, cdp.ErrTimeout) {
		return "", err
	}
	var evaluation map[string]json.RawMessage
	if err != nil || json.Unmarshal(data, &evaluation) != nil || nonempty(evaluation["exceptionDetails"]) {
		return "", errInjection
	}
	if err = wait(ctx, 3*time.Second); err != nil {
		return "", err
	}
	return o.cookies(ctx, policy)
}

func nonempty(raw json.RawMessage) bool {
	return len(raw) != 0 && string(raw) != `""` && string(raw) != "null"
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return cdp.ErrTimeout
	case <-timer.C:
		return nil
	}
}
