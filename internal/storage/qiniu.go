package storage

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/qiniu/go-sdk/v7/auth"
	qstorage "github.com/qiniu/go-sdk/v7/storage"
)

// qiniuClient 封装七牛 SDK，供文件管理器
// 使用。
type qiniuClient struct {
	acc     Account
	dbg     DebugFn
	mac     *auth.Credentials
	cfg     *qstorage.Config
	bm      *qstorage.BucketManager
	up      *qstorage.FormUploader
	s3cache map[string]S3Endpoint
}

func NewQiniuClient(a Account, dbg DebugFn) *qiniuClient {
	mac := auth.New(a.AK, a.SK)
	cfg := qstorage.NewConfig()
	cfg.UseHTTPS = true
	return &qiniuClient{
		acc:     a,
		dbg:     dbg,
		mac:     mac,
		cfg:     cfg,
		bm:      qstorage.NewBucketManager(mac, cfg),
		up:      qstorage.NewFormUploader(cfg),
		s3cache: map[string]S3Endpoint{},
	}
}

func (c *qiniuClient) logf(format string, args ...any) {
	if c.dbg != nil {
		c.dbg(format, args...)
	}
}

func (c *qiniuClient) Buckets() ([]string, error) {
	c.logf("── 七牛 列出空间")
	names, err := c.bm.Buckets(false)
	if err != nil {
		c.logf("   ✗ 列出空间失败：%v", err)
	}
	return names, err
}

func (c *qiniuClient) Domains(bucket string) ([]string, error) {
	info, err := c.bm.ListBucketDomains(bucket)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(info))
	for _, d := range info {
		if u := NormalizeDomain(d.Domain); u != "" {
			out = append(out, u)
		}
	}
	return out, nil
}

func (c *qiniuClient) List(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]Object, []string, string, bool, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	ret, hasNext, err := c.bm.ListFilesWithContext(ctx, bucket,
		qstorage.ListInputOptionsPrefix(prefix),
		qstorage.ListInputOptionsDelimiter(delimiter),
		qstorage.ListInputOptionsMarker(marker),
		qstorage.ListInputOptionsLimit(limit))
	if err != nil {
		c.logf("   ✗ 列表失败 bucket=%s prefix=%q marker=%q：%v", bucket, prefix, marker, err)
		return nil, nil, "", false, err
	}
	items, prefixes, next := ret.Items, ret.CommonPrefixes, ret.Marker
	objects := BuildObjects(prefix, items, prefixes)
	return objects, prefixes, next, hasNext, nil
}

// inPrefix 报告 key 是否为目录前缀的真实子项：
// 在其下且不是前缀本身（它自身的占位对象）。
func InPrefix(key, prefix string) bool {
	if key == "" || key == prefix {
		return false
	}
	return prefix == "" || strings.HasPrefix(key, prefix)
}

// buildObjects 把一次列表转成该目录的行对象，
// 去掉前缀自身的占位与前缀之外的项，使
// 列表绝不显示目录自身或同级项。
func BuildObjects(prefix string, items []qstorage.ListItem, prefixes []string) []Object {
	objects := make([]Object, 0, len(items)+len(prefixes))
	seen := make(map[string]bool, len(items)+len(prefixes))
	for _, it := range items {
		if !InPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		objects = append(objects, Object{
			Key:     it.Key,
			Size:    it.Fsize,
			Hash:    it.Hash,
			Mime:    it.MimeType,
			PutTime: it.PutTime,
			Class:   strconv.Itoa(it.Type),
			EndUser: it.EndUser,
			Dir:     strings.HasSuffix(it.Key, "/"),
		})
	}
	for _, p := range prefixes {
		if !InPrefix(p, prefix) || seen[p] {
			continue
		}
		seen[p] = true
		objects = append(objects, Object{Key: p, Dir: true})
	}
	return objects
}

func (c *qiniuClient) Stat(bucket, key string) (Object, error) {
	c.logf("── 七牛 HEAD %s/%s", bucket, key)
	fi, err := c.bm.Stat(bucket, key)
	if err != nil {
		c.logf("   ✗ %v", err)
		return Object{}, err
	}
	return Object{Key: key, Size: fi.Fsize, Hash: fi.Hash, Mime: fi.MimeType, PutTime: fi.PutTime, Class: strconv.Itoa(fi.Type), Dir: strings.HasSuffix(key, "/")}, nil
}

