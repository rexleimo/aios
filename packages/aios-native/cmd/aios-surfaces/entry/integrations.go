package entry

import (
	nethttp "net/http"

	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/filesystem"
	httpadapter "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/adapters/http"
	"github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/integrations"
)

func NewIntegration() *integrations.Service { return NewIntegrationWithHTTP(nil) }
func NewIntegrationWithHTTP(client *nethttp.Client) *integrations.Service {
	return &integrations.Service{Files: filesystem.IntegrationStore{}, HTTP: httpadapter.IntegrationHTTP{Client: client}}
}
