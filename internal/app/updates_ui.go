package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/LanMountain/LanMountainDesktop/internal/i18n"
	"github.com/LanMountain/LanMountainDesktop/resources"
	tinadecui "github.com/Tinadec/TinadecUI/mygo"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	repoURL     = "https://github.com/wwiinnddyy/LanMountainDesktop"
	releasesURL = "https://github.com/wwiinnddyy/LanMountainDesktop/releases"
	fallbackVer = "1.0.0-rc.1"
)

func (a *App) appVersionString() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return fallbackVer
}

// updaterDisabledReason explains why mygo.Updater.Enabled() returned false so
// Windows users know immediately whether it's a dev build or a non-writable dir.
func updaterDisabledReason() string {
	if mygo.IsDev() {
		return "当前为开发构建，将改为检查并跳转到安装包下载页"
	}
	exe, err := os.Executable()
	if err == nil && exe != "" {
		dir := filepath.Dir(exe)
		parent := filepath.Dir(dir)
		if probe, pErr := os.MkdirTemp(parent, ".lmd-probe-"); pErr != nil {
			return fmt.Sprintf("安装目录无写入权限（%s），将改为检查并下载最新安装包", dir)
		} else {
			_ = os.Remove(probe)
		}
	}
	return i18n.T("updates.status.disabled")
}

type manifestPreview struct {
	Version string `json:"version"`
	Date    string `json:"date"`
	URL     string `json:"url"`
}

func (a *App) checkForUpdatesFallback() {
	a.updateChecking = true
	a.updateErr = ""
	a.updateUpToDate = false
	a.bumpSettings()

	pre := a.State.ReceivePrereleases
	curVer := a.appVersionString()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		src := newS3UpdateSource()
		rc, err := src.Manifest(ctx, pre)
		var avail *mygo.Update
		var checkErr error
		if err != nil {
			checkErr = err
		} else {
			defer rc.Close()
			var mp manifestPreview
			if dErr := json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&mp); dErr != nil {
				checkErr = dErr
			} else if mp.Version != "" && compareReleaseVersions(mp.Version, curVer) > 0 {
				var dt time.Time
				if mp.Date != "" {
					dt, _ = time.Parse(time.RFC3339, mp.Date)
				}
				avail = &mygo.Update{
					Version: mp.Version,
					Notes:   "当前环境未启用原地自动替换，请点击「下载并安装」打开最新版发布页手动安装升级。",
					Date:    dt,
				}
			}
		}
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.updateChecking = false
			a.updateCheckedAt = time.Now()
			if checkErr != nil {
				a.updateErr = fmt.Sprintf("检查更新失败：%v", checkErr)
				a.updateAvail = nil
			} else if avail == nil {
				a.updateAvail = nil
				a.updateUpToDate = true
			} else {
				a.updateAvail = avail
				a.updateUpToDate = false
				a.updateReady = false
			}
			a.bumpSettings()
		})
	}()
}

func (a *App) checkForUpdates() {
	if a.updateChecking || a.updateInstalling {
		return
	}
	if !mygo.Updater.Enabled() {
		a.checkForUpdatesFallback()
		return
	}
	a.updateChecking = true
	a.updateErr = ""
	a.updateUpToDate = false
	a.bumpSettings()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		up, err := mygo.Updater.Check(ctx)
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.updateChecking = false
			a.updateCheckedAt = time.Now()
			if err != nil {
				if errors.Is(err, mygo.ErrUpdatesDisabled) {
					a.updateErr = ""
					a.updateAvail = nil
					a.checkForUpdatesFallback()
					return
				}
				a.updateErr = fmt.Sprintf("检查更新失败：%v", err)
			} else if up == nil {
				a.updateAvail = nil
				a.updateUpToDate = true
			} else {
				a.updateAvail = up
				a.updateUpToDate = false
				a.updateReady = false
				a.updateProgress = 0
				a.updateDownloaded = 0
				a.updateTotal = 0
			}
			a.bumpSettings()
		})
	}()
}

