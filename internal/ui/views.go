package ui

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// 文件表的列宽，表头与每行共用，使
// 各列对齐。
const (
	colCheck  = 22
	colIcon   = 16
	colGap    = 10
	colSize   = 76
	colType   = 110
	colTime   = 130
	colMenu   = 30
	listInset = 14
)

// showRefreshCDN 隐藏“刷新 CDN”操作（操作栏与
// 行/右键菜单），功能修复期间如此。实现
// （s.refreshCDN 与 cdn.go）保留；改为 true 即重新显示。
const showRefreshCDN = false

// 响应式列可见性，取自窗口宽度。
func showTypeCol(cx *core.Scope) bool { return cx.Env().Window().Width >= 900 }
func showTimeCol(cx *core.Scope) bool { return cx.Env().Window().Width >= 760 }

// colIf 仅在 cond 成立时显示某列节点。
func colIf(cond func() bool, node core.Node) core.Node {
	return core.Show{When: cond,
		Then: func(*core.Scope) core.Node { return node },
		Else: func(*core.Scope) core.Node { return core.View{} }}
}

func (s *appState) browseView(cx *core.Scope) core.Node {
	return core.View{
		Style:    core.Style{Direction: core.Column, FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{s.browseToolbar(cx), s.selectionBar(cx), s.fileList(cx)},
	}
}

func (s *appState) browseToolbar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	compact := cx.Env().Window().Width < 640
	filterW := core.Points(220)
	pathMax := core.Points(360)
	if compact {
		filterW = 130
		pathMax = 150
	}
	path := core.Text{ContentFunc: func() string {
		root := "/" + s.bucket.Get()
		if p := s.prefix.Get(); p != "" {
			return root + "/" + strings.TrimSuffix(p, "/")
		}
		return root
	}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
		Style: ui.TypeLabel.Merge(core.Style{MaxWidth: core.Pt(pathMax), FlexShrink: 1, MinWidth: core.Pt(0)}), StyleFunc: ui.Colored(colors.Text)}

	var newBtn, upBtn core.Node
	if compact {
		newBtn = ui.IconButton{Icon: lucide.FolderPlus, Label: s.t("action.new"), OnPress: func() { s.folderName.Set(""); s.showFolder.Set(true) }}
		upBtn = ui.IconButton{Icon: lucide.Upload, Label: s.t("action.upload"), Tint: colors.Accent, OnPress: func() { s.beginUpload() }}
	} else {
		newBtn = ui.Button{Text: s.t("action.new"), Icon: lucide.FolderPlus, Variant: ui.ButtonOutline, OnPress: func() { s.folderName.Set(""); s.showFolder.Set(true) }}
		upBtn = ui.Button{Text: s.t("action.upload"), Icon: lucide.Upload, Variant: ui.ButtonPrimary, OnPress: func() { s.beginUpload() }}
	}
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(8, 12),
			Wrap: core.Wrap, BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			ui.IconButton{Icon: lucide.ArrowLeft, Label: s.t("action.up"), OnPress: func() { s.goUp() }, Disabled: func() bool { return s.prefix.Get() == "" }},
			ui.IconButton{Icon: lucide.RefreshCw, Label: s.t("action.refresh"), OnPress: func() { s.loadList(false) }},
			path,
			core.View{Style: core.Style{FlexGrow: 1}},
			core.View{Style: core.Style{Width: core.Pt(filterW)}, Children: []core.Node{ui.Input{
				Value:       func() string { return s.filter.Get() },
				OnChange:    func(v string) { s.filter.Set(v) },
				Placeholder: s.t("ph.filterDir"),
			}}},
			newBtn,
			upBtn,
			core.Show{When: func() bool { return !compact }, Then: func(cx *core.Scope) core.Node {
				return ui.Button{Text: s.t("action.sync"), Icon: lucide.ArrowLeftRight, Variant: ui.ButtonOutline, OnPress: func() { s.openSync() }}
			}, Else: func(cx *core.Scope) core.Node {
				return ui.IconButton{Icon: lucide.ArrowLeftRight, Label: s.t("action.sync"), OnPress: func() { s.openSync() }}
			}},
		},
	}
}

// selAction 绘制一个选择操作：宽屏为文字按钮，
// 紧凑屏为方形图标按钮（带提示/标签）。
func (s *appState) selAction(compact bool, text string, icon func() *core.SVG, variant ui.ButtonVariant, danger bool, disabled func() bool, onPress func()) core.Node {
	if compact {
		var tint func() core.Color
		if danger {
			tint = ui.ColorsOf(s.sc).Danger
		}
		return ui.IconButton{Icon: icon, Label: text, Disabled: disabled, OnPress: onPress, Tint: tint}
	}
	return ui.Button{Text: text, Icon: icon, Variant: variant, Disabled: disabled, OnPress: onPress}
}

