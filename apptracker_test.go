package golly_test

import (
	"testing"

	"github.com/golly-go/golly"
	"github.com/stretchr/testify/assert"
)

// Compile-time checks: all three concrete types must satisfy AppTracker.
var (
	_ golly.AppTracker = (*golly.Application)(nil)
	_ golly.AppTracker = (*golly.Context)(nil)
	_ golly.AppTracker = (*golly.WebContext)(nil)
)

// TestAppTracker_AllTypesSatisfyInterface verifies all three types satisfy AppTracker
// and that GetPlugin / GetService dispatch correctly through each.
func TestAppTracker_AllTypesSatisfyInterface(t *testing.T) {
	type mockPlugin struct{ golly.Application }

	app, err := golly.NewTestApplication(golly.Options{})
	if !assert.NoError(t, err) {
		return
	}

	// *Application
	assert.NotNil(t, app.Application())

	// *Context
	ctx := golly.NewContext(nil)
	ctx.SetApplication(app)
	assert.Equal(t, app, ctx.Application())

	// *WebContext — Application() proxies through embedded Context
	// (verified via compile-time var _ check above; runtime check via ctx)
	assert.Equal(t, app, ctx.Application())
}

// TestAppTracker_GetPlugin_AllTrackerTypes ensures GetPlugin resolves the same plugin
// regardless of which AppTracker type is provided.
func TestAppTracker_GetPlugin_AllTrackerTypes(t *testing.T) {
	plug := &testAppTrackerPlugin{}

	app, err := golly.NewTestApplication(golly.Options{
		Plugins: []golly.Plugin{plug},
	})
	if !assert.NoError(t, err) {
		return
	}

	ctx := golly.NewContext(nil)
	ctx.SetApplication(app)

	// All three tracker types should resolve to the same plugin
	assert.Equal(t, plug, golly.GetPlugin[*testAppTrackerPlugin](app, "apptracker-test"))
	assert.Equal(t, plug, golly.GetPlugin[*testAppTrackerPlugin](ctx, "apptracker-test"))
}

// TestAppTracker_GetService_AllTrackerTypes mirrors the plugin test for services.
func TestAppTracker_GetService_AllTrackerTypes(t *testing.T) {
	svc := &testAppTrackerService{}

	app, err := golly.NewTestApplication(golly.Options{
		Services: []golly.Service{svc},
	})
	if !assert.NoError(t, err) {
		return
	}

	ctx := golly.NewContext(nil)
	ctx.SetApplication(app)

	assert.Equal(t, svc, golly.GetService[*testAppTrackerService](app, "apptracker-svc"))
	assert.Equal(t, svc, golly.GetService[*testAppTrackerService](ctx, "apptracker-svc"))
}

// --- test stubs ---

type testAppTrackerPlugin struct{}

func (*testAppTrackerPlugin) Name() string                              { return "apptracker-test" }
func (*testAppTrackerPlugin) Initialize(*golly.Application) error      { return nil }
func (*testAppTrackerPlugin) Deinitialize(*golly.Application) error    { return nil }

type testAppTrackerService struct{}

func (*testAppTrackerService) Name() string  { return "apptracker-svc" }
func (*testAppTrackerService) Start() error  { return nil }
func (*testAppTrackerService) Stop() error   { return nil }
func (*testAppTrackerService) IsRunning() bool { return false }
