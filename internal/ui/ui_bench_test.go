package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func BenchmarkUI_RenderSteadyFrame(b *testing.B) {
	application := newTestApp(b)
	application.NewTab("main.go", "package main\n\nfunc main() {\n\tprintln(\"Hello Gopad++\")\n}\n")
	gui := NewUI(application)

	tester := ui.NewTester(gui.Render, 960, 680)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_RenderTypingFrame(b *testing.B) {
	application := newTestApp(b)
	doc := application.NewTab("typing.txt", "Initial line 1\nInitial line 2\n")
	gui := NewUI(application)

	tester := ui.NewTester(gui.Render, 960, 680)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Simulate typing edit
		doc.Buffer.Edit(struct{ Start, End int; Text string }{Start: 0, End: 0, Text: "a"})
		tester.Frame()
	}
}

func BenchmarkUI_RenderSwitchTabFrame(b *testing.B) {
	application := newTestApp(b)
	for i := 1; i <= 5; i++ {
		application.NewTab(fmt.Sprintf("tab_%d.go", i), fmt.Sprintf("package p%d\n// line 2\n// line 3\n", i))
	}
	gui := NewUI(application)

	tester := ui.NewTester(gui.Render, 960, 680)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		application.SwitchTab(i % 5)
		tester.Frame()
	}
}

