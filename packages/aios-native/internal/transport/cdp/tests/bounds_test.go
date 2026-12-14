package cdp_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/rexleimo/aios/packages/aios-native/internal/transport/cdp"
)

func TestExact16MiBResponseAndOversize(t *testing.T) {
	for _, size := range []int{cdp.MessageLimit, cdp.MessageLimit + 1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			prefix, suffix := `{"id":1,"result":{"padding":"`, `"}}`
			payload := make([]byte, size)
			copy(payload, prefix)
			for i := len(prefix); i < size-len(suffix); i++ {
				payload[i] = 'x'
			}
			copy(payload[size-len(suffix):], suffix)
			_, config := fixture(t, func(ctx context.Context, c *websocket.Conn, _ []byte) {
				_ = c.Write(ctx, websocket.MessageText, payload)
			})
			config.CommandTimeout = 20 * time.Second
			client, err := cdp.Open(context.Background(), config)
			check(t, err == nil, "fixture connection failed")
			defer client.Close()
			data, err := client.Command(context.Background(), "", "Large", nil)
			if size == cdp.MessageLimit {
				check(t, err == nil && len(data) > cdp.MessageLimit-100, fmt.Sprintf("exact16MiB response rejected: err=%v len=%d", err, len(data)))
			} else {
				check(t, err == cdp.ErrCommand && len(data) == 0, "oversize became partial success")
			}
		})
	}
}