func (s *appState) selectionBar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	compact := cx.Env().Window().Width < 640
	none := func() bool { return len(s.activeKeys()) == 0 }
	single := func() bool { keys := s.activeKeys(); return len(keys) == 1 && !strings.HasSuffix(keys[0], "/") }
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Wrap: core.Wrap, Padding: core.Symmetric(6, 12),
			Background: ui.Alpha(colors.Accent(), 0.08), BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			s.selAction(compact, s.t("action.preview"), lucide.Eye, ui.ButtonGhost, false, func() bool { return !single() }, func() {
				if keys := s.activeKeys(); len(keys) == 1 && !strings.HasSuffix(keys[0], "/") {
					s.previewObject(object{Key: keys[0]})
				}
			}),
			s.selAction(compact, s.t("action.download"), lucide.Download, ui.ButtonGhost, false, none, func() {
				s.requestDownload(s.activeKeys())
			}),
			s.selAction(compact, s.t("action.copyTo"), lucide.Copy, ui.ButtonGhost, false, none, func() { s.showCopyMoveSelected(false) }),
			s.selAction(compact, s.t("action.moveTo"), lucide.ArrowLeftRight, ui.ButtonGhost, false, none, func() { s.showCopyMoveSelected(true) }),
			s.selAction(compact, s.t("action.copyLink"), lucide.Link, ui.ButtonGhost, false, func() bool { return !single() }, func() {
				keys := s.activeKeys()
				if len(keys) == 1 && !strings.HasSuffix(keys[0], "/") {
					s.copyLink(object{Key: keys[0]})
				}
			}),
			s.selAction(compact, s.t("action.migrate"), lucide.Send, ui.ButtonGhost, false, func() bool { return !hasFile(s.activeKeys()) }, func() { s.openMigrate(s.activeKeys()) }),
			s.selAction(compact, s.t("action.shareLinks"), lucide.Share2, ui.ButtonGhost, false, none, func() { s.openShare(s.activeKeys()) }),
			core.Show{When: func() bool { return showRefreshCDN && s.bucketDomain() != "" }, Then: func(cx *core.Scope) core.Node {
				return s.selAction(compact, s.t("action.refreshCDN"), lucide.RefreshCw, ui.ButtonGhost, false, none, func() { s.refreshCDN(s.activeKeys()) })
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
			s.selAction(compact, s.t("action.delete"), lucide.Trash, ui.ButtonDanger, true, none, func() { s.requestDelete(s.activeKeys()) }),
			ui.IconButton{Icon: lucide.Eraser, Label: s.t("action.clearSelection"), Disabled: none, OnPress: func() { s.clearSelected(); s.cursor.Set("") }},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{ContentFunc: func() string {
				if n := s.selectedCount(); n > 0 {
					return s.tf("status.checked", n)
				}
				if cur := s.cursor.Get(); cur != "" {
					return baseName(cur)
				}
				return s.t("status.noneSelected")
			}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style:     ui.TypeLabel.Merge(core.Style{FlexShrink: 1, MinWidth: core.Pt(0), TextAlign: core.TextAlignEnd, MaxWidth: core.Pt(360)}),
				StyleFunc: ui.Colored(colors.Text)},
		},
	}
}

func (s *appState) fileList(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style:      core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0), Direction: core.Column},
		OnFileDrop: func(uris []string) { s.dropFiles(uris) },
		Children: []core.Node{
			s.fileListHeader(cx),
			core.Show{
				When: func() bool { return len(s.visible.Get()) == 0 },
				Then: func(cx *core.Scope) core.Node {
					return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, MinHeight: core.Pt(160)}, Children: []core.Node{
						core.Show{When: func() bool { return s.loading.Get() }, Then: func(cx *core.Scope) core.Node {
							return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
								ui.Spinner{Size: 16},
								core.Text{Content: s.t("status.loading"), Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
							}}
						}, Else: func(cx *core.Scope) core.Node {
							return core.Text{ContentFunc: func() string {
								if len(s.accounts.Get()) == 0 {
									return s.t("status.noAccountAdd")
								}
								if s.bucket.Get() == "" {
									return s.t("status.chooseBucket")
								}
								return s.t("status.emptyDir")
							}, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
						}}}}
				},
				Else: func(cx *core.Scope) core.Node {
					return core.Scroll{
						Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0)},
						Children: []core.Node{
							core.Each(
								func() []object { return s.visible.Get() },
								func(o object) string { return o.Key },
								func(row *core.Scope, item func() object, _ func() int) core.Node {
									return s.fileRow(row, item())
								},
							),
							core.Show{When: func() bool { return s.hasNext.Get() }, Then: func(cx *core.Scope) core.Node {
								return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.All(10)}, Children: []core.Node{
									ui.Button{Text: s.t("action.loadMore"), Variant: ui.ButtonOutline, BusyLabel: s.t("status.loadingShort"),
										Busy: func() bool { return s.loadingMore.Get() }, OnPress: func() { s.loadList(true) }},
								}}
							}},
						},
					}
				},
			},
		},
	}
}

// cellText 是固定宽度的表格单元，不收缩，
// 尾部省略，使各列对齐。
func cellText(content string, style core.Style, width core.Points, align core.TextAlign, color func() core.Color) core.Node {
	style = style.Merge(core.Style{Width: core.Pt(width), FlexShrink: 0})
	if align != 0 {
		style = style.Merge(core.Style{TextAlign: align})
	}
	return core.Text{Content: content, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: style, StyleFunc: ui.Colored(color)}
}

