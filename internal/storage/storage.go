package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// storageClient 是应用驱动的对象存储后端：七牛 Kodo
// 走七牛 SDK，腾讯 COS 与阿里 OSS 走各自官方
// SDK。下载链接另经各厂商的
// S3 兼容端点预签名。
type Client interface {
	// buckets 列出账户可见的桶。
	Buckets() ([]string, error)
	// domains 列出桶绑定的 CDN/自定义域名。
	Domains(bucket string) ([]string, error)
	// list 返回桶列表的一页。
	List(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]Object, []string, string, bool, error)
	// stat 读取一个对象的元数据。
	Stat(bucket, key string) (Object, error)
	// remove 删除若干 key（S3 原始 key，目录由调用方展开）。
	Remove(bucket string, keys []string) error
	// move 先复制再删除一个对象。
	Move(srcBucket, srcKey, dstBucket, dstKey string) error
	// copy 复制一个对象。
	Copy(srcBucket, srcKey, dstBucket, dstKey string) error
	// transferPrefix 复制或移动 oldPrefix 下的全部对象。
	TransferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error)
	// movePrefix 在同一桶内移动 oldPrefix 下的全部对象。
	MovePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error)
	// upload 把 f 上传到 bucket/key，并报告进度。
	Upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error
	// makeFolder 创建一个目录占位对象。
	MakeFolder(ctx context.Context, bucket, key string) error
	// privateURL 经绑定的 CDN 域名返回签名链接；若为
	// 未建模 CDN 域名的厂商，则返回 ""。
	PrivateURL(domain, key string, ttl time.Duration) string
	// presign 为私有对象返回限时下载 URL；
	// 账户无可用的凭证时返回 ""。
	Presign(bucket, key string, ttl time.Duration) string
}

// 各厂商共用的下载/上传阈值。
const (
	// resumeUploadThreshold：超过此值时，七牛上传改用可恢复的
	// （分片）上传器，而不是单次表单上传。
	ResumeUploadThreshold = 4 << 20
	// multipartUploadThreshold：超过此值时，COS 上传改用分片。
	MultipartUploadThreshold = 20 << 20
)

// httpDownloadToFile 把 url 流式写入 path 处的新文件。
func HTTPDownloadToFile(ctx context.Context, url, path string) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return HTTPDownload(ctx, url, f)
}

// httpDownload 把 url 流式写入 w。
func HTTPDownload(ctx context.Context, url string, w io.Writer) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("下载失败：HTTP %s", resp.Status)
	}
	return io.Copy(w, resp.Body)
}

// httpFetchText 把 url 最多读取 max 字节作为文本。
func HTTPFetchText(ctx context.Context, url string, max int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("HTTP %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max))
	if err != nil {
		return "", err
	}
	if int64(len(b)) >= max {
		return string(b) + "\n\n…（内容过长，仅显示前 " + HumanSize(max) + "）", nil
	}
	return string(b), nil
}

// HTTPDownloadToFileProgress 把 url 流式写入 path 处的新文件，并报告进度
// （total 为响应声明的内容长度，可能为 -1；done 为已写入字节数）。
func HTTPDownloadToFileProgress(ctx context.Context, url, path string, onProgress func(total, done int64)) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("下载失败：HTTP %s", resp.Status)
	}
	total := resp.ContentLength
	var done int64
	buf := make([]byte, 64*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return done, werr
			}
			done += int64(n)
			if onProgress != nil {
				onProgress(total, done)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return done, rerr
		}
	}
	return done, nil
}

// HTTPDownloadResumeToFile 支持断点续传：offset>0 时发送 Range 请求并从该
// 偏移续写；若服务端不支持（返回 200 而非 206），则从头覆盖写。
// onProgress(total, done) 中 total 为最终总大小（未知为 -1），done 为绝对字节数。
func HTTPDownloadResumeToFile(ctx context.Context, url, path string, offset int64, onProgress func(total, done int64)) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	appendMode := offset > 0 && resp.StatusCode == http.StatusPartialContent
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("下载失败：HTTP %s", resp.Status)
	}
	flags := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		offset = 0
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	total := int64(-1)
	if resp.ContentLength > 0 {
		if appendMode {
			total = offset + resp.ContentLength
		} else {
			total = resp.ContentLength
		}
	}
	done := offset
	if onProgress != nil {
		onProgress(total, done)
	}
	buf := make([]byte, 64*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return done, werr
			}
			done += int64(n)
			if onProgress != nil {
				onProgress(total, done)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return done, rerr
		}
	}
	return done, nil
}

// ImageSigner 是可选能力：生成带图片处理参数、且签名有效的访问链接。
type ImageSigner interface {
	// ImageURL 返回 key 带处理规则 rule 的访问链接；domain 为账户绑定的
	// CDN/自定义域名（七牛、COS 必需，OSS 可空）。
	ImageURL(bucket, domain, key, rule string, ttl time.Duration) string
}
