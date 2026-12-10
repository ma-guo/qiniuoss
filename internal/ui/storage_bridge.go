package ui

import (
	"context"
	"io"
	"time"

	st "com.maguo.qiniuoss/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

// 本文件把已迁出的存储后端（internal/storage）桥接回
// 主包：类型别名、小包装与客户端适配器，使
// UI 与状态代码沿用原名字。

type (
	object        = st.Object
	account       = st.Account
	bucketInfo    = st.BucketInfo
	objectProps   = st.ObjectProps
	searchFilters = st.SearchFilters
	aclOption     = st.AclOption
	s3Endpoint    = st.S3Endpoint
	debugFn       = st.DebugFn
)

const (
	providerQiniu   = st.ProviderQiniu
	providerTencent = st.ProviderTencent
	providerAliyun  = st.ProviderAliyun
)

var qiniuZones = st.QiniuZones

// 厂商与模型辅助函数。
func providerLabel(p string) string                  { return st.ProviderLabel(p) }
func providerCode(p string) string                   { return st.ProviderCode(p) }
func normalizeRegion(provider, s string) string      { return st.NormalizeRegion(provider, s) }
func regionFromEndpoint(host string) string          { return st.RegionFromEndpoint(host) }
func humanSize(n int64) string                       { return st.HumanSize(n) }
func formatPutTime(putTime int64) string             { return st.FormatPutTime(putTime) }
func normalizeDomain(d string) string                { return st.NormalizeDomain(d) }
func guessMime(key string) string                    { return st.GuessMime(key) }
func objectKind(o object) string                     { return st.ObjectKind(o) }
func isTextKind(kind string) bool                    { return st.IsTextKind(kind) }
func isInlineKind(kind string) bool                  { return st.IsInlineKind(kind) }
func isPreviewText(o object) bool                    { return st.IsPreviewText(o) }
func extKind(key string) string                      { return st.ExtKind(key) }
func mimeKind(mime string) string                    { return st.MimeKind(mime) }
func sortObjects(objs []object)                      { st.SortObjects(objs) }
func childDirs(prefix string, raw []string) []string { return st.ChildDirs(prefix, raw) }
func baseName(key string) string                     { return st.BaseName(key) }
func parentPrefix(prefix string) string              { return st.ParentPrefix(prefix) }
func joinPrefix(prefix, key string) string           { return st.JoinPrefix(prefix, key) }
func normalizePrefix(p string) string                { return st.NormalizePrefix(p) }
func inPrefix(key, prefix string) bool               { return st.InPrefix(key, prefix) }
func aclOptions(provider string) []aclOption         { return st.AclOptions(provider) }
func objectACLOptions(provider string) []aclOption   { return st.ObjectACLOptions(provider) }
func bucketCreatedTime(v int64) string               { return st.BucketCreatedTime(v) }
func aliyunEncode(s string) string                   { return st.AliyunEncode(s) }
func matchMime(pattern, mime string) bool            { return st.MatchMime(pattern, mime) }
func splitList(s string) []string                    { return st.SplitList(s) }
func displaySize(n int64, readable bool) string      { return st.DisplaySize(n, readable) }
func parseTime(s string) (time.Time, error)          { return st.ParseTime(s) }
func parseSize(s string) (int64, error)              { return st.ParseSize(s) }
func buildListText(results []object, sep string, readable, header bool) string {
	return st.BuildListText(results, sep, readable, header)
}
func presignCompat(host, region, ak, sk, bucket, key string, ttl time.Duration) string {
	return st.PresignCompat(host, region, ak, sk, bucket, key, ttl)
}
func presignGET(ep s3Endpoint, accessKey, secretKey, bucket, key string, ttl time.Duration) string {
	return st.PresignGET(ep, accessKey, secretKey, bucket, key, ttl)
}
func uriEncode(s string, encodeSlash bool) string     { return st.URIEncode(s, encodeSlash) }
func regionFromS3Host(host string) string             { return st.RegionFromS3Host(host) }
func stripScheme(h string) string                     { return st.StripScheme(h) }
func ossRegionName(s string) string                   { return st.OSSRegionName(s) }
func ossEndpointFor(a account, region string) string  { return st.OSSEndpointFor(a, region) }
func ossBucketRegion(a account, bucket string) string { return st.OSSBucketRegion(a, bucket) }
func cosHostFor(a account, region string) string      { return st.COSHostFor(a, region) }

// 网络辅助函数。
func httpDownloadToFile(ctx context.Context, url, path string) (int64, error) {
	return st.HTTPDownloadToFile(ctx, url, path)
}
func httpDownload(ctx context.Context, url string, w io.Writer) (int64, error) {
	return st.HTTPDownload(ctx, url, w)
}
func httpFetchText(ctx context.Context, url string, max int64) (string, error) {
	return st.HTTPFetchText(ctx, url, max)
}
func ucQueryHosts(ctx context.Context, accessKey, secretKey, bucket string) (st.UCHosts, error) {
	return st.UCQueryHosts(ctx, accessKey, secretKey, bucket)
}
func rawList(ctx context.Context, rsHost, accessKey, secretKey, bucket, prefix, delimiter, marker string, limit int) (string, string, error) {
	return st.RawList(ctx, rsHost, accessKey, secretKey, bucket, prefix, delimiter, marker, limit)
}
func cdnRefresh(a account, urls []string) error { return st.CDNRefresh(a, urls) }

// storageClient 以 UI 调用的名字镜像 storage.Client。
type storageClient interface {
	buckets() ([]string, error)
	domains(bucket string) ([]string, error)
	list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error)
	stat(bucket, key string) (object, error)
	remove(bucket string, keys []string) error
	move(srcBucket, srcKey, dstBucket, dstKey string) error
	copy(srcBucket, srcKey, dstBucket, dstKey string) error
	transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error)
	movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error)
	upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error
	makeFolder(ctx context.Context, bucket, key string) error
	privateURL(domain, key string, ttl time.Duration) string
	presign(bucket, key string, ttl time.Duration) string
}

