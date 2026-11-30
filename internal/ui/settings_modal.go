package ui

import (
	"fmt"

	"gpad/internal/settings"

	"github.com/egoist/mygo/ui"
)

func (u *UI) renderSettingsModal(c *ui.Context, t *ui.Theme) {
	if !u.settingsOpen {
		return
	}
	cfg := u.currentSettings()

	ui.Modal(c, &u.settingsOpen, func() {
		ui.Column(c).Width(470).Background(t.Surface).Border(1, t.Border).Radius(8).Padding(16, 18).Gap(10).Children(func() {
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Preferences").FontSize(14).FontWeight(700).TextColor(t.Text)
				ui.Text(c, "Saved automatically").FontSize(10).TextColor(t.TextMuted)
			})
			renderMenuSeparator(c, t)

			renderSettingOptionRow(c, t, "New File Line Ending", func() {
				renderSegBtn(c, t, "sett-eol-lf", "LF", cfg.DefaultLineEnding == "lf", func() {
					u.updateSettings(func(s *settings.Settings) { s.DefaultLineEnding = "lf" })
				})
				renderSegBtn(c, t, "sett-eol-crlf", "CRLF", cfg.DefaultLineEnding == "crlf", func() {
					u.updateSettings(func(s *settings.Settings) { s.DefaultLineEnding = "crlf" })
				})
			})

			renderSettingOptionRow(c, t, "Tab Size", func() {
				for _, sz := range []int{2, 4, 8} {
					v := sz
					renderSegBtn(c, t, fmt.Sprintf("sett-tab-%d", v), fmt.Sprintf("%d", v), cfg.TabSize == v, func() {
						u.updateSettings(func(s *settings.Settings) { s.TabSize = v })
					})
				}
			})

			renderSettingOptionRow(c, t, "Indentation", func() {
				for _, opt := range []struct{ id, label string }{{"auto", "Auto"}, {"spaces", "Spaces"}, {"tabs", "Tabs"}} {
					o := opt
					renderSegBtn(c, t, "sett-ind-"+o.id, o.label, cfg.IndentStyle == o.id, func() {
						u.updateSettings(func(s *settings.Settings) { s.IndentStyle = o.id })
					})
				}
			})

			renderSettingOptionRow(c, t, "Word Wrap", func() {
				renderSegBtn(c, t, "sett-wrap-off", "Off", !cfg.WordWrap, func() {
					u.updateSettings(func(s *settings.Settings) { s.WordWrap = false })
				})
				renderSegBtn(c, t, "sett-wrap-on", "On", cfg.WordWrap, func() {
					u.updateSettings(func(s *settings.Settings) { s.WordWrap = true })
				})
			})

			renderSettingOptionRow(c, t, "Wrap Guide", func() {
				for _, col := range []int{0, 80, 100, 120} {
					v := col
					label := "Off"
					if v > 0 {
						label = fmt.Sprintf("%d", v)
					}
					renderSegBtn(c, t, fmt.Sprintf("sett-col-%d", v), label, cfg.WrapColumn == v, func() {
						u.updateSettings(func(s *settings.Settings) { s.WrapColumn = v })
					})
				}
			})

			renderSettingOptionRow(c, t, "Line Numbers", func() {
				for _, opt := range []struct{ id, label string }{{"on", "On"}, {"relative", "Relative"}, {"off", "Off"}} {
					o := opt
					renderSegBtn(c, t, "sett-ln-"+o.id, o.label, cfg.LineNumbers == o.id, func() {
						u.updateSettings(func(s *settings.Settings) { s.LineNumbers = o.id })
					})
				}
			})

			renderSettingOptionRow(c, t, "Whitespace", func() {
				for _, opt := range []struct{ id, label string }{{"selection", "Selection"}, {"none", "None"}, {"trailing", "Trailing"}, {"all", "All"}} {
					o := opt
					renderSegBtn(c, t, "sett-ws-"+o.id, o.label, cfg.ShowWhitespace == o.id, func() {
						u.updateSettings(func(s *settings.Settings) { s.ShowWhitespace = o.id })
					})
				}
			})

			renderSettingOptionRow(c, t, "Theme & Font", func() {
				for _, opt := range []struct{ id, label string }{{"system", "System"}, {"dark", "Dark"}, {"light", "Light"}} {
					o := opt
					renderSegBtn(c, t, "sett-th-"+o.id, o.label, cfg.Theme == o.id, func() {
						u.updateSettings(func(s *settings.Settings) { s.Theme = o.id })
					})
				}
				renderSegBtn(c, t, "sett-font-dec", "-", false, func() { u.ZoomOut() })
				ui.Text(c, fmt.Sprintf("%.0fpx", cfg.FontSize)).FontSize(11).TextColor(t.Text)
				renderSegBtn(c, t, "sett-font-inc", "+", false, func() { u.ZoomIn() })
			})

			renderSettingOptionRow(c, t, "Close / Exit Mode", func() {
				renderSegBtn(c, t, "sett-exit-hot", "Hot Exit", cfg.CloseBehavior == "hot_exit", func() {
					u.updateSettings(func(s *settings.Settings) { s.CloseBehavior = "hot_exit" })
				})
				renderSegBtn(c, t, "sett-exit-confirm", "Confirm Save", cfg.CloseBehavior == "confirm_on_exit", func() {
					u.updateSettings(func(s *settings.Settings) { s.CloseBehavior = "confirm_on_exit" })
				})
			})

			renderSettingOptionRow(c, t, "On Save & Typing", func() {
				renderSegBtn(c, t, "sett-autoclose", "Auto-Close Brackets", cfg.AutoCloseBrackets, func() {
					u.updateSettings(func(s *settings.Settings) { s.AutoCloseBrackets = !s.AutoCloseBrackets })
				})
				renderSegBtn(c, t, "sett-trim", "Trim Trailing", cfg.TrimTrailingOnSave, func() {
					u.updateSettings(func(s *settings.Settings) { s.TrimTrailingOnSave = !s.TrimTrailingOnSave })
				})
				renderSegBtn(c, t, "sett-finalnl", "Final Newline", cfg.EnsureFinalNewline, func() {
					u.updateSettings(func(s *settings.Settings) { s.EnsureFinalNewline = !s.EnsureFinalNewline })
				})
			})
			renderSettingOptionRow(c, t, "Format & Lint", func() {
				renderSegBtn(c, t, "sett-lint-save", "Lint on Save", cfg.Tooling.LintOnSave, func() {
					u.updateSettings(func(s *settings.Settings) { s.Tooling.LintOnSave = !s.Tooling.LintOnSave })
				})
				renderSegBtn(c, t, "sett-oxlint", "oxlint", cfg.Tooling.Plugins["oxlint"].Enabled, func() {
					u.updateSettings(func(s *settings.Settings) {
						p := s.Tooling.Plugins["oxlint"]
						p.Enabled = !p.Enabled
						s.Tooling.Plugins["oxlint"] = p
					})
				})
				renderSegBtn(c, t, "sett-oxfmt", "oxfmt", cfg.Tooling.Plugins["oxfmt"].Enabled, func() {
					u.updateSettings(func(s *settings.Settings) {
						p := s.Tooling.Plugins["oxfmt"]
						p.Enabled = !p.Enabled
						s.Tooling.Plugins["oxfmt"] = p
					})
				})
				renderSegBtn(c, t, "sett-gofmt", "gofmt", cfg.Tooling.Plugins["gofmt"].Enabled, func() {
					u.updateSettings(func(s *settings.Settings) {
						p := s.Tooling.Plugins["gofmt"]
						p.Enabled = !p.Enabled
						s.Tooling.Plugins["gofmt"] = p
					})
				})
				renderSegBtn(c, t, "sett-jsonfmt", "JSON", cfg.Tooling.Plugins["json-native"].Enabled, func() {
					u.updateSettings(func(s *settings.Settings) {
						p := s.Tooling.Plugins["json-native"]
						p.Enabled = !p.Enabled
						s.Tooling.Plugins["json-native"] = p
					})
				})
			})

			renderMenuSeparator(c, t)
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				resetBtn := ui.ButtonBase(c.Key("sett-reset")).Height(24).Padding(2, 10).Radius(4).Border(1, t.Border)
				if resetBtn.Hovered() {
					resetBtn.Background(t.SurfaceHover)
				}
				resetBtn.Children(func() {
					ui.Text(c, "Reset Defaults").FontSize(11).TextColor(t.Text)
				})
				if resetBtn.Clicked() && u.app.SettingsMgr != nil {
					_ = u.app.SettingsMgr.Reset()
				}

				doneBtn := ui.ButtonBase(c.Key("sett-done")).Height(24).Padding(2, 16).Radius(4).Background(t.Accent).AutoFocus()
				doneBtn.Children(func() {
					ui.Text(c, "Done").FontSize(11).FontWeight(600).TextColor(ui.RGB(255, 255, 255))
				})
				if doneBtn.Clicked() {
					u.settingsOpen = false
				}
			})
		})
	})
}

func renderSettingOptionRow(c *ui.Context, t *ui.Theme, label string, controls func()) {
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.Text)
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(controls)
	})
}

func renderSegBtn(c *ui.Context, t *ui.Theme, key, label string, active bool, onClick func()) {
	btn := ui.ButtonBase(c.Key(key)).Height(22).Padding(2, 8).Radius(3).FocusRing(false).Border(1, t.Border)
	if active {
		btn.Background(t.Accent)
	} else if btn.Hovered() {
		btn.Background(t.SurfaceHover)
	}
	btn.Children(func() {
		col := t.Text
		if active {
			col = ui.RGB(255, 255, 255)
		}
		ui.Text(c, label).FontSize(10).TextColor(col)
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
}
