package plugin

// Node mirrors mygo/ui declarative layout primitives so JS and Wasm plugins
// share one identical, theme-aware, natively rendered widget tree protocol.
type Node struct {
	Type        string    `json:"type"`                  // "row", "column", "box", "text", "icon", "progress", "button", "checkbox", "input", "webview", "divider", "spacer", "canvas"
	Text        string    `json:"text,omitempty"`        // text content, input value, or button/checkbox label
	Placeholder string    `json:"placeholder,omitempty"` // hint text for "input" nodes
	URL         string    `json:"url,omitempty"`         // target http/https URL for "webview" nodes
	Icon        string    `json:"icon,omitempty"`        // semantic icon token (e.g. "clock", "sun", "sparkles", "layers", "check")
	Value       float64   `json:"value,omitempty"`       // 0..1 progress value
	Checked     bool      `json:"checked,omitempty"`     // checkbox state
	Action      string    `json:"action,omitempty"`      // interactive callback identifier (or input field key)
	Payload     string    `json:"payload,omitempty"`     // optional payload passed back on action
	Style       NodeStyle `json:"style,omitempty"`       // layout and visual styling mirroring mygo/style
	Children    []Node    `json:"children,omitempty"`    // child nodes for containers
	Draw        []DrawCmd `json:"draw,omitempty"`        // flat 2D GPU primitives for "canvas" nodes (ideal for Wasm!)
}

// NodeStyle mirrors common mygo/style attributes and TinadecUI semantic color tokens.
type NodeStyle struct {
	Width       float32 `json:"width,omitempty"`
	Height      float32 `json:"height,omitempty"`
	Grow        float32 `json:"grow,omitempty"`
	Padding     float32 `json:"padding,omitempty"`
	PaddingX    float32 `json:"paddingX,omitempty"`
	PaddingY    float32 `json:"paddingY,omitempty"`
	Gap         float32 `json:"gap,omitempty"`
	Radius      float32 `json:"radius,omitempty"`
	Background  string  `json:"background,omitempty"`  // semantic token ("panel", "raised", "accent") or #RRGGBB / #RRGGBBAA
	BorderColor string  `json:"borderColor,omitempty"` // semantic token or hex
	BorderWidth float32 `json:"borderWidth,omitempty"`
	Align       string  `json:"align,omitempty"`   // "start", "center", "end", "stretch"
	Justify     string  `json:"justify,omitempty"` // "start", "center", "end", "between"
	FontSize    float32 `json:"fontSize,omitempty"`
	FontWeight  string  `json:"fontWeight,omitempty"` // "normal", "medium", "semibold", "bold"
	Color       string  `json:"color,omitempty"`      // semantic token ("primary", "secondary", "muted", "accent", "danger") or hex
	SingleLine  bool    `json:"singleLine,omitempty"`
	Opacity     float32 `json:"opacity,omitempty"` // 0 defaults to 1.0 unless explicit via SetOpacity? 0 means unset
	Dimmed      bool    `json:"dimmed,omitempty"`
}

// DrawCmd defines one flat 2D vector drawing primitive rendered directly onto
// the GPU painter (optimized for high-frequency Wasm dials, waveforms, and charts).
type DrawCmd struct {
	Op          string  `json:"op"` // "rect", "fillRect", "dashedRect", "circle", "fillCircle", "line"
	X           float32 `json:"x,omitempty"`
	Y           float32 `json:"y,omitempty"`
	W           float32 `json:"w,omitempty"`
	H           float32 `json:"h,omitempty"`
	X2          float32 `json:"x2,omitempty"`
	Y2          float32 `json:"y2,omitempty"`
	R           float32 `json:"r,omitempty"`
	Radius      float32 `json:"radius,omitempty"`
	StrokeWidth float32 `json:"strokeWidth,omitempty"`
	Color       string  `json:"color,omitempty"`
}

