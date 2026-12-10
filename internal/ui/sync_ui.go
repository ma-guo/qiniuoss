package ui

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
	"golang.org/x/text/unicode/norm"
)

// syncEntry 是本地与远端的一条对比结果。
type syncEntry struct {
	Rel        string
	LocalSize  int64
	RemoteSize int64
	LocalTime  int64 // Unix 秒
	RemoteTime int64 // Unix 秒
	HasLocal   bool
	HasRemote  bool
	State      string // 相同 / 仅本地 / 仅远端 / 不同
}

// syncTimeTolerance 是修改时间比较的容差（秒），吸收精度与时区差异。
const syncTimeTolerance = 2

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// syncStateOf 归类一条对比结果；byTime 为真时把修改时间也纳入比较。
func syncStateOf(e syncEntry, byTime bool) string {
	switch {
	case e.HasLocal && !e.HasRemote:
		return "仅本地"
	case !e.HasLocal && e.HasRemote:
		return "仅远端"
	case e.LocalSize != e.RemoteSize:
		return "不同"
	case byTime && abs64(e.LocalTime-e.RemoteTime) > syncTimeTolerance:
		return "不同"
	default:
		return "相同"
	}
}

// openSync 打开「同步 / 对比」对话框。
func (s *appState) openSync() {
	if _, ok := s.current(); !ok {
		s.errMsg.Set(s.t("error.noAccountManage"))
		return
	}
	s.syncPrefix.Set(s.prefix.Get())
	s.syncRows.Set(nil)
	s.syncSummary.Set("")
	s.showSync.Set(true)
}

// chooseSyncDir 选择本地目录。
func (s *appState) chooseSyncDir() {
	s.sc.PickDirectories(core.PickDirectoriesOptions{Title: s.t("dialog.chooseLocalDir")}, func(dirs []core.Directory, err error) {
		if err != nil {
			s.errMsg.Set(err.Error())
			return
		}
		if len(dirs) > 0 && dirs[0].Path != "" {
			s.syncDir.Set(dirs[0].Path)
		}
	})
}

type localFile struct {
	size  int64
	mtime int64
}
type remoteFile struct {
	size int64
	put  int64
}

// walkLocal 递归列举本地目录下的普通文件，键为相对路径。
func walkLocal(dir string, skipHidden bool) (map[string]localFile, error) {
	out := map[string]localFile{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, rerr := filepath.Rel(dir, p)
		if rerr != nil {
			return rerr
		}
		rel = filepath.ToSlash(rel)
		if skipHidden && hasHiddenSegment(rel) {
			return nil
		}
		fi, ferr := d.Info()
		if ferr != nil || !fi.Mode().IsRegular() {
			return nil
		}
		out[rel] = localFile{size: fi.Size(), mtime: fi.ModTime().Unix()}
		return nil
	})
	return out, err
}

