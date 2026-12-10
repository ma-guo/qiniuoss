package storage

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

// cosClient 驱动腾讯 COS：管理走官方 COS SDK，
// 下载链接走 S3 兼容预签名器。
type cosClient struct {
	acc     Account
	dbg     DebugFn
	http    *http.Client
	regions map[string]string // bucket -> region, 从列表中学到
	appid   string            // 腾讯云 APPID，从桶名中学到
}

func NewCosClient(a Account, dbg DebugFn) *cosClient {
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

// serviceHost 是某地域的 COS 服务主机，例如
// cos.ap-guangzhou.myqcloud.com，或账户自定义端点。自定义
// 端点不含点时（如 "ap-guangzhou"）视为地域。
func (c *cosClient) serviceHost(region string) string {
	ep := StripScheme(c.acc.Endpoint)
	if ep != "" && strings.Contains(ep, ".") {
		return ep
	}
	region = NormalizeRegion(ProviderTencent, ep)
	if region == "" {
		region = NormalizeRegion(ProviderTencent, c.acc.Region)
	}
	if region == "" {
		return ""
	}
	return "cos." + region + ".myqcloud.com"
}

func (c *cosClient) bucketRegion(bucket string) string {
	if r := c.regions[bucket]; r != "" {
		return NormalizeRegion(ProviderTencent, r)
	}
	if r := NormalizeRegion(ProviderTencent, c.acc.Region); r != "" {
		return r
	}
	return NormalizeRegion(ProviderTencent, c.acc.Endpoint)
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

// domains 列出 COS 桶绑定的 CDN/自定义域名。
func (c *cosClient) Domains(bucket string) ([]string, error) {
	cl, err := c.bucketClient(bucket)
	if err != nil {
		return nil, err
	}
	res, _, err := cl.Bucket.GetDomain(context.Background())
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(res.Rules))
	for _, r := range res.Rules {
		if u := NormalizeDomain(r.Name); u != "" {
			out = append(out, u)
		}
	}
	return out, nil
}

func (c *cosClient) Buckets() ([]string, error) {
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
		if c.appid == "" {
			c.appid = cosAppID(b.Name)
		}
	}
	c.logf("   ← %d 个空间：%v", len(names), names)
	return names, nil
}

func (c *cosClient) List(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]Object, []string, string, bool, error) {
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
	objs, prefixes := BuildCosObjects(prefix, res.Contents, res.CommonPrefixes)
	next := res.NextMarker
	if next == "" && res.IsTruncated && len(res.Contents) > 0 {
		next = res.Contents[len(res.Contents)-1].Key
	}
	return objs, prefixes, next, res.IsTruncated, nil
}

func (c *cosClient) Stat(bucket, key string) (Object, error) {
	c.logf("── COS HEAD %s/%s", bucket, key)
	cl, err := c.bucketClient(bucket)
	if err != nil {
		c.logf("   ✗ %v", err)
		return Object{}, err
	}
	resp, err := cl.Object.Head(context.Background(), key, nil)
	if err != nil {
		c.logf("   ✗ %v", err)
		return Object{}, err
	}
	size, _ := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	return Object{
		Key:     key,
		Size:    size,
		Hash:    strings.Trim(resp.Header.Get("ETag"), "\""),
		Mime:    resp.Header.Get("Content-Type"),
		PutTime: ParseS3Time(resp.Header.Get("Last-Modified")),
		Class:   resp.Header.Get("x-cos-storage-class"),
		Dir:     strings.HasSuffix(key, "/"),
	}, nil
}

