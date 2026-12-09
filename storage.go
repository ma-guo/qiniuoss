package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// storageClient is the object-storage backend the app drives: Qiniu Kodo
// through the Qiniu SDK, Tencent COS and Alibaba OSS through their official
// SDKs. Download links are presigned separately through each provider's
// S3-compatible endpoint.
type storageClient interface {
	// buckets lists the buckets the account can see.
	buckets() ([]string, error)
	// list returns one page of a bucket listing.
	list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error)
	// stat reads one object's metadata.
	stat(bucket, key string) (object, error)
	// remove deletes keys (S3 raw keys, directories expanded by the caller).
	remove(bucket string, keys []string) error
	// move copies then deletes one object.
	move(srcBucket, srcKey, dstBucket, dstKey string) error
	// copy copies one object.
	copy(srcBucket, srcKey, dstBucket, dstKey string) error
	// transferPrefix copies or moves every object under oldPrefix.
	transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error)
	// movePrefix moves every object under oldPrefix within a bucket.
	movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error)
	// upload puts f at bucket/key, reporting progress.
	upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error
	// makeFolder creates a directory marker object.
	makeFolder(ctx context.Context, bucket, key string) error
	// privateURL returns a signed link through a bound CDN domain, or ""
	// for providers without a modelled CDN domain.
	privateURL(domain, key string, ttl time.Duration) string
	// presign returns a time-limited download URL for a private object, or
	// "" when the account has no usable credentials.
	presign(bucket, key string, ttl time.Duration) string
}

// httpDownloadToFile streams url into a new file at path.
func httpDownloadToFile(ctx context.Context, url, path string) (int64, error) {
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return httpDownload(ctx, url, f)
}

// httpDownload streams url into w.
func httpDownload(ctx context.Context, url string, w io.Writer) (int64, error) {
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

// httpFetchText reads at most max bytes of url as text.
func httpFetchText(ctx context.Context, url string, max int64) (string, error) {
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
		return string(b) + "\n\n…（内容过长，仅显示前 " + humanSize(max) + "）", nil
	}
	return string(b), nil
}
