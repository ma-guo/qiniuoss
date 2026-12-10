package ui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// openProps 显示某对象的属性对话框，
// 预填其当前存储类型与内容类型。
func (s *appState) openProps(o object) {
	if o.Dir {
		return
	}
	s.propsKey.Set(o.Key)
	s.propsClass.Set(o.Class)
	s.propsType.Set(o.Mime)
	s.propsDisposition.Set("")
	s.propsCache.Set("")
	s.propsACL.Set("")
	s.showProps.Set(true)
}

func (s *appState) saveProps() {
	if _, ok := s.current(); !ok {
		return
	}
	c, _, ok := s.ensureClient()
	if !ok {
		return
	}
	oa, ok := c.(objectAdmin)
	if !ok {
		s.fail(fmt.Errorf("当前后端不支持修改对象属性"))
		return
	}
	bucket := s.bucket.Get()
	key := s.propsKey.Get()
	if bucket == "" || key == "" {
		return
	}
	p := objectProps{
		ContentType:        trimSpace(s.propsType.Get()),
		ContentDisposition: trimSpace(s.propsDisposition.Get()),
		CacheControl:       trimSpace(s.propsCache.Get()),
		StorageClass:       s.propsClass.Get(),
		ACL:                s.propsACL.Get(),
	}
	s.showProps.Set(false)
	s.setStatus(s.t("status.savingProps"))
	go func() {
		err := oa.setObjectProps(bucket, key, p)
		s.sc.Post(func() {
			if err != nil {
				s.fail(err)
				return
			}
			s.toast(s.t("status.propsSaved"))
			s.loadList(false)
		})
	}()
}

func (s *appState) propsDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showProps)
	field := func(label string, in core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, in,
		}}
	}
	classOpts := func() []ui.Option[string] {
		classes := s.storageClasses()
		opts := make([]ui.Option[string], 0, len(classes))
		for _, c := range classes {
			opts = append(opts, ui.Option[string]{Value: c.Token, Label: s.t(c.Key)})
		}
		return opts
	}
	aclOpts := objectACLOptions(s.currentProvider())
	aclSelect := core.Show{
		When: func() bool { return len(objectACLOptions(s.currentProvider())) > 0 },
		Then: func(cx *core.Scope) core.Node {
			opts := make([]ui.Option[string], 0, len(aclOpts))
			for _, o := range aclOpts {
				opts = append(opts, ui.Option[string]{Value: o.Value, Label: s.t(o.Label)})
			}
			return ui.Select[string]{Options: opts, Value: func() string { return s.propsACL.Get() },
				OnChange: func(v string) { s.propsACL.Set(v) }, Style: core.Style{Width: core.Pct(100)}}
		},
		Else: func(*core.Scope) core.Node { return core.View{} },
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.props"), DescriptionFunc: func() string { return s.propsKey.Get() },
		Children: dialogScroll(cx, 220, []core.Node{
			field(s.t("label.storageClass"), ui.Select[string]{
				OptionsFunc: classOpts, Value: func() string { return s.propsClass.Get() },
				OnChange: func(v string) { s.propsClass.Set(v) }, Style: core.Style{Width: core.Pct(100)}}),
			field("Content-Type", ui.Input{Value: func() string { return s.propsType.Get() },
				OnChange: func(v string) { s.propsType.Set(v) }, Placeholder: "image/png"}),
			field("Content-Disposition", ui.Input{Value: func() string { return s.propsDisposition.Get() },
				OnChange: func(v string) { s.propsDisposition.Set(v) }, Placeholder: "attachment; filename=..."}),
			field("Cache-Control", ui.Input{Value: func() string { return s.propsCache.Get() },
				OnChange: func(v string) { s.propsCache.Set(v) }, Placeholder: "max-age=3600"}),
			field(s.t("label.bucketACL"), aclSelect),
		}),
		Footer: footer(func() { s.showProps.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.save"), Icon: lucide.Save, Variant: ui.ButtonPrimary, OnPress: func() { s.saveProps() }}),
	}
}
