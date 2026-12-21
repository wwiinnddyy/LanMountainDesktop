//go:build wasip1 && wasm

package main

import (
	"encoding/json"
	"math"
	"strconv"
	"unsafe"
)

// Keep a simple pinned buffer map so GC never collects memory handed to the host.
var pinned = map[uint32][]byte{}

//go:wasmexport alloc
func alloc(size uint32) uint32 {
	if size == 0 {
		size = 1
	}
	buf := make([]byte, size)
	ptr := uint32(uintptr(unsafe.Pointer(&buf[0])))
	pinned[ptr] = buf
	return ptr
}

//go:wasmexport free
func free(ptr, _ uint32) {
	delete(pinned, ptr)
}

func readBytes(ptr, length uint32) []byte {
	if length == 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(uintptr(ptr))), int(length))
}

func returnBytes(b []byte) uint64 {
	if len(b) == 0 {
		return 0
	}
	ptr := alloc(uint32(len(b)))
	copy(readBytes(ptr, uint32(len(b))), b)
	return (uint64(ptr) << 32) | uint64(len(b))
}

type renderCtx struct {
	Width   float32           `json:"width"`
	Height  float32           `json:"height"`
	Dark    bool              `json:"dark"`
	NowUnix int64             `json:"nowUnix"`
	Config  map[string]string `json:"config"`
}

type actionEvent struct {
	Action string            `json:"action"`
	Config map[string]string `json:"config"`
}

type actionResult struct {
	ConfigPatch map[string]string `json:"configPatch,omitempty"`
	Toast       string            `json:"toast,omitempty"`
}

type drawCmd struct {
	Op     string  `json:"op"`
	X      float32 `json:"x,omitempty"`
	Y      float32 `json:"y,omitempty"`
	W      float32 `json:"w,omitempty"`
	H      float32 `json:"h,omitempty"`
	Radius float32 `json:"radius,omitempty"`
	Color  string  `json:"color,omitempty"`
}

type nodeStyle struct {
	Width      float32 `json:"width,omitempty"`
	Height     float32 `json:"height,omitempty"`
	Grow       float32 `json:"grow,omitempty"`
	Padding    float32 `json:"padding,omitempty"`
	Gap        float32 `json:"gap,omitempty"`
	Align      string  `json:"align,omitempty"`
	Justify    string  `json:"justify,omitempty"`
	FontSize   float32 `json:"fontSize,omitempty"`
	FontWeight string  `json:"fontWeight,omitempty"`
	Color      string  `json:"color,omitempty"`
	SingleLine bool    `json:"singleLine,omitempty"`
}

type node struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	Icon     string    `json:"icon,omitempty"`
	Action   string    `json:"action,omitempty"`
	Style    nodeStyle `json:"style,omitempty"`
	Children []node    `json:"children,omitempty"`
	Draw     []drawCmd `json:"draw,omitempty"`
}

//go:wasmexport render
func render(ptr, length uint32) uint64 {
	var ctx renderCtx
	_ = json.Unmarshal(readBytes(ptr, length), &ctx)

	title := ctx.Config["title"]
	if title == "" {
		title = "脉冲监视"
	}
	accent := ctx.Config["accent"]
	if accent == "" {
		accent = "#10b981"
	}
	bars := 12
	if n, err := strconv.Atoi(ctx.Config["bars"]); err == nil && n >= 6 && n <= 18 {
		bars = n
	}
	phase := 0
	if p, err := strconv.Atoi(ctx.Config["phase"]); err == nil {
		phase = p
	}

	canvasW := ctx.Width - 22
	if canvasW < 72 {
		canvasW = 100
	}
	canvasH := ctx.Height - 76
	if canvasH < 28 {
		canvasH = 28
	} else if canvasH > 64 {
		canvasH = 64
	}
	gap := float32(3)
	barW := (canvasW - gap*float32(bars-1)) / float32(bars)
	if barW < 2.5 {
		barW = 2.5
	}

	cmds := make([]drawCmd, 0, bars)
	t := float64(ctx.NowUnix) + float64(phase)*1.3
	for i := 0; i < bars; i++ {
		v := 0.25 + 0.72*math.Abs(math.Sin(t*0.7+float64(i)*0.55))
		bh := float32(v) * canvasH
		if bh < 4 {
			bh = 4
		}
		cmds = append(cmds, drawCmd{
			Op:     "fillRect",
			X:      float32(i) * (barW + gap),
			Y:      canvasH - bh,
			W:      barW,
			H:      bh,
			Radius: barW / 2,
			Color:  accent,
		})
	}

	root := node{
		Type:  "column",
		Style: nodeStyle{Padding: 11, Gap: 4, Grow: 1, Justify: "between"},
		Children: []node{
			{
				Type:  "row",
				Style: nodeStyle{Align: "center", Justify: "between", Gap: 4},
				Children: []node{
					{
						Type:  "row",
						Style: nodeStyle{Align: "center", Gap: 4, Grow: 1},
						Children: []node{
							{Type: "icon", Icon: "activity", Style: nodeStyle{Width: 13, Color: accent}},
							{Type: "text", Text: title, Style: nodeStyle{FontSize: 12, FontWeight: "semibold", Color: "secondary", SingleLine: true}},
						},
					},
					{Type: "text", Text: "WASM", Style: nodeStyle{FontSize: 9.5, FontWeight: "bold", Color: "muted", SingleLine: true}},
				},
			},
			{
				Type:  "canvas",
				Style: nodeStyle{Height: canvasH},
				Draw:  cmds,
			},
			{
				Type:  "row",
				Style: nodeStyle{Align: "center", Justify: "between", Gap: 6},
				Children: []node{
					{Type: "text", Text: "#" + strconv.Itoa(phase), Style: nodeStyle{FontSize: 10.5, FontWeight: "medium", Color: "muted", SingleLine: true}},
					{Type: "button", Text: "切换节奏", Action: "step"},
				},
			},
		},
	}

	out, _ := json.Marshal(root)
	return returnBytes(out)
}

//go:wasmexport on_action
func onAction(ptr, length uint32) uint64 {
	var ev actionEvent
	_ = json.Unmarshal(readBytes(ptr, length), &ev)
	if ev.Action != "step" {
		return 0
	}
	phase := 0
	if p, err := strconv.Atoi(ev.Config["phase"]); err == nil {
		phase = p
	}
	next := (phase + 1) % 8
	out, _ := json.Marshal(actionResult{
		ConfigPatch: map[string]string{"phase": strconv.Itoa(next)},
		Toast:       "波形节奏 #" + strconv.Itoa(next),
	})
	return returnBytes(out)
}

func main() {}
