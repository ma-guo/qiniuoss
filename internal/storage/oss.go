package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/nsgo-dev/nsgo/core"
)

// ossClient 驱动阿里 OSS：管理走官方 OSS SDK，
// 下载链接走 S3 兼容预签名器。
type ossClient struct {
	acc     Account
	dbg     DebugFn
	clients map[string]*oss.Client // endpoint host -> client
	regions map[string]string      // bucket -> region, learned from the list
}

func NewOssClient(a Account, dbg DebugFn) *ossClient {
	return &ossClient{
		acc:     a,
		dbg:     dbg,
		clients: map[string]*oss.Client{},
		regions: map[string]string{},
	}
}

func (c *ossClient) logf(format string, args ...any) {
	if c.dbg != nil {
		c.dbg(format, args...)
	}
}

// endpointFor 是某地域的 OSS 端点主机，例如
// oss-cn-hangzhou.aliyuncs.com，或账户自定义端点。自定义
// 端点不含点时（如 "oss-cn-hangzhou"）视为地域。
func (c *ossClient) endpointFor(region string) string {
	ep := StripScheme(c.acc.Endpoint)
	if ep != "" && strings.Contains(ep, ".") {
		return ep
	}
	region = NormalizeRegion(ProviderAliyun, ep)
	if region == "" {
		region = NormalizeRegion(ProviderAliyun, c.acc.Region)
	}
	if region == "" {
		return ""
	}
	return "oss-" + region + ".aliyuncs.com"
}

func (c *ossClient) bucketRegion(bucket string) string {
	if r := c.regions[bucket]; r != "" {
		return NormalizeRegion(ProviderAliyun, r)
	}
	if r := NormalizeRegion(ProviderAliyun, c.acc.Region); r != "" {
		return r
	}
	// 完整或裸端点（如 oss-cn-hangzhou.aliyuncs.com）也会
	// 得出地域。
	return NormalizeRegion(ProviderAliyun, c.acc.Endpoint)
}

func (c *ossClient) clientFor(region string) (*oss.Client, error) {
	host := c.endpointFor(region)
	if host == "" {
		return nil, fmt.Errorf("请填写区域（Region）")
	}
	if cl, ok := c.clients[host]; ok {
		return cl, nil
	}
	cl, err := oss.New("https://"+host, c.acc.AK, c.acc.SK)
	if err != nil {
		return nil, err
	}
	c.clients[host] = cl
	return cl, nil
}

func (c *ossClient) bucket(bucket string) (*oss.Bucket, error) {
	cl, err := c.clientFor(c.bucketRegion(bucket))
	if err != nil {
		return nil, err
	}
	return cl.Bucket(bucket)
}

// domains 列出 OSS 桶绑定的 CNAME（自定义/CDN 域名）。
func (c *ossClient) Domains(bucket string) ([]string, error) {
	cl, err := c.clientFor(c.bucketRegion(bucket))
	if err != nil {
		return nil, err
	}
	res, err := cl.ListBucketCname(bucket)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(res.Cname))
	for _, cn := range res.Cname {
		if u := NormalizeDomain(cn.Domain); u != "" {
			out = append(out, u)
		}
	}
	return out, nil
}

func (c *ossClient) Buckets() ([]string, error) {
	c.logf("── OSS 列出空间 region=%s endpoint=%s", c.acc.Region, c.endpointFor(c.acc.Region))
	cl, err := c.clientFor(c.acc.Region)
	if err != nil {
		c.logf("   ✗ %v", err)
		return nil, err
	}
	res, err := cl.ListBuckets()
	if err != nil {
		c.logf("   ✗ 列出空间失败：%v", err)
		return nil, err
	}
	names := make([]string, 0, len(res.Buckets))
	for _, b := range res.Buckets {
		names = append(names, b.Name)
		switch {
		case b.Region != "":
			c.regions[b.Name] = OSSRegionName(b.Region)
		case b.Location != "":
			c.regions[b.Name] = OSSRegionName(b.Location)
		}
	}
	c.logf("   ← %d 个空间：%v", len(names), names)
	return names, nil
}

