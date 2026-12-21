package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const (
	wasmCallTimeout    = 250 * time.Millisecond
	wasmMaxMemoryPages = 256     // 16 MiB ceiling per plugin module (64 KiB/page)
	maxOutputBytes     = 1 << 20 // 1 MiB JSON output ceiling shared by JS & Wasm
)

// wasmRuntime hosts a single external Wasm plugin inside a sandboxed, pure-Go
// wazero runtime (zero CGO, cross-platform).
//
// Module ABI:
//   - Export `memory`
//   - Export `alloc(size i32) -> i32` (or `lmd_alloc`)
//   - Optional export `free(ptr i32, size i32)` (or `lmd_free`)
//   - Export `render(ptr i32, len i32) -> i64` (or `lmd_render`):
//     returns packed `(outPtr << 32) | outLen` referencing UTF-8 JSON Node.
//   - Optional export `on_action(ptr i32, len i32) -> i64` (or `handle_action` / `lmd_on_action`):
//     returns packed `(outPtr << 32) | outLen` referencing UTF-8 JSON ActionResult (or 0).
//
// Optional host imports under module `"lmd"`:
//   - `host_log(ptr i32, len i32)`
//   - `host_now_unix() -> i64`
//   - `host_storage_get(keyPtr, keyLen, outPtr, outCap i32) -> i32`
//   - `host_storage_set(keyPtr, keyLen, valPtr, valLen i32) -> i32`
//
// WASI `wasi_snapshot_preview1` is instantiated with zero host mounts, env vars,
// or args so Go (`GOOS=wasip1 GOARCH=wasm -buildmode=c-shared`), TinyGo, Rust
// (`wasm32-wasip1`), and Zig reactor modules work safely out of the box.
type wasmRuntime struct {
	mu       sync.Mutex
	pluginID string
	rt       wazero.Runtime
	mod      api.Module
	allocFn  api.Function
	freeFn   api.Function
	renderFn api.Function
	actionFn api.Function
	storage  *pluginStorage
	closed   bool
}

// NewWasmRuntime loads, compiles, and instantiates a sandboxed Wasm plugin module.
func NewWasmRuntime(p *LoadedPlugin) (Runtime, error) {
	if p == nil {
		return nil, errors.New("nil plugin")
	}
	entryPath := filepath.Join(p.Dir, filepath.FromSlash(p.Manifest.Entry))
	wasmBytes, err := os.ReadFile(entryPath)
	if err != nil {
		return nil, fmt.Errorf("read wasm entry %q: %w", p.Manifest.Entry, err)
	}

	initCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cfg := wazero.NewRuntimeConfig().
		WithCloseOnContextDone(true).
		WithMemoryLimitPages(wasmMaxMemoryPages)
	rt := wazero.NewRuntimeWithConfig(initCtx, cfg)
	store := newPluginStorage(p)

	// Empty WASI sandbox: zero filesystem mounts, zero env, zero args.
	if _, err := wasi_snapshot_preview1.NewBuilder(rt).Instantiate(initCtx); err != nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("init wasi sandbox: %w", err)
	}

	// Minimal permission-gated host imports under module "lmd".
	if _, err := rt.NewHostModuleBuilder("lmd").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, m api.Module, ptr, length uint32) {
			if mem := m.Memory(); mem != nil {
				if b, ok := mem.Read(ptr, length); ok {
					log.Printf("[plugin:%s] %s", p.Manifest.ID, clipLog(string(b)))
				}
			}
		}).
		Export("host_log").
		NewFunctionBuilder().
		WithFunc(func() int64 {
			return time.Now().Unix()
		}).
		Export("host_now_unix").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, m api.Module, kPtr, kLen, outPtr, outCap uint32) int32 {
			mem := m.Memory()
			if mem == nil {
				return -1
			}
			kb, ok := mem.Read(kPtr, kLen)
			if !ok {
				return -1
			}
			val, found, err := store.get(string(kb))
			if err != nil || !found {
				return -1
			}
			vb := []byte(val)
			if uint32(len(vb)) > outCap {
				return -1
			}
			if !mem.Write(outPtr, vb) {
				return -1
			}
			return int32(len(vb))
		}).
		Export("host_storage_get").
		NewFunctionBuilder().
		WithFunc(func(_ context.Context, m api.Module, kPtr, kLen, vPtr, vLen uint32) int32 {
			mem := m.Memory()
			if mem == nil {
				return -1
			}
			kb, ok := mem.Read(kPtr, kLen)
			if !ok {
				return -1
			}
			vb, ok := mem.Read(vPtr, vLen)
			if !ok {
				return -1
			}
			if err := store.set(string(kb), string(vb)); err != nil {
				return -1
			}
			return 0
		}).
		Export("host_storage_set").
		Instantiate(initCtx); err != nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("init lmd host module: %w", err)
	}

	compiled, err := rt.CompileModule(initCtx, wasmBytes)
	if err != nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("compile wasm plugin %q: %w", p.Manifest.ID, err)
	}

	// Do not auto-run `_start` (reactor modules export `_initialize` or pure functions).
	modCfg := wazero.NewModuleConfig().WithName(p.Manifest.ID).WithStartFunctions("_initialize")
	mod, err := rt.InstantiateModule(initCtx, compiled, modCfg)
	if err != nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("instantiate wasm plugin %q: %w", p.Manifest.ID, err)
	}

	if mod.Memory() == nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("wasm plugin %q must export memory", p.Manifest.ID)
	}
	allocFn := findExportFunc(mod, "alloc", "lmd_alloc")
	if allocFn == nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("wasm plugin %q must export alloc(size)", p.Manifest.ID)
	}
	renderFn := findExportFunc(mod, "render", "lmd_render")
	if renderFn == nil {
		_ = rt.Close(context.Background())
		return nil, fmt.Errorf("wasm plugin %q must export render(ptr, len)", p.Manifest.ID)
	}

	return &wasmRuntime{
		pluginID: p.Manifest.ID,
		rt:       rt,
		mod:      mod,
		allocFn:  allocFn,
		freeFn:   findExportFunc(mod, "free", "lmd_free"),
		renderFn: renderFn,
		actionFn: findExportFunc(mod, "on_action", "handle_action", "lmd_on_action"),
		storage:  store,
	}, nil
}

