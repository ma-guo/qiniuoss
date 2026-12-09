package main

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// newClient builds the storage backend for an account: Qiniu Kodo through
// its SDK, Tencent COS and Alibaba OSS through their S3-compatible
// endpoints.
func newClient(a account) storageClient {
	switch providerCode(a.Provider) {
	case providerTencent, providerAliyun:
		return newS3Client(a)
	default:
		return newQiniuClient(a)
	}
}

// s3Client drives a bucket over an S3-compatible endpoint with AWS
// Signature Version 4. It uses virtual-hosted-style addressing
// (bucket.host), which both Tencent COS and Alibaba OSS require.
type s3Client struct {
	host   string // service endpoint without the bucket
	region string // SigV4 region
	ak, sk string
}

func newS3Client(a account) *s3Client {
	region := strings.TrimSpace(a.Region)
	host := strings.TrimSpace(a.Endpoint)
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host = strings.TrimSuffix(host, "/")
	if region == "" {
		region = regionFromEndpoint(host)
	}
	if host == "" {
		switch providerCode(a.Provider) {
		case providerTencent:
			if region != "" {
				host = "cos." + region + ".myqcloud.com"
			}
		case providerAliyun:
			if region != "" {
				host = "s3.oss-" + region + ".aliyuncs.com"
			}
		}
	}
	return &s3Client{host: host, region: region, ak: a.AK, sk: a.SK}
}

// regionFromEndpoint reads the region out of a provider's default
// endpoint, so an endpoint-only account still signs its requests.
func regionFromEndpoint(host string) string {
	switch {
	case strings.HasPrefix(host, "cos.") && strings.HasSuffix(host, ".myqcloud.com"):
		return strings.TrimSuffix(strings.TrimPrefix(host, "cos."), ".myqcloud.com")
	case strings.HasPrefix(host, "s3.oss-") && strings.HasSuffix(host, ".aliyuncs.com"):
		return strings.TrimSuffix(strings.TrimPrefix(host, "s3.oss-"), ".aliyuncs.com")
	}
	return ""
}

func (c *s3Client) ensure() error {
	if c.host == "" || c.region == "" {
		return fmt.Errorf("请填写区域（Region）")
	}
	if c.ak == "" || c.sk == "" {
		return fmt.Errorf("AccessKey 和 SecretKey 不能为空")
	}
	return nil
}

