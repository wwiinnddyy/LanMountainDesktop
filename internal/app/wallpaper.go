package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
)

// WallpaperKind classifies the selected desktop-mode wallpaper media type.
type WallpaperKind int

const (
	WallpaperNone WallpaperKind = iota
	WallpaperImage
	WallpaperAnimatedImage // GIF / APNG decoded natively in pure Go
	WallpaperVideo         // MP4 / MOV / MKV / WebM via cross-platform hardware-accelerated ui/video
)

// Label returns a concise Chinese badge label for k.
func (k WallpaperKind) Label() string {
	switch k {
	case WallpaperImage:
		return "图片"
	case WallpaperAnimatedImage:
		return "动图"
	case WallpaperVideo:
		return "视频"
	default:
		return "未设置"
	}
}

// ClassifyWallpaper infers the media category from path's extension.
func ClassifyWallpaper(path string) WallpaperKind {
	if strings.TrimSpace(path) == "" {
		return WallpaperNone
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp":
		return WallpaperImage
	case ".gif", ".apng":
		return WallpaperAnimatedImage
	case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi", ".wmv":
		return WallpaperVideo
	default:
		return WallpaperNone
	}
}

// closeWallpaperPlayer releases any open video/animation player safely.
func (a *App) closeWallpaperPlayer() {
	if a.wallpaperPlayer != nil {
		a.wallpaperPlayer.Close()
		a.wallpaperPlayer = nil
	}
}

// ensureWallpaperLoaded syncs the loaded image/GIF/video resource with a.State.WallpaperPath.
func (a *App) ensureWallpaperLoaded() {
	path := strings.TrimSpace(a.State.WallpaperPath)
	if path == a.wallpaperLoadedPath {
		return
	}
	a.closeWallpaperPlayer()
	a.wallpaperImage = nil
	a.wallpaperSVG = nil
	a.wallpaperKind = WallpaperNone
	a.wallpaperErr = ""
	a.wallpaperLoadedPath = path

	if path == "" {
		return
	}
	kind := ClassifyWallpaper(path)
	if kind == WallpaperNone {
		a.wallpaperErr = "不支持的壁纸格式：" + filepath.Ext(path)
		return
	}

	switch kind {
	case WallpaperImage:
		data, err := os.ReadFile(path)
		if err != nil {
			a.wallpaperErr = "无法读取壁纸文件：" + err.Error()
			return
		}
		bmp, err := ui.DecodeBitmap(data)
		if err == nil {
			a.wallpaperImage = bmp
			a.wallpaperKind = WallpaperImage
			return
		}
		if svg, serr := ui.ParseSVG(data); serr == nil {
			a.wallpaperSVG = svg
			a.wallpaperKind = WallpaperImage
			return
		}
		a.wallpaperErr = "无法解码图片：" + err.Error()
		return

	case WallpaperAnimatedImage:
		data, err := os.ReadFile(path)
		if err != nil {
			a.wallpaperErr = "无法读取动图壁纸：" + err.Error()
			return
		}
		var dec ui.VideoDecoder
		if strings.EqualFold(filepath.Ext(path), ".apng") {
			dec, err = ui.NewAPNGDecoder(data)
		} else {
			dec, err = ui.NewGIFDecoder(data)
		}
		if err != nil {
			a.wallpaperErr = "无法解码动图：" + err.Error()
			return
		}
		p, err := ui.NewVideoPlayer(dec)
		if err != nil {
			a.wallpaperErr = "无法创建动图播放器：" + err.Error()
			return
		}
		a.wallpaperPlayer = p.SetLoop(true).SetMuted(true)
		a.wallpaperKind = WallpaperAnimatedImage

	case WallpaperVideo:
		p, err := video.Open(path)
		if err != nil {
			a.wallpaperErr = "无法打开视频壁纸：" + err.Error()
			return
		}
		a.wallpaperPlayer = p.SetLoop(true).SetMuted(true)
		a.wallpaperKind = WallpaperVideo
	}
}

