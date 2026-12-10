package ui

import (
	"context"
	"fmt"
	"os"
	"time"
)

// 传输队列：上传与下载统一，可暂停/继续/重试。队列本身在 transferQueue
// （由 transferMu 保护），并镜像到 uploads 信号供 UI 显示。

// enqueueTransfer 把任务加入传输队列并启动工作协程（UI 线程调用）。
func (s *appState) enqueueTransfer(tasks []uploadTask) {
	if len(tasks) == 0 {
		return
	}
	s.transferMu.Lock()
	base := s.uploadSeq
	for i := range tasks {
		if tasks[i].ID == 0 {
			base++
			tasks[i].ID = base
		}
	}
	s.uploadSeq = base
	s.transferQueue = append(s.transferQueue, tasks...)
	if tasks[0].Kind == "sync" {
		s.transferHadSync = true
	}
	snap := append([]uploadTask(nil), s.transferQueue...)
	s.transferMu.Unlock()
	s.uploads.Set(snap)
	s.uploadPanel.Set(true)
	if tasks[0].Kind != "" {
		s.transferTab.Set(tasks[0].Kind)
	}
	s.startTransferWorker()
}

// startTransferWorker 若无工作协程在跑则启动一个（UI 线程调用）。
func (s *appState) startTransferWorker() {
	c, _, ok := s.ensureClient()
	if !ok {
		return
	}
	s.transferMu.Lock()
	if s.transferWorking {
		s.transferMu.Unlock()
		return
	}
	s.transferWorking = true
	s.transferMu.Unlock()
	bucket := s.bucket.Get()
	domain := s.domainFor(bucket)
	go s.transferLoop(c, bucket, domain)
}

func (s *appState) transferLoop(c storageClient, bucket, domain string) {
	for {
		t, ok := s.nextPendingTransfer()
		if !ok {
			s.transferMu.Lock()
			if s.anyPendingLocked() {
				s.transferMu.Unlock()
				continue
			}
			s.transferWorking = false
			hadSync := s.transferHadSync
			s.transferHadSync = false
			s.transferMu.Unlock()
			if hadSync {
				s.sc.Post(func() { s.toast(s.t("status.syncDone")) })
			}
			return
		}
		s.runTransfer(c, bucket, domain, t)
	}
}

// anyPendingLocked 报告是否有等待任务（须在持锁时调用）。
func (s *appState) anyPendingLocked() bool {
	for _, t := range s.transferQueue {
		if t.State == "等待" {
			return true
		}
	}
	return false
}

func (s *appState) nextPendingTransfer() (uploadTask, bool) {
	s.transferMu.Lock()
	defer s.transferMu.Unlock()
	for _, t := range s.transferQueue {
		if t.State == "等待" {
			return t, true
		}
	}
	return uploadTask{}, false
}

// updateTask 在锁内修改任务并镜像到 UI 信号（可从任意 goroutine 调用）。
func (s *appState) updateTask(id int, fn func(*uploadTask)) {
	s.transferMu.Lock()
	for i := range s.transferQueue {
		if s.transferQueue[i].ID == id {
			fn(&s.transferQueue[i])
		}
	}
	snap := append([]uploadTask(nil), s.transferQueue...)
	s.transferMu.Unlock()
	s.sc.Post(func() { s.uploads.Set(snap) })
}

func (s *appState) runTransfer(c storageClient, bucket, domain string, t uploadTask) {
	ctx, cancel := context.WithCancel(context.Background())
	s.transferMu.Lock()
	s.transferCancel[t.ID] = cancel
	s.transferMu.Unlock()
	defer func() {
		s.transferMu.Lock()
		delete(s.transferCancel, t.ID)
		s.transferMu.Unlock()
	}()

	state := "上传中"
	if t.Dir == "down" {
		state = "下载中"
	}
	s.updateTask(t.ID, func(x *uploadTask) { x.State = state; x.Error = "" })

	var err error
	if t.Dir == "down" {
		err = s.doDownloadTransfer(ctx, c, bucket, domain, t)
	} else {
		err = s.doUploadTransfer(ctx, c, bucket, t)
	}
	if err != nil {
		if ctx.Err() != nil {
			// 被暂停取消：保留进度，标记为已暂停。
			s.updateTask(t.ID, func(x *uploadTask) { x.State = "已暂停" })
			return
		}
		s.updateTask(t.ID, func(x *uploadTask) { x.State = "失败"; x.Error = err.Error() })
		return
	}
	s.updateTask(t.ID, func(x *uploadTask) { x.State = "完成" })
}