type bucketAdmin interface {
	createBucket(name, region, acl string) error
	deleteBucket(name string) error
	bucketInfo(name string) (bucketInfo, error)
}

type objectAdmin interface {
	setObjectProps(bucket, key string, p objectProps) error
}

// clientAdapter 用 UI 的名字暴露 storage.Client。
type clientAdapter struct {
	c        st.Client
	provider string
}

func newClient(a account, dbg debugFn) storageClient {
	return &clientAdapter{c: st.NewClient(a, dbg), provider: providerCode(a.Provider)}
}

func (a *clientAdapter) buckets() ([]string, error)              { return a.c.Buckets() }
func (a *clientAdapter) domains(bucket string) ([]string, error) { return a.c.Domains(bucket) }
func (a *clientAdapter) list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error) {
	return a.c.List(ctx, bucket, prefix, delimiter, marker, limit)
}
func (a *clientAdapter) stat(bucket, key string) (object, error)   { return a.c.Stat(bucket, key) }
func (a *clientAdapter) remove(bucket string, keys []string) error { return a.c.Remove(bucket, keys) }
func (a *clientAdapter) move(sb, sk, db, dk string) error          { return a.c.Move(sb, sk, db, dk) }
func (a *clientAdapter) copy(sb, sk, db, dk string) error          { return a.c.Copy(sb, sk, db, dk) }
func (a *clientAdapter) transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
	return a.c.TransferPrefix(ctx, copyOp, bucket, dstBucket, oldPrefix, newPrefix)
}
func (a *clientAdapter) movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return a.c.MovePrefix(ctx, bucket, oldPrefix, newPrefix)
}
func (a *clientAdapter) upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
	return a.c.Upload(ctx, bucket, key, f, progress)
}
func (a *clientAdapter) makeFolder(ctx context.Context, bucket, key string) error {
	return a.c.MakeFolder(ctx, bucket, key)
}
func (a *clientAdapter) privateURL(domain, key string, ttl time.Duration) string {
	return a.c.PrivateURL(domain, key, ttl)
}
func (a *clientAdapter) presign(bucket, key string, ttl time.Duration) string {
	return a.c.Presign(bucket, key, ttl)
}

func (a *clientAdapter) createBucket(name, region, acl string) error {
	ba, ok := a.c.(st.BucketAdmin)
	if !ok {
		return errString("当前后端不支持创建存储空间")
	}
	return ba.CreateBucket(name, region, acl)
}
func (a *clientAdapter) deleteBucket(name string) error {
	ba, ok := a.c.(st.BucketAdmin)
	if !ok {
		return errString("当前后端不支持删除存储空间")
	}
	return ba.DeleteBucket(name)
}
func (a *clientAdapter) bucketInfo(name string) (bucketInfo, error) {
	ba, ok := a.c.(st.BucketAdmin)
	if !ok {
		return bucketInfo{Name: name, Objects: -1, Size: -1}, errString("当前后端不支持读取存储空间详情")
	}
	return ba.BucketInfo(name)
}
func (a *clientAdapter) setObjectProps(bucket, key string, p objectProps) error {
	oa, ok := a.c.(st.ObjectAdmin)
	if !ok {
		return errString("当前后端不支持修改对象属性")
	}
	return oa.SetObjectProps(bucket, key, p)
}
func (a *clientAdapter) listRegions() ([]string, error) {
	rl, ok := a.c.(interface{ ListRegions() ([]string, error) })
	if !ok {
		return nil, errString("当前后端不支持获取区域")
	}
	return rl.ListRegions()
}

// httpDownloadToFileProgress 把 url 流式写入文件，并报告进度。
func httpDownloadToFileProgress(ctx context.Context, url, path string, onProgress func(total, done int64)) (int64, error) {
	return st.HTTPDownloadToFileProgress(ctx, url, path, onProgress)
}

// httpDownloadResumeToFile 从 offset 续传下载（见 storage.HTTPDownloadResumeToFile）。
func httpDownloadResumeToFile(ctx context.Context, url, path string, offset int64, onProgress func(total, done int64)) (int64, error) {
	return st.HTTPDownloadResumeToFile(ctx, url, path, offset, onProgress)
}

// imageURLer 让 UI 走「带处理参数签名」。
type imageURLer interface {
	imageURL(bucket, domain, key, rule string, ttl time.Duration) string
}

func (a *clientAdapter) imageURL(bucket, domain, key, rule string, ttl time.Duration) string {
	if iu, ok := a.c.(st.ImageSigner); ok {
		return iu.ImageURL(bucket, domain, key, rule, ttl)
	}
	return ""
}