// pickWallpaperFile opens the native OS file dialog off the UI thread so the
// desktop stays responsive while browsing images or videos.
func (a *App) pickWallpaperFile(c *ui.Context) {
	go func() {
		parent := a.settingsWin
		if parent == nil || parent.IsDestroyed() {
			parent = a.win
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: parent,
			Title:  "选择桌面壁纸（图片 / 动图 / 视频）",
			Filters: []mygo.FileFilter{
				{Name: "壁纸文件 (图片 / 动图 / 视频)", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp", "gif", "apng", "mp4", "mov", "m4v", "webm", "mkv"}},
				{Name: "图片", Extensions: []string{"png", "jpg", "jpeg", "webp", "bmp"}},
				{Name: "动图", Extensions: []string{"gif", "apng"}},
				{Name: "视频", Extensions: []string{"mp4", "mov", "m4v", "webm", "mkv"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		c.Post(func() {
			a.State.SetWallpaper(chosen)
			a.ensureWallpaperLoaded()
			if a.wallpaperErr != "" {
				a.State.ToastMessage = a.wallpaperErr
			}
			a.bumpWallpaper()
			a.syncAll()
		})
	}()
}

// renderWallpaperLayer draws the opaque Desktop Mode backdrop (solid canvas +
// optional image/GIF/APNG/video wallpaper + real-time GPU blur + dim scrim).
func (a *App) renderWallpaperLayer(c *ui.Context, isDesktop bool) {
	t := tinadecui.CurrentTokens(c)
	ui.Show(func() bool {
		_ = a.themeKeySig.Get()
		_ = a.wallpaperSig.Get()
		return isDesktop
	}, func() {
		ui.Box().
			IgnoreInput(true).
			Style(s.Of(
				s.Position(s.Absolute),
				s.Top(0),
				s.Left(0),
				s.Right(0),
				s.Bottom(0),
				s.ZIndex(0),
				s.Background(t.Canvas),
				s.Overflow(s.Clip),
			)).
			Children(func() {
				ui.DynamicOn(func() string {
					_ = a.wallpaperSig.Get()
					a.ensureWallpaperLoaded()
					return fmt.Sprintf("%s|%d|%.1f|%.2f",
						a.wallpaperLoadedPath, a.wallpaperKind, a.State.WallpaperBlur, a.State.WallpaperDim)
				}, func(string) {
					blur := clampf32(a.State.WallpaperBlur, 0, 40)
					dim := clampf32(a.State.WallpaperDim, 0, 0.75)
					scale := float32(1.0)
					if blur > 0 {
						// Slight overscan prevents blurred edges from bleeding transparent/blank rims.
						scale = 1.0 + clampf32(blur/200, 0.02, 0.16)
					}
					mediaStyle := s.Of(
						s.Position(s.Absolute),
						s.Top(0),
						s.Left(0),
						s.Right(0),
						s.Bottom(0),
						s.Width(s.Fill),
						s.Height(s.Fill),
						s.Scale(scale),
					)
					if blur > 0 {
						mediaStyle = s.Of(mediaStyle, s.Blur(blur))
					}

					switch a.wallpaperKind {
					case WallpaperImage:
						if a.wallpaperImage != nil {
							ui.Image(a.wallpaperImage).Fit(ui.Cover).Style(mediaStyle)
						} else if a.wallpaperSVG != nil {
							ui.Image(a.wallpaperSVG).Fit(ui.Cover).Style(mediaStyle)
						}
					case WallpaperAnimatedImage, WallpaperVideo:
						if a.wallpaperPlayer != nil {
							ui.Video(a.wallpaperPlayer).Fit(ui.Cover).Style(mediaStyle)
						}
					}

					if dim > 0 {
						ui.Box().
							IgnoreInput(true).
							Style(s.Of(
								s.Position(s.Absolute),
								s.Top(0),
								s.Left(0),
								s.Right(0),
								s.Bottom(0),
								s.Background(s.RGBA(0, 0, 0, dim)),
							))
					}
				})
			})
	})
}
