package main

import (
	"strings"
	"time"
)

// debugFn logs one line to the app's debug panel. It is safe to call from
// any goroutine: the app posts it to the UI thread.
type debugFn func(format string, args ...any)

// newClient builds the storage backend for an account: Qiniu Kodo through
// the Qiniu SDK, Tencent COS and Alibaba OSS through their official SDKs.
// Download links are always presigned through each provider's S3-compatible
// endpoint (see presignCompat). dbg, when set, receives request and error
// lines for the debug panel.
func newClient(a account, dbg debugFn) storageClient {
	switch providerCode(a.Provider) {
	case providerTencent:
		return newCosClient(a, dbg)
	case providerAliyun:
		return newOssClient(a, dbg)
	default:
		return newQiniuClient(a, dbg)
	}
}

// stripScheme removes a scheme and any trailing slash from a host or URL.
func stripScheme(h string) string {
	h = strings.TrimSpace(h)
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	return strings.TrimSuffix(h, "/")
}

// regionFromEndpoint reads the region out of a provider's default
// endpoint, so an endpoint-only account still signs its requests.
func regionFromEndpoint(host string) string {
	h := stripScheme(host)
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

// normalizeRegion reduces a user-entered region to its bare form. OSS
// regions are often written with the endpoint prefix, so all of
// "cn-hangzhou", "oss-cn-hangzhou" and "oss-cn-hangzhou.aliyuncs.com"
// become "cn-hangzhou"; a full endpoint of any provider is also accepted.
func normalizeRegion(provider, s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.Contains(s, ".") {
		if r := regionFromEndpoint(s); r != "" {
			return r
		}
	}
	if provider == providerAliyun {
		return strings.TrimPrefix(s, "oss-")
	}
	return s
}

// presignCompat returns an S3 Signature V4 presigned GET URL over a
// provider's S3-compatible endpoint, using virtual-hosted-style addressing
// (bucket.host).
func presignCompat(host, region, ak, sk, bucket, key string, ttl time.Duration) string {
	if host == "" || region == "" || ak == "" || sk == "" {
		return ""
	}
	if bucket == "" || key == "" || strings.HasSuffix(key, "/") {
		return ""
	}
	return presignS3(bucket+"."+host, region, ak, sk, "/"+uriEncode(key, false), ttl)
}
