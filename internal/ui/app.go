// Command qiniuoss 是基于
// NSGo 构建的多云对象存储桌面管理工具：七牛云 Kodo 走
// 七牛 SDK，腾讯 COS 与阿里 OSS 走其 S3 兼容端点。
package ui

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	// 通过 init 注册应用目录（appName，以及日后的 NSGo 组件
	// 消息），让 NSGo 及其控件使用
	// 应用的语言，而不是回退英文。
	_ "com.maguo.qiniuoss/internal/i18n/locales"
)

// narrow 报告窗口是否过窄，不应把侧栏
// 放在内容旁。
func narrow(cx *core.Scope) func() bool {
	return func() bool { return cx.Env().Window().Width < 860 }
}

// Root 是应用的首屏。
func Root(cx *core.Scope) core.Node {
	s := newState(cx)
	isNarrow := narrow(cx)
	// 设置应用菜单（macOS 菜单栏：关于之后加「功能介绍」）。
	s.installMenu(cx)
	// 整个视图建在 Dynamic 内，
	// 因此切换语言（所有 s.t 读取都依赖它）会重建标签。
	return core.Dynamic(func(cx *core.Scope) core.Node {
		cx.SetTitle(s.t("app.title"))
		colors := ui.ColorsOf(cx)
		return core.View{
			Style: core.Style{Direction: core.Row, FlexGrow: 1, FlexShrink: 1, Background: colors.Background(),
				PaddingEnv: core.EnvAll(core.EnvSafeArea)},
			Children: []core.Node{
				s.sidebarSlot(cx, isNarrow),
				core.View{
					Style: core.Style{Direction: core.Column, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)},
					Children: []core.Node{
						s.header(cx, isNarrow),
						s.errorBanner(cx),
						core.View{
							Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0)},
							Children: []core.Node{
								core.Show{
									When: func() bool { return s.tab.Get() == "search" },
									Then: s.searchView,
									Else: s.browseView,
								},
							},
						},
						core.Show{When: func() bool { return s.uploadPanel.Get() }, Then: s.uploadPanelView, Else: func(*core.Scope) core.Node { return core.View{} }},
						s.statusBar(cx),
						core.Show{When: func() bool { return s.debugOn.Get() }, Then: s.debugPanel, Else: func(*core.Scope) core.Node { return core.View{} }},
					},
				},
				s.dialogs(cx),
				// 用 Topmost overlay 包裹 toast，使其始终位于
				// 弹窗之上：toast overlay 在启动时挂载，之后打开的
				// 弹窗会把它盖住。
				core.Overlay{
					Topmost:       true,
					PointerEvents: core.PointerEventsBoxNone,
					Style:         core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0)},
					Children:      []core.Node{ui.Toasts{Toaster: s.toaster, Placement: ui.ToastBottom, CloseLabel: s.t("action.close")}},
				},
			},
		}
	})
}

func (s *appState) sidebar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Direction: core.Column, Width: core.Pt(248), FlexShrink: 0, Gap: 10,
			Padding:    core.Edges{Top: 14, Right: 12, Bottom: 12, Left: 12},
			Background: colors.Surface(), BorderWidth: 1, Borders: core.Edges{Right: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				ui.IconOf(lucide.HardDrive, 18, colors.Accent),
				core.Text{Content: s.t("app.title"), Style: ui.TypeTitle, StyleFunc: ui.Colored(colors.Text)},
			}},
			core.Text{Content: s.t("nav.account"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Select[int]{
				OptionsFunc: func() []ui.Option[int] {
					list := s.accounts.Get()
					opts := make([]ui.Option[int], 0, len(list))
					for i, a := range list {
						name := a.Name
						if name == "" {
							name = s.tf("account.name", i+1)
						}
						opts = append(opts, ui.Option[int]{Value: i, Label: name + " · " + s.t(providerLabel(a.Provider))})
					}
					return opts
				},
				Value:       func() int { return s.active.Get() },
				OnChange:    func(i int) { s.switchAccount(i) },
				Placeholder: s.t("ph.selectAccount"),
				Style:       core.Style{Width: core.Pct(100)},
			},
			core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
				ui.Button{Flex: 1, Text: s.t("nav.account"), Icon: lucide.Settings, Variant: ui.ButtonOutline, OnPress: func() { s.openAccountDialog() }},
				ui.Button{Flex: 1, Text: s.t("action.refresh"), Icon: lucide.RefreshCw, Variant: ui.ButtonOutline, OnPress: func() { s.refreshBuckets() }},
			}},
			core.View{Style: core.Style{Height: core.Pt(1), Background: colors.Border(), Margin: core.Edges{Top: 4, Bottom: 4}}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				core.Text{ContentFunc: func() string {
					label := s.t("nav.buckets")
					if a, ok := s.current(); ok {
						label += " · " + s.t(providerLabel(a.Provider))
					}
					return label
				}, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}), StyleFunc: ui.Colored(colors.Muted)},
				ui.Button{Text: s.t("action.newBucket"), Icon: lucide.Plus, Size: ui.SizeSmall, Variant: ui.ButtonOutline, OnPress: func() { s.openBucketCreate() }},
			}},
			s.bucketList(cx),
		},
	}
}

