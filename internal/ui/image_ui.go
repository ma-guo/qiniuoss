package ui

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// imageParams 是对话框提供的图片处理操作；
// 为零的字段不加入处理规则。
type imageParams struct {
	Width     int
	Height    int
	Quality   int
	Rotate    int
	Watermark string
}

// b64url 是图片 API 所需的 URL 安全 base64（无填充），
// 用于水印文字。
func b64url(s string) string {
	return base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString([]byte(s))
}

// processedImageURL 把厂商特定的图片处理规则追加到
// 可读 URL。适用于公开或 CDN 链接；签名 URL 可能
// 拒绝追加的规则。
func processedImageURL(provider, base string, p imageParams) string {
	if base == "" {
		return ""
	}
	var rule string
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
		if len(parts) == 0 {
			return base
		}
		rule = "x-oss-process=" + strings.Join(parts, "/")
	default: // Qiniu Kodo and Tencent COS share the imageMogr2 syntax.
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
		rule = strings.Join(segs, "/")
	}
	if strings.Contains(base, "?") {
		return base + "&" + rule
	}
	return base + "?" + rule
}

func atoiOr(s string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return def
}

// openImage 显示某图片对象的图片处理对话框。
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
	s.showImage.Set(true)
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

// imageURL 是当前对话框目标的处理后链接，或 ""。
func (s *appState) imageURL() string {
	key := s.imgKey.Get()
	if key == "" {
		return ""
	}
	return processedImageURL(s.currentProvider(), s.openURLFor(object{Key: key}), s.imageParamsNow())
}

func (s *appState) copyImageLink() {
	url := s.imageURL()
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
			ui.Image{Source: core.ImageSource{URI: s.imageURL()}, Label: s.imgKey.Get(),
				Style: core.Style{Width: core.Pct(100), Height: core.Pt(160)}},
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
			ui.Button{Text: s.t("action.copyLink"), Icon: lucide.Link, Variant: ui.ButtonOutline, OnPress: func() { s.copyImageLink() }},
			ui.Button{Text: s.t("action.openInBrowser"), Icon: lucide.ExternalLink, Variant: ui.ButtonPrimary, OnPress: func() {
				if url := s.imageURL(); url != "" {
					s.sc.OpenURL(url, nil)
				}
			}},
		},
	}
}
