package ui

import (
	"context"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// openMigrate 请求目标账户/桶，以复制（或移动）给定
// 源 key。它与账户无关：目标可以是
// 另一个桶、另一个账户，或完全另一个厂商。
func (s *appState) openMigrate(keys []string) {
	var files []string
	for _, k := range keys {
		if k != "" && !hasSuffixSlash(k) {
			files = append(files, k)
		}
	}
	if len(files) == 0 {
		return
	}
	s.migKeys = files
	// 目标默认设为活动账户。
	s.migAccount.Set(s.active.Get())
	s.migBucket.Set("")
	s.migPrefix.Set("")
	s.migDelete.Set(false)
	s.showMigrate.Set(true)
	s.loadMigrateBuckets()
}

func hasSuffixSlash(k string) bool { return k != "" && k[len(k)-1] == '/' }

// hasFile 报告 keys 中是否至少有一个文件（非目录）。
func hasFile(keys []string) bool {
	for _, k := range keys {
		if !hasSuffixSlash(k) {
			return true
		}
	}
	return false
}

// loadMigrateBuckets 列出目标账户的桶。
func (s *appState) loadMigrateBuckets() {
	list := s.accounts.Get()
	i := s.migAccount.Get()
	if i < 0 || i >= len(list) {
		s.migBuckets.Set(nil)
		return
	}
	c := newClient(list[i], s.dbgAsync)
	s.migLoading.Set(true)
	go func() {
		names, err := c.buckets()
		s.sc.Post(func() {
			s.migLoading.Set(false)
			if err != nil {
				s.fail(err)
				return
			}
			s.migBuckets.Set(names)
			if s.migBucket.Get() == "" && len(names) > 0 {
				s.migBucket.Set(names[0])
			}
		})
	}()
}

// runMigrate 把每个捕获的源 key 复制到目标账户的
// 桶：经签名读取 URL 与目标上传路径，
// 需要时随后删除源。
func (s *appState) runMigrate() {
	if len(s.migKeys) == 0 {
		return
	}
	srcClient, _, ok := s.ensureClient()
	if !ok {
		return
	}
	list := s.accounts.Get()
	ti := s.migAccount.Get()
	if ti < 0 || ti >= len(list) {
		s.errMsg.Set(s.t("error.migrateTargetRequired"))
		return
	}
	dstBucket := s.migBucket.Get()
	if dstBucket == "" {
		s.errMsg.Set(s.t("error.migrateTargetRequired"))
		return
	}
	target := list[ti]
	dst := newClient(target, s.dbgAsync)
	srcBucket := s.bucket.Get()
	domain := s.domainFor(srcBucket)
	prefix := normalizePrefix(s.migPrefix.Get())
	del := s.migDelete.Get()
	keys := append([]string(nil), s.migKeys...)
	// 不删源是「复制」，删源是「迁移」，文案随之切换。
	pendingKey, doneKey, partialKey, verb := "status.copying", "status.copied", "status.copyPartial", "复制"
	if del {
		pendingKey, doneKey, partialKey, verb = "status.migrating", "status.migrated", "status.migratePartial", "迁移"
	}
	s.showMigrate.Set(false)
	s.setStatus(s.tf(pendingKey, len(keys)))
	go func() {
		tmpDir, err := os.MkdirTemp("", "ossmig")
		if err != nil {
			s.sc.Post(func() { s.fail(err) })
			return
		}
		defer os.RemoveAll(tmpDir)
		done, failed := 0, 0
		for _, key := range keys {
			if err := s.migrateOne(context.Background(), srcClient, dst, domain, srcBucket, dstBucket, prefix, key, tmpDir, del); err != nil {
				s.dbgAsync("   ✗ %s %s 失败：%v", verb, key, err)
				failed++
			} else {
				done++
			}
			s.sc.Post(func() { s.setStatus(s.tf(pendingKey, len(keys))) })
		}
		s.sc.Post(func() {
			switch {
			case failed == 0:
				s.toast(s.tf(doneKey, done))
			default:
				s.setStatus(s.tf(partialKey, done, failed))
			}
			s.refreshBuckets()
		})
	}()
}

func (s *appState) migrateOne(ctx context.Context, src storageClient, dst storageClient, domain, srcBucket, dstBucket, prefix, key, tmpDir string, del bool) error {
	url := ""
	if domain != "" {
		url = src.privateURL(domain, key, 0)
	}
	if url == "" {
		url = src.presign(srcBucket, key, time.Hour)
	}
	if url == "" {
		return errString("无法生成源对象的读取链接")
	}
	tmp := tmpDir + "/" + baseName(key)
	n, err := httpDownloadToFile(ctx, url, tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	f := core.File{Name: baseName(key), MIME: guessMime(key), Size: n, Path: tmp}
	dstKey := prefix + baseName(key)
	if err := dst.upload(ctx, dstBucket, dstKey, f, nil); err != nil {
		return err
	}
	if del {
		return src.remove(srcBucket, []string{key})
	}
	return nil
}

// errString 是仅含消息的微型错误类型。
type errString string

func (e errString) Error() string { return string(e) }

func (s *appState) migrateDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showMigrate)
	field := func(label string, in core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, in,
		}}
	}
	accountOpts := func() []ui.Option[int] {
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
	}
	bucketOpts := func() []ui.Option[string] {
		names := s.migBuckets.Get()
		opts := make([]ui.Option[string], 0, len(names))
		for _, b := range names {
			opts = append(opts, ui.Option[string]{Value: b, Label: b})
		}
		return opts
	}
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.migrate"),
		DescriptionFunc: func() string { return s.tf("dialog.migrateDesc", len(s.migKeys)) },
		Children: dialogScroll(cx, 220, []core.Node{
			field(s.t("label.targetAccount"), ui.Select[int]{OptionsFunc: accountOpts,
				Value: func() int { return s.migAccount.Get() },
				OnChange: func(i int) {
					s.migAccount.Set(i)
					s.migBucket.Set("")
					s.loadMigrateBuckets()
				}, Style: core.Style{Width: core.Pct(100)}}),
			field(s.t("label.targetBucket"), ui.Select[string]{OptionsFunc: bucketOpts,
				Value:       func() string { return s.migBucket.Get() },
				OnChange:    func(v string) { s.migBucket.Set(v) },
				Placeholder: s.t("ph.selectBucket"), Style: core.Style{Width: core.Pct(100)}}),
			field(s.t("label.targetPrefix"), ui.Input{Value: func() string { return s.migPrefix.Get() },
				OnChange: func(v string) { s.migPrefix.Set(v) }, Placeholder: "backup/"}),
			ui.Checkbox{Checked: func() bool { return s.migDelete.Get() },
				Text:  s.t("label.migrateDelete"),
				Label: s.t("label.migrateDelete"), OnChange: func(v bool) { s.migDelete.Set(v) }},
		}),
		Footer: footer(func() { s.showMigrate.Set(false) }, s.t("action.cancel"),
			ui.Button{Text: s.t("action.migrate"), Icon: lucide.ArrowLeftRight, Variant: ui.ButtonPrimary, OnPress: func() { s.runMigrate() }}),
	}
}
