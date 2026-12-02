package autoload

import (
	"reflect"
	"testing"

	installedImpl "cnb.cool/mliev/dwz/dwz-server/v2/pkg/service/installed/impl"
	"cnb.cool/mliev/open/go-web/pkg/container"
	httpInterfaces "cnb.cool/mliev/open/go-web/pkg/server/http_server/interfaces"
)

type dispatchStubContext struct {
	httpInterfaces.RouterContextInterface
	method     string
	path       string
	nextCalled bool
	aborted    bool
}

func (d *dispatchStubContext) Method() string { return d.method }
func (d *dispatchStubContext) Path() string   { return d.path }
func (d *dispatchStubContext) Next()          { d.nextCalled = true }
func (d *dispatchStubContext) Abort()         { d.aborted = true }
func (d *dispatchStubContext) Set(string, any) {
}

func TestShortCodeDispatchPassesThroughWhenNotInstalled(t *testing.T) {
	container.ResetAll()
	t.Cleanup(func() { container.ResetAll() })

	inst := &installedImpl.Installed{}
	inst.SetInstalled(false)
	container.Register(container.NewSimpleProviderWithPriority(reflect.TypeFor[*installedImpl.Installed](), inst, 900))

	mw := shortCodeDispatch()
	ctx := &dispatchStubContext{method: "GET", path: "/abc123"}
	mw(ctx)

	if !ctx.nextCalled || ctx.aborted {
		t.Fatalf("expected pre-install /abc123 to pass through to InstallMiddleware, got nextCalled=%v aborted=%v", ctx.nextCalled, ctx.aborted)
	}
}