func (c *qiniuClient) Remove(bucket string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	c.logf("── 七牛 删除 %s：%d 项", bucket, len(keys))
	ops := make([]string, 0, len(keys))
	for _, key := range keys {
		ops = append(ops, qstorage.URIDelete(bucket, key))
	}
	return c.runBatch(ops)
}

func (c *qiniuClient) Move(srcBucket, srcKey, dstBucket, dstKey string) error {
	c.logf("── 七牛 移动 %s/%s → %s/%s", srcBucket, srcKey, dstBucket, dstKey)
	return c.runBatch([]string{qstorage.URIMove(srcBucket, srcKey, dstBucket, dstKey, true)})
}

func (c *qiniuClient) Copy(srcBucket, srcKey, dstBucket, dstKey string) error {
	c.logf("── 七牛 复制 %s/%s → %s/%s", srcBucket, srcKey, dstBucket, dstKey)
	return c.runBatch([]string{qstorage.URICopy(srcBucket, srcKey, dstBucket, dstKey, true)})
}

func (c *qiniuClient) copyMoveMany(copyOp bool, srcBucket, dstBucket string, keys []string, newKey func(string) string) error {
	ops := make([]string, 0, len(keys))
	for _, key := range keys {
		dst := newKey(key)
		if copyOp {
			ops = append(ops, qstorage.URICopy(srcBucket, key, dstBucket, dst, true))
		} else {
			ops = append(ops, qstorage.URIMove(srcBucket, key, dstBucket, dst, true))
		}
	}
	return c.runBatch(ops)
}

func (c *qiniuClient) runBatch(ops []string) error {
	if len(ops) == 0 {
		return nil
	}
	const chunk = 1000
	for len(ops) > 0 {
		n := len(ops)
		if n > chunk {
			n = chunk
		}
		rets, err := c.bm.Batch(ops[:n])
		if err != nil {
			c.logf("   ✗ 批量操作失败：%v", err)
			return err
		}
		for i, ret := range rets {
			if ret.Code != 200 {
				msg := fmt.Sprintf("操作 %d 失败，状态码 %d", i+1, ret.Code)
				if ret.Data.Error != "" {
					msg += "：" + ret.Data.Error
				}
				err := fmt.Errorf("%s", msg)
				c.logf("   ✗ 批量操作失败：%v", err)
				return err
			}
		}
		ops = ops[n:]
	}
	return nil
}

// transferPrefix 把 bucket 中 oldPrefix 下的全部对象复制或移动到
// dstBucket 的 newPrefix。
func (c *qiniuClient) TransferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	verb := "移动"
	if copyOp {
		verb = "复制"
	}
	c.logf("── 七牛 目录%s %s/%s → %s/%s", verb, bucket, oldPrefix, dstBucket, newPrefix)
	marker := ""
	moved := 0
	for {
		objects, _, next, hasNext, err := c.List(ctx, bucket, oldPrefix, "", marker, 1000)
		if err != nil {
			return moved, err
		}
		ops := make([]string, 0, len(objects))
		for _, o := range objects {
			dst := newPrefix + strings.TrimPrefix(o.Key, oldPrefix)
			if dst == o.Key && bucket == dstBucket {
				continue
			}
			if copyOp {
				ops = append(ops, qstorage.URICopy(bucket, o.Key, dstBucket, dst, true))
			} else {
				ops = append(ops, qstorage.URIMove(bucket, o.Key, dstBucket, dst, true))
			}
		}
		if err := c.runBatch(ops); err != nil {
			return moved, err
		}
		moved += len(ops)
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

func (c *qiniuClient) MovePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.TransferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

// upload 把 f 上传到 bucket/key。progress 是 SDK 的 OnProgress：
// 先收到总文件大小，再收到已上传字节数。
func (c *qiniuClient) Upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
	c.logf("── 七牛 上传 %s/%s（%d 字节）", bucket, key, f.Size)
	policy := qstorage.PutPolicy{Scope: bucket + ":" + key, Expires: 3600}
	token := policy.UploadToken(c.mac)
	// 较大的本地文件走可恢复（分片）上传器，
	// 这也让重试能续传而非从头开始。
	if f.Path != "" && f.Size >= ResumeUploadThreshold {
		c.logf("   → 分片上传（阈值 %d）", ResumeUploadThreshold)
		ru := qstorage.NewResumeUploader(c.cfg)
		extra := &qstorage.RputExtra{MimeType: f.MIME, TryTimes: 3}
		if progress != nil {
			progress(f.Size, 0)
		}
		var ret qstorage.PutRet
		if err := ru.PutFile(ctx, &ret, token, key, f.Path, extra); err != nil {
			c.logf("   ✗ 分片上传失败：%v", err)
			return err
		}
		if progress != nil {
			progress(f.Size, f.Size)
		}
		return nil
	}
	extra := &qstorage.PutExtra{MimeType: f.MIME, OnProgress: progress, TryTimes: 3}
	var ret qstorage.PutRet
	var err error
	if f.Path != "" {
		err = c.up.PutFile(ctx, &ret, token, key, f.Path, extra)
	} else {
		r, e := f.Open()
		if e != nil {
			return e
		}
		defer r.Close()
		err = c.up.Put(ctx, &ret, token, key, r, f.Size, extra)
	}
	if err != nil {
		c.logf("   ✗ 上传失败：%v", err)
	}
	return err
}