func findExportFunc(mod api.Module, names ...string) api.Function {
	for _, n := range names {
		if fn := mod.ExportedFunction(n); fn != nil {
			return fn
		}
	}
	return nil
}

func (r *wasmRuntime) callJSON(fn api.Function, input any) (outBytes []byte, retErr error) {
	defer func() {
		if rec := recover(); rec != nil {
			retErr = fmt.Errorf("wasm panic: %v", rec)
		}
	}()

	inBytes, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), wasmCallTimeout)
	defer cancel()

	mem := r.mod.Memory()
	if mem == nil {
		return nil, errors.New("wasm memory unavailable")
	}

	inLen := uint32(len(inBytes))
	allocRes, err := r.allocFn.Call(ctx, uint64(inLen))
	if err != nil {
		return nil, fmt.Errorf("wasm alloc: %w", err)
	}
	if len(allocRes) == 0 {
		return nil, errors.New("wasm alloc returned no pointer")
	}
	inPtr := uint32(allocRes[0])
	if !mem.Write(inPtr, inBytes) {
		return nil, errors.New("wasm memory write out of bounds")
	}
	if r.freeFn != nil {
		defer func() { _, _ = r.freeFn.Call(context.Background(), uint64(inPtr), uint64(inLen)) }()
	}

	callRes, err := fn.Call(ctx, uint64(inPtr), uint64(inLen))
	if err != nil {
		return nil, fmt.Errorf("wasm call: %w", err)
	}
	if len(callRes) == 0 || callRes[0] == 0 {
		return nil, nil
	}
	packed := callRes[0]
	outPtr := uint32(packed >> 32)
	outLen := uint32(packed & 0xffffffff)
	if outLen == 0 {
		return nil, nil
	}
	if outLen > maxOutputBytes {
		return nil, fmt.Errorf("wasm output exceeds %d bytes", maxOutputBytes)
	}
	buf, ok := mem.Read(outPtr, outLen)
	if !ok {
		return nil, errors.New("wasm memory read out of bounds")
	}
	cp := make([]byte, len(buf))
	copy(cp, buf)
	if r.freeFn != nil {
		_, _ = r.freeFn.Call(context.Background(), uint64(outPtr), uint64(outLen))
	}
	return cp, nil
}

func (r *wasmRuntime) Render(ctx RenderContext) (Node, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.mod == nil || r.renderFn == nil {
		return Node{}, errors.New("wasm runtime closed")
	}
	raw, err := r.callJSON(r.renderFn, ctx)
	if err != nil {
		return Node{}, err
	}
	if len(raw) == 0 {
		return Node{}, errors.New("wasm render returned empty output")
	}
	var node Node
	if err := json.Unmarshal(raw, &node); err != nil {
		return Node{}, fmt.Errorf("invalid node json from wasm plugin: %w", err)
	}
	if node.Type == "" {
		return Node{}, errors.New("wasm render node missing type")
	}
	return node, nil
}

func (r *wasmRuntime) HandleAction(ev ActionEvent) (ActionResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.mod == nil {
		return ActionResult{}, errors.New("wasm runtime closed")
	}
	if r.actionFn == nil {
		return ActionResult{}, nil
	}
	raw, err := r.callJSON(r.actionFn, ev)
	if err != nil {
		return ActionResult{}, err
	}
	if len(raw) == 0 {
		return ActionResult{}, nil
	}
	var res ActionResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return ActionResult{}, fmt.Errorf("invalid action result json from wasm plugin: %w", err)
	}
	return res, nil
}

func (r *wasmRuntime) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	r.mod = nil
	r.allocFn = nil
	r.freeFn = nil
	r.renderFn = nil
	r.actionFn = nil
	if r.rt != nil {
		err := r.rt.Close(context.Background())
		r.rt = nil
		return err
	}
	return nil
}
