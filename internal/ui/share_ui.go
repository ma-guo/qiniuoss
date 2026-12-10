package ui

import (
	"context"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// shareRow 是一条生成的签名链接。
type shareRow struct {
	Key string
	URL string
}

// shareTTLOptions 是对话框提供的链接有效期（S3 SigV4 限制
// 预签名 GET URL 最长 7 天）。
var shareTTLOptions = []struct {
	Seconds int
	Key     string
}{
	{3600, "ttl.hour"},
	{86400, "ttl.day"},
	{604800, "ttl.week"},
}

// openShare 为给定 key 生成签名链接（目录会
// 展开为其下的文件）。
func (s *appState) openShare(keys []string) {
	var targets []string
	for _, k := range keys {
		if k != "" {
			targets = append(targets, k)
		}
	}
	if len(targets) == 0 {
		return
	}
	s.shareKeys = targets
	s.shareTTL.Set(3600)
	s.shareRows.Set(nil)
	s.showShare.Set(true)
	s.buildShareRows()
}

func (s *appState) buildShareRows() {
	c, _, ok := s.ensureClient()
	if !ok {
		return
	}
	bucket := s.bucket.Get()
	domain := s.domainFor(bucket)
	ttl := time.Duration(s.shareTTL.Get()) * time.Second
	targets := append([]string(nil), s.shareKeys...)
	s.shareLoading.Set(true)
	s.shareRows.Set(nil)
	go func() {
		const cap = 2000
		var keys []string
		for _, k := range targets {
			if hasSuffixSlash(k) {
				marker := ""
				for {
					objs, _, next, more, err := c.list(context.Background(), bucket, k, "", marker, 1000)
					if err != nil {
						break
					}
					for _, o := range objs {
						if !o.Dir {
							keys = append(keys, o.Key)
						}
					}
					if len(keys) >= cap || !more || next == "" || next == marker {
						break
					}
					marker = next
				}
			} else {
				keys = append(keys, k)
			}
			if len(keys) >= cap {
				break
			}
		}
		rows := make([]shareRow, 0, len(keys))
		for _, key := range keys {
			u := ""
			if domain != "" {
				u = c.privateURL(domain, key, ttl)
			}
			if u == "" {
				u = c.presign(bucket, key, ttl)
			}
			rows = append(rows, shareRow{Key: key, URL: u})
		}
		s.sc.Post(func() {
			s.shareLoading.Set(false)
			s.shareRows.Set(rows)
		})
	}()
}

func (s *appState) copyAllShareLinks() {
	var urls []string
	for _, r := range s.shareRows.Get() {
		if r.URL != "" {
			urls = append(urls, r.URL)
		}
	}
	if len(urls) == 0 {
		return
	}
	s.sc.SetClipboard(strings.Join(urls, "\n"))
	s.toast(s.tf("status.linksCopied", len(urls)))
}

func (s *appState) shareCSV() {
	rows := s.shareRows.Get()
	if len(rows) == 0 {
		return
	}
	var b strings.Builder
	b.WriteString("Key,URL\n")
	for _, r := range rows {
		b.WriteString(csvField(r.Key))
		b.WriteByte(',')
		b.WriteString(csvField(r.URL))
		b.WriteByte('\n')
	}
	name := "qiniu-links-" + s.bucket.Get() + ".csv"
	s.sc.SaveFile(core.SaveOptions{Name: name, Data: []byte(b.String()), MIME: "text/csv"}, func(saved bool, path string, err error) {
		if err != nil {
			s.fail(err)
			return
		}
		if saved {
			s.setStatus(s.tf("status.exportedTo", path))
		}
	})
}

// csvField 在字段含逗号、引号或换行时为其加引号。
func csvField(v string) string {
	if strings.ContainsAny(v, ",\"\n\r") {
		return "\"" + strings.ReplaceAll(v, "\"", "\"\"") + "\""
	}
	return v
}

func (s *appState) shareDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showShare)
	ttlOpts := make([]ui.Option[int], 0, len(shareTTLOptions))
	for _, o := range shareTTLOptions {
		ttlOpts = append(ttlOpts, ui.Option[int]{Value: o.Seconds, Label: s.t(o.Key)})
	}
	rowsView := core.View{Style: core.Style{Direction: core.Column, Gap: 4}}
	var listChildren []core.Node
	listChildren = append(listChildren, core.Show{When: func() bool { return s.shareLoading.Get() }, Then: func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
			ui.Spinner{Size: 16}, core.Text{Content: s.t("status.loading"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}}
	}, Else: func(*core.Scope) core.Node { return core.View{} }})
	listChildren = append(listChildren, core.Scroll{Style: core.Style{MaxHeight: core.Pt(240), FlexShrink: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{core.Each(
			func() []shareRow {
				rows := s.shareRows.Get()
				if len(rows) > 200 {
					rows = rows[:200]
				}
				return rows
			},
			func(r shareRow) string { return r.Key },
			func(row *core.Scope, item func() shareRow, _ func() int) core.Node {
				r := item()
				return core.View{Style: core.Style{Direction: core.Column, Gap: 2, Padding: core.Symmetric(3, 0)}, Children: []core.Node{
					core.Text{Content: r.Key, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: ui.TypeLabel, StyleFunc: ui.Colored(ui.ColorsOf(row).Text)},
					core.Text{Content: r.URL, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: ui.TypeCaption, StyleFunc: ui.Colored(ui.ColorsOf(row).Muted), Selectable: core.SelectableOn},
				}}
			},
		)}})
	rowsView.Children = listChildren
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.shareLinks"),
		DescriptionFunc: func() string { return s.tf("dialog.shareLinksDesc", len(s.shareRows.Get())) },
		Children: dialogScroll(cx, 300, []core.Node{
			core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
				core.Text{Content: s.t("label.linkTTL"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				ui.Select[int]{Options: ttlOpts, Value: func() int { return s.shareTTL.Get() },
					OnChange: func(v int) { s.shareTTL.Set(v); s.buildShareRows() }, Style: core.Style{Width: core.Pct(100)}},
			}},
			rowsView,
		}),
		Footer: []core.Node{
			ui.Button{Text: s.t("action.close"), Variant: ui.ButtonGhost, OnPress: func() { s.showShare.Set(false) }},
			ui.Button{Text: s.t("action.copyAll"), Icon: lucide.Copy, Variant: ui.ButtonOutline, OnPress: func() { s.copyAllShareLinks() }},
			ui.Button{Text: s.t("action.exportCSV"), Icon: lucide.Download, Variant: ui.ButtonPrimary, OnPress: func() { s.shareCSV() }},
		},
	}
}
