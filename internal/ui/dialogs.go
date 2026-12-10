package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func (s *appState) dialogs(cx *core.Scope) core.Node {
	return core.View{Children: []core.Node{
		s.accountsDialog(cx),
		s.deleteAccountDialog(cx),
		s.bucketCreateDialog(cx),
		s.bucketInfoDialog(cx),
		s.bucketNoteDialog(cx),
		s.deleteBucketDialog(cx),
		s.propsDialog(cx),
		s.imageDialog(cx),
		s.migrateDialog(cx),
		s.shareDialog(cx),
		s.syncDialog(cx),
		s.featuresDialog(cx),
		s.folderDialog(cx),
		s.renameDialog(cx),
		s.copyMoveDialog(cx),
		s.previewDialog(cx),
		s.detailsDialog(cx),
		s.deleteDialog(cx),
		s.downloadDialog(cx),
	}}
}

// bind 把布尔信号转成 Open 函数与 OnOpenChange 一对。
func bind(sig *core.Signal[bool]) (func() bool, func(bool, base.Reason)) {
	return func() bool { return sig.Get() }, func(open bool, _ base.Reason) {
		if !open {
			sig.Set(false)
		}
	}
}

func footer(cancel func(), cancelText string, primary core.Node) []core.Node {
	nodes := []core.Node{ui.Button{Text: cancelText, Variant: ui.ButtonGhost, OnPress: cancel}}
	if primary != nil {
		nodes = append(nodes, primary)
	}
	return nodes
}

// dialogKeyboardStyle 在触屏平台把对话框抬到软键盘之上，
// 使输入与按钮在输入时保持可见。
func dialogKeyboardStyle() core.Style {
	return core.Style{MarginEnv: core.EnvEdges{Bottom: core.EnvKeyboard}}
}

// dialogScroll 约束对话框内容，使窗口过矮时
// 内容在面板内滚动，而不是溢出到
// 对话框背景之外。reserve 是留给标题、描述
// 与底部（及内边距）的空间。
func dialogScroll(cx *core.Scope, reserve core.Points, children []core.Node) []core.Node {
	return []core.Node{core.Scroll{
		StyleFunc: func() core.Style {
			h := cx.Env().Window().Height - 40 - reserve
			if h < 200 {
				h = 200
			}
			// Direction 与 Gap 恢复对话框主体的列间距，
			// 否则把内容移入滚动视图会丢失它。
			return core.Style{Direction: core.Column, Gap: 12, MaxHeight: core.Pt(h), FlexShrink: 1, MinHeight: core.Pt(0)}
		},
		Children: children,
	}}
}

