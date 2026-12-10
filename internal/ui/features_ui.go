package ui

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// featRow 是功能介绍表中的一行：功能名（中/英）与本应用、Kodo、COS、ossbrowser
// 四列的支持情况（✅ / ❌ / —）。
type featRow struct {
	zh, en string
	app    string
	kodo   string
	cos    string
	ali    string
}

// featureRows 是「功能介绍」页展示的对比表。
var featureRows = []featRow{
	{"多账户 / 多厂商", "Multi-account / multi-cloud", "✅", "❌", "❌", "❌"},
	{"浏览 / 上传 / 下载 / 删除 / 重命名 / 新建文件夹", "Browse / upload / download / delete / rename / new folder", "✅", "✅", "✅", "✅"},
	{"复制/移动、预览、复制链接、详情", "Copy/move, preview, copy link, details", "✅", "✅", "✅", "✅"},
	{"高级搜索（本地过滤 + 导出）", "Advanced search (filter + export)", "✅", "❌", "❌", "❌"},
	{"创建/删除 Bucket、信息/统计", "Create/delete bucket, info/stats", "✅", "✅", "✅", "✅"},
	{"修改对象存储类型", "Change storage class", "✅", "✅", "✅", "✅"},
	{"归档解冻（Restore）", "Restore from archive", "❌", "✅", "✅", "✅"},
	{"对象元数据 / HTTP 头 / ACL / 软链接", "Object metadata / headers / ACL / symlink", "✅", "—", "✅", "✅"},
	{"图片处理（处理链/水印）", "Image processing (chain/watermark)", "✅", "—", "✅", "—"},
	{"批量导出外链、外链有效期/域名选择", "Batch export links, link expiry/domain", "✅", "✅", "✅", "✅"},
	{"目录分享（提取码）/ 临时授权码", "Folder share (code) / temp credential", "❌", "✅", "✅", "✅"},
	{"大文件分片 / 断点续传、暂停 / 继续", "Multipart / resume, pause / resume", "✅", "✅", "✅", "✅"},
	{"版本控制 / 历史版本 / 文件碎片", "Versioning / versions / parts", "❌", "—", "✅", "✅"},
	{"文件同步（本地↔桶）、文件对比", "File sync (local↔bucket) / compare", "✅", "—", "✅", "—"},
	{"在线编辑文本并保存", "Edit text online and save", "❌", "—", "—", "✅"},
	{"传输加速开关", "Transfer acceleration", "❌", "✅", "—", "✅"},
	{"书签 / 收藏", "Bookmarks / favorites", "✅", "✅", "—", "✅"},
	{"网格/平铺视图、缩略图", "Grid view / thumbnails", "❌", "✅", "—", "✅"},
	{"跨云复制 / 迁移", "Cross-cloud copy / migrate", "✅", "—", "—", "—"},
	{"密钥安全存储（系统钥匙串）", "Secure key storage (keychain)", "❌", "❌", "—", "—"},
}

// installMenu 设置应用菜单（macOS 菜单栏；nil 恢复平台默认）。语言变化时重建。
func (s *appState) installMenu(cx *core.Scope) {
	cx.Effect(func() {
		desktop.SetApplicationMenu(cx, s.applicationMenuItems())
	})
}

// applicationMenuItems 重建整条应用菜单，在「关于」之后加入「功能介绍」。
func (s *appState) applicationMenuItems() []desktop.MenuItem {
	return []desktop.MenuItem{
		{Label: s.t("app.title"), Items: []desktop.MenuItem{
			{Role: desktop.MenuAbout},
			{Label: s.t("menu.features"), OnSelect: func() { s.showFeatures.Set(true) }},
			{Separator: true},
			{Role: desktop.MenuServices},
			{Separator: true},
			{Role: desktop.MenuHide},
			{Role: desktop.MenuHideOthers},
			{Role: desktop.MenuShowAll},
			{Separator: true},
			{Role: desktop.MenuQuit},
		}},
		{Label: s.t("menu.edit"), Items: []desktop.MenuItem{
			{Role: desktop.MenuUndo},
			{Role: desktop.MenuRedo},
			{Separator: true},
			{Role: desktop.MenuCut},
			{Role: desktop.MenuCopy},
			{Role: desktop.MenuPaste},
			{Role: desktop.MenuSelectAll},
		}},
		{Role: desktop.MenuWindowMenu},
		{Role: desktop.MenuHelpMenu},
	}
}

func (s *appState) featuresDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showFeatures)
	zh := s.lang.Get() == "zh"
	pick := func(r featRow) string {
		if zh {
			return r.zh
		}
		return r.en
	}
	head := func(text string) core.Node {
		return core.Text{Content: text, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(64), FlexShrink: 0, TextAlign: core.TextAlignCenter}),
			StyleFunc: ui.Colored(colors.Muted)}
	}
	cell := func(v string) core.Node {
		return core.Text{Content: v, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(64), FlexShrink: 0, TextAlign: core.TextAlignCenter}),
			StyleFunc: ui.Colored(colors.Text)}
	}
	featureHeader := "功能"
	firstCol := "OSS 管理"
	if !zh {
		featureHeader = "Feature"
	}
	rows := make([]core.Node, 0, len(featureRows)+1)
	rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(3, 0), BorderWidth: 1, Borders: core.Edges{Bottom: 1}, BorderColor: colors.Border()}, Children: []core.Node{
		core.Text{Content: featureHeader, Style: ui.TypeCaption.Merge(core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}), StyleFunc: ui.Colored(colors.Muted)},
		head(firstCol), head("Kodo"), head("COS"), head("ossbrowser"),
	}})
	for _, r := range featureRows {
		rows = append(rows, core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(3, 0)}, Children: []core.Node{
			core.Text{Content: pick(r), Style: core.Style{FontSize: 13, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, StyleFunc: ui.Colored(colors.Text)},
			cell(r.app), cell(r.kodo), cell(r.cos), cell(r.ali),
		}})
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.features"),
		Children: dialogScroll(cx, 200, []core.Node{
			core.Scroll{Style: core.Style{MaxHeight: core.Pt(420), FlexShrink: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Column, Gap: 2}, Children: rows},
			}},
		}),
		Footer: footer(func() { s.showFeatures.Set(false) }, s.t("action.close"), nil),
	}
}
