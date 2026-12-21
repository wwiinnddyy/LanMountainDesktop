// Package resources embeds the three selectable 阑山桌面 (LanMountainDesktop)
// vector brand marks and default raster icon assets into the binary.
package resources

import (
	_ "embed"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// LogoStyle identifies one of the three built-in 阑山桌面 brand mark styles.
type LogoStyle string

const (
	LogoLayered  LogoStyle = "layered"
	LogoFold     LogoStyle = "fold"
	LogoMistBlue LogoStyle = "mistblue"
)

// AllLogoStyles returns every selectable logo style in display order.
func AllLogoStyles() []LogoStyle {
	return []LogoStyle{LogoLayered, LogoFold, LogoMistBlue}
}

// ParseLogoStyle normalizes a persisted logo style string, defaulting to LogoLayered.
func ParseLogoStyle(raw string) LogoStyle {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "fold":
		return LogoFold
	case "mistblue":
		return LogoMistBlue
	default:
		return LogoLayered
	}
}

// Label returns the Chinese UI name for st.
func (st LogoStyle) Label() string {
	switch st {
	case LogoFold:
		return "折叠几何"
	case LogoMistBlue:
		return "阑山晨光"
	default:
		return "叠层毛玻璃"
	}
}

// Description returns a short visual description for st.
func (st LogoStyle) Description() string {
	switch st {
	case LogoFold:
		return "折纸折痕 · 灰阶"
	case LogoMistBlue:
		return "雾蓝触控 · 涟漪"
	default:
		return "双层锌灰 · 默认"
	}
}

//go:embed logo_layered.svg
var logoLayeredSVG []byte

//go:embed logo_fold.svg
var logoFoldSVG []byte

//go:embed logo_mistblue.svg
var logoMistBlueSVG []byte

// IconSVG is the default vector source of the application icon (layered frosted glass).
//
//go:embed icon.svg
var IconSVG []byte

// IconPNG is the 512×512 transparent PNG exported from the default logo style.
//
//go:embed icon.png
var IconPNG []byte

// IconICO is the multi-resolution transparent Windows ICO exported from the default logo style.
//
//go:embed icon.ico
var IconICO []byte

var (
	svgOnce        sync.Once
	parsedLayered  *ui.SVG
	parsedFold     *ui.SVG
	parsedMistBlue *ui.SVG
	brandOnce      sync.Once
	brandBmp       *ui.Bitmap
)

func initSVGs() {
	svgOnce.Do(func() {
		if svg, err := ui.ParseSVG(logoLayeredSVG); err == nil {
			parsedLayered = svg
		}
		if svg, err := ui.ParseSVG(logoFoldSVG); err == nil {
			parsedFold = svg
		}
		if svg, err := ui.ParseSVG(logoMistBlueSVG); err == nil {
			parsedMistBlue = svg
		}
	})
}

// BrandSVGStyle returns the lazily parsed vector logo for style st.
func BrandSVGStyle(st LogoStyle) *ui.SVG {
	initSVGs()
	switch ParseLogoStyle(string(st)) {
	case LogoFold:
		return parsedFold
	case LogoMistBlue:
		return parsedMistBlue
	default:
		return parsedLayered
	}
}

// BrandSVG returns the default vector logo (叠层毛玻璃).
func BrandSVG() *ui.SVG {
	return BrandSVGStyle(LogoLayered)
}

// BrandBitmap returns the lazily decoded transparent 512×512 application icon bitmap.
func BrandBitmap() *ui.Bitmap {
	brandOnce.Do(func() {
		if bmp, err := ui.DecodeBitmap(IconPNG); err == nil {
			brandBmp = bmp
		}
	})
	return brandBmp
}
