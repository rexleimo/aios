package rex

import "context"

// capture is used by a single exec stream copier. Wait joins that copier before
// the caller reads its fields; stdout and stderr use independent instances.
type capture struct {
	data     []byte
	limit    int
	exceeded bool
	cancel   context.CancelFunc
}

func (c *capture) Write(data []byte) (int, error) {
	n := min(len(data), c.limit-len(c.data))
	c.data = append(c.data, data[:n]...)
	if n < len(data) {
		c.exceeded = true
		c.cancel()
	}
	return len(data), nil
}