func checkCell(child core.Node) core.Node {
	return core.View{
		Style:    core.Style{Width: core.Pt(colCheck), FlexShrink: 0, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		Children: []core.Node{child},
	}
}

func (s *appState) fileListHeader(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: colGap,
			Padding: core.Symmetric(6, listInset), BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			checkCell(ui.Checkbox{
				Checked:       func() bool { return s.allVisibleSelected() },
				Indeterminate: func() bool { return s.someVisibleSelected() && !s.allVisibleSelected() },
				Label:         s.t("action.selectAll"),
				OnChange: func(v bool) {
					if v {
						s.selectAllVisible()
					} else {
						s.clearVisibleSelection()
					}
				},
			}),
			core.View{Style: core.Style{Width: core.Pt(colIcon), FlexShrink: 0}},
			s.sortHead(cx, s.t("label.name"), "name", 0, 0, true),
			s.sortHead(cx, s.t("label.size"), "size", colSize, core.TextAlignEnd, false),
			colIf(func() bool { return showTypeCol(cx) }, s.sortHead(cx, s.t("label.type"), "type", colType, 0, false)),
			colIf(func() bool { return showTimeCol(cx) }, s.sortHead(cx, s.t("label.modified"), "time", colTime, 0, false)),
			core.View{Style: core.Style{Width: core.Pt(colMenu), FlexShrink: 0}},
		},
	}
}

// sortHead 是可点击排序的列头：每次点击
// 在 无 → 升序 → 降序 → 无 间循环。激活列显示
// 箭头与强调色。
func (s *appState) sortHead(cx *core.Scope, label, col string, width core.Points, align core.TextAlign, grow bool) core.Node {
	active := func() bool { return s.sortCol.Get() == col }
	st := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: 0, Cursor: core.CursorPointer}
	if grow {
		st.FlexGrow, st.MinWidth = 1, core.Pt(0)
	} else {
		st.Width = core.Pt(width)
	}
	if align == core.TextAlignEnd {
		st.JustifyContent = core.JustifyEnd
	}
	return core.View{
		Style:   st,
		OnPress: func(core.PressEvent) { s.toggleSort(col) },
		Children: []core.Node{core.Text{
			ContentFunc: func() string {
				if !active() {
					return label
				}
				if s.sortAsc.Get() {
					return label + " ↑"
				}
				return label + " ↓"
			},
			MaxLines: 1, Style: ui.TypeCaption,
			StyleFunc: func() core.Style {
				colors := ui.ColorsOf(cx)
				if active() {
					return core.Style{Color: colors.Accent()} // primary color: label and arrow
				}
				return core.Style{Color: colors.Muted()}
			},
		}},
	}
}

// menuPresentation 决定上下文菜单的打开方式：桌面在指针处弹出，
// 触屏设备（手机/平板）为底部弹层，这正是
// 触屏显示菜单的方式。
func menuPresentation(cx *core.Scope) base.Presentation {
	if cx.Env().Desktop() {
		return base.PresentPopup
	}
	return base.PresentSheet
}

// rowMenuItems 是对象的文件操作菜单，由行的
// “更多”按钮与其右键菜单共用。canOpen 会加入“打开”
// 操作（进入目录或预览文件）。
func (s *appState) rowMenuItems(o object, canOpen bool) []core.Node {
	items := make([]core.Node, 0, 10)
	if canOpen {
		items = append(items, ui.MenuItem{Text: s.t("action.open"), Icon: lucide.FolderOpen, OnSelect: func() { s.activate(o) }})
	}
	if showRefreshCDN && s.bucketDomain() != "" && !o.Dir {
		items = append(items, ui.MenuItem{Text: s.t("action.refreshCDN"), Icon: lucide.RefreshCw, OnSelect: func() { s.refreshCDN([]string{o.Key}) }})
	}
	return append(items,
		ui.MenuItem{Text: s.t("action.preview"), Icon: lucide.Eye, OnSelect: func() { s.previewObject(o) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.details"), Icon: lucide.Info, OnSelect: func() { s.showDetailsFor(o) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.properties"), Icon: lucide.Settings, OnSelect: func() { s.openProps(o) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.imageProcess"), Icon: lucide.Image, OnSelect: func() { s.openImage(o) }, Disabled: func() bool { return o.Dir || objectKind(o) != "image" }},
		ui.MenuItem{Text: s.t("action.download"), Icon: lucide.Download, OnSelect: func() { s.downloadObject(o) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.copyLink"), Icon: lucide.Link, OnSelect: func() { s.copyLink(o) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.shareLinks"), Icon: lucide.Share2, OnSelect: func() { s.openShare([]string{o.Key}) }},
		ui.MenuItem{Text: s.t("action.openInBrowser"), Icon: lucide.ExternalLink, OnSelect: func() { s.openInBrowser(o) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.rename"), Icon: lucide.Pencil, OnSelect: func() { s.showRenameFor(o) }},
		ui.MenuItem{Text: s.t("action.copyToMenu"), Icon: lucide.Copy, OnSelect: func() { s.showCopyMoveFor(o, false) }},
		ui.MenuItem{Text: s.t("action.moveToMenu"), Icon: lucide.ArrowLeftRight, OnSelect: func() { s.showCopyMoveFor(o, true) }},
		ui.MenuItem{Text: s.t("action.migrate"), Icon: lucide.Send, OnSelect: func() { s.openMigrate([]string{o.Key}) }, Disabled: func() bool { return o.Dir }},
		ui.MenuItem{Text: s.t("action.delete"), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.requestDelete([]string{o.Key}) }},
	)
}

func (s *appState) fileRow(cx *core.Scope, o object) core.Node {
	colors := ui.ColorsOf(cx)
	kind := "file"
	if o.Dir {
		kind = "dir"
	} else {
		kind = objectKind(o)
	}
	size := humanSize(o.Size)
	if o.Dir {
		size = "—"
	}
	menu := core.View{
		Style: core.Style{Width: core.Pt(colMenu), FlexShrink: 0, Direction: core.Row, AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd},
		Children: []core.Node{ui.Menu{
			Trigger:  ui.Button{Icon: lucide.Ellipsis, Variant: ui.ButtonGhost, Size: ui.SizeSmall, Label: s.t("action.more")},
			Children: s.rowMenuItems(o, true),
		}},
	}
	row := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: colGap, Width: core.Pct(100), BoxSizing: core.BorderBox, Padding: core.Edges{Left: listInset, Right: listInset}, Cursor: core.CursorPointer},
		StyleFunc: func() core.Style {
			c := ui.ColorsOf(cx)
			switch {
			case s.isSelected(o.Key):
				return core.Style{Background: ui.Alpha(c.Accent(), 0.16)}
			case s.cursor.Get() == o.Key:
				return core.Style{Background: ui.Alpha(c.Accent(), 0.10)}
			default:
				return core.Style{Hover: &core.Style{Background: ui.Alpha(c.Text(), 0.05)}}
			}
		},
		OnPress: func(e core.PressEvent) { s.rowPress(o, e) },
		Children: []core.Node{
			checkCell(ui.Checkbox{
				Checked:  func() bool { return s.isSelected(o.Key) },
				Label:    "选择 " + o.Name(),
				OnChange: func(bool) { s.toggleSelected(o.Key) },
			}),
			ui.IconOf(fileIcon(kind), colIcon, fileColor(kind)),
			core.Text{Content: o.Name(), MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{Color: colors.Text(), FontSize: 13, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}},
			cellText(size, ui.TypeCaption, colSize, core.TextAlignEnd, colors.Text),
			colIf(func() bool { return showTypeCol(cx) }, cellText(o.Mime, ui.TypeCaption, colType, 0, colors.Muted)),
			colIf(func() bool { return showTimeCol(cx) }, cellText(formatPutTime(o.PutTime), ui.TypeCaption, colTime, 0, colors.Muted)),
			menu,
		},
	}
	return ui.ContextMenu{
		Style:        core.Style{Width: core.Pct(100)},
		Trigger:      row,
		Children:     s.rowMenuItems(o, true),
		Presentation: menuPresentation(cx),
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				s.cursor.Set(o.Key)
			}
		},
	}
}