func (c *qiniuClient) MakeFolder(ctx context.Context, bucket, key string) error {
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}
	c.logf("── 七牛 新建目录 %s/%s", bucket, key)
	policy := qstorage.PutPolicy{Scope: bucket + ":" + key, Expires: 3600}
	token := policy.UploadToken(c.mac)
	var ret qstorage.PutRet
	extra := &qstorage.PutExtra{MimeType: "application/qiniu-object-manager"}
	err := c.up.Put(ctx, &ret, token, key, bytes.NewReader(nil), 0, extra)
	if err != nil {
		c.logf("   ✗ %v", err)
	}
	return err
}

func (c *qiniuClient) PrivateURL(domain, key string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = time.Hour
	}
	deadline := time.Now().Add(ttl).Unix()
	return qstorage.MakePrivateURLv2(c.mac, NormalizeDomain(domain), key, deadline)
}

// s3EndpointFor 返回桶的 S3 兼容端点，取自
// 账户覆盖值，或从七牛发现一次后缓存。
func (c *qiniuClient) s3EndpointFor(bucket string) (S3Endpoint, bool) {
	if c.acc.S3Endpoint != "" {
		ep := S3Endpoint{Host: c.acc.S3Endpoint, Region: c.acc.S3Region}
		if ep.Region == "" {
			ep.Region = RegionFromS3Host(ep.Host)
		}
		return ep, true
	}
	if ep, ok := c.s3cache[bucket]; ok {
		return ep, true
	}
	ep, err := DiscoverS3(context.Background(), c.acc.AK, c.acc.SK, bucket)
	if err != nil {
		return S3Endpoint{}, false
	}
	c.s3cache[bucket] = ep
	return ep, true
}

// 账户有可用凭证时，presign 返回预签名的 S3 GET URL，
// 否则为 ""。
func (c *qiniuClient) Presign(bucket, key string, ttl time.Duration) string {
	if bucket == "" || key == "" || strings.HasSuffix(key, "/") {
		return ""
	}
	// 未配置 S3 密钥时回退到账户的 AccessKey / SecretKey。
	// （同上一行）
	ak, sk := c.acc.S3AccessKey, c.acc.S3SecretKey
	if ak == "" || sk == "" {
		ak, sk = c.acc.AK, c.acc.SK
	}
	if ak == "" || sk == "" {
		return ""
	}
	ep, ok := c.s3EndpointFor(bucket)
	if !ok || ep.Host == "" || ep.Region == "" {
		return ""
	}
	return PresignGET(ep, ak, sk, bucket, key, ttl)
}

// ImageURL 生成带处理链的链接：把处理规则作为原始查询串，放在 e/token 之前
// （七牛要求处理段在前、凭证在后）。
func (c *qiniuClient) ImageURL(bucket, domain, key, rule string, ttl time.Duration) string {
	domain = NormalizeDomain(domain)
	if domain == "" || key == "" {
		return ""
	}
	if ttl <= 0 {
		ttl = time.Hour
	}
	return qstorage.MakePrivateURLv2WithQueryString(c.mac, domain, key, rule, time.Now().Add(ttl).Unix())
}