func (s *appState) doUploadTransfer(ctx context.Context, c storageClient, bucket string, t uploadTask) error {
	file := t.File
	if file.Path == "" {
		file.Path = t.SrcPath
	}
	if file.Name == "" {
		file.Name = t.Name
	}
	last := -1
	err := c.upload(ctx, bucket, t.Key, file, func(fsize, up int64) {
		if fsize <= 0 {
			return
		}
		pct := int(up * 100 / fsize)
		if pct == last {
			return
		}
		last = pct
		s.updateTask(t.ID, func(x *uploadTask) { x.Done = up; x.Total = fsize })
	})
	if err == nil {
		s.updateTask(t.ID, func(x *uploadTask) { x.Done = x.Total })
	}
	return err
}

func (s *appState) doDownloadTransfer(ctx context.Context, c storageClient, bucket, domain string, t uploadTask) error {
	url := ""
	if domain != "" {
		url = c.privateURL(domain, t.Key, time.Hour)
	}
	if url == "" {
		url = c.presign(bucket, t.Key, time.Hour)
	}
	if url == "" {
		return fmt.Errorf("无法生成下载链接")
	}
	// 已有部分文件则从其大小处续传。
	offset := int64(0)
	if fi, err := os.Stat(t.SrcPath); err == nil && fi.Mode().IsRegular() {
		offset = fi.Size()
	}
	_, err := httpDownloadResumeToFile(ctx, url, t.SrcPath, offset, func(total, done int64) {
		s.updateTask(t.ID, func(x *uploadTask) {
			x.Done = done
			if total > 0 {
				x.Total = total
			}
		})
	})
	return err
}

// pauseTransfer 暂停一个任务（正在进行的会取消当前请求，保留已传进度）。
func (s *appState) pauseTransfer(id int) {
	s.transferMu.Lock()
	for i := range s.transferQueue {
		if s.transferQueue[i].ID == id && s.transferQueue[i].State != "完成" && s.transferQueue[i].State != "失败" {
			s.transferQueue[i].State = "已暂停"
		}
	}
	cancel := s.transferCancel[id]
	snap := append([]uploadTask(nil), s.transferQueue...)
	s.transferMu.Unlock()
	s.uploads.Set(snap)
	if cancel != nil {
		cancel()
	}
}

// resumeTransfer 继续一个已暂停的任务（下载从其进度续传）。
func (s *appState) resumeTransfer(id int) {
	s.updateTask(id, func(x *uploadTask) { x.State = "等待"; x.Error = "" })
	s.startTransferWorker()
}

// pauseAllTransfers 暂停全部未完成任务。
func (s *appState) pauseAllTransfers() {
	s.transferMu.Lock()
	var cancels []context.CancelFunc
	for i := range s.transferQueue {
		switch s.transferQueue[i].State {
		case "等待", "上传中", "下载中":
			if c := s.transferCancel[s.transferQueue[i].ID]; c != nil {
				cancels = append(cancels, c)
			}
			s.transferQueue[i].State = "已暂停"
		}
	}
	snap := append([]uploadTask(nil), s.transferQueue...)
	s.transferMu.Unlock()
	s.uploads.Set(snap)
	for _, c := range cancels {
		c()
	}
}

// resumeAllTransfers 继续全部已暂停任务。
func (s *appState) resumeAllTransfers() {
	s.transferMu.Lock()
	for i := range s.transferQueue {
		if s.transferQueue[i].State == "已暂停" {
			s.transferQueue[i].State = "等待"
			s.transferQueue[i].Error = ""
		}
	}
	snap := append([]uploadTask(nil), s.transferQueue...)
	s.transferMu.Unlock()
	s.uploads.Set(snap)
	s.startTransferWorker()
}

// hasPausedTransfers 报告是否有已暂停任务（用于显示「继续全部」）。
func (s *appState) hasPausedTransfers() bool {
	for _, t := range s.uploads.Get() {
		if t.State == "已暂停" {
			return true
		}
	}
	return false
}

// hasActiveTransfers 报告是否有等待/进行中的任务（用于显示「暂停全部」）。
func (s *appState) hasActiveTransfers() bool {
	for _, t := range s.uploads.Get() {
		switch t.State {
		case "等待", "上传中", "下载中":
			return true
		}
	}
	return false
}

// transferCount 返回某类（upload / sync）任务总数。
func (s *appState) transferCount(kind string) int {
	n := 0
	for _, t := range s.uploads.Get() {
		if t.Kind == kind {
			n++
		}
	}
	return n
}