func hasHiddenSegment(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// listRemoteAll 递归列举桶前缀下的全部对象，键为相对路径。
func listRemoteAll(ctx context.Context, c storageClient, bucket, prefix string) (map[string]remoteFile, error) {
	out := map[string]remoteFile{}
	marker := ""
	for {
		objs, _, next, more, err := c.list(ctx, bucket, prefix, "", marker, 1000)
		if err != nil {
			return nil, err
		}
		for _, o := range objs {
			if o.Dir {
				continue
			}
			out[strings.TrimPrefix(o.Key, prefix)] = remoteFile{size: o.Size, put: o.PutTime}
		}
		if !more || next == "" || next == marker {
			break
		}
		marker = next
	}
	return out, nil
}

// syncMatch 报告相对路径是否通过包含/排除过滤。
func syncMatch(rel, inc, exc string) bool {
	if inc != "" && !anyGlobMatch(inc, rel) {
		return false
	}
	if exc != "" && anyGlobMatch(exc, rel) {
		return false
	}
	return true
}

func anyGlobMatch(pats, rel string) bool {
	for _, p := range splitPatterns(pats) {
		if ok, _ := filepath.Match(p, rel); ok {
			return true
		}
		if ok, _ := filepath.Match(p, filepath.Base(rel)); ok {
			return true
		}
	}
	return false
}

func splitPatterns(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' })
}

// buildDiff 计算本地与远端的差异并写入结果表。
func (s *appState) buildDiff() {
	dir := strings.TrimSpace(s.syncDir.Get())
	if dir == "" {
		s.errMsg.Set(s.t("error.localDirRequired"))
		return
	}
	c, _, ok := s.ensureClient()
	if !ok {
		return
	}
	bucket := s.bucket.Get()
	prefix := normalizePrefix(s.syncPrefix.Get())
	byTime := s.syncCompare.Get() == "sizeTime"
	skipHidden := s.syncHidden.Get()
	inc, exc := s.syncInclude.Get(), s.syncExclude.Get()
	s.syncLoading.Set(true)
	s.syncRows.Set(nil)
	go func() {
		local, lerr := walkLocal(dir, skipHidden)
		remote, rerr := listRemoteAll(context.Background(), c, bucket, prefix)
		s.sc.Post(func() {
			s.syncLoading.Set(false)
			if lerr != nil {
				s.fail(lerr)
				return
			}
			if rerr != nil {
				s.fail(rerr)
				return
			}
			byKey := map[string]syncEntry{}
			merge := func(rel string) syncEntry {
				k := norm.NFC.String(rel)
				e := byKey[k]
				if e.Rel == "" {
					e.Rel = rel
				}
				return e
			}
			for rel, lf := range local {
				if !syncMatch(rel, inc, exc) {
					continue
				}
				e := merge(rel)
				e.HasLocal, e.LocalSize, e.LocalTime = true, lf.size, lf.mtime
				byKey[norm.NFC.String(rel)] = e
			}
			for rel, rf := range remote {
				if !syncMatch(rel, inc, exc) {
					continue
				}
				e := merge(rel)
				e.HasRemote, e.RemoteSize, e.RemoteTime = true, rf.size, rf.put/10_000_000
				byKey[norm.NFC.String(rel)] = e
			}
			rows := make([]syncEntry, 0, len(byKey))
			same, onlyLocal, onlyRemote, diff := 0, 0, 0, 0
			for _, e := range byKey {
				e.State = syncStateOf(e, byTime)
				switch e.State {
				case "相同":
					same++
				case "仅本地":
					onlyLocal++
				case "仅远端":
					onlyRemote++
				default:
					diff++
				}
				rows = append(rows, e)
			}
			sort.Slice(rows, func(i, j int) bool { return rows[i].Rel < rows[j].Rel })
			s.syncRows.Set(rows)
			s.syncSummary.Set(s.tf("sync.summary", same, onlyLocal, onlyRemote, diff))
		})
	}()
}

// runSync 按当前模式执行同步（对比/试运行只算差异）。
func (s *appState) runSync() {
	mode := s.syncMode.Get()
	dir := strings.TrimSpace(s.syncDir.Get())
	if dir == "" {
		s.errMsg.Set(s.t("error.localDirRequired"))
		return
	}
	if mode == "compare" || s.syncDryRun.Get() {
		s.buildDiff()
		return
	}
	rows := s.syncRows.Get()
	if len(rows) == 0 {
		s.errMsg.Set(s.t("error.previewFirst"))
		return
	}
	if _, _, ok := s.ensureClient(); !ok {
		return
	}
	bucket := s.bucket.Get()
	prefix := normalizePrefix(s.syncPrefix.Get())
	mirror := s.syncMirror.Get()

	var ups, downs, delRemote, delLocal []syncEntry
	for _, e := range rows {
		if mode == "up" {
			if e.State == "仅本地" {
				ups = append(ups, e)
			}
			if mirror && e.State == "仅远端" {
				delRemote = append(delRemote, e)
			}
		} else {
			if e.State == "仅远端" {
				downs = append(downs, e)
			}
			if mirror && e.State == "仅本地" {
				delLocal = append(delLocal, e)
			}
		}
	}
	if len(ups)+len(downs)+len(delRemote)+len(delLocal) == 0 {
		s.toast(s.t("status.syncNoChange"))
		return
	}
	var tasks []uploadTask
	for _, e := range ups {
		src := filepath.Join(dir, filepath.FromSlash(e.Rel))
		tasks = append(tasks, uploadTask{
			Name: filepath.Base(e.Rel), Key: prefix + e.Rel, Bucket: bucket, Kind: "sync",
			SrcPath: src, File: core.File{Name: filepath.Base(e.Rel), Size: e.LocalSize, Path: src},
			Total: e.LocalSize, State: "等待",
		})
	}
	for _, e := range downs {
		dst := filepath.Join(dir, filepath.FromSlash(e.Rel))
		_ = os.MkdirAll(filepath.Dir(dst), 0o755)
		tasks = append(tasks, uploadTask{
			Name: filepath.Base(e.Rel), Key: prefix + e.Rel, Bucket: bucket, Kind: "sync",
			Dir: "down", SrcPath: dst, Total: e.RemoteSize, State: "等待",
		})
	}
	s.showSync.Set(false)
	s.enqueueTransfer(tasks)
	if mirror && len(delRemote)+len(delLocal) > 0 {
		c, _, _ := s.ensureClient()
		go func() {
			for _, e := range delRemote {
				_ = c.remove(bucket, []string{prefix + e.Rel})
			}
			for _, e := range delLocal {
				_ = os.Remove(filepath.Join(dir, filepath.FromSlash(e.Rel)))
			}
			s.sc.Post(func() { s.buildDiff() })
		}()
	}
}

// stateLabel 是同步状态对应的翻译键。
func syncStateLabelKey(state string) string {
	switch state {
	case "仅本地":
		return "sync.onlyLocal"
	case "仅远端":
		return "sync.onlyRemote"
	case "不同":
		return "sync.different"
	default:
		return "sync.same"
	}
}

func (s *appState) syncDialog(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	open, onChange := bind(s.showSync)
	field := func(label string, in core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Column, Gap: 4}, Children: []core.Node{
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)}, in,
		}}
	}
	modeOpts := []ui.Option[string]{
		{Value: "compare", Label: s.t("sync.mode.compare")},
		{Value: "up", Label: s.t("sync.mode.up")},
		{Value: "down", Label: s.t("sync.mode.down")},
	}
	cmpOpts := []ui.Option[string]{
		{Value: "size", Label: s.t("sync.cmp.size")},
		{Value: "sizeTime", Label: s.t("sync.cmp.sizeTime")},
	}
	localRow := core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				if d := s.syncDir.Get(); d != "" {
					return d
				}
				return s.t("ph.noDirPicked")
			},
				MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
		}},
		ui.Button{Text: s.t("action.chooseDir"), Icon: lucide.FolderOpen, Variant: ui.ButtonOutline, OnPress: func() { s.chooseSyncDir() }},
	}}
	table := core.View{Style: core.Style{Direction: core.Column, Gap: 2}}
	var rowsChildren []core.Node
	rowsChildren = append(rowsChildren, core.Show{When: func() bool { return s.syncLoading.Get() }, Then: func(c *core.Scope) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter}, Children: []core.Node{
			ui.Spinner{Size: 16}, core.Text{Content: s.t("status.loading"), Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}}
	}, Else: func(*core.Scope) core.Node { return core.View{} }})
	rowsChildren = append(rowsChildren, core.Scroll{Style: core.Style{MaxHeight: core.Pt(260), FlexShrink: 1, MinHeight: core.Pt(0)},
		Children: []core.Node{core.Each(
			func() []syncEntry {
				rows := s.syncRows.Get()
				if len(rows) > 500 {
					rows = rows[:500]
				}
				return rows
			},
			func(e syncEntry) string { return e.Rel },
			func(row *core.Scope, item func() syncEntry, _ func() int) core.Node {
				e := item()
				c := ui.ColorsOf(row)
				return core.View{Style: core.Style{Direction: core.Row, Gap: 8, AlignItems: core.AlignCenter, Padding: core.Symmetric(3, 0)}, Children: []core.Node{
					core.Text{Content: e.Rel, MaxLines: 1, EllipsizeMode: core.EllipsizeMiddle,
						Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), FontSize: 13}, StyleFunc: ui.Colored(c.Text)},
					core.Text{Content: s.t(syncStateLabelKey(e.State)), Style: ui.TypeCaption, StyleFunc: ui.Colored(c.Muted)},
				}}
			},
		)}})
	table.Children = rowsChildren
	return ui.Dialog{
		Style: dialogKeyboardStyle(),
		Open:  open, OnOpenChange: onChange, Title: s.t("dialog.sync"),
		// 只能由「关闭」按钮关闭：禁用 Esc 与点击遮罩关闭。
		NoCloseOnEscape:        true,
		NoCloseOnBackdropPress: true,
		Children: dialogScroll(cx, 340, []core.Node{
			field(s.t("label.localDir"), localRow),
			field(s.t("label.remotePrefix"), ui.Input{Value: func() string { return s.syncPrefix.Get() },
				OnChange: func(v string) { s.syncPrefix.Set(v) }, Placeholder: s.t("ph.filterDir")}),
			field(s.t("label.syncMode"), ui.Select[string]{Options: modeOpts, Value: func() string { return s.syncMode.Get() },
				OnChange: func(v string) { s.syncMode.Set(v) }, Style: core.Style{Width: core.Pct(100)}}),
			field(s.t("label.compareMode"), ui.Select[string]{Options: cmpOpts, Value: func() string { return s.syncCompare.Get() },
				OnChange: func(v string) { s.syncCompare.Set(v) }, Style: core.Style{Width: core.Pct(100)}}),
			core.View{Style: core.Style{Direction: core.Row, Gap: 16, Wrap: core.Wrap, AlignItems: core.AlignCenter}, Children: []core.Node{
				ui.Checkbox{Text: s.t("label.skipHidden"), Checked: func() bool { return s.syncHidden.Get() }, OnChange: func(v bool) { s.syncHidden.Set(v) }},
				ui.Checkbox{Text: s.t("label.mirror"), Checked: func() bool { return s.syncMirror.Get() }, OnChange: func(v bool) { s.syncMirror.Set(v) }},
				ui.Checkbox{Text: s.t("label.dryRun"), Checked: func() bool { return s.syncDryRun.Get() }, OnChange: func(v bool) { s.syncDryRun.Set(v) }},
			}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 10}, Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
					field(s.t("label.include"), ui.Input{Value: func() string { return s.syncInclude.Get() }, OnChange: func(v string) { s.syncInclude.Set(v) }, Placeholder: "*.jpg, docs/*"})}},
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
					field(s.t("label.exclude"), ui.Input{Value: func() string { return s.syncExclude.Get() }, OnChange: func(v string) { s.syncExclude.Set(v) }, Placeholder: "*.tmp"})}},
			}},
			core.Text{ContentFunc: func() string { return s.syncSummary.Get() }, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			table,
		}),
		Footer: []core.Node{
			ui.Button{Text: s.t("action.close"), Variant: ui.ButtonGhost, OnPress: func() { s.showSync.Set(false) }},
			ui.Button{Text: s.t("action.previewDiff"), Icon: lucide.List, Variant: ui.ButtonOutline,
				Disabled: func() bool { return strings.TrimSpace(s.syncDir.Get()) == "" || s.syncLoading.Get() },
				OnPress:  func() { s.buildDiff() }},
			// 仅对比时没有同步动作，隐藏「开始同步」；否则按单向显示方向箭头。
			core.Show{When: func() bool { return s.syncMode.Get() != "compare" }, Then: func(cx *core.Scope) core.Node {
				return ui.Button{Text: s.t("action.startSync"),
					Icon: func() *core.SVG {
						if s.syncMode.Get() == "down" {
							return lucide.ArrowDown()
						}
						return lucide.ArrowUp()
					},
					Variant: ui.ButtonPrimary,
					Disabled: func() bool {
						if strings.TrimSpace(s.syncDir.Get()) == "" {
							return true
						}
						// 需先「预览差异」；试运行无需。
						return !s.syncDryRun.Get() && len(s.syncRows.Get()) == 0
					},
					OnPress: func() { s.runSync() }}
			}, Else: func(*core.Scope) core.Node { return core.View{} }},
		},
	}
}
