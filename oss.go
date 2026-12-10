package main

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

// ossClient drives Alibaba OSS: management through the official OSS SDK,
// download links through the S3-compatible presigner.
type ossClient struct {
	acc     account
	dbg     debugFn
	clients map[string]*oss.Client // endpoint host -> client
	regions map[string]string      // bucket -> region, learned from the list
}

func newOssClient(a account, dbg debugFn) *ossClient {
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

// endpointFor is the OSS endpoint host of a region, e.g.
// oss-cn-hangzhou.aliyuncs.com, or the account's custom endpoint. A custom
// endpoint with no dot (e.g. "oss-cn-hangzhou") is treated as a region.
func (c *ossClient) endpointFor(region string) string {
	ep := stripScheme(c.acc.Endpoint)
	if ep != "" && strings.Contains(ep, ".") {
		return ep
	}
	region = normalizeRegion(providerAliyun, ep)
	if region == "" {
		region = normalizeRegion(providerAliyun, c.acc.Region)
	}
	if region == "" {
		return ""
	}
	return "oss-" + region + ".aliyuncs.com"
}

func (c *ossClient) bucketRegion(bucket string) string {
	if r := c.regions[bucket]; r != "" {
		return normalizeRegion(providerAliyun, r)
	}
	if r := normalizeRegion(providerAliyun, c.acc.Region); r != "" {
		return r
	}
	// A full or bare endpoint (e.g. oss-cn-hangzhou.aliyuncs.com) also
	// yields a region.
	return normalizeRegion(providerAliyun, c.acc.Endpoint)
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

func (c *ossClient) buckets() ([]string, error) {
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
			c.regions[b.Name] = ossRegionName(b.Region)
		case b.Location != "":
			c.regions[b.Name] = ossRegionName(b.Location)
		}
	}
	c.logf("   ← %d 个空间：%v", len(names), names)
	return names, nil
}

// listRegions returns the OSS regions the service reports (DescribeRegions,
// GET /?regions), normalized to their bare ids and sorted. It is used to
// populate the account dialog's region dropdown.
func (c *ossClient) listRegions() ([]string, error) {
	c.logf("── OSS 获取区域列表")
	region := normalizeRegion(providerAliyun, c.acc.Region)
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
		id := normalizeRegion(providerAliyun, r.Region)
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

func (c *ossClient) list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error) {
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
	objs, prefixes := buildOssObjects(prefix, res.Objects, res.CommonPrefixes)
	return objs, prefixes, res.NextContinuationToken, res.IsTruncated, nil
}

func (c *ossClient) stat(bucket, key string) (object, error) {
	c.logf("── OSS HEAD %s/%s", bucket, key)
	b, err := c.bucket(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return object{}, err
	}
	h, err := b.GetObjectMeta(key)
	if err != nil {
		c.logf("   ✗ %v", err)
		return object{}, err
	}
	size, _ := strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	return object{
		Key:     key,
		Size:    size,
		Hash:    strings.Trim(h.Get("ETag"), "\""),
		Mime:    h.Get("Content-Type"),
		PutTime: parseS3Time(h.Get("Last-Modified")),
		Class:   h.Get("x-oss-storage-class"),
		Dir:     strings.HasSuffix(key, "/"),
	}, nil
}

func (c *ossClient) remove(bucket string, keys []string) error {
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

func (c *ossClient) copy(srcBucket, srcKey, dstBucket, dstKey string) error {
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

func (c *ossClient) move(srcBucket, srcKey, dstBucket, dstKey string) error {
	if err := c.copy(srcBucket, srcKey, dstBucket, dstKey); err != nil {
		return err
	}
	return c.remove(srcBucket, []string{srcKey})
}

func (c *ossClient) transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	verb := "移动"
	if copyOp {
		verb = "复制"
	}
	c.logf("── OSS 目录%s %s/%s → %s/%s", verb, bucket, oldPrefix, dstBucket, newPrefix)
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

func (c *ossClient) movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.transferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

func (c *ossClient) upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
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

func (c *ossClient) makeFolder(ctx context.Context, bucket, key string) error {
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
// through presign instead.
func (c *ossClient) privateURL(domain, key string, ttl time.Duration) string { return "" }

func (c *ossClient) presign(bucket, key string, ttl time.Duration) string {
	region := c.bucketRegion(bucket)
	if region == "" {
		return ""
	}
	// Links use the S3-compatible endpoint, not the OSS native one.
	u := presignCompat("s3.oss-"+region+".aliyuncs.com", region, c.acc.AK, c.acc.SK, bucket, key, ttl)
	c.logf("── OSS 预签名 %s/%s（region=%s）", bucket, key, region)
	return u
}

// ossProgress reports an upload's progress to the app's upload list.
type ossProgress struct {
	fn func(fsize, uploaded int64)
}

func (p ossProgress) ProgressChanged(e *oss.ProgressEvent) {
	if p.fn != nil && e != nil {
		p.fn(e.TotalBytes, e.ConsumedBytes)
	}
}

// ossRegionName normalizes an OSS location (oss-cn-hangzhou) to its region
// (cn-hangzhou).
func ossRegionName(s string) string {
	return strings.TrimPrefix(strings.TrimSpace(s), "oss-")
}

// buildOssObjects turns an OSS listing into the app's row objects.
func buildOssObjects(prefix string, items []oss.ObjectProperties, prefixPaths []string) ([]object, []string) {
	objs := make([]object, 0, len(items)+len(prefixPaths))
	seen := make(map[string]bool, len(items)+len(prefixPaths))
	for _, it := range items {
		if !inPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		var put int64
		if !it.LastModified.IsZero() {
			put = it.LastModified.Unix() * 10_000_000
		}
		objs = append(objs, object{
			Key:     it.Key,
			Size:    it.Size,
			Hash:    strings.Trim(it.ETag, "\""),
			Mime:    guessMime(it.Key),
			PutTime: put,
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