func (s *appState) bucketList(cx *core.Scope) core.Node {
	return core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{core.Scroll{
			Style: core.Style{FlexGrow: 1},
			Children: []core.Node{core.Each(
				func() []string { return s.buckets.Get() },
				func(b string) string { return b },
				func(row *core.Scope, item func() string, _ func() int) core.Node {
					name := item()
					body := core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0),
							Padding: core.Symmetric(7, 10), CornerRadius: ui.RadiusControl, Cursor: core.CursorPointer},
						StyleFunc: func() core.Style {
							c := ui.ColorsOf(row)
							if s.bucket.Get() == name {
								return core.Style{Background: ui.Alpha(c.Accent(), 0.14), Color: c.Accent()}
							}
							return core.Style{Hover: &core.Style{Background: ui.Alpha(c.Text(), 0.06)}, Color: c.Text()}
						},
						OnPress: func(core.PressEvent) { s.openBucket(name) },
						Children: []core.Node{
							ui.IconOf(lucide.Folder, 16, fileColor("dir")),
							core.View{Style: core.Style{Direction: core.Column, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 1}, Children: []core.Node{
								core.Text{Content: name, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: ui.TypeBody,
									StyleFunc: ui.Colored(ui.ColorsOf(row).Text)},
								core.Show{When: func() bool { return s.bucketMetaOf(name).Note != "" }, Then: func(c *core.Scope) core.Node {
									return core.Text{ContentFunc: func() string { return s.bucketMetaOf(name).Note },
										MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: ui.TypeCaption,
										StyleFunc: ui.Colored(ui.ColorsOf(c).Muted)}
								}, Else: func(*core.Scope) core.Node { return core.View{} }},
							}},
							core.Show{When: func() bool { return s.bucketMetaOf(name).Fav }, Then: func(c *core.Scope) core.Node {
								return ui.IconOf(lucide.Star, 13, ui.ColorsOf(c).Accent)
							}, Else: func(*core.Scope) core.Node { return core.View{} }},
							ui.Menu{Trigger: ui.Button{Icon: lucide.Ellipsis, Variant: ui.ButtonGhost, Size: ui.SizeSmall, Label: s.t("action.more")}, Children: s.bucketMenuItems(name)},
						},
					}
					return ui.ContextMenu{
						Style:        core.Style{Width: core.Pct(100)},
						Trigger:      body,
						Children:     s.bucketMenuItems(name),
						Presentation: menuPresentation(row),
					}
				},
			)},
		}},
	}
}

