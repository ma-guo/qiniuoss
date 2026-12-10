package main

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/qiniu/go-sdk/v7/auth"
	"github.com/qiniu/go-sdk/v7/storage"
)

// qiniuClient wraps the Qiniu SDK for the operations the file manager
// uses.
type qiniuClient struct {
	acc     account
	dbg     debugFn
	mac     *auth.Credentials
	cfg     *storage.Config
	bm      *storage.BucketManager
	up      *storage.FormUploader
	s3cache map[string]s3Endpoint
}

func newQiniuClient(a account, dbg debugFn) *qiniuClient {
	mac := auth.New(a.AK, a.SK)
	cfg := storage.NewConfig()
	cfg.UseHTTPS = true
	return &qiniuClient{
		acc:     a,
		dbg:     dbg,
		mac:     mac,
		cfg:     cfg,
		bm:      storage.NewBucketManager(mac, cfg),
		up:      storage.NewFormUploader(cfg),
		s3cache: map[string]s3Endpoint{},
	}
}

func (c *qiniuClient) logf(format string, args ...any) {
	if c.dbg != nil {
		c.dbg(format, args...)
	}
}

func (c *qiniuClient) buckets() ([]string, error) {
	c.logf("── 七牛 列出空间")
	names, err := c.bm.Buckets(false)
	if err != nil {
		c.logf("   ✗ 列出空间失败：%v", err)
	}
	return names, err
}

func (c *qiniuClient) domains(bucket string) ([]string, error) {
	info, err := c.bm.ListBucketDomains(bucket)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(info))
	for _, d := range info {
		if u := normalizeDomain(d.Domain); u != "" {
			out = append(out, u)
		}
	}
	return out, nil
}

func (c *qiniuClient) list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	ret, hasNext, err := c.bm.ListFilesWithContext(ctx, bucket,
		storage.ListInputOptionsPrefix(prefix),
		storage.ListInputOptionsDelimiter(delimiter),
		storage.ListInputOptionsMarker(marker),
		storage.ListInputOptionsLimit(limit))
	if err != nil {
		c.logf("   ✗ 列表失败 bucket=%s prefix=%q marker=%q：%v", bucket, prefix, marker, err)
		return nil, nil, "", false, err
	}
	items, prefixes, next := ret.Items, ret.CommonPrefixes, ret.Marker
	objects := buildObjects(prefix, items, prefixes)
	return objects, prefixes, next, hasNext, nil
}

// inPrefix reports whether key is a real child of the directory prefix:
// under it and not the prefix itself (its own marker object).
func inPrefix(key, prefix string) bool {
	if key == "" || key == prefix {
		return false
	}
	return prefix == "" || strings.HasPrefix(key, prefix)
}