func (s *appState) activate(o object) {
	if o.Dir {
		s.openDir(o.Key)
		return
	}
	s.previewObject(o)
}

// rowPress 单击高亮该行（复选框独立），
// 双击打开；修饰键单击勾选以备批量操作。
func (s *appState) rowPress(o object, e core.PressEvent) {
	if e.Clicks >= 2 {
		s.activate(o)
		return
	}
	if e.Modifiers.Control || e.Modifiers.Platform || e.Modifiers.Shift {
		s.toggleSelected(o.Key)
		return
	}
	s.cursor.Set(o.Key)
}

// searchRowPress 单击高亮结果，
// 双击预览文件；修饰键单击勾选以备批量操作。
func (s *appState) searchRowPress(o object, e core.PressEvent) {
	if e.Clicks >= 2 {
		if !o.Dir {
			s.previewObject(o)
		}
		return
	}
	if e.Modifiers.Control || e.Modifiers.Platform || e.Modifiers.Shift {
		s.search.toggleSelected(o.Key)
		return
	}
	s.search.cursor.Set(o.Key)
}

func (s *appState) allVisibleSelected() bool {
	objs := s.visible.Get()
	if len(objs) == 0 {
		return false
	}
	for _, o := range objs {
		if !s.isSelected(o.Key) {
			return false
		}
	}
	return true
}

func (s *appState) someVisibleSelected() bool {
	for _, o := range s.visible.Get() {
		if s.isSelected(o.Key) {
			return true
		}
	}
	return false
}

func (s *appState) selectAllVisible() {
	for _, o := range s.visible.Get() {
		if !s.isSelected(o.Key) {
			s.setSelected(o.Key, true)
		}
	}
}

func (s *appState) clearVisibleSelection() {
	for _, o := range s.visible.Get() {
		if s.isSelected(o.Key) {
			s.setSelected(o.Key, false)
		}
	}
}

func fileIcon(kind string) func() *core.SVG {
	switch kind {
	case "dir":
		return lucide.Folder
	case "image":
		return lucide.FileImage
	case "video":
		return lucide.FileVideoCamera
	case "audio":
		return lucide.FileMusic
	case "pdf":
		return lucide.FileText
	case "doc":
		return lucide.FileText
	case "markdown":
		return lucide.FileText
	case "text":
		return lucide.FileText
	case "code":
		return lucide.FileCode
	case "json":
		return lucide.FileBraces
	case "xml":
		return lucide.FileCode
	case "spreadsheet":
		return lucide.FileSpreadsheet
	case "presentation":
		return lucide.Presentation
	case "archive":
		return lucide.FileArchive
	case "font":
		return lucide.FileType
	case "app":
		return lucide.Package
	case "database":
		return lucide.Database
	case "key":
		return lucide.FileKey
	case "config":
		return lucide.FileCog
	case "log":
		return lucide.ScrollText
	case "script":
		return lucide.FileTerminal
	case "ebook":
		return lucide.BookOpen
	case "calendar":
		return lucide.Calendar
	case "contact":
		return lucide.FileUser
	default:
		return lucide.File
	}
}