func (s *appState) header(cx *core.Scope, isNarrow func() bool) core.Node {
	colors := ui.ColorsOf(cx)
	w := cx.Env().Window().Width
	compact := w < 480
	langItems := []core.Node{ui.MenuItem{Text: s.t("label.followSystem"), Checked: func() bool { return s.langPref.Get() == "" },
		OnSelect: func() { s.setLangPref("") }}}
	for _, l := range appLanguages {
		l := l
		langItems = append(langItems, ui.MenuItem{Text: l.Name, Checked: func() bool { return s.langPref.Get() == l.Tag },
			OnSelect: func() { s.setLangPref(l.Tag) }})
	}
	pad := core.Symmetric(10, 16)
	if compact {
		pad = core.Symmetric(8, 10)
	}
	// 窄屏时把 语言 / 传输 / 调试 三个按钮收进一个「…」菜单。
	var settings core.Node
	if compact {
		more := append([]core.Node{}, langItems...)
		more = append(more, ui.MenuSeparator{},
			ui.MenuItem{Text: s.t("action.transfers"), Icon: lucide.ArrowUpDown, OnSelect: func() { s.uploadPanel.Set(true) }},
			ui.MenuItem{Text: s.t("action.debugPanel"), Icon: lucide.Bug, Checked: func() bool { return s.debugOn.Get() },
				OnSelect: func() { s.debugOn.Set(!s.debugOn.Get()) }})
		settings = ui.Menu{
			Trigger:   ui.Button{Icon: lucide.Ellipsis, Variant: ui.ButtonGhost, Label: s.t("action.more")},
			Children:  more,
			MaxHeight: 420,
		}
	} else {
		settings = core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			ui.Menu{
				Trigger:   ui.Button{Icon: lucide.Languages, Variant: ui.ButtonGhost, Label: s.t("label.language")},
				Children:  langItems,
				MaxHeight: 320,
			},
			ui.IconButton{Icon: lucide.ArrowUpDown, Label: s.t("action.transfers"), Selected: func() bool { return s.uploadPanel.Get() },
				OnPress: func() { s.uploadPanel.Set(true) }},
			ui.IconButton{Icon: lucide.Bug, Label: s.t("action.debugPanel"), Selected: func() bool { return s.debugOn.Get() },
				OnPress: func() { s.debugOn.Set(!s.debugOn.Get()) }},
		}}
	}
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: pad, BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			core.Show{When: isNarrow, Then: func(cx *core.Scope) core.Node {
				return ui.IconButton{Icon: lucide.List, Label: s.t("action.menu"), OnPress: func() { s.showSidebar.Set(true) }}
			}, Else: func(cx *core.Scope) core.Node { return core.View{} }},
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
				ui.Tabs[string]{
					Variant: ui.TabsSegmented,
					Equal:   compact,
					Options: []ui.Option[string]{
						{Value: "browse", Label: s.t("nav.browse")},
						{Value: "search", Label: s.t("nav.search")},
					},
					Value:    func() string { return s.tab.Get() },
					OnChange: func(v string) { s.tab.Set(v) },
				},
			}},
			settings,
			core.Show{When: func() bool { return !compact }, Then: func(cx *core.Scope) core.Node {
				return core.Text{ContentFunc: func() string { return s.bucket.Get() }, Style: ui.TypeLabel, MaxLines: 1, StyleFunc: ui.Colored(colors.Muted)}
			}, Else: func(cx *core.Scope) core.Node { return core.View{} }},
		},
	}
}

// sidebarSlot 在宽窗口下把侧栏放在内容旁，
// 窄窗口下作为可关闭的浮层。
func (s *appState) sidebarSlot(cx *core.Scope, isNarrow func() bool) core.Node {
	return core.Show{
		When: func() bool { return !isNarrow() },
		Then: s.sidebar,
		Else: func(cx *core.Scope) core.Node {
			return core.Show{
				When: func() bool { return s.showSidebar.Get() },
				Then: func(cx *core.Scope) core.Node {
					colors := ui.ColorsOf(cx)
					return core.View{
						Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), ZIndex: 50},
						Children: []core.Node{
							core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
								Background: core.RGBA(0x000000, 0.4)}, OnPress: func(core.PressEvent) { s.showSidebar.Set(false) }},
							core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Bottom: core.Pt(0), Width: core.Pt(260),
								Background: colors.Background(), PaddingEnv: core.EnvEdges{Top: core.EnvSafeArea, Bottom: core.EnvSafeArea}}, Children: []core.Node{s.sidebar(cx)}},
						},
					}
				},
				Else: func(cx *core.Scope) core.Node { return core.View{} },
			}
		},
	}
}

