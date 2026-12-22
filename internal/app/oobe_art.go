package app

import (
	"math"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/grid"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const oobeMaxWidgets = 8

type oobeWidgetMorph struct {
	x, y, w, h float32
	alpha      float32
	tintKind   int // 0=clock, 1=weather, 2=note
}

// oobeArtState stores continuously interpolated parameters for the left-hand
// hand-drawn GPU vector stage inside OOBE. Every step change smoothly morphs
// mountain ridges, brand brackets, sun/moon orb, window frame, Dock pill,
// live template blocks, cloud/pin, and ink checkmark without hard cuts.
type oobeArtState struct {
	initialized bool
	lastNow     time.Time
	clock       float64

	// Global scene weights (0..1)
	mountainAlpha float32
	mountainYOff  float32
	bracketAlpha  float32
	bracketSpread float32
	orbX          float32
	orbY          float32
	orbR          float32
	moonMix       float32 // 0=sun rays, 1=crescent moon

	// Floating card / desktop monitor / board window morph
	frameX      float32
	frameY      float32
	frameW      float32
	frameH      float32
	frameRadius float32
	frameAlpha  float32
	dockAlpha   float32
	pageDots    float32
	glassSlash  float32
	swatchAlpha float32

	// Completion badge & weather cloud
	cloudAlpha float32
	cloudX     float32
	cloudY     float32
	checkAlpha float32
	checkTrim  float32

	// Live morphing widget wireframe blocks
	widgets [oobeMaxWidgets]oobeWidgetMorph
}

func newOOBEArtState() *oobeArtState {
	return &oobeArtState{}
}

func lerpf32(cur, target, alpha float32) float32 {
	return cur + (target-cur)*alpha
}

func clamp01f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (a *App) ensureOOBEArt() *oobeArtState {
	if a.oobeArt == nil {
		a.oobeArt = newOOBEArtState()
	}
	return a.oobeArt
}

func (st *oobeArtState) targetFor(step int, dark bool, material tinadecui.SurfaceMaterial, deskTpl, boardTpl grid.TemplateID, gridCfg grid.Config) oobeArtState {
	t := oobeArtState{
		orbX:          0.5,
		orbY:          0.38,
		orbR:          0.11,
		bracketSpread: 0.24,
	}
	if dark {
		t.moonMix = 1
	}

	// Helper to project a real template layout into normalized frame coords (0..1).
	fillTemplateWidgets := func(tplID grid.TemplateID, cw, ch float32, allowMulti bool) {
		tpl, ok := grid.LookupTemplate(tplID)
		if !ok || tpl.ID == grid.TemplateBlank {
			return
		}
		lay := gridCfg.ComputeLayout(cw, ch)
		slots, pages := grid.BuildTemplateSlots(tpl, lay, "art-", allowMulti)
		cols := float32(max(1, lay.Cols))
		rows := float32(max(1, lay.Rows))
		if pages > 1 {
			t.pageDots = 1
		}
		idx := 0
		for _, sl := range slots {
			if sl.Page != 0 || idx >= oobeMaxWidgets {
				continue
			}
			kind := 0
			switch sl.ActiveItem().Kind {
			case grid.StackItemKindWeather, grid.StackItemKindWeatherSquare, grid.StackItemKindWeatherHourly, grid.StackItemKindWeatherForecast:
				kind = 1
			case grid.StackItemKindMarkdownNote:
				kind = 2
			}
			t.widgets[idx] = oobeWidgetMorph{
				x:        float32(sl.Col) / cols,
				y:        float32(sl.Row) / rows,
				w:        float32(sl.ColSpan) / cols,
				h:        float32(sl.RowSpan) / rows,
				alpha:    1,
				tintKind: kind,
			}
			idx++
		}
	}

	switch step {
	case 0: // Welcome: serene hand-drawn mountain ridges + rising orb + brand brackets
		t.mountainAlpha = 1
		t.mountainYOff = 0
		t.bracketAlpha = 1
		t.bracketSpread = 0.23
		t.orbX = 0.52
		t.orbY = 0.42
		t.orbR = 0.105
		t.cloudAlpha = 0.65
		t.cloudX = 0.27
		t.cloudY = 0.29
		t.frameX, t.frameY, t.frameW, t.frameH = 0.24, 0.34, 0.52, 0.30
		t.frameRadius = 22
		t.frameAlpha = 0

	case 1: // Appearance: mountains soften away, sun/moon orb rises, floating material swatch card glides in
		t.mountainAlpha = 0.22
		t.mountainYOff = 0.12
		t.bracketAlpha = 0
		t.bracketSpread = 0.35
		t.orbX = 0.72
		t.orbY = 0.22
		t.orbR = 0.088
		t.frameX, t.frameY, t.frameW, t.frameH = 0.17, 0.35, 0.66, 0.38
		t.frameRadius = 22
		t.frameAlpha = 1
		t.swatchAlpha = 1
		if material != tinadecui.SurfaceMaterialNone {
			t.glassSlash = 1
		}
		t.cloudAlpha = 0.35
		t.cloudX = 0.22
		t.cloudY = 0.22

	case 2: // Desktop Mode template: wide desktop frame with live morphing template widgets
		t.mountainAlpha = 0.09
		t.mountainYOff = 0.18
		t.bracketAlpha = 0
		t.bracketSpread = 0.41
		t.orbX = 0.17
		t.orbY = 0.18
		t.orbR = 0.044
		t.frameX, t.frameY, t.frameW, t.frameH = 0.09, 0.29, 0.82, 0.44
		t.frameRadius = 14
		t.frameAlpha = 1
		t.dockAlpha = 0.9
		if material != tinadecui.SurfaceMaterialNone {
			t.glassSlash = 0.55
		}
		fillTemplateWidgets(deskTpl, defaultCanvasW, defaultCanvasH-120, true)

	case 3: // Board Mode template: shrinks & rounds into a floating movable window with prominent Dock
		t.mountainAlpha = 0.09
		t.mountainYOff = 0.20
		t.bracketAlpha = 0
		t.bracketSpread = 0.34
		t.orbX = 0.81
		t.orbY = 0.18
		t.orbR = 0.044
		t.frameX, t.frameY, t.frameW, t.frameH = 0.16, 0.28, 0.68, 0.43
		t.frameRadius = 24
		t.frameAlpha = 1
		t.dockAlpha = 1
		if material != tinadecui.SurfaceMaterialNone {
			t.glassSlash = 0.65
		}
		fillTemplateWidgets(boardTpl, float32(defaultBoardWidth), float32(defaultBoardHeight)-120, false)

	default: // Step 4 — Weather & Ready: balanced trio (cloud + ink check + sun) above settled mini board
		t.mountainAlpha = 0.24
		t.mountainYOff = 0.16
		t.bracketAlpha = 0
		t.bracketSpread = 0.25
		t.orbX = 0.74
		t.orbY = 0.26
		t.orbR = 0.062
		t.frameX, t.frameY, t.frameW, t.frameH = 0.22, 0.44, 0.56, 0.30
		t.frameRadius = 18
		t.frameAlpha = 0.92
		t.dockAlpha = 0.65
		t.cloudAlpha = 0.92
		t.cloudX = 0.25
		t.cloudY = 0.265
		t.checkAlpha = 1
		t.checkTrim = 1
		fillTemplateWidgets(boardTpl, float32(defaultBoardWidth), float32(defaultBoardHeight)-120, false)
	}
	return t
}

func (st *oobeArtState) stepToward(target oobeArtState, now time.Time, reduceMotion bool) (settled bool) {
	if !st.initialized || reduceMotion {
		*st = target
		st.initialized = true
		st.lastNow = now
		return true
	}
	dt := float32(now.Sub(st.lastNow).Seconds())
	if dt <= 0 || dt > 0.1 {
		dt = 0.016
	}
	st.lastNow = now
	st.clock += float64(dt)

	// Smooth exponential damping (~60 fps buttery settle over ~420ms).
	k := float32(1 - math.Exp(-float64(dt)*8.2))
	kSlow := float32(1 - math.Exp(-float64(dt)*5.2))

	diff := float32(0)
	track := func(cur *float32, tgt, rate float32) {
		d := float32(math.Abs(float64(*cur - tgt)))
		if d > diff {
			diff = d
		}
		*cur = lerpf32(*cur, tgt, rate)
	}

	track(&st.mountainAlpha, target.mountainAlpha, k)
	track(&st.mountainYOff, target.mountainYOff, k)
	track(&st.bracketAlpha, target.bracketAlpha, k)
	track(&st.bracketSpread, target.bracketSpread, k)
	track(&st.orbX, target.orbX, k)
	track(&st.orbY, target.orbY, k)
	track(&st.orbR, target.orbR, k)
	track(&st.moonMix, target.moonMix, k)

	track(&st.frameX, target.frameX, k)
	track(&st.frameY, target.frameY, k)
	track(&st.frameW, target.frameW, k)
	track(&st.frameH, target.frameH, k)
	track(&st.frameRadius, target.frameRadius, k)
	track(&st.frameAlpha, target.frameAlpha, k)
	track(&st.dockAlpha, target.dockAlpha, k)
	track(&st.pageDots, target.pageDots, k)
	track(&st.glassSlash, target.glassSlash, k)
	track(&st.swatchAlpha, target.swatchAlpha, k)

	track(&st.cloudAlpha, target.cloudAlpha, k)
	track(&st.cloudX, target.cloudX, k)
	track(&st.cloudY, target.cloudY, k)
	track(&st.checkAlpha, target.checkAlpha, k)
	track(&st.checkTrim, target.checkTrim, kSlow)

	for i := 0; i < oobeMaxWidgets; i++ {
		if target.widgets[i].alpha > 0.01 && st.widgets[i].alpha < 0.02 {
			// Spawn gently near the target center instead of flying in from (0,0).
			st.widgets[i].x = target.widgets[i].x + target.widgets[i].w*0.25
			st.widgets[i].y = target.widgets[i].y + target.widgets[i].h*0.25
			st.widgets[i].w = target.widgets[i].w * 0.5
			st.widgets[i].h = target.widgets[i].h * 0.5
			st.widgets[i].tintKind = target.widgets[i].tintKind
		} else if target.widgets[i].alpha > 0.01 {
			st.widgets[i].tintKind = target.widgets[i].tintKind
		}
		track(&st.widgets[i].x, target.widgets[i].x, k)
		track(&st.widgets[i].y, target.widgets[i].y, k)
		track(&st.widgets[i].w, target.widgets[i].w, k)
		track(&st.widgets[i].h, target.widgets[i].h, k)
		track(&st.widgets[i].alpha, target.widgets[i].alpha, k)
	}
	return diff < 0.0025
}

func (a *App) renderOOBEArtStage(c *ui.Context, t tinadecui.Tokens, step int) {
	st := a.ensureOOBEArt()
	canvas := ui.Box().
		IgnoreInput(true).
		Style(s.Of(s.Width(s.Fill), s.Height(s.Fill)))

	canvas.Draw(func(p *ui.Painter, r ui.Rect) {
		now := p.Now()
		reduce := p.ReduceMotion()
		target := st.targetFor(step, a.State.DarkMode, a.State.SurfaceMaterial, a.oobeDesktopTpl, a.oobeBoardTpl, a.State.Grid)
		settled := st.stepToward(target, now, reduce)
		if !settled {
			p.AnimationFrame()
		} else if !reduce {
			// Gentle breathing idle motion (~30 fps low power).
			st.clock += 0.032
			p.RepaintAfter(40 * time.Millisecond)
		}

		// Monochrome sketchbook palette with whisper-quiet semantic tints.
		ink := t.TextPrimary
		inkSoft := t.TextSecondary
		inkMuted := t.TextMuted
		bob := float32(0)
		if !reduce {
			bob = float32(math.Sin(st.clock*1.55)) * 4.5
		}
		driftX := float32(0)
		if !reduce {
			driftX = float32(math.Cos(st.clock*0.9)) * 6.0
		}

		// 1. Subtle sketch dot grid background.
		dotCol := inkMuted.Alpha(0.14)
		if t.Dark {
			dotCol = s.RGBA(255, 255, 255, 0.07)
		}
		spacing := float32(28)
		for y := r.Y + 24; y < r.Y+r.H-18; y += spacing {
			for x := r.X + 24; x < r.X+r.W-18; x += spacing {
				p.Fill(ui.Rect{X: x, Y: y, W: 1.6, H: 1.6}, dotCol, 1)
			}
		}

		w, h := r.W, r.H
		ox, oy := r.X, r.Y

		// 2. Hand-drawn layered misty mountain ridges ("阑山" motif).
		if st.mountainAlpha > 0.01 {
			mOff := st.mountainYOff * h
			drawSketchMountain(p, ox, oy+h*0.64+mOff+bob*0.35, w, h*0.17, 0.7, ink.Alpha(0.055*st.mountainAlpha), ink.Alpha(0.32*st.mountainAlpha), 1.6)
			drawSketchMountain(p, ox, oy+h*0.72+mOff-bob*0.25, w, h*0.15, 2.3, ink.Alpha(0.085*st.mountainAlpha), ink.Alpha(0.48*st.mountainAlpha), 1.9)
		}

		// 3. Hand-drawn brand brackets echoing resources/icon.png around the focal motif.
		if st.bracketAlpha > 0.01 {
			bcx, bcy := ox+w*0.5, oy+h*0.44+bob*0.45
			sp := min(w, h) * st.bracketSpread
			arm := sp * 0.44
			bCol := ink.Alpha(0.68 * st.bracketAlpha)
			// Top-right bracket
			drawSketchBracket(p, bcx+sp, bcy-sp, -arm, arm, bCol, 3.2, 1.1)
			// Bottom-left bracket
			drawSketchBracket(p, bcx-sp, bcy+sp, arm, -arm, bCol, 3.2, 2.4)
		}

		// 4. Hand-drawn morphing Sun / Crescent Moon orb.
		if st.orbR > 0.005 {
			cx := ox + st.orbX*w
			cy := oy + st.orbY*h + bob*0.8
			rad := min(w, h) * st.orbR
			orbFill := ink.Alpha(0.11)
			if t.Dark {
				orbFill = s.RGBA(255, 255, 255, 0.14)
			}
			// Soft double-drawn ink circle
			drawSketchCircle(p, cx, cy, rad, orbFill, ink.Alpha(0.76), 2.1, 0.5)
			drawSketchCircle(p, cx+1.5, cy-1.0, rad*0.97, s.Transparent, ink.Alpha(0.22), 1.0, 3.1)

			// Sun rays fade out as moonMix -> 1.
			if rayAlpha := (1 - st.moonMix) * clamp01f(st.orbR*10); rayAlpha > 0.03 {
				for i := 0; i < 8; i++ {
					ang := float64(i)*math.Pi/4 + st.clock*0.18
					r0 := rad + 7
					r1 := rad + 13 + float32(math.Sin(st.clock*2.4+float64(i)))*1.5
					drawSketchLine(p,
						cx+float32(math.Cos(ang))*r0, cy+float32(math.Sin(ang))*r0,
						cx+float32(math.Cos(ang))*r1, cy+float32(math.Sin(ang))*r1,
						ink.Alpha(0.50*rayAlpha), 1.5, float32(i))
				}
			}
			// Crescent moon inner cutout blends seamlessly with exact stage background.
			if st.moonMix > 0.04 {
				cutR := rad * 0.76
				cutBG := s.RGB(244, 244, 245)
				if t.Dark {
					cutBG = s.RGB(19, 19, 22)
				}
				drawSketchCircle(p, cx+rad*0.38, cy-rad*0.18, cutR, cutBG.Alpha(st.moonMix), s.Transparent, 0, 1.7)
			}
		}

		// 5. Hand-drawn drifting cloud.
		if st.cloudAlpha > 0.02 {
			drawSketchCloud(p, ox+st.cloudX*w+driftX, oy+st.cloudY*h+bob*0.4, min(w, h)*0.115, t.Panel.Alpha(0.85*st.cloudAlpha), ink.Alpha(0.60*st.cloudAlpha))
		}

		// 6. Morphing Floating Card -> Desktop Monitor -> Board Window frame.
		if st.frameAlpha > 0.01 {
			fx := ox + st.frameX*w
			fy := oy + st.frameY*h + bob*0.5
			fw := st.frameW * w
			fh := st.frameH * h
			fr := ui.Rect{X: fx, Y: fy, W: fw, H: fh}

			// Soft offset hand-drawn drop shadow
			p.Fill(ui.Rect{X: fx + 5, Y: fy + 7, W: fw, H: fh}, ink.Alpha(0.06*st.frameAlpha), st.frameRadius)
			// Frame surface
			frameBG := t.Panel.Alpha(0.92 * st.frameAlpha)
			if t.Dark {
				frameBG = s.RGBA(24, 24, 27, 0.90*st.frameAlpha)
			}
			p.Fill(fr, frameBG, st.frameRadius)
			// Main sketchy ink outline + faint second pen pass
			drawSketchRoundedRect(p, fr, st.frameRadius, ink.Alpha(0.72*st.frameAlpha), 2.0, 0.8)
			drawSketchRoundedRect(p, ui.Rect{X: fx - 1.5, Y: fy + 1.2, W: fw + 3, H: fh - 1}, st.frameRadius, ink.Alpha(0.18*st.frameAlpha), 1.0, 2.7)

			// Glass shimmer diagonal slashes (visible when Frosted / Liquid Glass chosen!)
			if st.glassSlash > 0.03 {
				sc := ink.Alpha(0.12 * st.glassSlash * st.frameAlpha)
				if t.Dark {
					sc = s.RGBA(255, 255, 255, 0.14*st.glassSlash*st.frameAlpha)
				}
				drawSketchLine(p, fx+fw*0.12, fy+fh*0.24, fx+fw*0.26, fy+fh*0.09, sc, 2.6, 1.0)
				drawSketchLine(p, fx+fw*0.18, fy+fh*0.30, fx+fw*0.34, fy+fh*0.13, sc, 1.4, 2.0)
			}

			// Step 1 appearance swatches inside frame.
			if st.swatchAlpha > 0.03 {
				swY := fy + fh*0.42
				swSize := min(fw, fh) * 0.24
				gap := swSize * 0.42
				startX := fx + (fw-(swSize*3+gap*2))*0.5
				swCols := []s.Color{
					s.RGBA(244, 244, 245, st.swatchAlpha),
					s.RGBA(161, 161, 170, st.swatchAlpha),
					s.RGBA(39, 39, 42, st.swatchAlpha),
				}
				for i, col := range swCols {
					sr := ui.Rect{X: startX + float32(i)*(swSize+gap), Y: swY - swSize*0.3, W: swSize, H: swSize}
					p.Fill(sr, col, 10)
					drawSketchRoundedRect(p, sr, 10, ink.Alpha(0.55*st.swatchAlpha), 1.4, float32(i)+1.1)
				}
				// Tiny hand-drawn caption squiggle lines
				drawSketchLine(p, fx+fw*0.26, fy+fh*0.74, fx+fw*0.74, fy+fh*0.74, inkMuted.Alpha(0.45*st.swatchAlpha), 2.0, 4.1)
				drawSketchLine(p, fx+fw*0.34, fy+fh*0.84, fx+fw*0.66, fy+fh*0.84, inkMuted.Alpha(0.28*st.swatchAlpha), 1.6, 5.2)
			}

			// Live morphing widget wireframe blocks mapped into frame inner area.
			padX := fw * 0.055
			padY := fh * 0.085
			inX, inY := fx+padX, fy+padY
			inW, inH := fw-padX*2, fh-padY*2
			for i := 0; i < oobeMaxWidgets; i++ {
				wm := st.widgets[i]
				if wm.alpha < 0.025 {
					continue
				}
				gap := float32(3.5)
				wr := ui.Rect{
					X: inX + wm.x*inW + gap,
					Y: inY + wm.y*inH + gap,
					W: max(float32(6), wm.w*inW-gap*2),
					H: max(float32(6), wm.h*inH-gap*2),
				}
				fillCol := ink.Alpha(0.09 * wm.alpha)
				strokeCol := ink.Alpha(0.50 * wm.alpha)
				switch wm.tintKind {
				case 1: // weather blue whisper
					fillCol = s.RGB(59, 130, 246).Alpha(0.15 * wm.alpha)
					strokeCol = s.RGB(59, 130, 246).Alpha(0.52 * wm.alpha)
				case 2: // note amber whisper
					fillCol = s.RGB(245, 158, 11).Alpha(0.15 * wm.alpha)
					strokeCol = s.RGB(217, 119, 6).Alpha(0.50 * wm.alpha)
				}
				p.Fill(wr, fillCol, 7)
				drawSketchRoundedRect(p, wr, 7, strokeCol, 1.35, float32(i)*1.3)
				// Tiny interior ink lines echoing real clock/weather/note content
				if wr.W > 28 && wr.H > 20 {
					lineCol := strokeCol.Alpha(0.42 * wm.alpha)
					drawSketchLine(p, wr.X+8, wr.Y+wr.H*0.36, wr.X+min(wr.W*0.58, 42), wr.Y+wr.H*0.36, lineCol, 2.0, float32(i)+7.1)
					drawSketchLine(p, wr.X+8, wr.Y+wr.H*0.62, wr.X+wr.W*0.72, wr.Y+wr.H*0.62, lineCol.Alpha(0.28*wm.alpha), 1.4, float32(i)+9.3)
				}
			}

			// Page indicator dots for multi-page Desktop templates.
			if st.pageDots > 0.04 {
				dy := fy + fh - 6
				p.Fill(ui.Rect{X: fx + fw*0.5 - 10, Y: dy - 1.5, W: 10, H: 3}, ink.Alpha(0.65*st.pageDots), 1.5)
				p.Fill(ui.Rect{X: fx + fw*0.5 + 4, Y: dy - 1.5, W: 3, H: 3}, inkMuted.Alpha(0.45*st.pageDots), 1.5)
			}

			// Hand-drawn floating Dock pill below the window / desktop frame.
			if st.dockAlpha > 0.03 {
				dw := min(fw*0.54, 152)
				dh := float32(18)
				dr := ui.Rect{X: fx + (fw-dw)*0.5, Y: fy + fh + 11, W: dw, H: dh}
				p.Fill(dr, frameBG.Alpha(0.95*st.dockAlpha), dh*0.5)
				drawSketchRoundedRect(p, dr, dh*0.5, ink.Alpha(0.60*st.dockAlpha), 1.5, 4.4)
				for k := 0; k < 4; k++ {
					dx := dr.X + dw*0.2 + float32(k)*(dw*0.2)
					p.Fill(ui.Rect{X: dx - 3, Y: dr.Y + dh*0.5 - 3, W: 6, H: 6}, inkSoft.Alpha(0.55*st.dockAlpha), 3)
				}
			}
		}

		// 7. Animated ink checkmark badge for Step 4 ("Ready").
		if st.checkAlpha > 0.02 {
			cx, cy := ox+w*0.50, oy+h*0.28+bob*0.6
			rad := float32(28)
			p.FillPath((&ui.Path{}).Circle(cx, cy, rad), s.RGB(16, 185, 129).Alpha(0.14*st.checkAlpha))
			drawSketchCircle(p, cx, cy, rad, s.Transparent, s.RGB(16, 185, 129).Alpha(0.78*st.checkAlpha), 2.1, 2.2)
			chk := (&ui.Path{}).
				MoveTo(cx-11, cy+1).
				QuadTo(cx-6, cy+6, cx-3, cy+10).
				QuadTo(cx+4, cy-1, cx+13, cy-9).
				Cap(ui.RoundCap).
				Join(ui.RoundJoin).
				Trim(0, clamp01f(st.checkTrim))
			p.StrokePath(chk, 3.0, s.RGB(16, 185, 129).Alpha(0.95*st.checkAlpha))
		}
	})
}

// --- Hand-drawn fine-liner sketch primitives (deterministic harmonic wobble) ---

func wobble(t, seed, amp float32) float32 {
	return float32(math.Sin(float64(t*6.28318+seed))) * amp
}

func drawSketchLine(p *ui.Painter, x0, y0, x1, y1 float32, col s.Color, width, seed float32) {
	mx := (x0+x1)*0.5 + wobble(0.5, seed, 1.3)
	my := (y0+y1)*0.5 + wobble(0.5, seed+1.9, 1.3)
	path := (&ui.Path{}).
		MoveTo(x0, y0).
		QuadTo(mx, my, x1, y1).
		Cap(ui.RoundCap)
	p.StrokePath(path, width, col)
}

func drawSketchCircle(p *ui.Painter, cx, cy, r float32, fill, stroke s.Color, width, seed float32) {
	const segs = 28
	path := &ui.Path{}
	for i := 0; i <= segs; i++ {
		ang := float64(i) * (2 * math.Pi / segs)
		rr := r + wobble(float32(i)/segs, seed, min(float32(1.4), r*0.035))
		px := cx + float32(math.Cos(ang))*rr
		py := cy + float32(math.Sin(ang))*rr
		if i == 0 {
			path.MoveTo(px, py)
		} else {
			path.LineTo(px, py)
		}
	}
	path.Close().Join(ui.RoundJoin)
	if fill.A > 0 {
		p.FillPath(path, fill)
	}
	if stroke.A > 0 && width > 0 {
		p.StrokePath(path, width, stroke)
	}
}

func drawSketchRoundedRect(p *ui.Painter, r ui.Rect, rad float32, col s.Color, width, seed float32) {
	if r.W <= 2 || r.H <= 2 {
		return
	}
	rad = min(rad, min(r.W, r.H)*0.48)
	x0, y0 := r.X, r.Y
	x1, y1 := r.X+r.W, r.Y+r.H
	wAmp := float32(0.85)
	path := (&ui.Path{}).
		MoveTo(x0+rad, y0).
		QuadTo((x0+x1)*0.5, y0+wobble(0.2, seed, wAmp), x1-rad, y0).
		QuadTo(x1, y0, x1, y0+rad).
		QuadTo(x1+wobble(0.4, seed+1.1, wAmp), (y0+y1)*0.5, x1, y1-rad).
		QuadTo(x1, y1, x1-rad, y1).
		QuadTo((x0+x1)*0.5, y1+wobble(0.6, seed+2.3, wAmp), x0+rad, y1).
		QuadTo(x0, y1, x0, y1-rad).
		QuadTo(x0+wobble(0.8, seed+3.5, wAmp), (y0+y1)*0.5, x0, y0+rad).
		QuadTo(x0, y0, x0+rad, y0).
		Close().
		Cap(ui.RoundCap).
		Join(ui.RoundJoin)
	p.StrokePath(path, width, col)
}

func drawSketchMountain(p *ui.Painter, x, baseY, w, peakH, seed float32, fill, stroke s.Color, sw float32) {
	path := (&ui.Path{}).MoveTo(x-4, baseY+160)
	const steps = 16
	for i := 0; i <= steps; i++ {
		t := float32(i) / steps
		px := x + t*w
		ridge := float32(math.Sin(float64(t*math.Pi*2.0+seed)))*0.5 + 0.5
		ridge2 := float32(math.Sin(float64(t*math.Pi*5.0+seed*1.7))) * 0.14
		py := baseY - (ridge*0.72+ridge2)*peakH
		path.LineTo(px, py)
	}
	path.LineTo(x+w+4, baseY+160).Close()
	p.FillPath(path, fill)

	strokePath := &ui.Path{}
	for i := 0; i <= steps; i++ {
		t := float32(i) / steps
		px := x + t*w
		ridge := float32(math.Sin(float64(t*math.Pi*2.0+seed)))*0.5 + 0.5
		ridge2 := float32(math.Sin(float64(t*math.Pi*5.0+seed*1.7))) * 0.14
		py := baseY - (ridge*0.72+ridge2)*peakH
		if i == 0 {
			strokePath.MoveTo(px, py)
		} else {
			strokePath.LineTo(px, py)
		}
	}
	p.StrokePath(strokePath.Cap(ui.RoundCap).Join(ui.RoundJoin), sw, stroke)
}

func drawSketchBracket(p *ui.Painter, cx, cy, dx, dy float32, col s.Color, width, seed float32) {
	path := (&ui.Path{}).
		MoveTo(cx+dx, cy+wobble(0.1, seed, 0.9)).
		QuadTo(cx+dx*0.18, cy+dy*0.02, cx, cy+dy*0.30).
		QuadTo(cx+dx*0.02, cy+dy*0.65, cx+wobble(0.7, seed+1.5, 0.9), cy+dy).
		Cap(ui.RoundCap).
		Join(ui.RoundJoin)
	p.StrokePath(path, width, col)
}

func drawSketchCloud(p *ui.Painter, cx, cy, sz float32, fill, stroke s.Color) {
	path := (&ui.Path{}).
		MoveTo(cx-sz*0.75, cy+sz*0.24).
		CubeTo(cx-sz*1.02, cy+sz*0.24, cx-sz*1.05, cy-sz*0.18, cx-sz*0.68, cy-sz*0.20).
		CubeTo(cx-sz*0.56, cy-sz*0.64, cx-sz*0.02, cy-sz*0.68, cx+sz*0.18, cy-sz*0.32).
		CubeTo(cx+sz*0.48, cy-sz*0.40, cx+sz*0.86, cy-sz*0.10, cx+sz*0.74, cy+sz*0.24).
		QuadTo(cx, cy+sz*0.28, cx-sz*0.75, cy+sz*0.24).
		Close().
		Join(ui.RoundJoin)
	p.FillPath(path, fill)
	p.StrokePath(path, 1.8, stroke)
}