// listRegions 返回服务上报的 OSS 地域（DescribeRegions，
// GET /?regions），归一化为裸 id 并排序。用于
// 填充账户对话框的地域下拉。
func (c *ossClient) ListRegions() ([]string, error) {
	c.logf("── OSS 获取区域列表")
	region := NormalizeRegion(ProviderAliyun, c.acc.Region)
	if region == "" {
		region = "cn-hangzhou"
	}
	cl, err := c.clientFor(region)
	if err != nil {
		c.logf("   ✗ %v", err)
		return nil, err
	}
	res, err := cl.DescribeRegions()
	if err != nil {
		c.logf("   ✗ 获取区域失败：%v", err)
		return nil, err
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(res.Regions))
	for _, r := range res.Regions {
		id := NormalizeRegion(ProviderAliyun, r.Region)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	c.logf("   ← %d 个区域：%v", len(out), out)
	return out, nil
}

func (c *ossClient) List(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]Object, []string, string, bool, error) {
	b, err := c.bucket(bucket)
	if err != nil {
		c.logf("   ✗ 列表 bucket=%s：%v", bucket, err)
		return nil, nil, "", false, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	opts := []oss.Option{oss.MaxKeys(limit)}
	if prefix != "" {
		opts = append(opts, oss.Prefix(prefix))
	}
	if delimiter != "" {
		opts = append(opts, oss.Delimiter(delimiter))
	}
	if marker != "" {
		opts = append(opts, oss.ContinuationToken(marker))
	}
	res, err := b.ListObjectsV2(opts...)
	if err != nil {
		c.logf("   ✗ 列表 bucket=%s prefix=%q marker=%q：%v", bucket, prefix, marker, err)
		return nil, nil, "", false, err
	}
	objs, prefixes := BuildOssObjects(prefix, res.Objects, res.CommonPrefixes)
	return objs, prefixes, res.NextContinuationToken, res.IsTruncated, nil
}

func (c *ossClient) Stat(bucket, key string) (Object, error) {
	c.logf("── OSS HEAD %s/%s", bucket, key)
	b, err := c.bucket(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return Object{}, err
	}
	h, err := b.GetObjectMeta(key)
	if err != nil {
		c.logf("   ✗ %v", err)
		return Object{}, err
	}
	size, _ := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	return Object{
		Key:     key,
		Size:    size,
		Hash:    strings.Trim(h.Get("ETag"), "\""),
		Mime:    h.Get("Content-Type"),
		PutTime: ParseS3Time(h.Get("Last-Modified")),
		Class:   h.Get("x-oss-storage-class"),
		Dir:     strings.HasSuffix(key, "/"),
	}, nil
}

func (c *ossClient) Remove(bucket string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	c.logf("── OSS 删除 %s：%d 项", bucket, len(keys))
	b, err := c.bucket(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	const chunk = 1000
	for len(keys) > 0 {
		n := min(len(keys), chunk)
		if _, err := b.DeleteObjects(keys[:n], oss.DeleteObjectsQuiet(true)); err != nil {
			c.logf("   ✗ 删除失败：%v", err)
			return err
		}
		keys = keys[n:]
	}
	return nil
}

func (c *ossClient) Copy(srcBucket, srcKey, dstBucket, dstKey string) error {
	dst, err := c.bucket(dstBucket)
	if err != nil {
		c.logf("   ✗ 复制 %s/%s：%v", srcBucket, srcKey, err)
		return err
	}
	_, err = dst.CopyObjectFrom(srcBucket, srcKey, dstKey)
	if err != nil {
		c.logf("   ✗ 复制 %s/%s → %s/%s：%v", srcBucket, srcKey, dstBucket, dstKey, err)
	}
	return err
}

func (c *ossClient) Move(srcBucket, srcKey, dstBucket, dstKey string) error {
	if err := c.Copy(srcBucket, srcKey, dstBucket, dstKey); err != nil {
		return err
	}
	return c.Remove(srcBucket, []string{srcKey})
}

func (c *ossClient) TransferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	verb := "移动"
	if copyOp {
		verb = "复制"
	}
	c.logf("── OSS 目录%s %s/%s → %s/%s", verb, bucket, oldPrefix, dstBucket, newPrefix)
	marker := ""
	moved := 0
	for {
		objs, _, next, hasNext, err := c.List(ctx, bucket, oldPrefix, "", marker, 1000)
		if err != nil {
			return moved, err
		}
		var done []string
		for _, o := range objs {
			dst := newPrefix + strings.TrimPrefix(o.Key, oldPrefix)
			if dst == o.Key && bucket == dstBucket {
				continue
			}
			if err := c.Copy(bucket, o.Key, dstBucket, dst); err != nil {
				return moved, err
			}
			moved++
			done = append(done, o.Key)
		}
		if !copyOp && len(done) > 0 {
			if err := c.Remove(bucket, done); err != nil {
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

func (c *ossClient) MovePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.TransferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

func (c *ossClient) Upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
	c.logf("── OSS 上传 %s/%s（%d 字节）", bucket, key, f.Size)
	b, err := c.bucket(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	var opts []oss.Option
	if f.MIME != "" {
		opts = append(opts, oss.ContentType(f.MIME))
	}
	if progress != nil {
		opts = append(opts, oss.Progress(ossProgress{fn: progress}))
	}
	if f.Path != "" {
		err := b.PutObjectFromFile(key, f.Path, opts...)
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
	err = b.PutObject(key, bytes.NewReader(data), opts...)
	if err != nil {
		c.logf("   ✗ 上传失败：%v", err)
	}
	return err
}

func (c *ossClient) MakeFolder(ctx context.Context, bucket, key string) error {
	c.logf("── OSS 新建目录 %s/%s", bucket, key)
	b, err := c.bucket(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}
	err = b.PutObject(key, bytes.NewReader(nil), oss.ContentLength(0))
	if err != nil {
		c.logf("   ✗ %v", err)
	}
	return err
}

// privateURL is empty: OSS has no CDN domain the app models, so links go
// 改走 presign。
func (c *ossClient) PrivateURL(domain, key string, ttl time.Duration) string { return "" }

func (c *ossClient) Presign(bucket, key string, ttl time.Duration) string {
	region := c.bucketRegion(bucket)
	if region == "" {
		return ""
	}
	// 链接使用 S3 兼容端点，而非 OSS 原生端点。
	u := PresignCompat("s3.oss-"+region+".aliyuncs.com", region, c.acc.AK, c.acc.SK, bucket, key, ttl)
	c.logf("── OSS 预签名 %s/%s（region=%s）", bucket, key, region)
	return u
}

// ossProgress 把上传进度报告给应用的上传列表。
type ossProgress struct {
	fn func(fsize, uploaded int64)
}

func (p ossProgress) ProgressChanged(e *oss.ProgressEvent) {
	if p.fn != nil && e != nil {
		p.fn(e.TotalBytes, e.ConsumedBytes)
	}
}

// ossRegionName 把 OSS 位置（oss-cn-hangzhou）归一化为地域
// （cn-hangzhou）。
func OSSRegionName(s string) string {
	return strings.TrimPrefix(strings.TrimSpace(s), "oss-")
}

// buildOssObjects 把 OSS 列表转成应用的行对象。
func BuildOssObjects(prefix string, items []oss.ObjectProperties, prefixPaths []string) ([]Object, []string) {
	objs := make([]Object, 0, len(items)+len(prefixPaths))
	seen := make(map[string]bool, len(items)+len(prefixPaths))
	for _, it := range items {
		if !InPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		var put int64
		if !it.LastModified.IsZero() {
			put = it.LastModified.Unix() * 10_000_000
		}
		objs = append(objs, Object{
			Key:     it.Key,
			Size:    it.Size,
			Hash:    strings.Trim(it.ETag, "\""),
			Mime:    GuessMime(it.Key),
			PutTime: put,
			Class:   it.StorageClass,
			Dir:     strings.HasSuffix(it.Key, "/"),
		})
	}
	prefixes := make([]string, 0, len(prefixPaths))
	for _, p := range prefixPaths {
		if !InPrefix(p, prefix) || seen[p] {
			continue
		}
		seen[p] = true
		prefixes = append(prefixes, p)
		objs = append(objs, Object{Key: p, Dir: true})
	}
	return objs, prefixes
}

// OSSEndpointFor 返回账户与地域对应的 OSS 端点；
// 供应用测试使用。
func OSSEndpointFor(a Account, region string) string {
	return NewOssClient(a, nil).endpointFor(region)
}

// OSSBucketRegion 返回客户端为某桶采用的地域。
func OSSBucketRegion(a Account, bucket string) string {
	return NewOssClient(a, nil).bucketRegion(bucket)
}

// ImageURL 用原生端点的签名生成带 x-oss-process 处理链的链接（私有桶也有效）。
func (c *ossClient) ImageURL(bucket, domain, key, rule string, ttl time.Duration) string {
	b, err := c.bucket(bucket)
	if err != nil {
		return ""
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	u, err := b.SignURL(key, oss.HTTPGet, int64(ttl/time.Second), oss.Process(rule))
	if err != nil {
		return ""
	}
	return u
}