func (s *appState) errorBanner(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: func() bool { return s.errMsg.Get() != "" },
		Then: func(cx *core.Scope) core.Node {
			return core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(8, 16),
					Background: ui.Alpha(colors.Danger(), 0.12)},
				Children: []core.Node{
					ui.IconOf(lucide.CircleAlert, 16, colors.Danger),
					core.Text{ContentFunc: func() string { return s.errMsg.Get() }, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1}), StyleFunc: ui.Colored(colors.Danger)},
					ui.IconButton{Icon: lucide.X, Label: s.t("action.close"), OnPress: func() { s.errMsg.Set("") }},
				},
			}
		},
	}
}

func (s *appState) statusBar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(6, 16),
			BorderWidth: 1, Borders: core.Edges{Top: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			core.Show{When: func() bool { return s.loading.Get() }, Then: func(cx *core.Scope) core.Node {
				return ui.Spinner{Size: 14}
			}},
			core.Text{ContentFunc: func() string { return s.status.Get() }, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{ContentFunc: func() string {
				n := s.selectedCount()
				if n == 0 {
					return ""
				}
				return s.tf("status.selected", n)
			}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		},
	}
}

// debugPanel 显示应用发起的 API 调用及其原始响应。
func (s *appState) debugPanel(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	compact := cx.Env().Window().Width < 640
	copyLog := func() {
		var b strings.Builder
		for _, e := range s.debugLog.Get() {
			b.WriteString(e.Text)
			b.WriteByte('\n')
		}
		s.sc.SetClipboard(b.String())
		s.setStatus(s.t("status.debugCopied"))
	}
	buttons := []core.Node{
		ui.Button{Text: s.t("action.copy"), Size: ui.SizeSmall, Variant: ui.ButtonGhost, OnPress: copyLog},
		ui.Button{Text: s.t("action.clear"), Size: ui.SizeSmall, Variant: ui.ButtonGhost, OnPress: func() { s.clearDebug() }},
	}
	if compact {
		buttons = []core.Node{
			ui.IconButton{Icon: lucide.Copy, Label: s.t("action.copy"), OnPress: copyLog},
			ui.IconButton{Icon: lucide.Eraser, Label: s.t("action.clear"), OnPress: func() { s.clearDebug() }},
		}
	}
	header := append([]core.Node{
		core.Text{Content: s.t("debug.title"), MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
			Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, StyleFunc: ui.Colored(colors.Text)},
	}, buttons...)
	header = append(header, ui.IconButton{Icon: lucide.X, Label: s.t("action.closeDebug"), OnPress: func() { s.debugOn.Set(false) }})
	return core.View{
		Style: core.Style{Direction: core.Column, Height: core.Pt(220), BorderWidth: 1, Borders: core.Edges{Top: 1},
			BorderColor: colors.Border(), Background: colors.Field()},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(4, 10)}, Children: header},
			core.Scroll{Style: core.Style{FlexGrow: 1, Padding: core.All(8)}, Children: []core.Node{core.Each(
				func() []debugEntry { return s.debugLog.Get() },
				func(e debugEntry) int { return e.Seq },
				func(row *core.Scope, item func() debugEntry, _ func() int) core.Node {
					return core.Text{ContentFunc: func() string { return item().Text }, Style: ui.TypeCode,
						StyleFunc: ui.Colored(ui.ColorsOf(row).Text), Selectable: core.SelectableOn}
				},
			)}},
		},
	}
}

func (s *appState) openAccountDialog() {
	list := s.accounts.Get()
	if len(list) > 0 {
		i := s.active.Get()
		if i < 0 || i >= len(list) {
			i = 0
		}
		s.loadAccountEditor(i)
	} else {
		s.resetAccountEditor()
	}
	s.showAccounts.Set(true)
}

// resetAccountEditor 清空表单以便新建账户。
func (s *appState) resetAccountEditor() {
	s.editIdx.Set(-1)
	s.accProvider.Set(providerQiniu)
	s.accName.Set("")
	s.accAK.Set("")
	s.accSK.Set("")
	s.accRegion.Set("")
	s.accEndpoint.Set("")
	s.accS3AK.Set("")
	s.accS3SK.Set("")
}