func BenchmarkUI_RenderLargeDocumentFrame(b *testing.B) {
	application := newTestApp(b)
	var codeBuilder strings.Builder
	for i := 1; i <= 10000; i++ {
		codeBuilder.WriteString(fmt.Sprintf("func fn%d() { println(%d) }\n", i, i))
	}
	application.NewTab("large.go", codeBuilder.String())
	gui := NewUI(application)

	tester := ui.NewTester(gui.Render, 960, 680)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_TabBar_Candidate_A_DisconnectedButtons(b *testing.B) {
	application := newTestApp(b)
	for i := 1; i <= 8; i++ {
		application.NewTab(fmt.Sprintf("doc_%d.go", i), "package main\n")
	}

	renderA := func(c *ui.Context) {
		t := c.Theme()
		ui.Row(c).FillWidth().Height(28).Background(t.Surface).Padding(2, 4).Gap(2).AlignItems(ui.Center).Children(func() {
			for i, doc := range application.Tabs {
				idx := i
				isActive := idx == application.ActiveTab
				bg := t.Surface
				if isActive {
					bg = t.Background
				}
				tabRow := ui.Row(c.Key(fmt.Sprintf("tab-a-%d", idx))).Height(24).Background(bg).Padding(2, 6).Gap(4).AlignItems(ui.Center)
				tabRow.Children(func() {
					if doc.IsDirty() {
						ui.Text(c, "●").FontSize(10).TextColor(t.Warning)
					}
					btn := ui.Button(c.Key(fmt.Sprintf("tab-a-title-%d", idx)), doc.Title).Padding(0, 4)
					if btn.Clicked() {
						application.SwitchTab(idx)
					}
					closeBtn := ui.Button(c.Key(fmt.Sprintf("tab-a-close-%d", idx)), "×").Padding(0, 2)
					if closeBtn.Clicked() {
						application.CloseTab(idx)
					}
				})
			}
		})
	}

	tester := ui.NewTester(renderA, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_TabBar_Candidate_B_CohesiveSinglePill(b *testing.B) {
	application := newTestApp(b)
	for i := 1; i <= 8; i++ {
		application.NewTab(fmt.Sprintf("doc_%d.go", i), "package main\n")
	}

	renderB := func(c *ui.Context) {
		t := c.Theme()
		ui.Row(c).FillWidth().Height(28).Background(t.Surface).Padding(2, 4).Gap(3).AlignItems(ui.Center).Children(func() {
			for i, doc := range application.Tabs {
				idx := i
				isActive := idx == application.ActiveTab
				bg := t.Surface
				if isActive {
					bg = t.Background
				}

				tabPill := ui.ButtonBase(c.Key(fmt.Sprintf("tab-b-%d", idx))).Height(24).Radius(4).Padding(0, 6).FocusRing(false).AlignItems(ui.Center)
				if !isActive && tabPill.Hovered() {
					tabPill.Background(t.SurfaceHover)
				} else {
					tabPill.Background(bg)
				}

				tabPill.ContextMenu(func(m *ui.Menu) {
					if m.Item("Close Tab").Chosen() {
						application.CloseTab(idx)
					}
					if m.Item("Close Other Tabs").Chosen() {
						application.CloseOtherTabs(idx)
					}
					if m.Item("Close Tabs to the Right").Chosen() {
						application.CloseTabsToRight(idx)
					}
					m.Separator()
					if m.Item("Copy Full Path").Chosen() {
						application.CopyFilePath(idx)
					}
				})

				var closedClicked bool
				tabPill.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						textElem := ui.Text(c, doc.Title).FontSize(11).SingleLine()
						if isActive {
							textElem.TextColor(t.Text).FontWeight(600)
						} else {
							textElem.TextColor(t.TextMuted)
						}

						if tabPill.Hovered() {
							closeBtn := ui.ButtonBase(c.Key(fmt.Sprintf("tab-b-close-%d", idx))).Size(14, 14).Radius(3).Center().FocusRing(false)
							if closeBtn.Hovered() {
								closeBtn.Background(t.SurfaceHover)
							}
							closeBtn.Children(func() {
								ui.Text(c, "✕").FontSize(9).TextColor(t.Text)
							})
							if closeBtn.Clicked() {
								closedClicked = true
								application.CloseTab(idx)
							}
						} else if doc.IsDirty() {
							ui.Row(c).Size(14, 14).Center().Children(func() {
								ui.Text(c, "●").FontSize(8).TextColor(t.Warning)
							})
						} else {
							ui.Box(c).Size(14, 14)
						}
					})
				})

				if !closedClicked && tabPill.Clicked() {
					application.SwitchTab(idx)
				}
			}
		})
	}

	tester := ui.NewTester(renderB, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_Search_Candidate_A_CustomSearchBar(b *testing.B) {
	application := newTestApp(b)
	var codeBuilder strings.Builder
	for i := 1; i <= 1000; i++ {
		codeBuilder.WriteString(fmt.Sprintf("func fn%d() { println(\"test pattern %d\") }\n", i, i))
	}
	application.NewTab("search_a.go", codeBuilder.String())
	gui := NewUI(application)

	searchQuery := "test pattern"
	renderA := func(c *ui.Context) {
		t := c.Theme()
		ui.Column(c).Fill().Padding(0).Gap(0).Children(func() {
			ui.Row(c).FillWidth().Height(28).Background(t.SurfaceHover).Padding(2, 8).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Find:").FontSize(12).TextColor(t.TextMuted)
				ui.TextInput(c.Key("custom-search-input"), &searchQuery).Width(240)
				ui.Text(c, "1000 matches").FontSize(12).TextColor(t.Accent)
			})
			gui.renderEditor(c)
		})
	}

	tester := ui.NewTester(renderA, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_Search_Candidate_B_NativeEditorFindBar(b *testing.B) {
	application := newTestApp(b)
	var codeBuilder strings.Builder
	for i := 1; i <= 1000; i++ {
		codeBuilder.WriteString(fmt.Sprintf("func fn%d() { println(\"test pattern %d\") }\n", i, i))
	}
	doc := application.NewTab("search_b.go", codeBuilder.String())
	gui := NewUI(application)

	gui.OpenFind()
	doc.State.Find("test pattern")

	tester := ui.NewTester(gui.Render, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_TabBar24Tabs(b *testing.B) {
	b.Run("Candidate_A_PlainRowOverflow", func(b *testing.B) {
		application := newTestApp(b)
		for i := 1; i <= 23; i++ {
			application.NewTab(fmt.Sprintf("tab_%02d.go", i), "package main\n")
		}
		gui := NewUI(application)

		renderA := func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).FillWidth().Height(28).Background(t.Surface).Padding(2, 4, 0, 4).Gap(2).AlignItems(ui.End).Children(func() {
				for i, doc := range gui.app.Tabs {
					idx := i
					isActive := idx == gui.app.ActiveTab
					pill := ui.ButtonBase(c.Key(fmt.Sprintf("bench-tab-a-%d", idx))).Height(26).Radius(4, 4, 0, 0).Padding(0, 8).FocusRing(false).AlignItems(ui.Center)
					if isActive {
						pill.Background(t.Background).BorderWidth(1, 1, 0, 1).BorderColor(t.Border)
					} else {
						pill.Background(t.Surface)
					}
					pill.Children(func() {
						ui.Text(c, doc.Title).FontSize(11).SingleLine().TextColor(t.Text)
					})
				}
			})
		}

		tester := ui.NewTester(renderA, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})

	b.Run("Candidate_B_ScrollHorizontalWithOverflowMenu", func(b *testing.B) {
		application := newTestApp(b)
		for i := 1; i <= 23; i++ {
			application.NewTab(fmt.Sprintf("tab_%02d.go", i), "package main\n")
		}
		gui := NewUI(application)

		renderB := func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).FillWidth().Height(28).Background(t.Surface).Padding(2, 4, 0, 4).Gap(2).AlignItems(ui.End).Children(func() {
				ui.ScrollHorizontal(c.Key("bench-tab-scroll")).Grow(1).Shrink(1).Height(26).Gap(2).AlignItems(ui.End).Children(func() {
					for i, doc := range gui.app.Tabs {
						idx := i
						isActive := idx == gui.app.ActiveTab
						pill := ui.ButtonBase(c.Key(fmt.Sprintf("bench-tab-b-%d", idx))).Height(26).Radius(4, 4, 0, 0).Padding(0, 8).FocusRing(false).AlignItems(ui.Center).Shrink(0)
						if isActive {
							pill.Background(t.Background).BorderWidth(1, 1, 0, 1).BorderColor(t.Border)
						} else {
							pill.Background(t.Surface)
						}
						pill.Children(func() {
							ui.Text(c, doc.Title).FontSize(11).SingleLine().TextColor(t.Text)
						})
					}
				})
				newBtn := ui.ButtonBase(c.Key("bench-new-tab")).Size(24, 24).Radius(4).Center().FocusRing(false).Shrink(0)
				newBtn.Children(func() { ui.Text(c, "+").FontSize(14).TextColor(t.TextMuted) })
				listBtn := ui.ButtonBase(c.Key("bench-tab-list")).Size(22, 24).Radius(4).Center().FocusRing(false).Shrink(0)
				listBtn.Children(func() { ui.Text(c, "▾").FontSize(11).TextColor(t.TextMuted) })
			})
		}

		tester := ui.NewTester(renderB, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})
}

func BenchmarkUI_SettingsSyncSteadyFrame(b *testing.B) {
	b.Run("Candidate_A_PerFrameApplyAllFields", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("settings_a.go", "package main\nfunc main() {}\n")
		gui := NewUI(application)
		guides := []int{100}

		renderA := func(c *ui.Context) {
			if doc.State != nil {
				doc.State.TabSize = 4
				doc.State.Indent = editor.IndentSpaces
				doc.State.LineNumbers = editor.LineNumbersOn
				doc.State.Whitespace = editor.WhitespaceSelection
				doc.State.WrapColumn = 100
				doc.State.WrapGuides = guides
				doc.State.NoAutoClose = false
				doc.State.Font.Size = 13
				if doc.State.IsSoftWrap() {
					doc.State.ToggleSoftWrap()
				}
			}
			gui.Render(c)
		}

		tester := ui.NewTester(renderA, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})

	b.Run("Candidate_B_VersionStampedApply", func(b *testing.B) {
		application := newTestApp(b)
		doc := application.NewTab("settings_b.go", "package main\nfunc main() {}\n")
		gui := NewUI(application)
		guides := []int{100}
		const settingsVer uint64 = 1
		var appliedVer uint64

		renderB := func(c *ui.Context) {
			if doc.State != nil && appliedVer != settingsVer {
				doc.State.TabSize = 4
				doc.State.Indent = editor.IndentSpaces
				doc.State.LineNumbers = editor.LineNumbersOn
				doc.State.Whitespace = editor.WhitespaceSelection
				doc.State.WrapColumn = 100
				doc.State.WrapGuides = guides
				doc.State.NoAutoClose = false
				doc.State.Font.Size = 13
				if doc.State.IsSoftWrap() {
					doc.State.ToggleSoftWrap()
				}
				appliedVer = settingsVer
			}
			gui.Render(c)
		}

		tester := ui.NewTester(renderB, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})
}

func BenchmarkUI_Toolbar_Candidate_A_EmojiStringRendering(b *testing.B) {
	emojis := []string{"📄", "📂", "💾", "🗂️", "✕", "✂️", "📋", "📥", "↩️", "↪️", "🔍", "🔄", "➡️", "📐", "➕", "➖"}
	renderEmoji := func(c *ui.Context) {
		t := c.Theme()
		ui.Row(c).FillWidth().Height(24).Background(t.Surface).Padding(1, 6).Gap(2).AlignItems(ui.Center).Children(func() {
			for idx, em := range emojis {
				e := em
				btn := ui.ButtonBase(c.Key(fmt.Sprintf("emoji-btn-%d", idx))).Size(22, 22).Radius(3).Center()
				btn.Children(func() {
					ui.Text(c, e).FontSize(12)
				})
			}
		})
	}

	tester := ui.NewTester(renderEmoji, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_Toolbar_Candidate_B_SVGVectorRendering(b *testing.B) {
	application := newTestApp(b)
	gui := NewUI(application)

	renderSVG := func(c *ui.Context) {
		t := c.Theme()
		gui.renderToolbar(c, t)
	}

	tester := ui.NewTester(renderSVG, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_MenuBar_Candidate_B_InWindowCompact(b *testing.B) {
	application := newTestApp(b)
	gui := NewUI(application)

	renderMenu := func(c *ui.Context) {
		t := c.Theme()
		gui.renderMenuBar(c, t)
	}

	tester := ui.NewTester(renderMenu, 960, 680)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tester.Frame()
	}
}

func BenchmarkUI_TabBar24Tabs_DragReorderReady(b *testing.B) {
	type benchTabDrag struct{ DocID string }

	b.Run("Candidate_A_EagerPointerPositionPerTab", func(b *testing.B) {
		application := newTestApp(b)
		for i := 1; i <= 23; i++ {
			application.NewTab(fmt.Sprintf("tab_%02d.go", i), "package main\n")
		}
		gui := NewUI(application)

		renderA := func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).FillWidth().Height(28).Background(t.Surface).Padding(2, 4, 0, 4).Gap(2).AlignItems(ui.End).Children(func() {
				ui.ScrollHorizontal(c.Key("bench-drag-a-scroll")).Grow(1).Shrink(1).Height(26).Gap(2).AlignItems(ui.End).Children(func() {
					for i, doc := range gui.app.Tabs {
						if doc == nil {
							continue
						}
						idx := i
						pill := ui.ButtonBase(c.Key("bench-drag-a-"+doc.ID)).Height(26).Radius(4, 4, 0, 0).Padding(0, 8).FocusRing(false).AlignItems(ui.Center).Shrink(0)
						pill.Background(t.Surface).Drag(benchTabDrag{DocID: doc.ID})
						_, _, _ = pill.PointerPosition()
						_ = pill.Bounds()
						if _, over := ui.DragOver[benchTabDrag](pill); over {
							_ = idx
						}
						if _, dropped := ui.Drop[benchTabDrag](pill); dropped {
							_ = idx
						}
						pill.Children(func() {
							ui.Text(c, doc.Title).FontSize(11).SingleLine().TextColor(t.Text)
						})
					}
				})
			})
		}

		tester := ui.NewTester(renderA, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})

	b.Run("Candidate_B_LazyDragOverGate", func(b *testing.B) {
		application := newTestApp(b)
		for i := 1; i <= 23; i++ {
			application.NewTab(fmt.Sprintf("tab_%02d.go", i), "package main\n")
		}
		gui := NewUI(application)

		renderB := func(c *ui.Context) {
			t := c.Theme()
			ui.Row(c).FillWidth().Height(28).Background(t.Surface).Padding(2, 4, 0, 4).Gap(2).AlignItems(ui.End).Children(func() {
				ui.ScrollHorizontal(c.Key("bench-drag-b-scroll")).Grow(1).Shrink(1).Height(26).Gap(2).AlignItems(ui.End).Children(func() {
					for i, doc := range gui.app.Tabs {
						if doc == nil {
							continue
						}
						idx := i
						pill := ui.ButtonBase(c.Key("bench-drag-b-"+doc.ID)).Height(26).Radius(4, 4, 0, 0).Padding(0, 8).FocusRing(false).AlignItems(ui.Center).Shrink(0)
						pill.Background(t.Surface).Drag(benchTabDrag{DocID: doc.ID})
						if dragged, over := ui.DragOver[benchTabDrag](pill); over && dragged.DocID != doc.ID {
							_, _, _ = pill.PointerPosition()
							_ = pill.Bounds()
							_ = idx
						}
						if _, dropped := ui.Drop[benchTabDrag](pill); dropped {
							_ = idx
						}
						pill.Children(func() {
							ui.Text(c, doc.Title).FontSize(11).SingleLine().TextColor(t.Text)
						})
					}
				})
			})
		}

		tester := ui.NewTester(renderB, 960, 680)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			tester.Frame()
		}
	})
}