func (a *App) installAvailableUpdate() {
	up := a.updateAvail
	if up == nil || a.updateInstalling || a.updateReady {
		return
	}
	if !mygo.Updater.Enabled() {
		targetURL := releasesURL
		if strings.TrimSpace(up.Version) != "" {
			targetURL = fmt.Sprintf("%s/tag/v%s", releasesURL, strings.TrimPrefix(strings.TrimSpace(up.Version), "v"))
		}
		go func() { _ = mygo.Shell.OpenExternal(targetURL) }()
		return
	}
	a.updateInstalling = true
	a.updateErr = ""
	a.updateProgress = 0
	a.updateDownloaded = 0
	a.updateTotal = 0
	a.bumpSettings()

	go func() {
		var lastReportUnix int64
		err := up.Install(context.Background(), func(downloaded, total int64) {
			nowNs := time.Now().UnixNano()
			prev := atomic.LoadInt64(&lastReportUnix)
			if total > 0 && downloaded < total && nowNs-prev < int64(80*time.Millisecond) {
				return
			}
			atomic.StoreInt64(&lastReportUnix, nowNs)
			pct := float64(0)
			if total > 0 {
				pct = float64(downloaded) / float64(total)
				if pct > 1 {
					pct = 1
				}
			}
			mygo.RunOnMain(func() {
				defer func() { _ = recover() }()
				a.updateDownloaded = downloaded
				a.updateTotal = total
				a.updateProgress = pct
				a.bumpSettings()
			})
		})
		mygo.RunOnMain(func() {
			defer func() { _ = recover() }()
			a.updateInstalling = false
			if err != nil {
				a.updateErr = fmt.Sprintf("下载或安装更新失败：%v", err)
			} else {
				a.updateProgress = 1
				a.updateReady = true
				a.updateErr = ""
			}
			a.bumpSettings()
		})
	}()
}

func formatBytesMB(n int64) string {
	if n <= 0 {
		return "0 MB"
	}
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
}