// fileColor 给文件类型图标着色，使各类别一眼
// 可辨，正如文件管理器为类型图标着色。
func fileColor(kind string) func() core.Color {
	switch kind {
	case "dir":
		return solid(0x3B82F6) // blue
	case "image":
		return solid(0x16A34A) // green
	case "video":
		return solid(0x7C3AED) // violet
	case "audio":
		return solid(0xDB2777) // pink
	case "pdf":
		return solid(0xDC2626) // red
	case "doc":
		return solid(0x2563EB) // blue
	case "spreadsheet":
		return solid(0x15A34A) // green
	case "presentation":
		return solid(0xEA580C) // orange
	case "ebook":
		return solid(0x9333EA) // purple
	case "archive":
		return solid(0xD97706) // amber
	case "font":
		return solid(0x0D9488) // teal
	case "app":
		return solid(0x4F46E5) // indigo
	case "database":
		return solid(0x0891B2) // cyan
	case "key":
		return solid(0xB45309) // brown-amber
	case "config":
		return solid(0x64748B) // slate
	case "code":
		return solid(0x0284C7) // sky
	case "json":
		return solid(0xCA8A04) // yellow
	case "xml":
		return solid(0xEA580C) // orange
	case "markdown":
		return solid(0x4338CA) // indigo
	case "log":
		return solid(0x6B7280) // gray
	case "script":
		return solid(0x059669) // emerald
	case "calendar":
		return solid(0xE11D48) // rose
	case "contact":
		return solid(0x0EA5E9) // sky
	case "text":
		return solid(0x475569) // slate
	default:
		return solid(0x94A3B8) // gray
	}
}

func solid(hex uint32) func() core.Color {
	return func() core.Color { return core.RGB(hex) }
}

// --- advanced search -------------------------------------------------

// searchTypesLabel 以当前语言命名已选的存储类型。
// （同上一行）
func (s *appState) searchTypesLabel() string {
	m := s.search.classes.Get()
	names := make([]string, 0, len(m))
	for _, c := range s.storageClasses() {
		if m[c.Token] {
			names = append(names, s.t(c.Key))
		}
	}
	if len(names) == 0 {
		return s.t("label.allTypes")
	}
	return strings.Join(names, "、")
}