func (s *appState) loadAccountEditor(i int) {
	list := s.accounts.Get()
	if i < 0 || i >= len(list) {
		return
	}
	a := list[i]
	s.editIdx.Set(i)
	s.accProvider.Set(providerCode(a.Provider))
	s.accName.Set(a.Name)
	s.accAK.Set(a.AK)
	s.accSK.Set(a.SK)
	s.accRegion.Set(a.Region)
	s.accEndpoint.Set(a.Endpoint)
	s.accS3AK.Set(a.S3AccessKey)
	s.accS3SK.Set(a.S3SecretKey)
}

func (s *appState) saveAccountEditor() {
	name := trimSpace(s.accName.Get())
	ak := trimSpace(s.accAK.Get())
	sk := trimSpace(s.accSK.Get())
	if ak == "" || sk == "" {
		s.errMsg.Set(s.t("error.accessKeyRequired"))
		return
	}
	if name == "" {
		name = s.t("nav.account") + " " + itoa(len(s.accounts.Get())+1)
	}
	provider := providerCode(s.accProvider.Get())
	region := trimSpace(s.accRegion.Get())
	endpoint := trimSpace(s.accEndpoint.Get())
	if provider != providerQiniu && region == "" && endpoint == "" {
		s.errMsg.Set(s.t("error.regionRequired"))
		return
	}
	s3ak := trimSpace(s.accS3AK.Get())
	s3sk := trimSpace(s.accS3SK.Get())
	if provider != providerQiniu {
		// S3 密钥专用于七牛；COS/OSS 用主密钥签名。
		s3ak, s3sk = "", ""
	}
	list := append([]account(nil), s.accounts.GetUntracked()...)
	i := s.editIdx.Get()
	if i >= 0 && i < len(list) {
		domains := list[i].Domains
		s3ep, s3region := list[i].S3Endpoint, list[i].S3Region
		list[i] = account{Provider: provider, Name: name, AK: ak, SK: sk, Domains: domains,
			Region: region, Endpoint: endpoint, S3AccessKey: s3ak, S3SecretKey: s3sk,
			S3Endpoint: s3ep, S3Region: s3region}
	} else {
		list = append(list, account{Provider: provider, Name: name, AK: ak, SK: sk,
			Region: region, Endpoint: endpoint, S3AccessKey: s3ak, S3SecretKey: s3sk})
		i = len(list) - 1
	}
	s.accounts.Set(list)
	if i >= 0 {
		s.active.Set(i)
	}
	s.persist()
	s.showAccounts.Set(false)
	s.client = nil
	s.search.clearClasses()
	s.bucket.Set("")
	s.objects.Set(nil)
	s.refreshBuckets()
}

// accountNameAt 是账户 i 的显示名，或由其序号推出的
// 缺省名。
func (s *appState) accountNameAt(i int) string {
	list := s.accounts.Get()
	if i < 0 || i >= len(list) {
		return ""
	}
	if name := list[i].Name; name != "" {
		return name
	}
	return s.tf("account.name", i+1)
}

// requestDeleteAccount 删除账户 i 前请求确认。
func (s *appState) requestDeleteAccount(i int) {
	s.accDeleteIdx.Set(i)
	s.showDeleteAccount.Set(true)
}

// confirmDeleteAccount 删除确认对话框所指的账户。
func (s *appState) confirmDeleteAccount() {
	i := s.accDeleteIdx.GetUntracked()
	s.showDeleteAccount.Set(false)
	s.deleteAccount(i)
}

func (s *appState) deleteAccount(i int) {
	list := s.accounts.Get()
	if i < 0 || i >= len(list) {
		return
	}
	delete(s.bucketByAK, list[i].AK)
	list = append(list[:i:i], list[i+1:]...)
	s.accounts.Set(list)
	active := s.active.Get()
	if active >= len(list) {
		active = len(list) - 1
	}
	s.active.Set(active)
	s.persist()
	if active < 0 {
		s.resetAccountEditor()
	} else {
		s.loadAccountEditor(active)
	}
	s.client = nil
	s.bucket.Set("")
	s.objects.Set(nil)
	s.refreshBuckets()
}

func trimSpace(s string) string { return strings.TrimSpace(s) }

func itoa(n int) string { return strconv.Itoa(n) }
