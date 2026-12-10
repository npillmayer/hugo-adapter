package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/preview"
	u "github.com/urfave/cli/v3"
)

func (i *invocation) serve(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "serve", 0); err != nil {
		return err
	}
	interval := c.Duration("poll-interval")
	if interval < 50*time.Millisecond || interval > time.Minute {
		return invalid("--poll-interval must be between 50ms and 1m")
	}
	store, err := i.store(false)
	if err != nil {
		return err
	}
	defer store.Close()
	server, err := preview.New(preview.Source{Store: store}, interval)
	if err != nil {
		return err
	}
	listener, err := preview.Listen(c.String("listen"))
	if err != nil {
		return failure{2, "Cannot listen at --listen; use an available literal loopback IP:port (port 0 chooses a free port)."}
	}
	url := "http://" + listener.Addr().String() + "/preview"
	i.result.Data = map[string]any{"url": url, "read_only": true, "poll_interval": interval.String()}
	i.result.Status = "stopped"
	i.result.Next = "Run build separately to publish a new PDF; recover explicitly after an interrupted build."
	fmt.Fprintln(i.stderr, "Preview: "+url)
	return server.Run(ctx, listener)
}
