package storage

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// cdnRefresh 把 url 提交到账户厂商的 CDN 缓存刷新 API。
// 它与对象存储 API 相互独立：URL 必须位于
// 桶绑定的 CDN 域名下，且账户需具备该 CDN 权限。
func CDNRefresh(a Account, urls []string) error {
	if len(urls) == 0 {
		return nil
	}
	switch ProviderCode(a.Provider) {
	case ProviderTencent:
		return RefreshTencentCDN(a, urls)
	case ProviderAliyun:
		return RefreshAliyunCDN(a, urls)
	default:
		return RefreshQiniuCDN(a, urls)
	}
}

func DoCDN(req *http.Request) error {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("CDN 刷新失败：HTTP %s：%s", resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// refreshQiniuCDN 提交到七牛融合 CDN 刷新 API（QBox 鉴权）。
func RefreshQiniuCDN(a Account, urls []string) error {
	const path = "/v2/tune/refresh"
	body, _ := json.Marshal(map[string]any{"urls": urls})
	req, err := http.NewRequest(http.MethodPost, "https://fusion.qiniuapi.com"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "QBox "+a.AK+":"+ManagementSign(a.SK, path, "", string(body)))
	return DoCDN(req)
}

// refreshTencentCDN 调用腾讯云 CDN PurgeUrlsCache（TC3-HMAC-SHA256）。
func RefreshTencentCDN(a Account, urls []string) error {
	const (
		host    = "cdn.tencentcloudapi.com"
		service = "cdn"
		action  = "PurgeUrlsCache"
		version = "2018-06-06"
	)
	body, _ := json.Marshal(map[string]any{"Urls": urls})
	req, err := http.NewRequest(http.MethodPost, "https://"+host, bytes.NewReader(body))
	if err != nil {
		return err
	}
	now := time.Now()
	ts := strconv.FormatInt(now.Unix(), 10)
	date := now.UTC().Format("2006-01-02")
	ct := "application/json; charset=utf-8"

	canonicalHeaders := "content-type:" + ct + "\nhost:" + host + "\nx-tc-action:" + strings.ToLower(action) + "\n"
	signedHeaders := "content-type;host;x-tc-action"
	canonicalRequest := strings.Join([]string{
		http.MethodPost, "/", "", canonicalHeaders, signedHeaders, HexSHA256(string(body)),
	}, "\n")
	scope := date + "/" + service + "/tc3_request"
	stringToSign := strings.Join([]string{"TC3-HMAC-SHA256", ts, scope, HexSHA256(canonicalRequest)}, "\n")
	secretDate := HmacSHA256([]byte("TC3"+a.SK), date)
	secretService := HmacSHA256(secretDate, service)
	secretSigning := HmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(HmacSHA256(secretSigning, stringToSign))

	req.Header.Set("Content-Type", ct)
	req.Header.Set("Host", host)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", version)
	req.Header.Set("X-TC-Timestamp", ts)
	req.Header.Set("Authorization", "TC3-HMAC-SHA256 Credential="+a.AK+"/"+scope+
		", SignedHeaders="+signedHeaders+", Signature="+signature)
	return DoCDN(req)
}

// refreshAliyunCDN 调用阿里云 CDN RefreshObjectCaches（RPC，HMAC-SHA1）。
func RefreshAliyunCDN(a Account, urls []string) error {
	params := map[string]string{
		"AccessKeyId":      a.AK,
		"Action":           "RefreshObjectCaches",
		"Format":           "JSON",
		"ObjectPath":       strings.Join(urls, "\n"),
		"ObjectType":       "File",
		"SignatureMethod":  "HMAC-SHA1",
		"SignatureNonce":   strconv.FormatInt(time.Now().UnixNano(), 10),
		"SignatureVersion": "1.0",
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"Version":          "2018-05-10",
	}
	names := make([]string, 0, len(params))
	for k := range params {
		names = append(names, k)
	}
	sort.Strings(names)
	var q strings.Builder
	for i, k := range names {
		if i > 0 {
			q.WriteByte('&')
		}
		q.WriteString(AliyunEncode(k))
		q.WriteByte('=')
		q.WriteString(AliyunEncode(params[k]))
	}
	canonical := q.String()
	stringToSign := "POST&" + AliyunEncode("/") + "&" + AliyunEncode(canonical)
	sig := HmacSHA1Base64([]byte(a.SK+"&"), stringToSign)
	canonical += "&Signature=" + AliyunEncode(sig)

	req, err := http.NewRequest(http.MethodPost, "https://cdn.aliyuncs.com/", strings.NewReader(canonical))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return DoCDN(req)
}

// aliyunEncode 是阿里云 RPC 签名的百分号编码。
func AliyunEncode(s string) string { return URIEncode(s, true) }

// hmacSHA1Base64 用 key 对数据签名，标准 base64 编码。
func HmacSHA1Base64(key []byte, data string) string {
	h := hmac.New(sha1.New, key)
	h.Write([]byte(data))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