func (s *appState) searchView(cx *core.Scope) core.Node {
	return core.View{
		Style:    core.Style{Direction: core.Column, FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{s.searchForm(cx), s.searchSelectionBar(cx), s.searchResults(cx)},
	}
}

// searchSelectionBar 承载对高级搜索结果中已勾选项的文件操作。
// （同上一行）
func (s *appState) searchSelectionBar(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	compact := cx.Env().Window().Width < 640
	q := s.search
	none := func() bool { return len(q.activeKeys()) == 0 }
	single := func() bool { return len(q.activeKeys()) == 1 }
	return core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Wrap: core.Wrap, Padding: core.Symmetric(6, 12),
			Background: ui.Alpha(colors.Accent(), 0.08), BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			ui.Checkbox{
				Checked:       func() bool { return q.allSelected() },
				Indeterminate: func() bool { return q.someSelected() && !q.allSelected() },
				Text:          s.t("action.selectAll"),
				OnChange: func(v bool) {
					if v {
						q.selectAll()
					} else {
						q.clearSelected()
					}
				},
			},
			s.selAction(compact, s.t("action.preview"), lucide.Eye, ui.ButtonGhost, false, func() bool { return !single() }, func() {
				if keys := q.activeKeys(); len(keys) == 1 {
					s.previewObject(object{Key: keys[0]})
				}
			}),
			s.selAction(compact, s.t("action.download"), lucide.Download, ui.ButtonGhost, false, none, func() {
				s.requestDownload(q.activeKeys())
			}),
			s.selAction(compact, s.t("action.copyTo"), lucide.Copy, ui.ButtonGhost, false, none, func() { s.showCopyMoveKeys(q.activeKeys(), false) }),
			s.selAction(compact, s.t("action.moveTo"), lucide.ArrowLeftRight, ui.ButtonGhost, false, none, func() { s.showCopyMoveKeys(q.activeKeys(), true) }),
			s.selAction(compact, s.t("action.copyLink"), lucide.Link, ui.ButtonGhost, false, func() bool { return !single() }, func() {
				if keys := q.activeKeys(); len(keys) == 1 {
					s.copyLink(object{Key: keys[0]})
				}
			}),
			s.selAction(compact, s.t("action.migrate"), lucide.Send, ui.ButtonGhost, false, func() bool { return !hasFile(q.activeKeys()) }, func() { s.openMigrate(q.activeKeys()) }),
			s.selAction(compact, s.t("action.shareLinks"), lucide.Share2, ui.ButtonGhost, false, none, func() { s.openShare(q.activeKeys()) }),
			core.Show{When: func() bool { return showRefreshCDN && s.bucketDomain() != "" }, Then: func(cx *core.Scope) core.Node {
				return s.selAction(compact, s.t("action.refreshCDN"), lucide.RefreshCw, ui.ButtonGhost, false, none, func() { s.refreshCDN(q.activeKeys()) })
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
			s.selAction(compact, s.t("action.delete"), lucide.Trash, ui.ButtonDanger, true, none, func() { s.requestDelete(q.activeKeys()) }),
			ui.IconButton{Icon: lucide.Eraser, Label: s.t("action.clearSelection"), Disabled: none, OnPress: func() { q.clearSelected(); q.cursor.Set("") }},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{ContentFunc: func() string {
				if n := q.selectedCount(); n > 0 {
					return s.tf("status.checked", n)
				}
				if cur := q.cursor.Get(); cur != "" {
					return baseName(cur)
				}
				return s.t("status.noneSelected")
			}, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style:     ui.TypeLabel.Merge(core.Style{FlexShrink: 1, MinWidth: core.Pt(0), TextAlign: core.TextAlignEnd, MaxWidth: core.Pt(360)}),
				StyleFunc: ui.Colored(colors.Text)},
		},
	}
}

func (s *appState) searchForm(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	q := s.search
	field := func(label string, in core.Node, width core.Points) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4, Width: core.Pt(width)}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			in,
		}}
	}
	textInput := func(sig *core.Signal[string], placeholder string) core.Node {
		return ui.Input{Value: func() string { return sig.Get() }, OnChange: func(v string) { sig.Set(v) }, Placeholder: placeholder}
	}
	typeItems := []core.Node{ui.MenuItem{Text: s.t("action.clearTypes"), OnSelect: func() { q.clearClasses() }}}
	for _, st := range s.storageClasses() {
		st := st
		typeItems = append(typeItems, ui.MenuItem{
			Text:            s.tf("types.item", s.t(st.Key), st.Token),
			NoCloseOnSelect: true,
			Checked:         func() bool { return q.hasClass(st.Token) },
			OnSelect:        func() { q.toggleClass(st.Token) },
		})
	}
	typeMenu := ui.Menu{
		Trigger: ui.Button{Label: s.t("label.storageClass")},
		Face: core.View{
			Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, Width: core.Pct(100),
				Height: core.Pt(ui.SizeSmall.Height()), Padding: core.Symmetric(0, 10), BorderWidth: 1,
				BorderColor: colors.FieldBorder(), CornerRadius: ui.RadiusControl, Background: colors.Field(), OverflowX: core.Hidden},
			StyleFunc: func() core.Style { return core.Style{Hover: &core.Style{Background: colors.Hover()}} },
			Children: []core.Node{
				ui.IconOf(lucide.ListFilter, 14, colors.Muted),
				// 单行、按宽度裁剪的标签：省略号只在
				// 文本溢出其框时显示。
				core.Text{ContentFunc: func() string { return s.searchTypesLabel() }, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
					Style: core.Style{Color: colors.Text(), FontSize: 13, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}},
			},
		},
		MaxHeight: 260,
		Children:  typeItems,
	}
	fieldsRow := func(wrap bool) core.Node {
		st := core.Style{Direction: core.Row, Gap: 10}
		if wrap {
			st.Wrap = core.Wrap
		}
		return core.View{Style: st, Children: []core.Node{
			field(s.t("label.prefix"), textInput(q.prefix, "images/2024/"), 110),
			field(s.t("label.suffixes"), textInput(q.suffixes, "png,jpg,gif"), 110),
			field(s.t("label.mime"), textInput(q.mimes, "image/*,text/*"), 110),
			field(s.t("label.storageClass"), typeMenu, 220),
			field(s.t("label.minSize"), textInput(q.minSize, "10K"), 120),
			field(s.t("label.maxSize"), textInput(q.maxSize, "5M"), 120),
			field(s.t("label.startTime"), textInput(q.start, "2024-01-01 00:00:00"), 200),
			field(s.t("label.endTime"), textInput(q.end, "2024-12-31 23:59:59"), 200),
		}}
	}
	return core.View{
		Style: core.Style{Direction: core.Column, Gap: 10, Padding: core.All(14),
			BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				core.Text{Content: s.t("search.title"), Style: ui.TypeTitle, StyleFunc: ui.Colored(colors.Text)},
				core.View{Style: core.Style{FlexGrow: 1}},
				ui.IconButton{Icon: func() *core.SVG {
					if q.collapsed.Get() {
						return lucide.ChevronDown()
					}
					return lucide.ChevronUp()
				}, Label: s.t("action.expandCollapse"), OnPress: func() { q.collapsed.Set(!q.collapsed.Get()) }},
			}},
			core.Show{When: func() bool { return !q.collapsed.Get() }, Then: func(cx *core.Scope) core.Node {
				return fieldsRow(true)
			}, Else: func(cx *core.Scope) core.Node {
				// 折叠：参数占一行，在窄屏上
				// 横向滚动，而不是堆成多行。
				return core.Scroll{Horizontal: true, HideIndicator: true, Style: core.Style{Height: core.Pt(56), FlexShrink: 0},
					Children: []core.Node{fieldsRow(false)}}
			}},
			core.Show{When: func() bool { return !q.collapsed.Get() }, Then: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16, Wrap: core.Wrap}, Children: []core.Node{
					ui.Checkbox{Text: s.t("label.includeDirs"), Checked: func() bool { return q.includeDirs.Get() }, OnChange: func(v bool) { q.includeDirs.Set(v) }},
					ui.Checkbox{Text: s.t("label.readableSize"), Checked: func() bool { return q.readable.Get() }, OnChange: func(v bool) { q.readable.Set(v) }},
					ui.Checkbox{Text: s.t("label.exportHeader"), Checked: func() bool { return q.header.Get() }, OnChange: func(v bool) { q.header.Set(v) }},
					core.View{Style: core.Style{Width: core.Pt(160)}, Children: []core.Node{ui.Select[string]{
						Options:  []ui.Option[string]{{Value: "tab", Label: s.t("label.tabSep")}, {Value: "comma", Label: s.t("label.commaSep")}},
						Value:    func() string { return q.sep.Get() },
						OnChange: func(v string) { q.sep.Set(v) },
					}}},
				}}
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
				ui.Button{Text: s.t("action.startSearch"), Icon: lucide.Search, Variant: ui.ButtonPrimary, OnPress: func() { s.runSearch() },
					Busy: func() bool { return q.scanning.Get() }, BusyLabel: s.t("status.scanningShort")},
				ui.Button{Text: s.t("action.stop"), Icon: lucide.X, Variant: ui.ButtonOutline, OnPress: func() { s.runSearch() }, Disabled: func() bool { return !q.scanning.Get() }},
				ui.Button{Text: s.t("action.exportResults"), Icon: lucide.Save, Variant: ui.ButtonOutline, OnPress: func() { s.exportResults() }},
				core.Text{ContentFunc: func() string {
					return s.tf("status.scanResult", q.scanned.Get(), len(q.results.Get()))
				}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			}},
			core.Show{When: func() bool { return q.errMsg.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{ContentFunc: func() string { return q.errMsg.Get() }, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Danger)}
			}},
		},
	}
}

