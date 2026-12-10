package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/tencentyun/cos-go-sdk-v5"
)

// cosClient drives Tencent COS: management through the official COS SDK,
// download links through the S3-compatible presigner.
type cosClient struct {
	acc     account
	dbg     debugFn
	http    *http.Client
	regions map[string]string // bucket -> region, learned from the list
}

func newCosClient(a account, dbg debugFn) *cosClient {
	return &cosClient{
		acc:     a,
		dbg:     dbg,
		regions: map[string]string{},
		http: &http.Client{Transport: &cos.AuthorizationTransport{
			SecretID:  a.AK,
			SecretKey: a.SK,
		}},
	}
}

func (c *cosClient) logf(format string, args ...any) {
	if c.dbg != nil {
		c.dbg(format, args...)
	}
}

// serviceHost is the COS service host of a region, e.g.
// cos.ap-guangzhou.myqcloud.com, or the account's custom endpoint. A custom
// endpoint with no dot (e.g. "ap-guangzhou") is treated as a region.
func (c *cosClient) serviceHost(region string) string {
	ep := stripScheme(c.acc.Endpoint)
	if ep != "" && strings.Contains(ep, ".") {
		return ep
	}
	region = normalizeRegion(providerTencent, ep)
	if region == "" {
		region = normalizeRegion(providerTencent, c.acc.Region)
	}
	if region == "" {
		return ""
	}
	return "cos." + region + ".myqcloud.com"
}

func (c *cosClient) bucketRegion(bucket string) string {
	if r := c.regions[bucket]; r != "" {
		return normalizeRegion(providerTencent, r)
	}
	if r := normalizeRegion(providerTencent, c.acc.Region); r != "" {
		return r
	}
	return normalizeRegion(providerTencent, c.acc.Endpoint)
}

func (c *cosClient) bucketClient(bucket string) (*cos.Client, error) {
	host := c.serviceHost(c.bucketRegion(bucket))
	if host == "" {
		return nil, fmt.Errorf("请填写区域（Region）")
	}
	u, err := url.Parse("https://" + bucket + "." + host)
	if err != nil {
		return nil, err
	}
	cl := cos.NewClient(&cos.BaseURL{BucketURL: u}, c.http)
	if c.acc.Endpoint != "" {
		cl.DisableURLCheck()
	}
	return cl, nil
}

func (c *cosClient) serviceClient() (*cos.Client, error) {
	host := c.serviceHost(c.acc.Region)
	if host == "" {
		return nil, fmt.Errorf("请填写区域（Region）")
	}
	u, err := url.Parse("https://" + host)
	if err != nil {
		return nil, err
	}
	cl := cos.NewClient(&cos.BaseURL{ServiceURL: u}, c.http)
	if c.acc.Endpoint != "" {
		cl.DisableURLCheck()
	}
	return cl, nil
}

func (c *cosClient) buckets() ([]string, error) {
	c.logf("── COS 列出空间 region=%s host=%s", c.acc.Region, c.serviceHost(c.acc.Region))
	cl, err := c.serviceClient()
	if err != nil {
		c.logf("   ✗ %v", err)
		return nil, err
	}
	res, _, err := cl.Service.Get(context.Background())
	if err != nil {
		c.logf("   ✗ 列出空间失败：%v", err)
		return nil, err
	}
	names := make([]string, 0, len(res.Buckets))
	for _, b := range res.Buckets {
		names = append(names, b.Name)
		if b.Region != "" {
			c.regions[b.Name] = b.Region
		}
	}
	c.logf("   ← %d 个空间：%v", len(names), names)
	return names, nil
}

