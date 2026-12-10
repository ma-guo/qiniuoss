package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// bucketMeta 是按账户的桶备注与收藏标记，存于本地
// （对象存储厂商都没有用户备注或收藏）。
type bucketMeta struct {
	Note string `json:"note,omitempty"`
	Fav  bool   `json:"fav,omitempty"`
}

// bucketMetaKey 把桶的本地元数据限定到活动账户。
func (s *appState) bucketMetaKey(bucket string) string {
	ak := ""
	if a, ok := s.current(); ok {
		ak = a.AK
	}
	return ak + "|" + bucket
}

func (s *appState) bucketMetaOf(bucket string) bucketMeta {
	return s.bucketMeta.Get()[s.bucketMetaKey(bucket)]
}

func (s *appState) setBucketMeta(bucket string, m bucketMeta) {
	cur := s.bucketMeta.GetUntracked()
	next := make(map[string]bucketMeta, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	next[s.bucketMetaKey(bucket)] = m
	s.bucketMeta.Set(next)
	s.persist()
}

// forgetBucketMeta 移除某个桶的本地备注与收藏。
func (s *appState) forgetBucketMeta(key string) {
	cur := s.bucketMeta.GetUntracked()
	next := make(map[string]bucketMeta, len(cur))
	for k, v := range cur {
		if k != key {
			next[k] = v
		}
	}
	s.bucketMeta.Set(next)
	s.persist()
}

// sortBuckets 按收藏优先、再按名称大小写不敏感
// 排序。
func (s *appState) sortBuckets(names []string) []string {
	out := append([]string(nil), names...)
	sort.SliceStable(out, func(i, j int) bool {
		fi, fj := s.bucketMetaOf(out[i]).Fav, s.bucketMetaOf(out[j]).Fav
		if fi != fj {
			return fi
		}
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// bucketAdminOf 返回活动客户端的桶管理能力。
func (s *appState) bucketAdminOf() (bucketAdmin, bool) {
	c, _, ok := s.ensureClient()
	if !ok {
		return nil, false
	}
	ba, ok := c.(bucketAdmin)
	return ba, ok
}

// --- 创建 ---

func (s *appState) openBucketCreate() {
	a, ok := s.current()
	if !ok {
		return
	}
	provider := providerCode(a.Provider)
	s.bkName.Set("")
	if provider == providerQiniu {
		s.bkRegion.Set("z0")
	} else {
		s.bkRegion.Set(normalizeRegion(provider, a.Region))
	}
	if opts := aclOptions(provider); len(opts) > 0 {
		s.bkACL.Set(opts[0].Value)
	}
	s.showBucketCreate.Set(true)
}

func (s *appState) createBucketConfirm() {
	a, ok := s.current()
	if !ok {
		return
	}
	ba, ok := s.bucketAdminOf()
	if !ok {
		s.fail(fmt.Errorf("当前后端不支持创建存储空间"))
		return
	}
	// 三家厂商都只允许小写字母、数字与连字符，故先归一化为小写再校验。
	name := strings.ToLower(trimSpace(s.bkName.Get()))
	if name == "" {
		s.errMsg.Set(s.t("error.bucketNameRequired"))
		return
	}
	if !validBucketName(name) {
		s.errMsg.Set(s.t("error.bucketNameInvalid"))
		return
	}
	region := trimSpace(s.bkRegion.Get())
	acl := s.bkACL.Get()
	if providerCode(a.Provider) == providerTencent && region == "" {
		s.errMsg.Set(s.t("error.regionRequired"))
		return
	}
	ak := a.AK
	s.showBucketCreate.Set(false)
	s.setStatus(s.tf("status.bucketCreating", name))
	go func() {
		err := ba.createBucket(name, region, acl)
		s.sc.Post(func() {
			if err != nil {
				s.fail(err)
				return
			}
			s.toast(s.tf("status.bucketCreated", name))
			if s.bucketByAK == nil {
				s.bucketByAK = map[string]string{}
			}
			s.bucketByAK[ak] = name
			s.persist()
			s.refreshBuckets()
		})
	}()
}

// --- 详情 ---

func (s *appState) openBucketInfo(name string) {
	s.bucketInfoName.Set(name)
	s.bkInfo.Set(bucketInfo{Name: name, Objects: -1, Size: -1})
	s.bkInfoErr.Set("")
	s.showBucketInfo.Set(true)
	ba, ok := s.bucketAdminOf()
	if !ok {
		s.bkInfoLoading.Set(false)
		s.bkInfoErr.Set("当前后端不支持读取存储空间详情")
		return
	}
	s.bkInfoLoading.Set(true)
	go func() {
		bi, err := ba.bucketInfo(name)
		s.sc.Post(func() {
			s.bkInfoLoading.Set(false)
			if err != nil {
				s.bkInfoErr.Set(err.Error())
				return
			}
			s.bkInfo.Set(bi)
		})
	}()
}

// --- 备注 / 收藏 ---

func (s *appState) openBucketNote(name string) {
	s.bucketNoteName.Set(name)
	s.bkNote.Set(s.bucketMetaOf(name).Note)
	s.showBucketNote.Set(true)
}

func (s *appState) saveBucketNote() {
	name := s.bucketNoteName.Get()
	m := s.bucketMetaOf(name)
	m.Note = trimSpace(s.bkNote.Get())
	s.setBucketMeta(name, m)
	s.showBucketNote.Set(false)
}

func (s *appState) toggleBucketFav(name string) {
	m := s.bucketMetaOf(name)
	m.Fav = !m.Fav
	s.setBucketMeta(name, m)
	s.buckets.Set(s.sortBuckets(s.buckets.Get()))
}

// --- 删除 ---

func (s *appState) requestDeleteBucket(name string) {
	s.deleteBucketName.Set(name)
	s.showDeleteBucket.Set(true)
}

func (s *appState) confirmDeleteBucket() {
	name := s.deleteBucketName.Get()
	s.showDeleteBucket.Set(false)
	if name == "" {
		return
	}
	ba, ok := s.bucketAdminOf()
	if !ok {
		s.fail(fmt.Errorf("当前后端不支持删除存储空间"))
		return
	}
	s.setStatus(s.tf("status.bucketDeleting", name))
	key := s.bucketMetaKey(name)
	go func() {
		err := ba.deleteBucket(name)
		s.sc.Post(func() {
			if err != nil {
				s.fail(err)
				return
			}
			s.toast(s.tf("status.bucketDeleted", name))
			s.forgetBucketMeta(key)
			if s.bucket.GetUntracked() == name {
				s.bucket.Set("")
				s.objects.Set(nil)
			}
			s.refreshBuckets()
		})
	}()
}

// bucketMenuItems 是侧栏中某桶的行/右键菜单。
func (s *appState) bucketMenuItems(name string) []core.Node {
	favLabel := "action.favorite"
	if s.bucketMetaOf(name).Fav {
		favLabel = "action.unfavorite"
	}
	return []core.Node{
		ui.MenuItem{Text: s.t("action.open"), Icon: lucide.FolderOpen, OnSelect: func() { s.openBucket(name) }},
		ui.MenuItem{Text: s.t("action.details"), Icon: lucide.Info, OnSelect: func() { s.openBucketInfo(name) }},
		ui.MenuItem{Text: s.t("label.bucketNote"), Icon: lucide.Pencil, OnSelect: func() { s.openBucketNote(name) }},
		ui.MenuItem{Text: s.t(favLabel), Icon: lucide.Star, OnSelect: func() { s.toggleBucketFav(name) }},
		ui.MenuItem{Text: s.t("action.delete"), Icon: lucide.Trash, Variant: ui.MenuItemDanger, OnSelect: func() { s.requestDeleteBucket(name) }},
	}
}

// --- 对话框 ---

func (s *appState) bucketCreateDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showBucketCreate)
	provider := func() string { return s.currentProvider() }
	field := func(label string, in core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, in,
		}}
	}
	regionSelect := core.Show{When: func() bool { return provider() == providerQiniu },
		Then: func(cx *core.Scope) core.Node {
			opts := make([]ui.Option[string], 0, len(qiniuZones))
			for _, z := range qiniuZones {
				opts = append(opts, ui.Option[string]{Value: z.ID, Label: z.ID + " · " + z.Label})
			}
			return ui.Select[string]{Options: opts, Value: func() string { return s.bkRegion.Get() },
				OnChange: func(v string) { s.bkRegion.Set(v) }, Style: core.Style{Width: core.Pct(100)}}
		},
		Else: func(cx *core.Scope) core.Node {
			return ui.Input{Value: func() string { return s.bkRegion.Get() },
				OnChange: func(v string) { s.bkRegion.Set(v) }, Placeholder: "ap-guangzhou"}
		},
	}
	aclSelect := core.Show{When: func() bool { return provider() != providerQiniu },
		Then: func(cx *core.Scope) core.Node {
			opts := []ui.Option[string]{}
			for _, o := range aclOptions(provider()) {
				opts = append(opts, ui.Option[string]{Value: o.Value, Label: s.t(o.Label)})
			}
			return ui.Select[string]{Options: opts, Value: func() string { return s.bkACL.Get() },
				OnChange: func(v string) { s.bkACL.Set(v) }, Style: core.Style{Width: core.Pct(100)}}
		},
		Else: func(*core.Scope) core.Node { return core.View{} },
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.newBucket"), Description: s.t("dialog.newBucketDesc"),
		Children: dialogScroll(cx, 220, []core.Node{
			field(s.t("label.bucketName"), ui.Input{Value: func() string { return s.bkName.Get() },
				OnChange: func(v string) { s.bkName.Set(v) }, Placeholder: "my-bucket", AutoFocus: true}),
			field(s.t("label.bucketRegion"), regionSelect),
			field(s.t("label.bucketACL"), aclSelect),
		}),
		Footer: footer(func() { s.showBucketCreate.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.ok"), Icon: lucide.Check, Variant: ui.ButtonPrimary, OnPress: func() { s.createBucketConfirm() }}),
	}
}

func (s *appState) bucketInfoDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showBucketInfo)
	row := func(label, value string) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 10, MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption.Merge(core.Style{Width: core.Pt(96), FlexShrink: 0}), StyleFunc: ui.Colored(colors.Muted)},
			core.Text{Content: value, MaxLines: 2, EllipsizeMode: core.EllipsizeTail,
				Style: core.Style{FontSize: 13, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, StyleFunc: ui.Colored(colors.Text), Selectable: core.SelectableOn},
		}}
	}
	numOrDash := func(n int64) string {
		if n < 0 {
			return "—"
		}
		return fmt.Sprintf("%d", n)
	}
	sizeOrDash := func(n int64) string {
		if n < 0 {
			return "—"
		}
		return humanSize(n)
	}
	body := dialogScroll(cx, 200, []core.Node{
		core.Show{When: func() bool { return s.bkInfoLoading.Get() }, Then: func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
				ui.Spinner{Size: 16}, core.Text{Content: s.t("status.loading"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			}}
		}, Else: func(cx *core.Scope) core.Node { return core.View{} }},
		core.Show{When: func() bool { return s.bkInfoErr.Get() != "" }, Then: func(cx *core.Scope) core.Node {
			return core.Text{ContentFunc: func() string { return s.bkInfoErr.Get() }, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Danger)}
		}, Else: func(cx *core.Scope) core.Node { return core.View{} }},
		core.View{Style: core.Style{Direction: core.Column, Gap: 8}, Children: []core.Node{
			row(s.t("label.bucketName"), s.bucketInfoName.Get()),
			row(s.t("label.bucketNote"), orDash(s.bucketMetaOf(s.bucketInfoName.Get()).Note)),
			row(s.t("label.bucketRegion"), orDash(s.bkInfo.Get().Region)),
			row(s.t("label.bucketACL"), s.t(aclLabelKey(s.bkInfo.Get().ACL))),
			row(s.t("field.created"), bucketCreatedTime(s.bkInfo.Get().Created)),
			row(s.t("field.objects"), numOrDash(s.bkInfo.Get().Objects)),
			row(s.t("field.size"), sizeOrDash(s.bkInfo.Get().Size)),
			row(s.t("field.domains"), strings.Join(s.bkInfo.Get().Domains, "\n")),
		}},
	})
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.bucketInfo"),
		Children: body,
		Footer:   footer(func() { s.showBucketInfo.Set(false) }, s.t("action.close"), nil),
	}
}

