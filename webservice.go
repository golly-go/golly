package golly

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"sync/atomic"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

type WebService struct {
	application *Application
	server      *http.Server
	running     atomic.Bool
}

func (*WebService) Name() string       { return "web" }
func (ws *WebService) IsRunning() bool { return ws.running.Load() }

func (ws *WebService) Initialize(app *Application) error {
	ws.application = app

	bind := bindFromConfig(app, "bind", "port")
	if bind == "" || bind == ":" {
		bind = ":9000"
	}

	ws.server = &http.Server{
		Addr:              bind,
		Handler:           ws,
		ReadTimeout:       app.config.GetDuration("timeouts.read"),
		WriteTimeout:      app.config.GetDuration("timeouts.write"),
		IdleTimeout:       app.config.GetDuration("timeouts.idle"),
		ReadHeaderTimeout: app.config.GetDuration("timeouts.header"),
	}

	return nil
}

func (ws *WebService) Commands() []*cobra.Command {
	return []*cobra.Command{
		{
			Use:   "routes",
			Short: "List all routes",
			Run: Command(func(app *Application, cmd *cobra.Command, args []string) error {
				fmt.Println("Listing Routes:")

				lines := buildPath(app.routes, "")
				sort.Strings(lines)

				w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
				_, _ = fmt.Fprintln(w, "METHOD\tPATH\tDESCRIPTION\tQUERY\tINPUT\tOUTPUT")
				for _, line := range lines {
					_, _ = fmt.Fprintln(w, line)
				}
				_ = w.Flush()
				return nil
			}),
		},
	}
}

func (ws *WebService) Start() error {
	ws.running.Store(true)
	defer ws.running.Store(false)

	ws.application.logger.Infof("listening on %s", ws.server.Addr)
	if err := ws.server.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// Stop drains the server for up to 10 seconds. Application shutdown uses
// StopContext with the shutdown deadline instead.
func (ws *WebService) Stop() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	return ws.StopContext(ctx)
}

// StopContext drains the server until ctx is done; see DrainHTTPServer.
func (ws *WebService) StopContext(ctx context.Context) error {
	if !ws.running.Load() {
		return nil
	}

	ws.application.logger.Trace("shutting down webserver")
	return DrainHTTPServer(ctx, ws.application, ws.server)
}

func (ws *WebService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	RouteRequest(ws.application, r, w)
}

func BindFromConfig(a *Application, fullBindEnv, portEnv string) string {
	return bindFromConfig(a, fullBindEnv, portEnv)
}

func bindFromConfig(a *Application, fullBindEnv, portEnv string) string {
	bind := a.config.GetString(fullBindEnv)
	if bind == "" {
		bind = ":" + a.config.GetString(portEnv)
	}
	return bind
}

var _ Service = (*WebService)(nil)

// DrainHTTPServer gracefully stops server for application shutdown. It keeps
// serving for shutdown.drain_delay (env SHUTDOWN_DRAIN_DELAY, default 0), while
// the default /status route answers 503, so load balancers stop routing before
// the listener closes. It then stops accepting connections and waits for
// in-flight requests until ctx is done, when remaining connections are closed.
func DrainHTTPServer(ctx context.Context, app *Application, server *http.Server) error {
	if delay := app.config.GetDuration("shutdown.drain_delay"); delay > 0 {
		app.logger.Infof("draining: serving for %s before closing the listener", delay)

		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
		}
	}

	err := server.Shutdown(ctx)
	if err != nil && ctx.Err() != nil {
		app.logger.Warnf("shutdown timeout: closing in-flight HTTP connections")
		return errors.Join(err, server.Close())
	}
	return err
}
