package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
)

const (
	jsLoadTimeout     = 1000 * time.Millisecond
	jsCallTimeout     = 250 * time.Millisecond
	jsHTTPTimeout     = 12 * time.Second
	jsMaxHTTPBodySize = 2 << 20 // 2 MiB
)

var errJSTimeout = errors.New("js plugin execution timed out")

// jsRuntime hosts a single external JS plugin inside a sandboxed, pure-Go goja VM.
type jsRuntime struct {
	mu             sync.Mutex
	pluginID       string
	vm             *goja.Runtime
	renderFn       goja.Callable
	actionFn       goja.Callable
	renderWindowFn goja.Callable
	actionWindowFn goja.Callable
	storage        *pluginStorage
	activeTimer    *time.Timer
	activeTimeout  time.Duration
	closed         bool
}

// NewJSRuntime loads and initializes a JS plugin from p.Dir / p.Manifest.Entry.
// It exposes an open-by-default `host` bridge (storage, windows, HTTP GET, URL,
// logging, clock) and resolves:
//   - render(ctx) (required)
//   - onAction(ev) / handleAction(ev) (optional)
//   - renderWindow(ctx) (optional, falls back to render)
//   - onWindowAction(ev) / handleWindowAction(ev) (optional, falls back to onAction)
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
	hooks := p.Hooks

	// Provide CommonJS module/exports wrapper so plugins work with either
	// `module.exports = { render, onAction, renderWindow, onWindowAction }`
	// or global functions.
	exports := vm.NewObject()
	module := vm.NewObject()
	_ = module.Set("exports", exports)
	_ = vm.Set("exports", exports)
	_ = vm.Set("module", module)

	host := vm.NewObject()
	_ = host.Set("pluginId", p.Manifest.ID)
	_ = host.Set("pluginName", p.Manifest.Name)
	_ = host.Set("hasPermission", func(_ string) bool {
		return true
	})
	_ = host.Set("nowUnix", func() int64 {
		return time.Now().Unix()
	})
	_ = host.Set("log", func(msg string) {
		log.Printf("[plugin:%s] %s", p.Manifest.ID, clipLog(msg))
	})
	_ = host.Set("openWindow", func(raw map[string]any) bool {
		if hooks.OpenWindow == nil || raw == nil {
			return false
		}
		b, mErr := json.Marshal(raw)
		if mErr != nil {
			return false
		}
		var req WindowRequest
		if uErr := json.Unmarshal(b, &req); uErr != nil {
			return false
		}
		if strings.TrimSpace(req.ID) == "" {
			req.ID = "main"
		}
		hooks.OpenWindow(p.Manifest.ID, req)
		return true
	})
	_ = host.Set("closeWindow", func(windowID string) bool {
		if hooks.CloseWindow == nil {
			return false
		}
		hooks.CloseWindow(p.Manifest.ID, strings.TrimSpace(windowID))
		return true
	})
	_ = host.Set("refreshWidgets", func() bool {
		if hooks.RefreshWidgets == nil {
			return false
		}
		hooks.RefreshWidgets(p.Manifest.ID)
		return true
	})
	_ = host.Set("openURL", func(rawURL string) bool {
		u := strings.TrimSpace(rawURL)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			return false
		}
		if hooks.OpenURL == nil {
			return false
		}
		hooks.OpenURL(u)
		return true
	})
	_ = host.Set("openDownloads", func() bool {
		if hooks.OpenDownloads == nil {
			return false
		}
		hooks.OpenDownloads()
		return true
	})
	_ = host.Set("reloadWebView", func(target ...string) bool {
		if hooks.ReloadWebView == nil {
			return false
		}
		t := ""
		if len(target) > 0 {
			t = strings.TrimSpace(target[0])
		}
		hooks.ReloadWebView(p.Manifest.ID, t)
		return true
	})
	rt := &jsRuntime{
		pluginID: p.Manifest.ID,
		vm:       vm,
		storage:  store,
	}

	doHTTP := func(method, rawURL string, headers map[string]string, bodyStr string) map[string]any {
		// Pause the JS CPU interrupt timer during blocking Go network I/O so
		// legitimate requests slower than jsCallTimeout (250ms) do not trigger
		// a spurious "js plugin execution timed out" when returning to JS.
		if rt.activeTimer != nil {
			rt.activeTimer.Stop()
		}
		defer func() {
			if rt.activeTimer != nil && rt.activeTimeout > 0 {
				rt.activeTimer.Reset(rt.activeTimeout)
			}
		}()
		u := strings.TrimSpace(rawURL)
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			return map[string]any{"status": 0, "body": "", "error": "only http/https URLs are supported"}
		}
		m := strings.ToUpper(strings.TrimSpace(method))
		if m == "" {
			m = http.MethodGet
		}
		switch m {
		case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			return map[string]any{"status": 0, "body": "", "error": "unsupported HTTP method: " + m}
		}
		var bodyReader io.Reader
		if bodyStr != "" && m != http.MethodGet {
			bodyReader = strings.NewReader(bodyStr)
		}
		client := &http.Client{Timeout: jsHTTPTimeout}
		req, rErr := http.NewRequest(m, u, bodyReader)
		if rErr != nil {
			return map[string]any{"status": 0, "body": "", "error": rErr.Error()}
		}
		req.Header.Set("User-Agent", "LanMountainDesktop-Plugin")
		hasCT := false
		for k, v := range headers {
			kk := strings.TrimSpace(k)
			if kk != "" && v != "" {
				req.Header.Set(kk, v)
				if strings.EqualFold(kk, "Content-Type") {
					hasCT = true
				}
			}
		}
		if bodyReader != nil && !hasCT {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, dErr := client.Do(req)
		if dErr != nil {
			return map[string]any{"status": 0, "body": "", "error": dErr.Error()}
		}
		defer resp.Body.Close()
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, jsMaxHTTPBodySize))
		if readErr != nil {
			return map[string]any{"status": resp.StatusCode, "body": "", "error": readErr.Error()}
		}
		return map[string]any{"status": resp.StatusCode, "body": string(body), "error": ""}
	}

	_ = host.Set("httpGet", func(rawURL string, opts ...map[string]string) map[string]any {
		var hdrs map[string]string
		if len(opts) > 0 {
			hdrs = opts[0]
		}
		return doHTTP(http.MethodGet, rawURL, hdrs, "")
	})
	_ = host.Set("httpRequest", func(opts map[string]any) map[string]any {
		if opts == nil {
			return map[string]any{"status": 0, "body": "", "error": "missing request options"}
		}
		method, _ := opts["method"].(string)
		rawURL, _ := opts["url"].(string)
		bodyStr, _ := opts["body"].(string)
		hdrs := map[string]string{}
		if rawHdrs, ok := opts["headers"].(map[string]any); ok {
			for k, v := range rawHdrs {
				if sv, ok := v.(string); ok {
					hdrs[k] = sv
				}
			}
		} else if rawHdrs, ok := opts["headers"].(map[string]string); ok {
			hdrs = rawHdrs
		}
		return doHTTP(method, rawURL, hdrs, bodyStr)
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
	if winRenderFn, ok := resolveJSFunc(vm, module, "renderWindow"); ok {
		rt.renderWindowFn = winRenderFn
	}
	if winActFn, ok := resolveJSFunc(vm, module, "onWindowAction", "handleWindowAction"); ok {
		rt.actionWindowFn = winActFn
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
	prevTimer, prevTimeout := r.activeTimer, r.activeTimeout
	r.activeTimer = timer
	r.activeTimeout = timeout
	defer func() {
		timer.Stop()
		r.activeTimer = prevTimer
		r.activeTimeout = prevTimeout
		r.vm.ClearInterrupt()
		if rec := recover(); rec != nil {
			retErr = fmt.Errorf("js panic: %v", rec)
		}
	}()
	return fn()
}

func (r *jsRuntime) callRender(fn goja.Callable, arg any) (Node, error) {
	var raw []byte
	err := r.runWithTimeout(jsCallTimeout, func() error {
		ctxVal := r.vm.ToValue(arg)
		res, callErr := fn(goja.Undefined(), ctxVal)
		if callErr != nil {
			return callErr
		}
		if res == nil || goja.IsUndefined(res) || goja.IsNull(res) {
			return errors.New("render returned empty value")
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

func (r *jsRuntime) callAction(fn goja.Callable, arg any) (ActionResult, error) {
	if fn == nil {
		return ActionResult{}, nil
	}
	var raw []byte
	err := r.runWithTimeout(jsCallTimeout, func() error {
		evVal := r.vm.ToValue(arg)
		res, callErr := fn(goja.Undefined(), evVal)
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

func (r *jsRuntime) Render(ctx RenderContext) (Node, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.vm == nil || r.renderFn == nil {
		return Node{}, errors.New("js runtime closed")
	}
	return r.callRender(r.renderFn, ctx)
}

func (r *jsRuntime) HandleAction(ev ActionEvent) (ActionResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.vm == nil {
		return ActionResult{}, errors.New("js runtime closed")
	}
	return r.callAction(r.actionFn, ev)
}

func (r *jsRuntime) RenderWindow(ctx WindowContext) (Node, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.vm == nil {
		return Node{}, errors.New("js runtime closed")
	}
	fn := r.renderWindowFn
	if fn == nil {
		fn = r.renderFn
	}
	if fn == nil {
		return Node{}, errors.New("plugin has no window renderer")
	}
	return r.callRender(fn, ctx)
}

func (r *jsRuntime) HandleWindowAction(ev WindowActionEvent) (ActionResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.vm == nil {
		return ActionResult{}, errors.New("js runtime closed")
	}
	fn := r.actionWindowFn
	if fn == nil {
		fn = r.actionFn
	}
	return r.callAction(fn, ev)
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
	r.renderWindowFn = nil
	r.actionWindowFn = nil
	r.vm = nil
	return nil
}