func (s *appState) accountsDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showAccounts)
	close := func() { s.showAccounts.Set(false) }
	field := func(label string, in core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, in,
		}}
	}
	provider := func() string { return providerCode(s.accProvider.Get()) }
	isQiniu := func() bool { return provider() == providerQiniu }
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.accounts"), Description: s.t("dialog.accountsDesc"),
		Children: dialogScroll(cx, 220, []core.Node{
			core.View{Style: core.Style{Direction: core.Column, Gap: 6}, Children: []core.Node{
				core.Text{Content: s.t("label.existingAccounts"), Style: ui.TypeLabel, StyleFunc: ui.Colored(colors.Text)},
				core.Each(
					func() []account { return s.accounts.Get() },
					func(a account) string { return a.Name + "|" + a.AK },
					func(row *core.Scope, item func() account, index func() int) core.Node {
						a := item()
						i := index()
						name := a.Name
						if name == "" {
							name = s.tf("account.name", i+1)
						}
						return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.Symmetric(6, 8),
							CornerRadius: ui.RadiusControl, BorderWidth: 1, BorderColor: ui.ColorsOf(row).Border()},
							Children: []core.Node{
								core.Text{Content: name, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1})},
								core.Text{Content: s.t(providerLabel(a.Provider)), Style: ui.TypeCaption, StyleFunc: ui.Colored(ui.ColorsOf(row).Muted)},
								core.Text{Content: maskKey(a.AK), Style: ui.TypeCaption, StyleFunc: ui.Colored(ui.ColorsOf(row).Muted)},
								ui.Button{Text: s.t("action.use"), Size: ui.SizeSmall, Variant: ui.ButtonOutline, OnPress: func() { s.switchAccount(i); s.loadAccountEditor(i) }},
								ui.IconButton{Icon: lucide.Trash, Label: s.t("action.delete"), OnPress: func() { s.requestDeleteAccount(i) }},
							}}
					},
				),
			}},
			core.View{Style: core.Style{Height: core.Pt(1), Background: colors.Border(), Margin: core.Edges{Top: 4, Bottom: 4}}},
			field(s.t("label.accountType"), ui.Select[string]{
				Options: []ui.Option[string]{
					{Value: providerQiniu, Label: s.t(providerLabel(providerQiniu))},
					{Value: providerTencent, Label: s.t(providerLabel(providerTencent))},
					{Value: providerAliyun, Label: s.t(providerLabel(providerAliyun))},
				},
				Value:    func() string { return providerCode(s.accProvider.Get()) },
				OnChange: func(v string) { s.accProvider.Set(v) },
				Style:    core.Style{Width: core.Pct(100)},
			}),
			field(s.t("label.name"), ui.Input{Value: func() string { return s.accName.Get() }, OnChange: func(v string) { s.accName.Set(v) }, Placeholder: s.t("ph.accountName")}),
			field("AccessKey", ui.Input{Value: func() string { return s.accAK.Get() }, OnChange: func(v string) { s.accAK.Set(v) }, Placeholder: "AK"}),
			field("SecretKey", ui.Input{Value: func() string { return s.accSK.Get() }, OnChange: func(v string) { s.accSK.Set(v) }, Masked: true, Placeholder: "SK"}),
			core.Show{When: func() bool { return !isQiniu() }, Then: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{Direction: core.Column, Gap: 8}, Children: []core.Node{
					core.Text{Content: s.t("hint.s3Compatible"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
					core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
						core.Text{Content: s.t("label.region"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
							core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
								ui.Combobox[string]{
									Options: regionOptions(provider(), s.accRegion.Get(), s.regionFetched.Get()[provider()]),
									Value: func() []string {
										if v := normalizeRegion(provider(), s.accRegion.Get()); v != "" {
											return []string{v}
										}
										return nil
									},
									OnChange: func(v []string) {
										if len(v) > 0 {
											s.accRegion.Set(v[0])
										} else {
											s.accRegion.Set("")
										}
									},
									Placeholder: "cn-hangzhou",
									Empty:       s.t("status.noMatchingRegion"),
								},
							}},
							ui.IconButton{Icon: lucide.RefreshCw, Label: s.t("action.fetchRegions"), OnPress: func() { s.fetchRegions() }},
						}},
					}},
					field(s.t("label.customEndpoint"), ui.Input{Value: func() string { return s.accEndpoint.Get() }, OnChange: func(v string) { s.accEndpoint.Set(v) }, Placeholder: "cos.<region>.myqcloud.com"}),
				}}
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
			core.Show{When: isQiniu, Then: func(cx *core.Scope) core.Node {
				return ui.Collapsible{
					Open:         func() bool { return s.showS3.Get() },
					OnOpenChange: func(open bool) { s.showS3.Set(open) },
					Text:         s.t("label.s3Keys"),
					Content: core.View{Style: core.Style{Direction: core.Column, Gap: 8, Margin: core.Edges{Top: 6}}, Children: []core.Node{
						core.Text{Content: s.t("hint.s3Sign"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
						field("S3 AccessKey", ui.Input{Value: func() string { return s.accS3AK.Get() }, OnChange: func(v string) { s.accS3AK.Set(v) }, Placeholder: s.t("ph.s3AccessKey")}),
						field("S3 SecretKey", ui.Input{Value: func() string { return s.accS3SK.Get() }, OnChange: func(v string) { s.accS3SK.Set(v) }, Masked: true, Placeholder: "S3 SecretKey"}),
					}},
				}
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
			core.View{Style: core.Style{Direction: core.Row, Gap: 8, JustifyContent: core.JustifyEnd}, Children: []core.Node{
				ui.Button{Text: s.t("action.new"), Icon: lucide.File, Variant: ui.ButtonGhost, OnPress: func() { s.resetAccountEditor() }},
			}},
		}),
		Footer: footer(close, s.t("action.close"), ui.Button{Text: s.t("action.save"), Icon: lucide.Save, Variant: ui.ButtonPrimary, OnPress: func() { s.saveAccountEditor() }}),
	}
}