func (s *appState) searchResults(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	q := s.search
	return core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0), Padding: core.All(8)},
		Children: []core.Node{core.Show{
			When: func() bool { return len(q.results.Get()) == 0 },
			Then: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, MinHeight: core.Pt(160)},
					Children: []core.Node{core.Text{ContentFunc: func() string {
						if q.scanning.Get() {
							return s.t("status.scanning")
						}
						return s.t("status.searchHint")
					}, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}}}
			},
			Else: func(cx *core.Scope) core.Node {
				return core.Scroll{
					Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0)},
					Children: []core.Node{core.Each(
						func() []object { return q.results.Get() },
						func(o object) string { return o.Key },
						func(row *core.Scope, item func() object, _ func() int) core.Node {
							return s.searchRow(row, item())
						},
					)},
				}
			},
		}},
	}
}

func (s *appState) searchRow(row *core.Scope, o object) core.Node {
	colors := ui.ColorsOf(row)
	q := s.search
	size := displaySize(o.Size, q.readable.Get())
	kind := objectKind(o)
	items := s.rowMenuItems(o, false)
	body := core.View{
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: colGap, Width: core.Pct(100), BoxSizing: core.BorderBox, Padding: core.Edges{Left: listInset, Right: listInset}, Cursor: core.CursorPointer},
		StyleFunc: func() core.Style {
			c := ui.ColorsOf(row)
			switch {
			case q.isSelected(o.Key):
				return core.Style{Background: ui.Alpha(c.Accent(), 0.16)}
			case q.cursor.Get() == o.Key:
				return core.Style{Background: ui.Alpha(c.Accent(), 0.10)}
			default:
				return core.Style{Hover: &core.Style{Background: ui.Alpha(c.Text(), 0.05)}}
			}
		},
		OnPress: func(e core.PressEvent) { s.searchRowPress(o, e) },
		Children: []core.Node{
			checkCell(ui.Checkbox{
				Checked:  func() bool { return q.isSelected(o.Key) },
				Label:    "选择 " + o.Key,
				OnChange: func(bool) { q.toggleSelected(o.Key) },
			}),
			ui.IconOf(fileIcon(kind), colIcon, fileColor(kind)),
			core.Text{Content: o.Key, MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{Color: colors.Text(), FontSize: 13, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}},
			cellText(size, ui.TypeCaption, colSize, core.TextAlignEnd, colors.Text),
			colIf(func() bool { return showTypeCol(row) }, cellText(o.Mime, ui.TypeCaption, colType, 0, colors.Muted)),
			colIf(func() bool { return showTimeCol(row) }, cellText(formatPutTime(o.PutTime), ui.TypeCaption, colTime, 0, colors.Muted)),
		},
	}
	return ui.ContextMenu{
		Style:        core.Style{Width: core.Pct(100)},
		Trigger:      body,
		Children:     items,
		Presentation: menuPresentation(row),
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				q.cursor.Set(o.Key)
			}
		},
	}
}

// uploadPanelView 是传输列表：分「上传 / 同步」两段，每个文件一行。
func (s *appState) uploadPanelView(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Direction: core.Column, Height: core.Pt(220), BorderWidth: 1, Borders: core.Edges{Top: 1},
			BorderColor: colors.Border(), Background: colors.Field()},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(4, 10), Wrap: core.Wrap}, Children: []core.Node{
				ui.Tabs[string]{
					Variant: ui.TabsSegmented,
					Options: []ui.Option[string]{
						{Value: "upload", Label: s.tf("transfer.tab.upload", s.transferCount("upload"))},
						{Value: "sync", Label: s.tf("transfer.tab.sync", s.transferCount("sync"))},
					},
					Value:    func() string { return s.transferTab.Get() },
					OnChange: func(v string) { s.transferTab.Set(v) },
				},
				core.View{Style: core.Style{FlexGrow: 1}},
				core.Show{When: func() bool { return s.hasActiveTransfers() }, Then: func(cx *core.Scope) core.Node {
					return ui.Button{Text: s.t("action.pauseAll"), Icon: lucide.Pause, Size: ui.SizeSmall, Variant: ui.ButtonGhost, OnPress: func() { s.pauseAllTransfers() }}
				}, Else: func(cx *core.Scope) core.Node { return core.View{} }},
				core.Show{When: func() bool { return s.hasPausedTransfers() }, Then: func(cx *core.Scope) core.Node {
					return ui.Button{Text: s.t("action.resumeAll"), Icon: lucide.Play, Size: ui.SizeSmall, Variant: ui.ButtonGhost, OnPress: func() { s.resumeAllTransfers() }}
				}, Else: func(cx *core.Scope) core.Node { return core.View{} }},
				ui.Button{Text: s.t("action.clearFinished"), Size: ui.SizeSmall, Variant: ui.ButtonGhost, OnPress: func() { s.clearFinishedUploads() }},
				ui.IconButton{Icon: lucide.X, Label: s.t("action.collapse"), OnPress: func() { s.uploadPanel.Set(false) }},
			}},
			core.Scroll{Style: core.Style{FlexGrow: 1, Padding: core.All(8)}, Children: []core.Node{core.Each(
				func() []uploadTask {
					kind := s.transferTab.Get()
					all := s.uploads.Get()
					out := make([]uploadTask, 0, len(all))
					for _, t := range all {
						if t.Kind == kind {
							out = append(out, t)
						}
					}
					return out
				},
				func(t uploadTask) int { return t.ID },
				func(row *core.Scope, item func() uploadTask, _ func() int) core.Node {
					return s.uploadRow(row, item)
				},
			)}},
		},
	}
}

