package ui

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// imageParams 是对话框提供的图片处理操作；为零的字段不加入处理规则。
type imageParams struct {
	Width     int
	Height    int
	Quality   int
	Rotate    int
	Watermark string
}

// b64url 是图片 API 所需的 URL 安全 base64（无填充），用于水印文字。
func b64url(s string) string {
	return base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString([]byte(s))
}

// imageRule 按厂商生成处理规则（不含 ? 前缀，也没有 x-oss-process= 键）。
func imageRule(provider string, p imageParams) string {
	switch providerCode(provider) {
	case providerAliyun:
		var parts []string
		if p.Width > 0 || p.Height > 0 {
			parts = append(parts, fmt.Sprintf("image/resize,w_%d,h_%d,m_fill", p.Width, p.Height))
		}
		if p.Rotate != 0 {
			parts = append(parts, fmt.Sprintf("image/rotate,%d", p.Rotate))
		}
		if p.Quality > 0 {
			parts = append(parts, fmt.Sprintf("image/quality,q_%d", p.Quality))
		}
		if p.Watermark != "" {
			parts = append(parts, "image/watermark,text_"+b64url(p.Watermark))
		}
		return strings.Join(parts, "/")
	default: // 七牛 Kodo 与腾讯 COS 共用 imageMogr2 语法
		segs := []string{"imageMogr2"}
		if p.Width > 0 || p.Height > 0 {
			segs = append(segs, fmt.Sprintf("thumbnail/%dx%d!", p.Width, p.Height))
		}
		if p.Rotate != 0 {
			segs = append(segs, fmt.Sprintf("rotate/%d", p.Rotate))
		}
		if p.Quality > 0 {
			segs = append(segs, fmt.Sprintf("quality/%d", p.Quality))
		}
		if p.Watermark != "" {
			segs = append(segs, "watermark/2/text/"+b64url(p.Watermark))
		}
		return strings.Join(segs, "/")
	}
}

// openImage 显示图片处理对话框：先设默认参数并生成一次预览。
func (s *appState) openImage(o object) {
	if o.Dir || objectKind(o) != "image" {
		return
	}
	s.imgKey.Set(o.Key)
	s.imgW.Set("200")
	s.imgH.Set("")
	s.imgQ.Set("")
	s.imgRot.Set("")
	s.imgWM.Set("")
	s.imgPreview.Set("")
	s.showImage.Set(true)
	s.refreshImagePreview()
}

func (s *appState) imageParamsNow() imageParams {
	return imageParams{
		Width:     atoiOr(s.imgW.Get(), 0),
		Height:    atoiOr(s.imgH.Get(), 0),
		Quality:   atoiOr(s.imgQ.Get(), 0),
		Rotate:    atoiOr(s.imgRot.Get(), 0),
		Watermark: trimSpace(s.imgWM.Get()),
	}
}

// refreshImagePreview 按当前参数重建预览链接，并写入 imgPreview 信号。
// 只在打开与手动刷新时调用，避免随每次输入重算、重载图片。
func (s *appState) refreshImagePreview() {
	key := s.imgKey.Get()
	if key == "" {
		s.imgPreview.Set("")
		return
	}
	c, _, ok := s.ensureClient()
	if !ok {
		s.imgPreview.Set("")
		return
	}
	iu, ok := c.(imageURLer)
	if !ok {
		s.imgPreview.Set("")
		return
	}
	bucket := s.bucket.Get()
	rule := imageRule(s.currentProvider(), s.imageParamsNow())
	s.imgPreview.Set(iu.imageURL(bucket, s.domainFor(bucket), key, rule, time.Hour))
}

func (s *appState) copyImageLink() {
	url := s.imgPreview.Get()
	if url == "" {
		s.errMsg.Set(s.t("error.noImageLink"))
		return
	}
	s.sc.SetClipboard(url)
	s.toast(s.t("status.linkCopied"))
}

func (s *appState) imageDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showImage)
	field := func(label string, in core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, in,
		}}
	}
	num := func(sig *core.Signal[string], ph string) core.Node {
		return ui.Input{Value: func() string { return sig.Get() }, OnChange: func(v string) { sig.Set(v) }, Placeholder: ph}
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.imageProcess"), DescriptionFunc: func() string { return s.imgKey.Get() },
		Children: dialogScroll(cx, 300, []core.Node{
			core.View{Style: core.Style{Direction: core.Column, Gap: 6}, Children: []core.Node{
				ui.Image{Source: core.ImageSource{URI: s.imgPreview.Get()}, Label: s.imgKey.Get(),
					Style: core.Style{Width: core.Pct(100), Height: core.Pt(160)}},
				core.Show{When: func() bool { return s.imgPreview.Get() == "" }, Then: func(c *core.Scope) core.Node {
					return core.Text{Content: s.t("error.noImageLink"), Style: ui.TypeCaption, StyleFunc: ui.Colored(ui.ColorsOf(c).Danger)}
				}, Else: func(*core.Scope) core.Node { return core.View{} }},
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{field(s.t("label.width"), num(s.imgW, "200"))}},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{field(s.t("label.height"), num(s.imgH, "auto"))}},
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{field(s.t("label.quality"), num(s.imgQ, "90"))}},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{field(s.t("label.rotate"), num(s.imgRot, "0"))}},
			}},
			field(s.t("label.watermark"), ui.Input{Value: func() string { return s.imgWM.Get() },
				OnChange: func(v string) { s.imgWM.Set(v) }, Placeholder: s.t("ph.watermark")}),
		}),
		Footer: []core.Node{
			ui.Button{Text: s.t("action.close"), Variant: ui.ButtonGhost, OnPress: func() { s.showImage.Set(false) }},
			ui.Button{Text: s.t("action.refresh"), Icon: lucide.RefreshCw, Variant: ui.ButtonOutline, OnPress: func() { s.refreshImagePreview() }},
			ui.Button{Text: s.t("action.copyLink"), Icon: lucide.Link, Variant: ui.ButtonOutline, OnPress: func() { s.copyImageLink() }},
			ui.Button{Text: s.t("action.openInBrowser"), Icon: lucide.ExternalLink, Variant: ui.ButtonPrimary, OnPress: func() {
				if url := s.imgPreview.Get(); url != "" {
					s.sc.OpenURL(url, nil)
				}
			}},
		},
	}
}

// atoiOr 解析十进制整数，失败时返回 def。
func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return def
}
