package http

import (
	"bytes"
	"context"
	"io"
	nethttp "net/http"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
)

type IntegrationHTTP struct{ Client *nethttp.Client }

func (adapter IntegrationHTTP) Post(ctx context.Context, endpoint string, raw []byte) (integrations.HTTPResponse, error) {
	client := adapter.Client
	if client == nil {
		client = nethttp.DefaultClient
	}
	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return integrations.HTTPResponse{}, err
	}
	request.Header.Set("content-type", "application/json")
	request.Header.Set("accept", "application/json, text/event-stream")
	response, err := client.Do(request)
	if err != nil {
		return integrations.HTTPResponse{}, err
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	return integrations.HTTPResponse{Status: response.StatusCode, Text: text}, err
}