func (s *appState) bucketNoteDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showBucketNote)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.bucketNote"),
		DescriptionFunc: func() string { return s.bucketNoteName.Get() },
		Children: dialogScroll(cx, 160, []core.Node{
			core.Text{Content: s.t("label.bucketNote"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			ui.Input{Value: func() string { return s.bkNote.Get() }, OnChange: func(v string) { s.bkNote.Set(v) },
				OnSubmit: func(string) { s.saveBucketNote() }, AutoFocus: true},
		}),
		Footer: footer(func() { s.showBucketNote.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.ok"), Variant: ui.ButtonPrimary, OnPress: func() { s.saveBucketNote() }}),
	}
}

func (s *appState) deleteBucketDialog(cx *core.Scope) core.Node {
	open, onChange := bind(s.showDeleteBucket)
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.confirmDeleteBucket"),
		DescriptionFunc: func() string { return s.tf("dialog.deleteBucketDesc", s.deleteBucketName.Get()) },
		Role:            core.RoleAlertDialog,
		Footer: footer(func() { s.deleteBucketName.Set(""); s.showDeleteBucket.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.delete"), Icon: lucide.Trash, Variant: ui.ButtonDanger, OnPress: func() { s.confirmDeleteBucket() }}),
	}
}

// validBucketName 报告桶名是否符合三家厂商的规则：仅小写字母、数字与连字符，
// 以字母或数字开头和结尾，长度 3–63。
func validBucketName(name string) bool {
	if len(name) < 3 || len(name) > 63 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '-':
			if i == 0 || i == len(name)-1 {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// orDash 显示值，为空时显示破折号。
func orDash(v string) string {
	if strings.TrimSpace(v) == "" {
		return "—"
	}
	return v
}

// aclLabelKey 把厂商 ACL 取值映射到其翻译键。
func aclLabelKey(acl string) string {
	switch strings.ToLower(strings.TrimSpace(acl)) {
	case "private":
		return "acl.private"
	case "public-read":
		return "acl.publicRead"
	case "public-read-write":
		return "acl.publicReadWrite"
	case "":
		return "acl.default"
	default:
		return "acl.default"
	}
}
