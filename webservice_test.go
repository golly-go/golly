package golly

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebService(t *testing.T) {
	ws := &WebService{}

	t.Run("Name", func(t *testing.T) {
		assert.Equal(t, "web", ws.Name())
	})

	t.Run("Initialize and Config Binding", func(t *testing.T) {
		app, err := NewTestApplication(Options{})
		require.NoError(t, err)

		// Default bind
		err = ws.Initialize(app)
		assert.NoError(t, err)
		assert.Equal(t, ":9000", ws.server.Addr)

		// Custom bind from config
		app.Config().Set("bind", ":9999")
		err = ws.Initialize(app)
		assert.NoError(t, err)
		assert.Equal(t, ":9999", ws.server.Addr)

		// Custom port from config
		app.Config().Set("bind", "")
		app.Config().Set("port", "8888")
		err = ws.Initialize(app)
		assert.NoError(t, err)
		assert.Equal(t, ":8888", ws.server.Addr)
	})

	t.Run("Commands", func(t *testing.T) {
		cmds := ws.Commands()
		assert.Len(t, cmds, 1)
		assert.Equal(t, "routes", cmds[0].Use)
	})

	t.Run("IsRunning", func(t *testing.T) {
		assert.False(t, ws.IsRunning())
		ws.running.Store(true)
		assert.True(t, ws.IsRunning())
		ws.running.Store(false)
	})
}

// serveBlocking serves a handler that signals entered and then waits for
// release, returning the server and its base URL.
func serveBlocking(t *testing.T, entered chan<- struct{}, release <-chan struct{}) (*http.Server, string) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		_, _ = io.WriteString(w, "done")
	})}
	go func() { _ = server.Serve(ln) }()

	return server, "http://" + ln.Addr().String()
}

type getResult struct {
	body string
	err  error
}

func get(url string) <-chan getResult {
	out := make(chan getResult, 1)
	go func() {
		resp, err := http.Get(url)
		if err != nil {
			out <- getResult{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		out <- getResult{body: string(b), err: err}
	}()
	return out
}

func TestDrainHTTPServer_FinishesInFlightRequests(t *testing.T) {
	app, err := NewTestApplication(Options{})
	require.NoError(t, err)
	t.Cleanup(ResetTestApp)

	entered, release := make(chan struct{}), make(chan struct{})
	server, url := serveBlocking(t, entered, release)

	resp := get(url)
	<-entered

	drained := make(chan error, 1)
	go func() { drained <- DrainHTTPServer(context.Background(), app, server) }()

	close(release)

	r := <-resp
	require.NoError(t, r.err)
	assert.Equal(t, "done", r.body)
	assert.NoError(t, <-drained)
}

func TestDrainHTTPServer_ClosesConnectionsAtDeadline(t *testing.T) {
	app, err := NewTestApplication(Options{})
	require.NoError(t, err)
	t.Cleanup(ResetTestApp)

	entered, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) })
	server, url := serveBlocking(t, entered, release)

	resp := get(url)
	<-entered

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.ErrorIs(t, DrainHTTPServer(ctx, app, server), context.Canceled)
	assert.Error(t, (<-resp).err, "the stuck request is cut off")
}

func TestDrainHTTPServer_DrainDelayEndsAtDeadline(t *testing.T) {
	app, err := NewTestApplication(Options{})
	require.NoError(t, err)
	t.Cleanup(ResetTestApp)
	app.Config().Set("shutdown.drain_delay", "1h")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.NoError(t, DrainHTTPServer(ctx, app, &http.Server{}))
}

func TestWebService_StopContextWhenNotRunning(t *testing.T) {
	assert.NoError(t, (&WebService{}).StopContext(context.Background()))
}
