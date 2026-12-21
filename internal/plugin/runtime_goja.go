package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/dop251/goja"
)

const (
	jsLoadTimeout = 1000 * time.Millisecond
	jsCallTimeout = 250 * time.Millisecond
)

var errJSTimeout = errors.New("js plugin execution timed out")

// jsRuntime hosts a single external JS plugin inside a sandboxed, pure-Go goja VM.
type jsRuntime struct {
	mu       sync.Mutex
	pluginID string
	vm       *goja.Runtime
	renderFn goja.Callable
	actionFn goja.Callable
	storage  *pluginStorage
	closed   bool
}

// NewJSRuntime loads and initializes a JS plugin from p.Dir / p.Manifest.Entry.
// It exposes a permission-gated `host` object and resolves `render` (required)
// and `onAction` / `handleAction` (optional) from either global scope or
// CommonJS `module.exports` / `exports`.
func NewJSRuntime(p *LoadedPlugin) (Runtime, error) {
	if p == nil {
		return nil, errors.New("nil plugin")
	}
	entryPath := filepath.Join(p.Dir, filepath.FromSlash(p.Manifest.Entry))
	src, err := os.ReadFile(entryPath)
	if err != nil {
		return nil, fmt.Errorf("read js entry %q: %w", p.Manifest.Entry, err)
	}

	vm := goja.New()
	vm.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))
	store := newPluginStorage(p)

	// Provide minimal CommonJS module/exports wrapper so plugins work with
	// either `module.exports = { render, onAction }` or global functions.
	exports := vm.NewObject()
	module := vm.NewObject()
	_ = module.Set("exports", exports)
	_ = vm.Set("exports", exports)
	_ = vm.Set("module", module)

	// Minimal permission-gated host bridge.
	host := vm.NewObject()
	_ = host.Set("pluginId", p.Manifest.ID)
	_ = host.Set("pluginName", p.Manifest.Name)
	_ = host.Set("hasPermission", func(name string) bool {
		return p.Manifest.hasPermission(name)
	})
	_ = host.Set("nowUnix", func() int64 {
		return time.Now().Unix()
	})
	_ = host.Set("log", func(msg string) {
		log.Printf("[plugin:%s] %s", p.Manifest.ID, clipLog(msg))
	})
	storageObj := vm.NewObject()
	_ = storageObj.Set("get", func(key string) any {
		v, ok, err := store.get(key)
		if err != nil || !ok {
			return nil
		}
		return v
	})
	_ = storageObj.Set("set", func(key, val string) bool {
		return store.set(key, val) == nil
	})
	_ = storageObj.Set("remove", func(key string) bool {
		return store.remove(key) == nil
	})
	_ = host.Set("storage", storageObj)
	_ = vm.Set("host", host)

	rt := &jsRuntime{
		pluginID: p.Manifest.ID,
		vm:       vm,
		storage:  store,
	}

	if err := rt.runWithTimeout(jsLoadTimeout, func() error {
		_, err := vm.RunString(string(src))
		return err
	}); err != nil {
		return nil, fmt.Errorf("init js plugin %q: %w", p.Manifest.ID, err)
	}

	renderFn, ok := resolveJSFunc(vm, module, "render")
	if !ok {
		return nil, fmt.Errorf("js plugin %q must export render(ctx)", p.Manifest.ID)
	}
	rt.renderFn = renderFn
	if actFn, ok := resolveJSFunc(vm, module, "onAction", "handleAction"); ok {
		rt.actionFn = actFn
	}
	return rt, nil
}

func resolveJSFunc(vm *goja.Runtime, module *goja.Object, names ...string) (goja.Callable, bool) {
	if expVal := module.Get("exports"); expVal != nil && !goja.IsUndefined(expVal) && !goja.IsNull(expVal) {
		expObj := expVal.ToObject(vm)
		for _, n := range names {
			if fn, ok := goja.AssertFunction(expObj.Get(n)); ok {
				return fn, true
			}
		}
	}
	for _, n := range names {
		if fn, ok := goja.AssertFunction(vm.Get(n)); ok {
			return fn, true
		}
	}
	return nil, false
}

func (r *jsRuntime) runWithTimeout(timeout time.Duration, fn func() error) (retErr error) {
	r.vm.ClearInterrupt()
	timer := time.AfterFunc(timeout, func() {
		r.vm.Interrupt(errJSTimeout)
	})
	defer func() {
		timer.Stop()
		r.vm.ClearInterrupt()
		if rec := recover(); rec != nil {
			retErr = fmt.Errorf("js panic: %v", rec)
		}
	}()
	return fn()
}

func (r *jsRuntime) Render(ctx RenderContext) (Node, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.vm == nil || r.renderFn == nil {
		return Node{}, errors.New("js runtime closed")
	}

	var raw []byte
	err := r.runWithTimeout(jsCallTimeout, func() error {
		ctxVal := r.vm.ToValue(ctx)
		res, callErr := r.renderFn(goja.Undefined(), ctxVal)
		if callErr != nil {
			return callErr
		}
		if res == nil || goja.IsUndefined(res) || goja.IsNull(res) {
			return errors.New("render(ctx) returned empty value")
		}
		var mErr error
		raw, mErr = json.Marshal(res.Export())
		return mErr
	})
	if err != nil {
		return Node{}, err
	}
	if len(raw) > maxOutputBytes {
		return Node{}, fmt.Errorf("js render output exceeds %d bytes", maxOutputBytes)
	}
	var node Node
	if err := json.Unmarshal(raw, &node); err != nil {
		return Node{}, fmt.Errorf("invalid node json from js plugin: %w", err)
	}
	if node.Type == "" {
		return Node{}, errors.New("js render node missing type")
	}
	return node, nil
}

func (r *jsRuntime) HandleAction(ev ActionEvent) (ActionResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.vm == nil {
		return ActionResult{}, errors.New("js runtime closed")
	}
	if r.actionFn == nil {
		return ActionResult{}, nil
	}

	var raw []byte
	err := r.runWithTimeout(jsCallTimeout, func() error {
		evVal := r.vm.ToValue(ev)
		res, callErr := r.actionFn(goja.Undefined(), evVal)
		if callErr != nil {
			return callErr
		}
		if res == nil || goja.IsUndefined(res) || goja.IsNull(res) {
			return nil
		}
		var mErr error
		raw, mErr = json.Marshal(res.Export())
		return mErr
	})
	if err != nil {
		return ActionResult{}, err
	}
	if len(raw) == 0 {
		return ActionResult{}, nil
	}
	if len(raw) > maxOutputBytes {
		return ActionResult{}, fmt.Errorf("js action output exceeds %d bytes", maxOutputBytes)
	}
	var out ActionResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return ActionResult{}, fmt.Errorf("invalid action result json from js plugin: %w", err)
	}
	return out, nil
}

func (r *jsRuntime) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.renderFn = nil
	r.actionFn = nil
	r.vm = nil
	return nil
}