// buildObjects turns a listing into the row objects for a directory,
// dropping the prefix's own marker and anything outside the prefix, so a
// listing never shows the directory itself or a sibling.
func buildObjects(prefix string, items []storage.ListItem, prefixes []string) []object {
	objects := make([]object, 0, len(items)+len(prefixes))
	seen := make(map[string]bool, len(items)+len(prefixes))
	for _, it := range items {
		if !inPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		objects = append(objects, object{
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
		if !inPrefix(p, prefix) || seen[p] {
			continue
		}
		seen[p] = true
		objects = append(objects, object{Key: p, Dir: true})
	}
	return objects
}

func (c *qiniuClient) stat(bucket, key string) (object, error) {
	c.logf("── 七牛 HEAD %s/%s", bucket, key)
	fi, err := c.bm.Stat(bucket, key)
	if err != nil {
		c.logf("   ✗ %v", err)
		return object{}, err
	}
	return object{Key: key, Size: fi.Fsize, Hash: fi.Hash, Mime: fi.MimeType, PutTime: fi.PutTime, Class: strconv.Itoa(fi.Type), Dir: strings.HasSuffix(key, "/")}, nil
}

func (c *qiniuClient) remove(bucket string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	c.logf("── 七牛 删除 %s：%d 项", bucket, len(keys))
	ops := make([]string, 0, len(keys))
	for _, key := range keys {
		ops = append(ops, storage.URIDelete(bucket, key))
	}
	return c.runBatch(ops)
}

func (c *qiniuClient) move(srcBucket, srcKey, dstBucket, dstKey string) error {
	c.logf("── 七牛 移动 %s/%s → %s/%s", srcBucket, srcKey, dstBucket, dstKey)
	return c.runBatch([]string{storage.URIMove(srcBucket, srcKey, dstBucket, dstKey, true)})
}

func (c *qiniuClient) copy(srcBucket, srcKey, dstBucket, dstKey string) error {
	c.logf("── 七牛 复制 %s/%s → %s/%s", srcBucket, srcKey, dstBucket, dstKey)
	return c.runBatch([]string{storage.URICopy(srcBucket, srcKey, dstBucket, dstKey, true)})
}

func (c *qiniuClient) copyMoveMany(copyOp bool, srcBucket, dstBucket string, keys []string, newKey func(string) string) error {
	ops := make([]string, 0, len(keys))
	for _, key := range keys {
		dst := newKey(key)
		if copyOp {
			ops = append(ops, storage.URICopy(srcBucket, key, dstBucket, dst, true))
		} else {
			ops = append(ops, storage.URIMove(srcBucket, key, dstBucket, dst, true))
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

// transferPrefix copies or moves every object under oldPrefix in bucket to
// newPrefix in dstBucket.
func (c *qiniuClient) transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	verb := "移动"
	if copyOp {
		verb = "复制"
	}
	c.logf("── 七牛 目录%s %s/%s → %s/%s", verb, bucket, oldPrefix, dstBucket, newPrefix)
	marker := ""
	moved := 0
	for {
		objects, _, next, hasNext, err := c.list(ctx, bucket, oldPrefix, "", marker, 1000)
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
				ops = append(ops, storage.URICopy(bucket, o.Key, dstBucket, dst, true))
			} else {
				ops = append(ops, storage.URIMove(bucket, o.Key, dstBucket, dst, true))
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

func (c *qiniuClient) movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.transferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

// upload puts f at bucket/key. progress is the SDK's OnProgress: it
// receives the total file size first, then the bytes uploaded so far.
func (c *qiniuClient) upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
	c.logf("── 七牛 上传 %s/%s（%d 字节）", bucket, key, f.Size)
	policy := storage.PutPolicy{Scope: bucket + ":" + key, Expires: 3600}
	token := policy.UploadToken(c.mac)
	extra := &storage.PutExtra{MimeType: f.MIME, OnProgress: progress, TryTimes: 3}
	var ret storage.PutRet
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

func (c *qiniuClient) makeFolder(ctx context.Context, bucket, key string) error {
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}
	c.logf("── 七牛 新建目录 %s/%s", bucket, key)
	policy := storage.PutPolicy{Scope: bucket + ":" + key, Expires: 3600}
	token := policy.UploadToken(c.mac)
	var ret storage.PutRet
	extra := &storage.PutExtra{MimeType: "application/qiniu-object-manager"}
	err := c.up.Put(ctx, &ret, token, key, bytes.NewReader(nil), 0, extra)
	if err != nil {
		c.logf("   ✗ %v", err)
	}
	return err
}

func (c *qiniuClient) privateURL(domain, key string, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = time.Hour
	}
	deadline := time.Now().Add(ttl).Unix()
	return storage.MakePrivateURLv2(c.mac, normalizeDomain(domain), key, deadline)
}

// s3EndpointFor returns the S3-compatible endpoint of a bucket, from the
// account's override or discovered from Qiniu once and cached.
func (c *qiniuClient) s3EndpointFor(bucket string) (s3Endpoint, bool) {
	if c.acc.S3Endpoint != "" {
		ep := s3Endpoint{Host: c.acc.S3Endpoint, Region: c.acc.S3Region}
		if ep.Region == "" {
			ep.Region = regionFromS3Host(ep.Host)
		}
		return ep, true
	}
	if ep, ok := c.s3cache[bucket]; ok {
		return ep, true
	}
	ep, err := discoverS3(context.Background(), c.acc.AK, c.acc.SK, bucket)
	if err != nil {
		return s3Endpoint{}, false
	}
	c.s3cache[bucket] = ep
	return ep, true
}

// presign returns a presigned S3 GET URL when the account has usable
// credentials, else "".
func (c *qiniuClient) presign(bucket, key string, ttl time.Duration) string {
	if bucket == "" || key == "" || strings.HasSuffix(key, "/") {
		return ""
	}
	// Fall back to the account's AccessKey / SecretKey when no S3 keys
	// are set.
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
	return presignGET(ep, ak, sk, bucket, key, ttl)
}
