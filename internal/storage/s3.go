package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// s3Endpoint 是桶的 S3 兼容端点，从七牛的
// uc 服务发现或手工设置。
type S3Endpoint struct {
	Host   string // e.g. s3.cn-south-1.qiniucs.com
	Region string // e.g. cn-south-1
}

// ucHosts 是七牛 uc 服务为某桶上报的内容。
type UCHosts struct {
	Region  string
	S3Host  string
	S3Alias string
	RsHost  string
	RsfHost string
	IoHost  string
	UpHosts []string
}

// ucQueryHosts 向七牛 uc 服务查询某桶的 API 主机。
func UCQueryHosts(ctx context.Context, accessKey, secretKey, bucket string) (UCHosts, error) {
	const path = "/v4/query"
	query := "ak=" + url.QueryEscape(accessKey) + "&bucket=" + url.QueryEscape(bucket)
	u := "https://uc.qbox.me" + path + "?" + query
	sign := HmacSHA1Base64URL(secretKey, path+"?"+query)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return UCHosts{}, err
	}
	req.Header.Set("Authorization", "QBox "+sign)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return UCHosts{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return UCHosts{}, fmt.Errorf("uc query HTTP %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var out struct {
		Hosts []struct {
			Region string `json:"region"`
			S3     struct {
				Domains     []string `json:"domains"`
				RegionAlias string   `json:"region_alias"`
			} `json:"s3"`
			Rs struct {
				Domains []string `json:"domains"`
			} `json:"rs"`
			Rsf struct {
				Domains []string `json:"domains"`
			} `json:"rsf"`
			Io struct {
				Domains []string `json:"domains"`
			} `json:"io"`
			Up struct {
				Domains []string `json:"domains"`
			} `json:"up"`
		} `json:"hosts"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return UCHosts{}, err
	}
	if len(out.Hosts) == 0 {
		return UCHosts{}, fmt.Errorf("uc 返回为空")
	}
	h := out.Hosts[0]
	first := func(s []string) string {
		if len(s) == 0 {
			return ""
		}
		return strings.TrimPrefix(strings.TrimPrefix(s[0], "https://"), "http://")
	}
	return UCHosts{
		Region: h.Region, S3Host: first(h.S3.Domains), S3Alias: h.S3.RegionAlias,
		RsHost: first(h.Rs.Domains), RsfHost: first(h.Rsf.Domains), IoHost: first(h.Io.Domains),
		UpHosts: h.Up.Domains,
	}, nil
}

// discoverS3 向七牛 uc 服务查询某桶的 S3 端点。
func DiscoverS3(ctx context.Context, accessKey, secretKey, bucket string) (S3Endpoint, error) {
	h, err := UCQueryHosts(ctx, accessKey, secretKey, bucket)
	if err != nil {
		return S3Endpoint{}, err
	}
	if h.S3Host == "" {
		return S3Endpoint{}, fmt.Errorf("该空间没有 S3 端点信息")
	}
	region := h.S3Alias
	if region == "" {
		region = RegionFromS3Host(h.S3Host)
	}
	return S3Endpoint{Host: h.S3Host, Region: region}, nil
}

// managementSign 是管理 API 请求的 QBox 令牌：
// 签名覆盖 "path?query\nbody"。
func ManagementSign(secretKey, path, query, body string) string {
	return HmacSHA1Base64URL(secretKey, path+"?"+query+"\n"+body)
}

// rawList 直接调用 rsf 列表 API，返回请求 URL 与
// 原始响应体，供调试面板显示。
func RawList(ctx context.Context, rsHost, accessKey, secretKey, bucket, prefix, delimiter, marker string, limit int) (string, string, error) {
	if rsHost == "" {
		return "", "", fmt.Errorf("没有 rsf host（uc 未返回）")
	}
	q := url.Values{}
	q.Set("bucket", bucket)
	if prefix != "" {
		q.Set("prefix", prefix)
	}
	if delimiter != "" {
		q.Set("delimiter", delimiter)
	}
	if marker != "" {
		q.Set("marker", marker)
	}
	q.Set("limit", fmt.Sprintf("%d", limit))
	query := q.Encode()
	path := "/list"
	reqURL := "https://" + rsHost + path + "?" + query

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return reqURL, "", err
	}
	req.Header.Set("Authorization", "QBox "+accessKey+":"+ManagementSign(secretKey, path, query, ""))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return reqURL, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return reqURL, string(body), fmt.Errorf("HTTP %s", resp.Status)
	}
	return reqURL, string(body), nil
}

func RegionFromS3Host(host string) string {
	s := host
	s = strings.TrimSuffix(s, ".qiniucs.com")
	s = strings.TrimPrefix(s, "s3.")
	s = strings.TrimPrefix(s, "s3-")
	return s
}

// presignGET 返回从桶经 S3 兼容端点（默认路径风格）下载 key 的
// AWS Signature V4 预签名 URL。ttl 是
// 其有效期。
func PresignGET(ep S3Endpoint, accessKey, secretKey, bucket, key string, ttl time.Duration) string {
	return PresignS3(ep.Host, ep.Region, accessKey, secretKey,
		"/"+URIEncode(bucket, false)+"/"+URIEncode(key, false), ttl)
}

// presignS3 为 canonicalURI 在 host 上签名 GET，使虚拟主机
// 风格的 S3 兼容端点（host 为 bucket.host）与
// 路径风格签名一致。
func PresignS3(host, region, accessKey, secretKey, canonicalURI string, ttl time.Duration) string {
	if ttl <= 0 || ttl > 7*24*time.Hour {
		ttl = time.Hour
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")
	scope := dateStamp + "/" + region + "/s3/aws4_request"

	params := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    accessKey + "/" + scope,
		"X-Amz-Date":          amzDate,
		"X-Amz-Expires":       fmt.Sprintf("%d", int(ttl.Seconds())),
		"X-Amz-SignedHeaders": "host",
	}
	names := make([]string, 0, len(params))
	for k := range params {
		names = append(names, k)
	}
	sort.Strings(names)
	var qb strings.Builder
	for i, k := range names {
		if i > 0 {
			qb.WriteByte('&')
		}
		qb.WriteString(URIEncode(k, true))
		qb.WriteByte('=')
		qb.WriteString(URIEncode(params[k], true))
	}
	canonicalQuery := qb.String()

	canonicalHeaders := "host:" + host + "\n"
	signedHeaders := "host"
	canonicalRequest := strings.Join([]string{
		"GET", canonicalURI, canonicalQuery, canonicalHeaders, signedHeaders, "UNSIGNED-PAYLOAD",
	}, "\n")

	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, HexSHA256(canonicalRequest),
	}, "\n")

	signingKey := HmacSHA256(
		HmacSHA256(HmacSHA256(HmacSHA256([]byte("AWS4"+secretKey), dateStamp), region), "s3"),
		"aws4_request")
	signature := hex.EncodeToString(HmacSHA256(signingKey, stringToSign))

	return "https://" + host + canonicalURI + "?" + canonicalQuery + "&X-Amz-Signature=" + signature
}

// uriEncode 是 AWS 的 RFC 3986 编码；encodeSlash 为 false 时
// 路径中的 "/" 保留。
func URIEncode(s string, encodeSlash bool) string {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.~"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case strings.IndexByte(unreserved, c) >= 0:
			b.WriteByte(c)
		case c == '/' && !encodeSlash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func HexSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func HmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func HmacSHA1Base64URL(secret, data string) string {
	h := hmac.New(sha1.New, []byte(secret))
	h.Write([]byte(data))
	return base64.URLEncoding.EncodeToString(h.Sum(nil))
}