func (c *cosClient) Remove(bucket string, keys []string) error {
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

func (c *cosClient) Copy(srcBucket, srcKey, dstBucket, dstKey string) error {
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

func (c *cosClient) Move(srcBucket, srcKey, dstBucket, dstKey string) error {
	if err := c.Copy(srcBucket, srcKey, dstBucket, dstKey); err != nil {
		return err
	}
	return c.Remove(srcBucket, []string{srcKey})
}

func (c *cosClient) TransferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	verb := "移动"
	if copyOp {
		verb = "复制"
	}
	c.logf("── COS 目录%s %s/%s → %s/%s", verb, bucket, oldPrefix, dstBucket, newPrefix)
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

func (c *cosClient) MovePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.TransferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

func (c *cosClient) Upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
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
	// 较大的本地文件走分片上传；单次 PUT 会触及
	// 对象大小上限且无法续传。
	if f.Path != "" && f.Size >= MultipartUploadThreshold {
		c.logf("   → 分片上传（阈值 %d）", MultipartUploadThreshold)
		mu := &cos.MultiUploadOptions{
			PartSize:       10,
			ThreadPoolSize: 5,
			OptIni: &cos.InitiateMultipartUploadOptions{
				ObjectPutHeaderOptions: &cos.ObjectPutHeaderOptions{ContentType: f.MIME},
			},
		}
		if progress != nil {
			mu.OptIni.Listener = cosProgress{fn: progress}
		}
		if _, _, err := cl.Object.Upload(ctx, key, f.Path, mu); err != nil {
			c.logf("   ✗ 分片上传失败：%v", err)
			return err
		}
		return nil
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

func (c *cosClient) MakeFolder(ctx context.Context, bucket, key string) error {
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

// privateURL 为空：应用未建模 COS 的 CDN 域名，链接
// 改走 presign。
func (c *cosClient) PrivateURL(domain, key string, ttl time.Duration) string { return "" }

func (c *cosClient) Presign(bucket, key string, ttl time.Duration) string {
	region := c.bucketRegion(bucket)
	host := c.serviceHost(region)
	u := PresignCompat(host, region, c.acc.AK, c.acc.SK, bucket, key, ttl)
	c.logf("── COS 预签名 %s/%s（region=%s）", bucket, key, region)
	return u
}

// cosProgress 把上传进度报告给应用的上传列表。
type cosProgress struct {
	fn func(fsize, uploaded int64)
}

func (p cosProgress) ProgressChangedCallback(e *cos.ProgressEvent) {
	if p.fn != nil && e != nil {
		p.fn(e.TotalBytes, e.ConsumedBytes)
	}
}

// buildCosObjects 把 COS 列表转成应用的行对象。
func BuildCosObjects(prefix string, items []cos.Object, prefixPaths []string) ([]Object, []string) {
	objs := make([]Object, 0, len(items)+len(prefixPaths))
	seen := make(map[string]bool, len(items)+len(prefixPaths))
	for _, it := range items {
		if !InPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		objs = append(objs, Object{
			Key:     it.Key,
			Size:    it.Size,
			Hash:    strings.Trim(it.ETag, "\""),
			Mime:    GuessMime(it.Key),
			PutTime: ParseS3Time(it.LastModified),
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

// parseS3Time 把 S3 风格时间戳（列表用 RFC 3339，头用 RFC
// 1123）转为七牛的 100 纳秒纪元，供应用格式化。
func ParseS3Time(s string) int64 {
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

// COSHostFor 返回账户与地域对应的 COS 服务主机；
// 供应用测试使用。
func COSHostFor(a Account, region string) string {
	return NewCosClient(a, nil).serviceHost(region)
}

// ImageURL 生成带图片处理链的链接。COS 图像处理需签名，暂支持：已绑定域名
// （域名直连 + 处理查询）；无域名时退回原生端点（公开桶可用，私有桶会 403）。
func (c *cosClient) ImageURL(bucket, domain, key, rule string, ttl time.Duration) string {
	if key == "" {
		return ""
	}
	if domain = NormalizeDomain(domain); domain != "" {
		return domain + "/" + key + "?" + rule
	}
	host := c.serviceHost(c.bucketRegion(bucket))
	if host == "" {
		return ""
	}
	return "https://" + bucket + "." + host + "/" + key + "?" + rule
}