// request signs and sends one S3 request. body may be nil; size is its
// length; payloadHash is its hex SHA-256 (emptyPayloadSHA256 for none).
func (c *s3Client) request(ctx context.Context, method, bucket, key string, params map[string]string, body io.Reader, size int64, payloadHash string, extra map[string]string) (*http.Response, error) {
	if err := c.ensure(); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	canonicalURI := "/" + uriEncode(key, false)
	canonicalQuery := canonicalQueryString(params)

	host := c.host
	if bucket != "" {
		host = bucket + "." + c.host
	}
	headers := map[string]string{
		"host":                 host,
		"x-amz-date":           amzDate,
		"x-amz-content-sha256": payloadHash,
	}
	for k, v := range extra {
		headers[strings.ToLower(k)] = v
	}
	authorization := signV4(method, canonicalURI, canonicalQuery, c.region, c.ak, c.sk, amzDate, dateStamp, payloadHash, headers)

	u := "https://" + host + canonicalURI
	if canonicalQuery != "" {
		u += "?" + canonicalQuery
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if size < 0 {
		size = 0
	}
	req.ContentLength = size
	for k, v := range headers {
		if k == "host" {
			continue // net/http writes Host from the URL
		}
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", authorization)
	return http.DefaultClient.Do(req)
}

// signV4 returns an AWS Signature Version 4 Authorization header value.
// headers maps lower-cased header names to values and must include host;
// it is the header set the request will send.
func signV4(method, canonicalURI, canonicalQuery, region, accessKey, secretKey, amzDate, dateStamp, payloadHash string, headers map[string]string) string {
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, k := range names {
		ch.WriteString(k)
		ch.WriteByte(':')
		ch.WriteString(strings.TrimSpace(headers[k]))
		ch.WriteByte('\n')
	}
	signedHeaders := strings.Join(names, ";")

	canonicalRequest := strings.Join([]string{
		method, canonicalURI, canonicalQuery, ch.String(), signedHeaders, payloadHash,
	}, "\n")
	scope := dateStamp + "/" + region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256", amzDate, scope, sha256HexBytes([]byte(canonicalRequest)),
	}, "\n")
	signingKey := hmacSHA256(
		hmacSHA256(hmacSHA256(hmacSHA256([]byte("AWS4"+secretKey), dateStamp), region), "s3"),
		"aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	return "AWS4-HMAC-SHA256 Credential=" + accessKey + "/" + scope +
		", SignedHeaders=" + signedHeaders + ", Signature=" + signature
}

// canonicalQueryString sorts the parameters and RFC 3986-encodes them, as
// AWS Signature Version 4 requires.
func canonicalQueryString(params map[string]string) string {
	if len(params) == 0 {
		return ""
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(uriEncode(k, true))
		b.WriteByte('=')
		b.WriteString(uriEncode(params[k], true))
	}
	return b.String()
}

func readBody(resp *http.Response) ([]byte, error) {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return body, fmt.Errorf("HTTP %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	return body, nil
}

func (c *s3Client) buckets() ([]string, error) {
	resp, err := c.request(context.Background(), http.MethodGet, "", "", nil, nil, 0, emptyPayloadSHA256, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := readBody(resp)
	if err != nil {
		return nil, err
	}
	var out struct {
		Buckets []struct {
			Name string `xml:"Name"`
		} `xml:"Buckets>Bucket"`
	}
	if err := xml.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(out.Buckets))
	for _, b := range out.Buckets {
		names = append(names, b.Name)
	}
	return names, nil
}

func (c *s3Client) list(ctx context.Context, bucket, prefix, delimiter, marker string, limit int) ([]object, []string, string, bool, error) {
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	params := map[string]string{
		"list-type": "2",
		"max-keys":  strconv.Itoa(limit),
	}
	if prefix != "" {
		params["prefix"] = prefix
	}
	if delimiter != "" {
		params["delimiter"] = delimiter
	}
	if marker != "" {
		params["continuation-token"] = marker
	}
	resp, err := c.request(ctx, http.MethodGet, bucket, "", params, nil, 0, emptyPayloadSHA256, nil)
	if err != nil {
		return nil, nil, "", false, err
	}
	defer resp.Body.Close()
	body, err := readBody(resp)
	if err != nil {
		return nil, nil, "", false, err
	}
	var out struct {
		IsTruncated           bool   `xml:"IsTruncated"`
		NextContinuationToken string `xml:"NextContinuationToken"`
		Contents              []struct {
			Key          string `xml:"Key"`
			Size         int64  `xml:"Size"`
			ETag         string `xml:"ETag"`
			LastModified string `xml:"LastModified"`
		} `xml:"Contents"`
		CommonPrefixes []struct {
			Prefix string `xml:"Prefix"`
		} `xml:"CommonPrefixes"`
	}
	if err := xml.Unmarshal(body, &out); err != nil {
		return nil, nil, "", false, err
	}
	objects := make([]object, 0, len(out.Contents)+len(out.CommonPrefixes))
	seen := make(map[string]bool, len(out.Contents)+len(out.CommonPrefixes))
	for _, it := range out.Contents {
		if !inPrefix(it.Key, prefix) {
			continue
		}
		seen[it.Key] = true
		objects = append(objects, object{
			Key:     it.Key,
			Size:    it.Size,
			Hash:    strings.Trim(it.ETag, "\""),
			PutTime: parseS3Time(it.LastModified),
			Dir:     strings.HasSuffix(it.Key, "/"),
		})
	}
	prefixes := make([]string, 0, len(out.CommonPrefixes))
	for _, p := range out.CommonPrefixes {
		if !inPrefix(p.Prefix, prefix) || seen[p.Prefix] {
			continue
		}
		seen[p.Prefix] = true
		prefixes = append(prefixes, p.Prefix)
		objects = append(objects, object{Key: p.Prefix, Dir: true})
	}
	return objects, prefixes, out.NextContinuationToken, out.IsTruncated, nil
}

func (c *s3Client) stat(bucket, key string) (object, error) {
	resp, err := c.request(context.Background(), http.MethodHead, bucket, key, nil, nil, 0, emptyPayloadSHA256, nil)
	if err != nil {
		return object{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return object{}, fmt.Errorf("HTTP %s", resp.Status)
	}
	size, _ := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	return object{
		Key:     key,
		Size:    size,
		Hash:    strings.Trim(resp.Header.Get("ETag"), "\""),
		Mime:    resp.Header.Get("Content-Type"),
		PutTime: parseS3Time(resp.Header.Get("Last-Modified")),
		Dir:     strings.HasSuffix(key, "/"),
	}, nil
}

func (c *s3Client) remove(bucket string, keys []string) error {
	const chunk = 1000
	for len(keys) > 0 {
		n := len(keys)
		if n > chunk {
			n = chunk
		}
		if err := c.deleteChunk(bucket, keys[:n]); err != nil {
			return err
		}
		keys = keys[n:]
	}
	return nil
}

// deleteChunk posts one DeleteObjects request for at most 1000 keys.
func (c *s3Client) deleteChunk(bucket string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><Delete>`)
	for _, k := range keys {
		b.WriteString("<Object><Key>")
		b.WriteString(xmlEscape(k))
		b.WriteString("</Key></Object>")
	}
	b.WriteString("</Delete>")
	body := []byte(b.String())
	sum := md5.Sum(body)
	headers := map[string]string{
		"content-type": "application/xml",
		"content-md5":  base64.StdEncoding.EncodeToString(sum[:]),
	}
	resp, err := c.request(context.Background(), http.MethodPost, bucket, "", map[string]string{"delete": ""},
		bytes.NewReader(body), int64(len(body)), sha256HexBytes(body), headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, err := readBody(resp)
	if err != nil {
		return err
	}
	// S3 answers 200 with a per-key error list.
	var out struct {
		Errors []struct {
			Key     string `xml:"Key"`
			Code    string `xml:"Code"`
			Message string `xml:"Message"`
		} `xml:"Error"`
	}
	if err := xml.Unmarshal(respBody, &out); err == nil && len(out.Errors) > 0 {
		e := out.Errors[0]
		return fmt.Errorf("删除 %s 失败：%s %s", e.Key, e.Code, e.Message)
	}
	return nil
}

func (c *s3Client) copy(srcBucket, srcKey, dstBucket, dstKey string) error {
	source := "/" + uriEncode(srcBucket, false) + "/" + uriEncode(srcKey, false)
	headers := map[string]string{"x-amz-copy-source": source}
	resp, err := c.request(context.Background(), http.MethodPut, dstBucket, dstKey, nil, nil, 0, emptyPayloadSHA256, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := readBody(resp)
	if err != nil {
		return err
	}
	// A copy that fails after the headers still returns 200 with an error.
	var out struct {
		Code    string `xml:"Code"`
		Message string `xml:"Message"`
	}
	if err := xml.Unmarshal(body, &out); err == nil && out.Code != "" {
		return fmt.Errorf("复制失败：%s %s", out.Code, out.Message)
	}
	return nil
}

func (c *s3Client) move(srcBucket, srcKey, dstBucket, dstKey string) error {
	if err := c.copy(srcBucket, srcKey, dstBucket, dstKey); err != nil {
		return err
	}
	return c.remove(srcBucket, []string{srcKey})
}

func (c *s3Client) transferPrefix(ctx context.Context, copyOp bool, bucket, dstBucket, oldPrefix, newPrefix string) (int, error) {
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

func (c *s3Client) movePrefix(ctx context.Context, bucket, oldPrefix, newPrefix string) (int, error) {
	return c.transferPrefix(ctx, false, bucket, bucket, oldPrefix, newPrefix)
}

func (c *s3Client) upload(ctx context.Context, bucket, key string, f core.File, progress func(fsize, uploaded int64)) error {
	// SigV4 signs the payload, so hash it before sending. A file on disk is
	// read twice (hash, then stream); a stream without a path is buffered
	// once, since it may not reopen.
	if f.Path == "" {
		r, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return err
		}
		return c.put(ctx, bucket, key, bytes.NewReader(data), int64(len(data)), sha256HexBytes(data), f.MIME, progress)
	}
	first, err := f.Open()
	if err != nil {
		return err
	}
	sum, err := hashReader(first)
	first.Close()
	if err != nil {
		return err
	}
	body, err := f.Open()
	if err != nil {
		return err
	}
	defer body.Close()
	return c.put(ctx, bucket, key, body, f.Size, sum, f.MIME, progress)
}

// put sends one PutObject request.
func (c *s3Client) put(ctx context.Context, bucket, key string, body io.Reader, size int64, payloadHash, mime string, progress func(fsize, uploaded int64)) error {
	var reader io.Reader = body
	if progress != nil {
		reader = &progressReader{r: body, total: size, fn: progress}
	}
	headers := map[string]string{}
	if mime != "" {
		headers["content-type"] = mime
	}
	resp, err := c.request(ctx, http.MethodPut, bucket, key, nil, reader, size, payloadHash, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = readBody(resp)
	return err
}

func (c *s3Client) makeFolder(ctx context.Context, bucket, key string) error {
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}
	headers := map[string]string{"content-type": "application/x-directory"}
	resp, err := c.request(ctx, http.MethodPut, bucket, key, nil, nil, 0, emptyPayloadSHA256, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, err = readBody(resp)
	return err
}

// privateURL is empty: Tencent COS and Alibaba OSS have no CDN domain the
// app models, so links go through presign instead.
func (c *s3Client) privateURL(domain, key string, ttl time.Duration) string { return "" }

func (c *s3Client) presign(bucket, key string, ttl time.Duration) string {
	if c.ensure() != nil || bucket == "" || key == "" || strings.HasSuffix(key, "/") {
		return ""
	}
	return presignS3(bucket+"."+c.host, c.region, c.ak, c.sk, "/"+uriEncode(key, false), ttl)
}

// progressReader reports bytes read so an upload can show progress.
type progressReader struct {
	r     io.Reader
	total int64
	read  int64
	fn    func(fsize, uploaded int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.read += int64(n)
	p.fn(p.total, p.read)
	return n, err
}

func hashReader(r io.Reader) (string, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func xmlEscape(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// parseS3Time converts an S3 timestamp (RFC 3339 in listings, RFC 1123 in
// HEAD headers) to Qiniu's 100-nanosecond epoch, which the app formats.
func parseS3Time(s string) int64 {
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