// RenderContext provides runtime state, exact pixel box, and instance config
// to a plugin widget on render.
type RenderContext struct {
	PluginID string            `json:"pluginId"`
	WidgetID string            `json:"widgetId"`
	SlotID   string            `json:"slotId"`
	ItemID   string            `json:"itemId"`
	Width    float32           `json:"width"`
	Height   float32           `json:"height"`
	ColSpan  int               `json:"colSpan"`
	RowSpan  int               `json:"rowSpan"`
	Dark     bool              `json:"dark"`
	NowUnix  int64             `json:"nowUnix"`
	Config   map[string]string `json:"config,omitempty"`
}

// WindowRequest asks the host to open (or focus) a standalone native window
// whose content is rendered entirely by the plugin.
type WindowRequest struct {
	ID      string            `json:"id"`
	Title   string            `json:"title"`
	Width   int               `json:"width,omitempty"`
	Height  int               `json:"height,omitempty"`
	Payload string            `json:"payload,omitempty"`
	Config  map[string]string `json:"config,omitempty"`
}

// WindowContext is passed to a plugin's renderWindow(ctx) callback.
type WindowContext struct {
	PluginID string            `json:"pluginId"`
	WindowID string            `json:"windowId"`
	Title    string            `json:"title"`
	Width    float32           `json:"width"`
	Height   float32           `json:"height"`
	Dark     bool              `json:"dark"`
	NowUnix  int64             `json:"nowUnix"`
	Payload  string            `json:"payload,omitempty"`
	Config   map[string]string `json:"config,omitempty"`
	Inputs   map[string]string `json:"inputs,omitempty"`
}

// WindowActionEvent is passed to a plugin's onWindowAction(ev) callback.
type WindowActionEvent struct {
	WindowID string            `json:"windowId"`
	Action   string            `json:"action"`
	Payload  string            `json:"payload,omitempty"`
	Config   map[string]string `json:"config,omitempty"`
	Inputs   map[string]string `json:"inputs,omitempty"`
}

// ActionEvent describes a user interaction (button click, checkbox toggle, etc.)
// dispatched back to the plugin runtime.
type ActionEvent struct {
	WidgetID string            `json:"widgetId"`
	SlotID   string            `json:"slotId"`
	ItemID   string            `json:"itemId"`
	Action   string            `json:"action"`
	Payload  string            `json:"payload,omitempty"`
	Config   map[string]string `json:"config,omitempty"`
}

// ActionResult carries optional instance config patches, window actions, and user feedback toast.
type ActionResult struct {
	ConfigPatch    map[string]string `json:"configPatch,omitempty"`
	Toast          string            `json:"toast,omitempty"`
	OpenWindow     *WindowRequest    `json:"openWindow,omitempty"`
	CloseWindow    string            `json:"closeWindow,omitempty"`
	RefreshWidgets bool              `json:"refreshWidgets,omitempty"`
}

// HostHooks lets the host app wire native window opening, closing, URL opening,
// and live widget refresh callbacks without coupling internal/plugin to UI code.
type HostHooks struct {
	OpenWindow     func(pluginID string, req WindowRequest)
	CloseWindow    func(pluginID, windowID string)
	OpenURL        func(url string)
	OpenDownloads  func()
	ReloadWebView  func(pluginID, target string)
	RefreshWidgets func(pluginID string)
}

// Runtime is implemented uniformly by JS (goja) and Wasm (wazero) adapters.
type Runtime interface {
	Render(ctx RenderContext) (Node, error)
	HandleAction(ev ActionEvent) (ActionResult, error)
	Close() error
}

// WindowRuntime is optionally implemented by runtimes that support plugin-defined
// standalone native windows (JS supports it directly; Wasm can trigger windows via
// ActionResult.OpenWindow as well).
type WindowRuntime interface {
	RenderWindow(ctx WindowContext) (Node, error)
	HandleWindowAction(ev WindowActionEvent) (ActionResult, error)
}

// RuntimeFactory constructs a Runtime instance for a validated enabled plugin.
type RuntimeFactory func(p *LoadedPlugin) (Runtime, error)