// uploadControls 是任务行尾的 暂停/继续/重试 按钮。
func (s *appState) uploadControls(get func() uploadTask) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Width: core.Pt(26), FlexShrink: 0, JustifyContent: core.JustifyEnd}, Children: []core.Node{
		core.Show{When: func() bool {
			st := get().State
			return st == "等待" || transferringTask(get())
		}, Then: func(cx *core.Scope) core.Node {
			return ui.IconButton{Icon: lucide.Pause, Label: s.t("action.pause"), OnPress: func() { s.pauseTransfer(get().ID) }}
		}, Else: func(*core.Scope) core.Node { return core.View{} }},
		core.Show{When: func() bool { return get().State == "已暂停" }, Then: func(cx *core.Scope) core.Node {
			return ui.IconButton{Icon: lucide.Play, Label: s.t("action.resume"), OnPress: func() { s.resumeTransfer(get().ID) }}
		}, Else: func(*core.Scope) core.Node { return core.View{} }},
		core.Show{When: func() bool { return get().State == "失败" }, Then: func(cx *core.Scope) core.Node {
			return ui.IconButton{Icon: lucide.RefreshCw, Label: s.t("action.retry"), OnPress: func() { s.resumeTransfer(get().ID) }}
		}, Else: func(*core.Scope) core.Node { return core.View{} }},
	}}
}

func (s *appState) uploadRow(row *core.Scope, get func() uploadTask) core.Node {
	colors := ui.ColorsOf(row)
	stateColor := func() core.Color {
		switch get().State {
		case "完成":
			return colors.Up()
		case "失败":
			return colors.Danger()
		default:
			return colors.Muted()
		}
	}
	// 百分比与明细分别是固定宽度、右对齐的、
	// 等宽单元，使整块靠右，且
	// 百分比或大小变化时都不会跳动。
	percent := func() string {
		t := get()
		if !transferringTask(t) {
			return ""
		}
		pct := 0
		if t.Total > 0 {
			pct = int(t.Done * 100 / t.Total)
		}
		return fmt.Sprintf("%3d%%", pct)
	}
	detail := func() string {
		t := get()
		switch t.State {
		case "完成":
			return "✓ " + s.t("upload.done")
		case "失败":
			if t.Error != "" {
				return "✗ " + s.t("upload.failed") + "：" + t.Error
			}
			return "✗ " + s.t("upload.failed")
		case "上传中", "下载中":
			return fmt.Sprintf("%s / %s", humanSize(t.Done), humanSize(t.Total))
		case "已暂停":
			return "⏸ " + s.t("action.pause")
		default:
			return s.t("upload.waiting")
		}
	}
	cell := func(content func() string, width core.Points) core.Node {
		return core.Text{ContentFunc: content, MaxLines: 1,
			Style:     ui.TypeCaption.Merge(core.Style{Width: core.Pt(width), FlexShrink: 0, FontFamily: ui.Mono, TextAlign: core.TextAlignEnd}),
			StyleFunc: ui.Colored(stateColor)}
	}
	return core.View{
		Style: core.Style{Direction: core.Column, Gap: 4, Padding: core.Symmetric(4, 8)},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
				ui.IconOf(func() *core.SVG {
					if get().Dir == "down" {
						return lucide.ArrowDown()
					}
					return lucide.ArrowUp()
				}, 12, func() core.Color { return colors.Muted() }),
				ui.IconOf(func() *core.SVG { return fileIcon(extKind(get().Name))() }, colIcon, func() core.Color { return fileColor(extKind(get().Name))() }),
				core.Text{ContentFunc: func() string { return get().Name }, MaxLines: 1,
					Style: core.Style{Color: colors.Text(), FontSize: 13, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}},
				cell(percent, 46),
				cell(detail, 176),
				s.uploadControls(get),
			}},
			core.Show{When: func() bool { st := get().State; return st != "完成" && st != "失败" }, Then: func(cx *core.Scope) core.Node {
				return ui.Progress{Value: func() float32 {
					t := get()
					if t.Total <= 0 {
						return 0
					}
					return float32(t.Done) * 100 / float32(t.Total)
				}}
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
		},
	}
}