// renderUpdatesSettingsPage renders the 关于与更新 page inside Settings, wired
// directly to mygo.Updater (Ed25519 signature verification + delta updates) with
// a read-only manifest check fallback when in-place self-update is unavailable.
func (a *App) renderUpdatesSettingsPage(c *ui.Context) {
	t := tinadecui.CurrentTokens(c)

	ui.DynamicOn(a.settingsRevSig.Get, func(int) {
		ver := a.appVersionString()
		enabled := mygo.Updater.Enabled()
		channelLbl := i18n.T("updates.channel.stable")
		channelTone := tinadecui.ToneSuccess
		if a.State.ReceivePrereleases {
			channelLbl = i18n.T("updates.channel.pre")
			channelTone = tinadecui.ToneInfo
		}

		// 1. Hero version & status card.
		hero := ui.Column().
			Style(s.Of(
				s.Width(s.Fill),
				s.Padding(tinadecui.Space(4)+2),
				s.Gap(tinadecui.Space(4)),
				s.Radius(tinadecui.RadiusCard+2),
				s.Background(t.Panel.Alpha(0.94)),
				s.BorderWidth(1),
				s.BorderColor(t.BorderCard),
				s.Enter(s.Of(s.Opacity(0), s.Y(8))),
				ui.Animate(&settingsPageTransition),
			))
		tinadecui.ApplySurfaceMaterial(hero, t, tinadecui.SurfaceCard)
		hero.Children(func() {
			ui.Row().
				Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16))).
				Children(func() {
					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(14), s.MinWidth(0), s.Grow(1))).Children(func() {
						if svg := resources.BrandSVGStyle(a.State.LogoStyle); svg != nil {
							ui.Image(svg).Fit(ui.Contain).Style(s.Of(s.Size(48), s.NoShrink(true)))
						}
						ui.Column().Style(s.Of(s.Gap(4), s.MinWidth(0))).Children(func() {
							ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.Wrap(true))).Children(func() {
								ui.Text(i18n.T("app.title")).Style(s.Of(
									s.FontSize(20),
									s.FontWeight(s.Bold),
									s.TextColor(t.TextPrimary),
								))
								tinadecui.Badge(c, "v"+ver, tinadecui.ToneNeutral)
								tinadecui.Badge(c, channelLbl, channelTone)
							})
							statusMsg := i18n.T("updates.status.default")
							if a.updateReady {
								statusMsg = i18n.T("updates.status.ready")
							} else if a.updateInstalling {
								statusMsg = i18n.T("updates.status.install")
							} else if a.updateChecking {
								statusMsg = i18n.T("updates.status.checking")
							} else if a.updateAvail != nil {
								statusMsg = i18n.Tf("updates.status.available", a.updateAvail.Version)
							} else if a.updateUpToDate {
								statusMsg = i18n.Tf("updates.status.upToDate", a.updateCheckedAt.Format("15:04"))
							} else if !enabled {
								statusMsg = updaterDisabledReason()
							}
							ui.Text(statusMsg).Style(s.Of(
								s.FontSize(t.Type.Meta),
								s.TextColor(t.TextSecondary),
							))
						})
					})

					ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(8), s.NoShrink(true))).Children(func() {
						if a.updateReady {
							tinadecui.ButtonWith(c, i18n.T("updates.relaunch"), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonPrimary,
								Size:    tinadecui.SizeSM,
								Icon:    tinadecui.IconRefresh,
								OnClick: func() {
									mygo.App.Relaunch()
								},
							})
						} else if a.updateAvail != nil && !a.updateInstalling {
							tinadecui.ButtonWith(c, i18n.T("updates.download"), tinadecui.ButtonOptions{
								Variant: tinadecui.ButtonPrimary,
								Size:    tinadecui.SizeSM,
								Icon:    tinadecui.IconDownload,
								OnClick: func() {
									a.installAvailableUpdate()
								},
							})
						} else {
							checkLbl := i18n.T("updates.check")
							if a.updateChecking {
								checkLbl = i18n.T("updates.checking")
							} else if a.updateInstalling {
								checkLbl = i18n.T("updates.installing")
							}
							tinadecui.ButtonWith(c, checkLbl, tinadecui.ButtonOptions{
								Variant:  tinadecui.ButtonPrimary,
								Size:     tinadecui.SizeSM,
								Icon:     tinadecui.IconRefresh,
								Disabled: a.updateChecking || a.updateInstalling,
								OnClick: func() {
									a.checkForUpdates()
								},
							})
						}
					})
				})

			if a.updateErr != "" {
				ui.Row().
					Style(s.Of(
						s.Width(s.Fill),
						s.Padding(9, 12),
						s.Gap(8),
						s.Align(s.Center),
						s.Radius(tinadecui.RadiusControlMD),
						s.Background(t.Danger.Alpha(0.10)),
						s.BorderWidth(1),
						s.BorderColor(t.Danger.Alpha(0.28)),
					)).
					Children(func() {
						ui.Icon(tinadecui.IconAlert).Style(s.Of(s.Size(15), s.TextColor(t.Danger), s.NoShrink(true)))
						ui.Text(a.updateErr).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextPrimary), s.Grow(1)))
					})
			}

			if a.updateInstalling || a.updateReady {
				pct := max(0.0, min(1.0, a.updateProgress))
				meta := fmt.Sprintf("%.0f%%", pct*100)
				if a.updateTotal > 0 {
					meta = fmt.Sprintf("%s / %s · %.0f%%", formatBytesMB(a.updateDownloaded), formatBytesMB(a.updateTotal), pct*100)
				} else if a.updateReady {
					meta = "已验证签名 · 准备重启"
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center))).Children(func() {
						lbl := i18n.T("updates.downloading")
						if a.updateReady {
							lbl = i18n.T("updates.done")
						}
						ui.Text(lbl).Style(s.Of(s.FontSize(t.Type.Meta), s.FontWeight(s.Medium), s.TextColor(t.TextPrimary)))
						ui.Text(meta).Style(s.Of(s.FontSize(t.Type.Meta), s.TextColor(t.TextMuted)))
					})
					ui.Box().
						Style(s.Of(
							s.Width(s.Fill),
							s.Height(7),
							s.Radius(3.5),
							s.Background(t.Raised),
							s.Overflow(s.Clip),
						)).
						Children(func() {
							barC := t.Accent
							if a.updateReady {
								barC = t.Success
							}
							ui.Box().Style(s.Of(
								s.Width(s.Percent(float32(pct*100))),
								s.Height(s.Fill),
								s.Radius(3.5),
								s.Background(barC),
							))
						})
				})
			}
		})

		// 2. Available update release notes card.
		if a.updateAvail != nil {
			up := a.updateAvail
			sub := "已通过官方清单校验，安装时会再次验证 Ed25519 签名"
			if !enabled {
				sub = "点击「下载新版安装包」前往 GitHub Releases 获取对应平台安装包"
			} else if !up.Date.IsZero() {
				sub = fmt.Sprintf("发布于 %s · 安装时自动验证 Ed25519 签名", up.Date.Format("2006-01-02"))
			}
			renderIconSection(c, tinadecui.IconSparkles, fmt.Sprintf("新版本 v%s", up.Version), sub, nil, func() {
				notes := strings.TrimSpace(up.Notes)
				if notes == "" {
					notes = "该版本暂未附带详细更新日志，可点击下方「查看全部发布版本」了解详情。"
				}
				ui.Box().
					Style(s.Of(
						s.Width(s.Fill),
						s.Padding(12, 14),
						s.Radius(tinadecui.RadiusControlMD),
						s.Background(t.Raised.Alpha(0.55)),
					)).
					Children(func() {
						ui.Text(notes).Style(s.Of(
							s.FontSize(t.Type.Meta),
							s.TextColor(t.TextSecondary),
							s.LineHeight(1.55),
						))
					})
			})
		}

		// 3. Update channel preferences & project links.
		renderIconSection(c, tinadecui.IconSettings, i18n.T("updates.card.title"), i18n.T("updates.card.sub"), nil, func() {
			renderToggleRowWithDesc(c, tinadecui.IconSparkles, i18n.T("updates.pre.title"),
				i18n.T("updates.pre.desc"),
				a.State.ReceivePrereleases,
				func() {
					next := !a.State.ReceivePrereleases
					a.State.ReceivePrereleases = next
					mygo.Updater.SetPrereleases(next)
					a.State.SaveLayout()
					a.updateUpToDate = false
					a.bumpSettings()
				},
			)
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Margin(6, 0), s.Background(t.BorderDefault.Alpha(0.35))))
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10), s.Wrap(true))).Children(func() {
				ui.Text(i18n.T("updates.source.note")).Style(s.Of(
					s.FontSize(t.Type.Meta),
					s.TextColor(t.TextMuted),
				))
				ui.Row().Style(s.Of(s.Gap(8), s.NoShrink(true), s.Wrap(true))).Children(func() {
					tinadecui.ButtonWith(c, i18n.T("oobe.reopen"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonSecondary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconSparkles,
						OnClick: func() {
							a.OpenOOBEWindow()
						},
					})
					tinadecui.ButtonWith(c, i18n.T("updates.releases.btn"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonSecondary,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconExternalLink,
						OnClick: func() {
							go func() { _ = mygo.Shell.OpenExternal(releasesURL) }()
						},
					})
					tinadecui.ButtonWith(c, i18n.T("updates.repo.btn"), tinadecui.ButtonOptions{
						Variant: tinadecui.ButtonGhost,
						Size:    tinadecui.SizeSM,
						Icon:    tinadecui.IconCode,
						OnClick: func() {
							go func() { _ = mygo.Shell.OpenExternal(repoURL) }()
						},
					})
				})
			})
		})

		// 4. In-app Feedback Center (prefills GitHub Issue template + optional diagnostics).
		a.renderFeedbackCard(c)
	})
}