// deleteAccountDialog 删除账户前请求确认。
func (s *appState) deleteAccountDialog(cx *core.Scope) core.Node {
	open, onChange := bind(s.showDeleteAccount)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.confirmDeleteAccount"),
		DescriptionFunc: func() string {
			return s.tf("dialog.deleteAccountDesc", s.accountNameAt(s.accDeleteIdx.Get()))
		},
		Role: core.RoleAlertDialog,
		Footer: footer(func() { s.accDeleteIdx.Set(-1); s.showDeleteAccount.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.delete"), Icon: lucide.Trash, Variant: ui.ButtonDanger, OnPress: func() { s.confirmDeleteAccount() }}),
	}
}

func maskKey(k string) string {
	if len(k) <= 8 {
		return k
	}
	return k[:4] + "…" + k[len(k)-4:]
}

func (s *appState) folderDialog(cx *core.Scope) core.Node {
	return s.simpleInputDialog(cx, s.showFolder, s.t("dialog.newFolder"), s.t("label.folderName"), s.folderName, func() { s.makeFolder(s.folderName.Get()) })
}

func (s *appState) simpleInputDialog(cx *core.Scope, openSig *core.Signal[bool], title, label string, value *core.Signal[string], confirm func()) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(openSig)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: title,
		Children: dialogScroll(cx, 160, []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Input{Value: func() string { return value.Get() }, OnChange: func(v string) { value.Set(v) }, OnSubmit: func(string) { confirm() }, AutoFocus: true},
		}),
		Footer: footer(func() { openSig.Set(false) }, s.t("action.cancel"), ui.Button{Text: s.t("action.ok"), Variant: ui.ButtonPrimary, OnPress: confirm}),
	}
}

func (s *appState) renameDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showRename)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("action.rename"),
		DescriptionFunc: func() string { return s.target.Get().Key },
		Children: dialogScroll(cx, 200, []core.Node{
			core.Text{Content: s.t("label.newName"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Input{Value: func() string { return s.renameValue.Get() }, OnChange: func(v string) { s.renameValue.Set(v) },
				OnSubmit: func(string) { s.applyRename() }, AutoFocus: true},
		}),
		Footer: footer(func() { s.showRename.Set(false) }, s.t("action.cancel"), ui.Button{Text: s.t("action.rename"), Variant: ui.ButtonPrimary, OnPress: func() { s.applyRename() }}),
	}
}

