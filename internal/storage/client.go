package storage

import (
	"strings"
	"time"
)

// debugFn 向应用的调试面板写入一行。可从
// 任意 goroutine 调用：应用会把它投递到 UI 线程。
type DebugFn func(format string, args ...any)

// newClient 为账户构建存储后端：七牛 Kodo 走
// 七牛 SDK，腾讯 COS 与阿里 OSS 走各自官方 SDK。
// 下载链接一律经各厂商的 S3 兼容
// 端点预签名（见 presignCompat）。dbg 非空时接收请求与错误
// 行，供调试面板显示。
func NewClient(a Account, dbg DebugFn) Client {
	switch ProviderCode(a.Provider) {
	case ProviderTencent:
		return NewCosClient(a, dbg)
	case ProviderAliyun:
		return NewOssClient(a, dbg)
	default:
		return NewQiniuClient(a, dbg)
	}
}

// stripScheme 去掉主机或 URL 的协议与结尾斜杠。
func StripScheme(h string) string {
	h = strings.TrimSpace(h)
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	return strings.TrimSuffix(h, "/")
}

// regionFromEndpoint 从厂商默认
// 端点中读出地域，使只填端点的账户也能签名。
func RegionFromEndpoint(host string) string {
	h := StripScheme(host)
	switch {
	case strings.HasPrefix(h, "cos.") && strings.HasSuffix(h, ".myqcloud.com"):
		return strings.TrimSuffix(strings.TrimPrefix(h, "cos."), ".myqcloud.com")
	case strings.HasPrefix(h, "s3.oss-") && strings.HasSuffix(h, ".aliyuncs.com"):
		return strings.TrimSuffix(strings.TrimPrefix(h, "s3.oss-"), ".aliyuncs.com")
	case strings.HasPrefix(h, "oss-") && strings.HasSuffix(h, ".aliyuncs.com"):
		return strings.TrimSuffix(strings.TrimPrefix(h, "oss-"), ".aliyuncs.com")
	}
	return ""
}

// normalizeRegion 把用户填写的地域化简为裸形式。OSS
// 地域常带端点前缀，因此
// "cn-hangzhou"、"oss-cn-hangzhou" 与 "oss-cn-hangzhou.aliyuncs.com"
// 都化成 "cn-hangzhou"；任意厂商的完整端点也可接受。
func NormalizeRegion(provider, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.Contains(s, ".") {
		if r := RegionFromEndpoint(s); r != "" {
			return r
		}
	}
	if provider == ProviderAliyun {
		return strings.TrimPrefix(s, "oss-")
	}
	return s
}

// presignCompat 在厂商的 S3 兼容端点上生成
// AWS Signature V4 预签名 GET URL，采用虚拟主机风格寻址
// （bucket.host）。
func PresignCompat(host, region, ak, sk, bucket, key string, ttl time.Duration) string {
	if host == "" || region == "" || ak == "" || sk == "" {
		return ""
	}
	if bucket == "" || key == "" || strings.HasSuffix(key, "/") {
		return ""
	}
	return PresignS3(bucket+"."+host, region, ak, sk, "/"+URIEncode(key, false), ttl)
}