func (c *cosClient) list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error) {
	cl, err := c.bucketClient(bucket)
	if err != nil {
		c.logf("   ✗ 列表 bucket=%s：%v", bucket, err)
		return nil, nil, "", false, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	res, _, err := cl.Bucket.Get(ctx, &cos.BucketGetOptions{
		Prefix:    prefix,
		Delimiter: delimiter,
		Marker:    marker,
		MaxKeys:   limit,
	})
	if err != nil {
		c.logf("   ✗ 列表 bucket=%s prefix=%q marker=%q：%v", bucket, prefix, marker, err)
		return nil, nil, "", false, err
	}
	objs, prefixes := buildCosObjects(prefix, res.Contents, res.CommonPrefixes)
	next := res.NextMarker
	if next == "" && res.IsTruncated && len(res.Contents) > 0 {
		next = res.Contents[len(res.Contents)-1].Key
	}
	return objs, prefixes, next, res.IsTruncated, nil
}

func (c *cosClient) stat(bucket, key string) (object, error) {
	c.logf("── COS HEAD %s/%s", bucket, key)
	cl, err := c.bucketClient(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return object{}, err
	}
	resp, err := cl.Object.Head(context.Background(), key, nil)
	if err != nil {
		c.logf("   ✗ %v", err)
		return object{}, err
	}
	size, _ := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	return object{
		Key:     key,
		Size:    size,
		Hash:    strings.Trim(resp.Header.Get("ETag"), "\""),
		Mime:    resp.Header.Get("Content-Type"),
		PutTime: parseS3Time(resp.Header.Get("Last-Modified")),
		Class:   resp.Header.Get("x-cos-storage-class"),
		Dir:     strings.HasSuffix(key, "/"),
	}, nil
}

func (c *cosClient) remove(bucket string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	c.logf("── COS 删除 %s：%d 项", bucket, len(keys))
	cl, err := c.bucketClient(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	const chunk = 1000
	for len(keys) > 0 {
		n := min(len(keys), chunk)
		objs := make([]cos.Object, 0, n)
		for _, k := range keys[:n] {
			objs = append(objs, cos.Object{Key: k})
		}
		res, _, err := cl.Object.DeleteMulti(context.Background(), &cos.ObjectDeleteMultiOptions{Objects: objs})
		if err != nil {
			c.logf("   ✗ 删除失败：%v", err)
			return err
		}
		if res != nil && len(res.Errors) > 0 {
			e := res.Errors[0]
			return fmt.Errorf("删除 %s 失败：%s %s", e.Key, e.Code, e.Message)
		}
		keys = keys[n:]
	}
	return nil
}

func (c *cosClient) copy(srcBucket, srcKey, dstBucket, dstKey string) error {
	dst, err := c.bucketClient(dstBucket)
	if err != nil {
		c.logf("   ✗ 复制 %s/%s：%v", srcBucket, srcKey, err)
		return err
	}
	host := c.serviceHost(c.bucketRegion(srcBucket))
	if host == "" {
		return fmt.Errorf("请填写区域（Region）")
	}
	source := srcBucket + "." + host + "/" + srcKey
	_, _, err = dst.Object.Copy(context.Background(), dstKey, source, nil)
	if err != nil {
		c.logf("   ✗ 复制 %s/%s → %s/%s：%v", srcBucket, srcKey, dstBucket, dstKey, err)
	}
	return err
}

func (c *cosClient) move(srcBucket, srcKey, dstBucket, dstKey string) error {
	if err := c.copy(srcBucket, srcKey, dstBucket, dstKey); err != nil {
		return err
	}
	return c.remove(srcBucket, []string{srcKey})
}

func (c *cosClient) transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	verb := "移动"
	if copyOp {
		verb = "复制"
	}
	c.logf("── COS 目录%s %s/%s → %s/%s", verb, bucket, oldPrefix, dstBucket, newPrefix)
	marker := ""
	moved := 0
	for {
		objs, _, next, hasNext, err := c.list(ctx, bucket, oldPrefix, "", marker, 1000)
		if err != nil {
			return moved, err
		}
		var done []string
		for _, o := range objs {
			dst := newPrefix + strings.TrimPrefix(o.Key, oldPrefix)
			if dst == o.Key && bucket == dstBucket {
				continue
			}
			if err := c.copy(bucket, o.Key, dstBucket, dst); err != nil {
				return moved, err
			}
			moved++
			done = append(done, o.Key)
		}
		if !copyOp && len(done) > 0 {
			if err := c.remove(bucket, done); err != nil {
				return moved, err
			}
		}
		if moved > 5000 {
			return moved, fmt.Errorf("目录对象超过 5000 个，已停止")
		}
		if !hasNext || next == "" || next == marker {
			break
		}
		marker = next
	}
	return moved, nil
}

func (c *cosClient) movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.transferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

func (c *cosClient) upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
	c.logf("── COS 上传 %s/%s（%d 字节）", bucket, key, f.Size)
	cl, err := c.bucketClient(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	opts := &cos.ObjectPutOptions{ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{}}
	if f.MIME != "" {
		opts.ContentType = f.MIME
	}
	if progress != nil {
		opts.Listener = cosProgress{fn: progress}
	}
	if f.Path != "" {
		_, err := cl.Object.PutFromFile(ctx, key, f.Path, opts)
		if err != nil {
			c.logf("   ✗ 上传失败：%v", err)
		}
		return err
	}
	r, err := f.Open()
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	data, err := io.ReadAll(r)
	r.Close()
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	opts.ContentLength = int64(len(data))
	_, err = cl.Object.Put(ctx, key, bytes.NewReader(data), opts)
	if err != nil {
		c.logf("   ✗ 上传失败：%v", err)
	}
	return err
}

func (c *cosClient) makeFolder(ctx context.Context, bucket, key string) error {
	c.logf("── COS 新建目录 %s/%s", bucket, key)
	cl, err := c.bucketClient(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}
	opts := &cos.ObjectPutOptions{ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{
		ContentType:   "application/x-directory",
		ContentLength: 0,
	}}
	_, err = cl.Object.Put(ctx, key, bytes.NewReader(nil), opts)
	if err != nil {
		c.logf("   ✗ %v", err)
	}
	return err
}

// privateURL is empty: COS has no CDN domain the app models, so links go
// through presign instead.
func (c *cosClient) privateURL(domain, key string, ttl time.Duration) string { return "" }

func (c *cosClient) presign(bucket, key string, ttl time.Duration) string {
	region := c.bucketRegion(bucket)
	host := c.serviceHost(region)
	u := presignCompat(host, region, c.acc.AK, c.acc.SK, bucket, key, ttl)
	c.logf("── COS 预签名 %s/%s（region=%s）", bucket, key, region)
	return u
}

// cosProgress reports an upload's progress to the app's upload list.
type cosProgress struct {
	fn func(fsize, uploaded int64)
}

func (p cosProgress) ProgressChangedCallback(e *cos.ProgressEvent) {
	if p.fn != nil && e != nil {
		p.fn(e.TotalBytes, e.ConsumedBytes)
	}
}

// buildCosObjects turns a COS listing into the app's row objects.
func buildCosObjects(prefix string, items []cos.Object, prefixPaths []string) ([]object, []string) {
	objs := make([]object, 0, len(items)+len(prefixPaths))
	seen := make(map[string]bool, len(items)+len(prefixPaths))
	for _, it := range items {
		if !inPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		objs = append(objs, object{
			Key:     it.Key,
			Size:    it.Size,
			Hash:    strings.Trim(it.ETag, "\""),
			Mime:    guessMime(it.Key),
			PutTime: parseS3Time(it.LastModified),
			Class:   it.StorageClass,
			Dir:     strings.HasSuffix(it.Key, "/"),
		})
	}
	prefixes := make([]string, 0, len(prefixPaths))
	for _, p := range prefixPaths {
		if !inPrefix(p, prefix) || seen[p] {
			continue
		}
		seen[p] = true
		prefixes = append(prefixes, p)
		objs = append(objs, object{Key: p, Dir: true})
	}
	return objs, prefixes
}

// parseS3Time converts an S3-style timestamp (RFC 3339 in listings, RFC
// 1123 in headers) to Qiniu's 100-nanosecond epoch, which the app formats.
func parseS3Time(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Unix() * 10_000_000
	}
	if t, err := time.Parse(http.TimeFormat, s); err == nil {
		return t.Unix() * 10_000_000
	}
	return 0
}