func (s *appState) copyMoveDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	compact := cx.Env().Window().Width < 640
	treeH := core.Points(220)
	if compact {
		treeH = 140
	}
	open, onChange := bind(s.showCopyMove)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange,
		// 禁用触屏弹层的下滑关闭，使在
		// 目录树内拖拽时滚动树而不是移动弹层。
		NoCloseOnBackdropPress: true,
		TitleFunc: func() string {
			if s.copyIsMove.Get() {
				return s.t("action.moveTo")
			}
			return s.t("action.copyTo")
		},
		DescriptionFunc: func() string {
			n := len(s.pendingTransfer)
			if n <= 1 {
				return s.target.Get().Key
			}
			return s.tf("status.itemsFew", n)
		},
		Children: dialogScroll(cx, 260, []core.Node{
			core.Text{Content: s.t("label.destBucket"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Select[string]{
				OptionsFunc: func() []ui.Option[string] {
					names := s.buckets.Get()
					opts := make([]ui.Option[string], 0, len(names))
					for _, n := range names {
						opts = append(opts, ui.Option[string]{Value: n, Label: n})
					}
					return opts
				},
				Value:    func() string { return s.copyBucket.Get() },
				OnChange: func(v string) { s.copyBucket.Set(v); s.loadDirTree(v) },
				Style:    core.Style{Width: core.Pct(100)},
			},
			core.Text{Content: s.t("label.destPrefix"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Input{Value: func() string { return s.copyPrefix.Get() }, OnChange: func(v string) { s.copyPrefix.Set(v) }, Placeholder: "如 backup/2024/"},
			core.Text{Content: s.t("hint.pickFromTree"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Tree{
				Roots:         s.treeRoots,
				Children:      s.treeChildren,
				Expanded:      func(key any) bool { p, _ := key.(string); return s.dirExpanded.Get()[p] },
				OnExpand:      s.treeOnExpand,
				Selection:     s.dirSel,
				EstimatedSize: 28,
				ToggleLabel:   s.t("action.expand"),
				Label:         s.t("label.tree"),
				Style:         core.Style{Height: core.Pt(treeH), FlexShrink: 0, BorderWidth: 1, BorderColor: colors.Border(), CornerRadius: ui.RadiusControl, MinWidth: core.Pt(0)},
				Empty:         core.Text{Content: s.t("hint.noSubfolders"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				Row: func(row *core.Scope, item ui.TreeItem) core.Node {
					key, _ := item.Key().(string)
					if key == dirLoadingKey {
						return core.Text{Content: "加载中…", Style: ui.TypeCaption, StyleFunc: ui.Colored(ui.ColorsOf(row).Muted)}
					}
					return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, FlexGrow: 1, MinWidth: core.Pt(0)},
						Children: []core.Node{
							core.Text{Content: baseName(key) + "/", Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1}), MaxLines: 1},
							ui.Button{Text: s.t("action.select"), Size: ui.SizeSmall, Variant: ui.ButtonGhost,
								OnPress: func() { s.copyPrefix.Set(key) }},
						}}
				},
			},
		}),
		Footer: footer(func() { s.showCopyMove.Set(false) }, s.t("action.cancel"), ui.Button{
			TextFunc: func() string {
				if s.copyIsMove.Get() {
					return s.t("action.move")
				}
				return s.t("action.copy")
			},
			Variant: ui.ButtonPrimary, OnPress: func() { s.applyCopyMove() }}),
	}
}

func (s *appState) previewDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open := func() bool { return s.showPreview.Get() }
	onChange := func(o bool, _ base.Reason) {
		if !o {
			s.closePreview()
		}
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("action.preview"),
		DescriptionFunc: func() string { return s.target.Get().Key },
		Children: dialogScroll(cx, 220, []core.Node{
			core.Show{When: func() bool { return s.previewErr.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return core.Text{ContentFunc: func() string { return s.previewErr.Get() }, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Danger)}
			}},
			core.Show{When: func() bool { return s.previewErr.Get() == "" && s.previewLoading.Get() }, Then: func(cx *core.Scope) core.Node {
				return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, Padding: core.All(16)}, Children: []core.Node{
					ui.Spinner{Size: 18},
					core.Text{Content: "加载中…", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
				}}
			}},
			core.Show{When: func() bool { return s.previewErr.Get() == "" && !s.previewLoading.Get() }, Then: func(cx *core.Scope) core.Node {
				o := s.target.Get()
				local := s.previewPath.Get()
				url := s.previewURL.Get()
				if isPreviewText(o) {
					return core.Scroll{
						Style: core.Style{MaxHeight: core.Pt(360), Background: colors.Field(), CornerRadius: ui.RadiusControl, Padding: core.All(10)},
						Children: []core.Node{core.Text{ContentFunc: func() string { return s.previewText.Get() },
							Style: ui.TypeCode, Selectable: core.SelectableOn}},
					}
				}
				switch objectKind(o) {
				case "image":
					src := url
					if local != "" {
						src = local
					}
					return core.Image{Source: core.Src(src), ResizeMode: core.Contain,
						Style: core.Style{Width: core.Pct(100), Height: core.Pt(360)}}
				case "video":
					src := url
					if local != "" {
						src = local
					}
					return core.Video{Source: src, Controls: true, Style: core.Style{Width: core.Pct(100), Height: core.Pt(360)}}
				case "audio":
					return core.Text{Content: s.t("preview.audioHint"), Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
				case "pdf":
					return core.Text{Content: s.t("preview.pdfHint"), Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
				default:
					return core.Text{Content: s.t("preview.unsupported"), Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
				}
			}},
		}),
		Footer: []core.Node{
			ui.Button{Text: s.t("action.close"), Variant: ui.ButtonGhost, OnPress: func() { s.closePreview() }},
			ui.Button{Text: s.t("action.copyLink"), Icon: lucide.Link, Variant: ui.ButtonOutline, OnPress: func() { s.copyPreviewLink() }},
			ui.Button{Text: s.t("action.openInBrowser"), Icon: lucide.ExternalLink, Variant: ui.ButtonOutline, OnPress: func() {
				if u := s.previewURL.Get(); u != "" {
					s.sc.OpenURL(u, nil)
					return
				}
				s.openInBrowser(s.target.Get())
			}},
		},
	}
}

func (s *appState) detailsDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showDetails)
	row := func(k, v string) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 12, AlignItems: core.AlignStart}, Children: []core.Node{
			core.Text{Content: k, Style: ui.TypeLabel.Merge(core.Style{Width: core.Pt(96)}), StyleFunc: ui.Colored(colors.Muted)},
			core.Text{Content: v, Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: 1}), Selectable: core.SelectableOn},
		}}
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.details"),
		Children: dialogScroll(cx, 200, []core.Node{core.View{Style: core.Style{Direction: core.Column, Gap: 8}, Children: []core.Node{
			row("Key", s.target.Get().Key),
			row("大小", fmt.Sprintf("%s (%d 字节)", humanSize(s.target.Get().Size), s.target.Get().Size)),
			row("MIME", s.target.Get().Mime),
			row("Hash", s.target.Get().Hash),
			row(s.t("label.storageClass"), s.storageClassLabel(s.target.Get().Class)),
			row(s.t("label.uploaded"), formatPutTime(s.target.Get().PutTime)),
			row("EndUser", s.target.Get().EndUser),
		}}}),
		Footer: footer(func() { s.showDetails.Set(false) }, s.t("action.close"), nil),
	}
}

func (s *appState) deleteDialog(cx *core.Scope) core.Node {
	open, onChange := bind(s.showDelete)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.confirmDelete"),
		DescriptionFunc: func() string {
			return s.tf("dialog.deleteDesc", len(s.pendingDelete))
		},
		Role: core.RoleAlertDialog,
		Footer: footer(func() { s.pendingDelete = nil; s.showDelete.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.delete"), Icon: lucide.Trash, Variant: ui.ButtonDanger, OnPress: func() { s.confirmDelete() }}),
	}
}

func (s *appState) downloadDialog(cx *core.Scope) core.Node {
	open, onChange := bind(s.showDownload)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.confirmDownload"),
		DescriptionFunc: func() string {
			if len(s.pendingDownload) <= 1 {
				return s.t("dialog.downloadOne")
			}
			return s.tf("dialog.downloadMany", len(s.pendingDownload))
		},
		Footer: footer(func() { s.pendingDownload = nil; s.showDownload.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.download"), Icon: lucide.Download, Variant: ui.ButtonPrimary, OnPress: func() {
				keys := s.pendingDownload
				s.pendingDownload = nil
				s.showDownload.Set(false)
				s.downloadKeys(keys)
			}}),
	}
}
