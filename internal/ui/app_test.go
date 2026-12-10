package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	st "com.maguo.qiniuoss/internal/storage"
	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/qiniu/go-sdk/v7/storage"
	"github.com/tencentyun/cos-go-sdk-v5"
)

func TestHumanSize(t *testing.T) {
	cases := map[int64]string{
		0:          "0 B",
		512:        "512 B",
		1024:       "1.00 KB",
		1536:       "1.50 KB",
		1048576:    "1.00 MB",
		1073741824: "1.00 GB",
	}
	for in, want := range cases {
		if got := humanSize(in); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"":     0,
		"1024": 1024,
		"10K":  10 * 1024,
		"5M":   5 * 1024 * 1024,
		"2g":   2 * 1024 * 1024 * 1024,
		"1.5M": 1572864,
	}
	for in, want := range cases {
		got, err := parseSize(in)
		if err != nil {
			t.Fatalf("parseSize(%q) error: %v", in, err)
		}
		if got != want {
			t.Errorf("parseSize(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseTime(t *testing.T) {
	got, err := parseTime("2024-03-01-12-30-45")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 3, 1, 12, 30, 45, 0, time.Local)
	if !got.Equal(want) {
		t.Errorf("parseTime = %v, want %v", got, want)
	}
	if empty, err := parseTime("  "); err != nil || !empty.IsZero() {
		t.Errorf("parseTime(empty) = %v, %v", empty, err)
	}
	if _, err := parseTime("not-a-date"); err == nil {
		t.Error("parseTime(bad) expected error")
	}
}

func TestMatchMime(t *testing.T) {
	cases := []struct {
		pattern, mime string
		want          bool
	}{
		{"*", "image/png", true},
		{"*/*", "image/png", true},
		{"image/*", "image/png", true},
		{"image/*", "text/plain", false},
		{"image/png", "image/png", true},
		{"png", "image/png", true},
	}
	for _, c := range cases {
		if got := matchMime(c.pattern, c.mime); got != c.want {
			t.Errorf("matchMime(%q,%q) = %v, want %v", c.pattern, c.mime, got, c.want)
		}
	}
}

func TestSearchFilters(t *testing.T) {
	now := time.Now()
	put := func(tm time.Time) int64 { return tm.Unix() * 10_000_000 }
	objs := []object{
		{Key: "images/a.png", Size: 100, Mime: "image/png", PutTime: put(now.Add(-2 * time.Hour))},
		{Key: "images/b.jpg", Size: 5000, Mime: "image/jpeg", PutTime: put(now.Add(-time.Hour))},
		{Key: "docs/c.txt", Size: 10, Mime: "text/plain", PutTime: put(now.Add(-30 * time.Minute))},
		{Key: "images/", Dir: true},
	}
	f := searchFilters{Suffixes: []string{"png"}, Mimes: []string{"image/*"}, MinSize: 50, IncludeDirs: false}
	var matched []string
	for _, o := range objs {
		if f.Match(o) {
			matched = append(matched, o.Key)
		}
	}
	if len(matched) != 1 || matched[0] != "images/a.png" {
		t.Fatalf("matched = %v, want [images/a.png]", matched)
	}

	// 仅有下界的时间窗口
	f2 := searchFilters{Start: now.Add(-90 * time.Minute), IncludeDirs: false}
	count := 0
	for _, o := range objs {
		if f2.Match(o) {
			count++
		}
	}
	if count != 2 {
		t.Errorf("time filter count = %d, want 2", count)
	}

	// 要求时包含目录
	f3 := searchFilters{IncludeDirs: true}
	if !f3.Match(object{Key: "images/", Dir: true}) {
		t.Error("expected directory to match")
	}

	// 存储类型过滤按厂商标识匹配，大小写不敏感
	f4 := searchFilters{Classes: []string{"STANDARD_IA"}, IncludeDirs: true}
	if !f4.Match(object{Key: "x", Class: "standard_ia"}) {
		t.Error("class filter should match case-insensitively")
	}
	if f4.Match(object{Key: "y", Class: "STANDARD"}) {
		t.Error("class filter should reject a different class")
	}
}

func TestStorageClasses(t *testing.T) {
	cases := []struct {
		name    string
		classes []storageClass
		want    int
	}{
		{"qiniu", qiniuStorageClasses, 5},
		{"oss", ossStorageClasses, 5},
		{"cos", cosStorageClasses, 7},
	}
	for _, c := range cases {
		if len(c.classes) != c.want {
			t.Errorf("%s classes = %d, want %d", c.name, len(c.classes), c.want)
		}
		for _, sc := range c.classes {
			if sc.Token == "" || sc.Key == "" {
				t.Errorf("%s has an empty class entry", c.name)
			}
		}
	}
}

func TestBuildListText(t *testing.T) {
	objs := []object{
		{Key: "a.txt", Size: 1024, Hash: "h", PutTime: 123, Mime: "text/plain", Class: "0", EndUser: "u"},
	}
	out := buildListText(objs, "\t", false, true)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(lines))
	}
	if !strings.HasPrefix(lines[0], "Key\tFileSize") {
		t.Errorf("header = %q", lines[0])
	}
	if lines[1] != "a.txt\t1024\th\t123\ttext/plain\t0\tu" {
		t.Errorf("row = %q", lines[1])
	}

	readable := buildListText(objs, ",", true, false)
	if readable != "a.txt,1.00 KB,h,123,text/plain,0,u\n" {
		t.Errorf("readable = %q", readable)
	}
}

func TestGuessMime(t *testing.T) {
	cases := map[string]string{
		"a/b.png":   "image/png",
		"photo.JPG": "image/jpeg",
		"notes.txt": "text/plain",
		"clip.mp4":  "video/mp4",
		"dir/":      "",
		"noext":     "",
		"":          "",
	}
	for in, want := range cases {
		if got := guessMime(in); got != want {
			t.Errorf("guessMime(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"":                 "",
		"cdn.example.com/": "https://cdn.example.com",
		"http://x.com":     "http://x.com",
		"https://x.com/":   "https://x.com",
	}
	for in, want := range cases {
		if got := normalizeDomain(in); got != want {
			t.Errorf("normalizeDomain(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPrefixHelpers(t *testing.T) {
	if got := normalizePrefix("images"); got != "images/" {
		t.Errorf("normalizePrefix = %q", got)
	}
	if got := parentPrefix("a/b/c/"); got != "a/b/" {
		t.Errorf("parentPrefix = %q", got)
	}
	if got := baseName("a/b/c.txt"); got != "c.txt" {
		t.Errorf("baseName = %q", got)
	}
	if got := baseName("a/b/"); got != "b" {
		t.Errorf("baseName(dir) = %q, want b", got)
	}
	if got := (object{Key: "images/", Dir: true}).Name(); got != "images" {
		t.Errorf("dir Name() = %q, want images", got)
	}
	if got := (object{Key: "a/b/photo.png"}).Name(); got != "photo.png" {
		t.Errorf("file Name() = %q, want photo.png", got)
	}
}

func TestURIEncode(t *testing.T) {
	cases := map[string]string{
		"a b":      "a%20b",
		"a/b":      "a/b",
		"a+b":      "a%2Bb",
		"café.png": "caf%C3%A9.png",
	}
	for in, want := range cases {
		if got := uriEncode(in, false); got != want {
			t.Errorf("uriEncode(%q,false) = %q, want %q", in, got, want)
		}
	}
	if got := uriEncode("a/b", true); got != "a%2Fb" {
		t.Errorf("uriEncode(a/b,true) = %q", got)
	}
}

func TestRegionFromS3Host(t *testing.T) {
	cases := map[string]string{
		"s3.cn-south-1.qiniucs.com": "cn-south-1",
		"s3-cn-east-1.qiniucs.com":  "cn-east-1",
	}
	for in, want := range cases {
		if got := regionFromS3Host(in); got != want {
			t.Errorf("regionFromS3Host(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPresignGET(t *testing.T) {
	ep := s3Endpoint{Host: "s3.cn-south-1.qiniucs.com", Region: "cn-south-1"}
	u := presignGET(ep, "AKID", "SECRET", "ixibu", "a/b c.png", 15*time.Minute)
	for _, want := range []string{
		"https://s3.cn-south-1.qiniucs.com/ixibu/a/b%20c.png?",
		"X-Amz-Algorithm=AWS4-HMAC-SHA256",
		"X-Amz-Credential=AKID%2F",
		"%2Fcn-south-1%2Fs3%2Faws4_request",
		"X-Amz-SignedHeaders=host",
		"X-Amz-Signature=",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("presignGET missing %q in %s", want, u)
		}
	}
}

func TestRegionFromEndpoint(t *testing.T) {
	cases := map[string]string{
		"cos.ap-guangzhou.myqcloud.com":        "ap-guangzhou",
		"s3.oss-cn-hangzhou.aliyuncs.com":      "cn-hangzhou",
		"oss-cn-shenzhen.aliyuncs.com":         "cn-shenzhen",
		"https://cos.ap-beijing.myqcloud.com/": "ap-beijing",
		"example.com":                          "",
	}
	for in, want := range cases {
		if got := regionFromEndpoint(in); got != want {
			t.Errorf("regionFromEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
	if got := stripScheme("https://cos.ap-guangzhou.myqcloud.com/"); got != "cos.ap-guangzhou.myqcloud.com" {
		t.Errorf("stripScheme = %q", got)
	}
}

func TestNormalizeRegion(t *testing.T) {
	cases := []struct{ provider, in, want string }{
		{providerAliyun, "cn-hangzhou", "cn-hangzhou"},
		{providerAliyun, "oss-cn-hangzhou", "cn-hangzhou"},
		{providerAliyun, "oss-cn-hangzhou.aliyuncs.com", "cn-hangzhou"},
		{providerAliyun, "s3.oss-cn-hangzhou.aliyuncs.com", "cn-hangzhou"},
		{providerAliyun, "  cn-shanghai ", "cn-shanghai"},
		{providerTencent, "ap-guangzhou", "ap-guangzhou"},
		{providerTencent, "cos.ap-guangzhou.myqcloud.com", "ap-guangzhou"},
	}
	for _, c := range cases {
		if got := normalizeRegion(c.provider, c.in); got != c.want {
			t.Errorf("normalizeRegion(%q,%q) = %q, want %q", c.provider, c.in, got, c.want)
		}
	}
	// 带 "oss-" 前缀的地域不得变成 "oss-oss-..."。
	if got := ossEndpointFor(account{Provider: providerAliyun, Region: "oss-cn-hangzhou"}, "oss-cn-hangzhou"); got != "oss-cn-hangzhou.aliyuncs.com" {
		t.Errorf("endpointFor(region=oss-cn-hangzhou) = %q", got)
	}
	// 不含点的自定义端点视为地域，而非主机。
	if got := ossEndpointFor(account{Provider: providerAliyun, Endpoint: "oss-cn-hangzhou"}, ""); got != "oss-cn-hangzhou.aliyuncs.com" {
		t.Errorf("endpointFor(endpoint=oss-cn-hangzhou) = %q", got)
	}
	if got := ossBucketRegion(account{Provider: providerAliyun, Endpoint: "oss-cn-hangzhou"}, "any"); got != "cn-hangzhou" {
		t.Errorf("bucketRegion(endpoint=oss-cn-hangzhou) = %q", got)
	}
}

func TestRegionOptions(t *testing.T) {
	opts := regionOptions(providerAliyun, "", nil)
	if len(opts) != len(ossRegions) {
		t.Errorf("oss options = %d, want %d", len(opts), len(ossRegions))
	}
	// 拉取值与当前值合并，归一化并去重。
	opts = regionOptions(providerAliyun, "oss-cn-hangzhou", []string{"oss-ap-southeast-9", "cn-hangzhou"})
	seen := map[string]bool{}
	countHangzhou := 0
	for _, o := range opts {
		seen[o.Value] = true
		if o.Value == "cn-hangzhou" {
			countHangzhou++
		}
	}
	for _, want := range []string{"cn-hangzhou", "ap-southeast-9"} {
		if !seen[want] {
			t.Errorf("options missing %q", want)
		}
	}
	if countHangzhou != 1 {
		t.Errorf("cn-hangzhou appears %d times, want 1", countHangzhou)
	}
	if opts := regionOptions(providerTencent, "", nil); len(opts) != len(cosRegions) {
		t.Errorf("cos options = %d, want %d", len(opts), len(cosRegions))
	}
}

func TestPresignCompat(t *testing.T) {
	if got := presignCompat("", "cn-hangzhou", "ak", "sk", "b", "k", time.Hour); got != "" {
		t.Errorf("presignCompat without host = %q, want empty", got)
	}
	u := presignCompat("s3.oss-cn-hangzhou.aliyuncs.com", "cn-hangzhou", "AK", "SK", "mybucket", "a/b.png", time.Hour)
	for _, want := range []string{
		"https://mybucket.s3.oss-cn-hangzhou.aliyuncs.com/a/b.png?",
		"X-Amz-Algorithm=AWS4-HMAC-SHA256",
		"X-Amz-Signature=",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("presignCompat missing %q in %s", want, u)
		}
	}
}

func TestOssRegionName(t *testing.T) {
	if got := ossRegionName("oss-cn-hangzhou"); got != "cn-hangzhou" {
		t.Errorf("ossRegionName(oss-cn-hangzhou) = %q", got)
	}
	if got := ossRegionName("cn-shanghai"); got != "cn-shanghai" {
		t.Errorf("ossRegionName(cn-shanghai) = %q", got)
	}
}

func TestParseS3Time(t *testing.T) {
	want := time.Date(2009, 10, 12, 17, 50, 30, 0, time.UTC).Unix() * 10_000_000
	if got := st.ParseS3Time("2009-10-12T17:50:30.000Z"); got != want {
		t.Errorf("st.ParseS3Time(RFC3339) = %d, want %d", got, want)
	}
	if got := st.ParseS3Time("Wed, 12 Oct 2009 17:50:30 GMT"); got != want {
		t.Errorf("st.ParseS3Time(RFC1123) = %d, want %d", got, want)
	}
	if got := st.ParseS3Time(""); got != 0 {
		t.Errorf("st.ParseS3Time(empty) = %d, want 0", got)
	}
}

func TestBuildCosObjects(t *testing.T) {
	items := []cos.Object{
		{Key: "a/", Size: 0}, // own marker, dropped
		{Key: "a/x.png", Size: 10, ETag: "\"h1\"", LastModified: "2024-01-02T03:04:05Z"},
		{Key: "b/sib.png", Size: 20}, // sibling, dropped
	}
	objs, prefixes := st.BuildCosObjects("a/", items, []string{"a/sub/", "b/other/", "a/"})
	keys := make([]string, 0, len(objs))
	for _, o := range objs {
		keys = append(keys, o.Key)
	}
	sort.Strings(keys)
	if want := []string{"a/sub/", "a/x.png"}; !slices.Equal(keys, want) {
		t.Errorf("buildCosObjects keys = %v, want %v", keys, want)
	}
	if len(prefixes) != 1 || prefixes[0] != "a/sub/" {
		t.Errorf("buildCosObjects prefixes = %v", prefixes)
	}
}

func TestBuildOssObjects(t *testing.T) {
	lm := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	items := []oss.ObjectProperties{
		{Key: "a/x.png", Size: 10, ETag: "\"h1\"", LastModified: lm},
		{Key: "b/sib.png", Size: 20},
	}
	objs, prefixes := st.BuildOssObjects("a/", items, []string{"a/sub/"})
	keys := make([]string, 0, len(objs))
	for _, o := range objs {
		keys = append(keys, o.Key)
	}
	sort.Strings(keys)
	if want := []string{"a/sub/", "a/x.png"}; !slices.Equal(keys, want) {
		t.Errorf("buildOssObjects keys = %v, want %v", keys, want)
	}
	if len(prefixes) != 1 || prefixes[0] != "a/sub/" {
		t.Errorf("buildOssObjects prefixes = %v", prefixes)
	}
	for _, o := range objs {
		if o.Key == "a/x.png" && o.PutTime != lm.Unix()*10_000_000 {
			t.Errorf("buildOssObjects put time = %d", o.PutTime)
		}
	}
}

func TestNewClientByProvider(t *testing.T) {
	cases := []struct {
		a    account
		want string
	}{
		{account{Provider: providerQiniu}, providerQiniu},
		{account{Provider: providerTencent, Region: "ap-guangzhou"}, providerTencent},
		{account{Provider: providerAliyun, Region: "cn-hangzhou"}, providerAliyun},
	}
	for _, c := range cases {
		ad, ok := newClient(c.a, nil).(*clientAdapter)
		if !ok || ad.provider != c.want {
			t.Errorf("newClient(%s) provider = %v, want %s", c.want, ad, c.want)
		}
	}
	if got := cosHostFor(account{Provider: providerTencent, Region: "ap-guangzhou"}, "ap-guangzhou"); got != "cos.ap-guangzhou.myqcloud.com" {
		t.Errorf("cos serviceHost = %q", got)
	}
	if got := ossEndpointFor(account{Provider: providerAliyun, Region: "cn-hangzhou"}, "cn-hangzhou"); got != "oss-cn-hangzhou.aliyuncs.com" {
		t.Errorf("oss endpointFor = %q", got)
	}
}

func TestActiveIndex(t *testing.T) {
	accts := []account{{Name: "a", AK: "A"}, {Name: "b", AK: "B"}, {Name: "c", AK: "C"}}
	cases := []struct {
		ak   string
		idx  int
		want int
	}{
		{"C", 0, 2}, // remembered AK wins
		{"", 1, 1},  // falls back to the remembered index
		{"X", 9, 0}, // unknown AK and stale index -> first
		{"B", 2, 1}, // AK wins over a stale index
	}
	for _, c := range cases {
		if got := activeIndex(accts, c.ak, c.idx); got != c.want {
			t.Errorf("activeIndex(%q,%d) = %d, want %d", c.ak, c.idx, got, c.want)
		}
	}
	if got := activeIndex(nil, "A", 0); got != -1 {
		t.Errorf("activeIndex(empty) = %d, want -1", got)
	}
}

func TestChooseBucket(t *testing.T) {
	names := []string{"a", "b", "c"}
	cases := []struct{ remembered, current, want string }{
		{"b", "", "b"},  // remembered wins
		{"", "c", "c"},  // falls back to the current, still present
		{"z", "z", "a"}, // stale both -> first
		{"", "", "a"},   // nothing remembered -> first
	}
	for _, c := range cases {
		if got := chooseBucket(names, c.remembered, c.current); got != c.want {
			t.Errorf("chooseBucket(%q,%q) = %q, want %q", c.remembered, c.current, got, c.want)
		}
	}
	if got := chooseBucket(nil, "a", "b"); got != "" {
		t.Errorf("chooseBucket(empty) = %q, want empty", got)
	}
}

func TestAliyunEncode(t *testing.T) {
	cases := map[string]string{
		"a b":   "a%20b",
		"a+b":   "a%2Bb",
		"a/b":   "a%2Fb",
		"~-_.:": "~-_.%3A",
	}
	for in, want := range cases {
		if got := aliyunEncode(in); got != want {
			t.Errorf("aliyunEncode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestACLLabelKey(t *testing.T) {
	cases := map[string]string{
		"private":           "acl.private",
		"public-read":       "acl.publicRead",
		"public-read-write": "acl.publicReadWrite",
		"":                  "acl.default",
		"weird":             "acl.default",
	}
	for in, want := range cases {
		if got := aclLabelKey(in); got != want {
			t.Errorf("aclLabelKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCSVField(t *testing.T) {
	cases := map[string]string{
		"a":    "a",
		"a,b":  "\"a,b\"",
		"a\"b": "\"a\"\"b\"",
		"a\nb": "\"a\nb\"",
	}
	for in, want := range cases {
		if got := csvField(in); got != want {
			t.Errorf("csvField(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBucketInfoHelpers(t *testing.T) {
	if got := bucketCreatedTime(0); got != "—" {
		t.Errorf("bucketCreatedTime(0) = %q, want —", got)
	}
	if got := orDash("  "); got != "—" {
		t.Errorf("orDash(blank) = %q, want —", got)
	}
	if got := orDash("x"); got != "x" {
		t.Errorf("orDash(x) = %q, want x", got)
	}
}

func TestProviderCode(t *testing.T) {
	cases := map[string]string{
		"":          providerQiniu,
		"qiniu":     providerQiniu,
		"tencent":   providerTencent,
		"aliyun":    providerAliyun,
		"something": providerQiniu,
	}
	for in, want := range cases {
		if got := providerCode(in); got != want {
			t.Errorf("providerCode(%q) = %q, want %q", in, got, want)
		}
	}
	if providerLabel(providerTencent) != "provider.tencent" {
		t.Errorf("providerLabel(tencent) = %q", providerLabel(providerTencent))
	}
}

func TestIsPreviewText(t *testing.T) {
	cases := []struct {
		o    object
		want bool
	}{
		{object{Key: "a/", Dir: true}, false},
		{object{Key: "notes.txt"}, true},
		{object{Key: "main.go"}, true},
		{object{Key: "data.json"}, true},
		{object{Key: "page.html"}, true},
		{object{Key: "README.md"}, true},
		{object{Key: "conf.yaml"}, true},
		{object{Key: "run.log"}, true},
		{object{Key: "table.csv"}, true},
		{object{Key: "table.tsv"}, true},
		{object{Key: "query.sql"}, true},
		{object{Key: "main.zig"}, true},
		{object{Key: "doc.rst"}, true},
		{object{Key: "server.pem"}, true},
		{object{Key: "client.key"}, true},
		{object{Key: "cert.p12"}, false},
		{object{Key: "noext", Mime: "text/plain"}, true},
		{object{Key: "photo.png"}, false},
		{object{Key: "movie.mp4"}, false},
		{object{Key: "book.xlsx"}, false},
		{object{Key: "archive.zip"}, false},
		{object{Key: "unknown.zzz"}, false},
	}
	for _, c := range cases {
		if got := isPreviewText(c.o); got != c.want {
			t.Errorf("isPreviewText(%+v) = %v, want %v", c.o, got, c.want)
		}
	}
}

func TestExtKind(t *testing.T) {
	cases := map[string]string{
		"a/photo.PNG": "image",
		"movie.mp4":   "video",
		"song.flac":   "audio",
		"doc.pdf":     "pdf",
		"data.json":   "json",
		"page.html":   "xml",
		"main.go":     "code",
		"main.zig":    "code",
		"query.sql":   "code",
		"app.sol":     "code",
		"script.tcl":  "code",
		"doc.rst":     "text",
		"conf.tf":     "config",
		"notes.ipynb": "text",
		"book.xlsx":   "spreadsheet",
		"report.docx": "doc",
		"slides.pptx": "presentation",
		"novel.epub":  "ebook",
		"icons.svgz":  "image",
		"data.jsonld": "json",
		"feed.rss":    "xml",
		"meet.ics":    "calendar",
		"card.vcf":    "contact",
		"mod.wasm":    "app",
		"lib.class":   "app",
		"bundle.zip":  "archive",
		"font.woff2":  "font",
		"setup.dmg":   "archive",
		"app.db":      "database",
		"server.pem":  "text",
		"client.key":  "text",
		"cert.p12":    "key",
		"redis.conf":  "config",
		"run.log":     "log",
		"deploy.sh":   "script",
		"README.md":   "markdown",
		"notes.txt":   "text",
		"unknown.zzz": "other",
		"noext":       "other",
	}
	for in, want := range cases {
		if got := extKind(in); got != want {
			t.Errorf("extKind(%q) = %q, want %q", in, got, want)
		}
	}
	if !isTextKind("json") || isTextKind("doc") || !isInlineKind("image") || isInlineKind("archive") {
		t.Error("isTextKind/isInlineKind misclassified")
	}
}

func TestInPrefix(t *testing.T) {
	cases := []struct {
		key, prefix string
		want        bool
	}{
		{"a/", "a/", false},    // the directory's own marker
		{"a/x", "a/", true},    // a file in it
		{"a/sub/", "a/", true}, // a sub-directory
		{"b/y", "a/", false},   // a sibling
		{"a", "a/", false},     // "a" is not under "a/"
		{"x", "", true},        // anything is under root
		{"a/", "", true},       // a top-level directory
		{"", "a/", false},      // empty key
		{"", "", false},        // empty key at root
	}
	for _, c := range cases {
		if got := inPrefix(c.key, c.prefix); got != c.want {
			t.Errorf("inPrefix(%q,%q) = %v, want %v", c.key, c.prefix, got, c.want)
		}
	}
}

func TestChildDirs(t *testing.T) {
	got := childDirs("a/", []string{"a/", "a/x/", "a/y/", "b/", "a/x/", "", "a"})
	want := []string{"a/x/", "a/y/"}
	if !slices.Equal(got, want) {
		t.Errorf("childDirs(a/) = %v, want %v", got, want)
	}
	got = childDirs("", []string{"a/", "b/", "a/", "", "c"})
	want = []string{"a/", "b/", "c"}
	if !slices.Equal(got, want) {
		t.Errorf("childDirs(root) = %v, want %v", got, want)
	}
	if got := childDirs("a/", nil); len(got) != 0 {
		t.Errorf("childDirs(empty) = %v, want none", got)
	}
}

func TestBuildObjects(t *testing.T) {
	items := []storage.ListItem{
		{Key: "a/", Fsize: 0}, // own marker, dropped
		{Key: "a/x.png", Fsize: 10},
		{Key: "a/sub/", Fsize: 0},     // directory marker item
		{Key: "b/sib.png", Fsize: 20}, // sibling, dropped
		{Key: "", Fsize: 0},           // empty, dropped
	}
	prefixes := []string{"a/child/", "b/other/", "a/", "a/child/"}
	objs := st.BuildObjects("a/", items, prefixes)
	keys := make([]string, 0, len(objs))
	for _, o := range objs {
		keys = append(keys, o.Key)
		if o.Key == "a/" {
			t.Errorf("own marker leaked into objects")
		}
		if strings.HasPrefix(o.Key, "b/") {
			t.Errorf("sibling %q leaked into objects", o.Key)
		}
	}
	sort.Strings(keys)
	want := []string{"a/child/", "a/sub/", "a/x.png"}
	if !slices.Equal(keys, want) {
		t.Errorf("buildObjects keys = %v, want %v", keys, want)
	}
	for _, o := range objs {
		if (o.Key == "a/child/" || o.Key == "a/sub/") && !o.Dir {
			t.Errorf("%q should be a directory", o.Key)
		}
		if o.Key == "a/x.png" && o.Dir {
			t.Errorf("%q should not be a directory", o.Key)
		}
	}
}

// TestFileRowsFollowData 守护文件列表的响应性：各行必须
// 在目录对象变化时跟随（即切换时
// 显示上一个目录的 bug）。
func TestFileRowsFollowData(t *testing.T) {
	var data *core.Signal[[]object]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		data = core.NewSignalFunc(cx, []object{{Key: "a/", Dir: true}, {Key: "b/", Dir: true}}, nil)
		return core.View{Style: core.Style{Width: core.Pt(600), Height: core.Pt(300)}, Children: []core.Node{
			core.Scroll{Style: core.Style{FlexGrow: 1}, Children: []core.Node{core.Each(
				func() []object { return data.Get() },
				func(o object) string { return o.Key },
				func(row *core.Scope, item func() object, _ func() int) core.Node {
					return core.Text{Content: item().Name(), TestID: "row"}
				},
			)}},
		}}
	})
	app.Post(func() {
		data.Set([]object{{Key: "eden/2022/", Dir: true}, {Key: "eden/2023/", Dir: true}, {Key: "eden/zip/", Dir: true}})
	})
	app.WaitFor("text:2022", time.Second)
	if !app.Exists("text:2022") || !app.Exists("text:zip") {
		t.Fatal("rows did not follow the new data")
	}
	if app.Exists("text:a") {
		t.Fatal("previous directory's row still shown")
	}
}

// TestBucketListLongNameAndOverflow 守护侧栏桶列表，防止
// 超长名称（正常名的 5 倍）与超多桶数：各行
// 必须留在面板内（长名尾部省略），列表必须
// 滚动而非溢出。
func TestBucketListLongNameAndOverflow(t *testing.T) {
	long := strings.Repeat("bucket-name-", 25) // ~300 chars, ~5x a normal name
	const panel, panelH, count = 248, 400, 200
	buckets := make([]string, count)
	for i := range buckets {
		buckets[i] = fmt.Sprintf("bucket-%03d-%s", i, long)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(panel), Height: core.Pt(panelH), Direction: core.Column},
			Children: []core.Node{core.Scroll{TestID: "buckets", Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, Children: []core.Node{
				core.Each(
					func() []string { return buckets },
					func(s string) string { return s },
					func(row *core.Scope, item func() string, index func() int) core.Node {
						return core.View{TestID: "row", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0), Padding: core.Symmetric(7, 10)},
							Children: []core.Node{
								ui.IconOf(lucide.Folder, 16, fileColor("dir")),
								core.Text{TestID: "name", Content: item(), MaxLines: 1, EllipsizeMode: core.EllipsizeTail,
									Style: ui.TypeBody.Merge(core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0)})},
							}}
					},
				),
			}}},
		}
	})
	scroll := app.WaitFor("id:buckets", time.Second)
	if h := scroll.Bounds().Size.Height; h > panelH+1 {
		t.Errorf("bucket panel height %v exceeds %d (content would overflow)", h, panelH)
	}
	rows := app.Query("id:row")
	if len(rows) != count {
		t.Fatalf("rows = %d, want %d", len(rows), count)
	}
	for _, r := range rows[:min(5, len(rows))] {
		if w := r.Bounds().Size.Width; w > panel {
			t.Errorf("row width %v exceeds panel %d", w, panel)
		}
	}
	names := app.Query("id:name")
	if len(names) == 0 {
		t.Fatal("no name views")
	}
	if w := names[0].Bounds().Size.Width; w > panel {
		t.Errorf("name width %v exceeds panel %d", w, panel)
	}
	// 列表会滚动：桶很多时内容高于
	// 面板，滚动会把行上移。
	before := rows[0].Bounds().Origin.Y
	app.ScrollTo("id:buckets", core.Point{Y: 400})
	after := app.Query("id:row")
	if len(after) == 0 {
		t.Fatal("no rows after scroll")
	}
	if after[0].Bounds().Origin.Y >= before {
		t.Errorf("bucket list did not scroll: first row y %v -> %v", before, after[0].Bounds().Origin.Y)
	}
}

// TestRowsFollowItemChange 守护用响应式
// ContentFunc（读取 item）构建的行会跟随就地变更，
// 正如上传列表的状态那样。
func TestRowsFollowItemChange(t *testing.T) {
	type task struct {
		ID    int
		Name  string
		State string
	}
	var items *core.Signal[[]task]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		items = core.NewSignalFunc(cx, []task{{1, "a.zip", "等待"}}, nil)
		return core.View{Style: core.Style{Width: core.Pt(500), Height: core.Pt(200)}, Children: []core.Node{core.Each(
			func() []task { return items.Get() },
			func(t task) int { return t.ID },
			func(row *core.Scope, item func() task, _ func() int) core.Node {
				return core.Text{ContentFunc: func() string { return item().State }, TestID: "st"}
			},
		)}}
	})
	app.WaitFor("text:等待", time.Second)
	app.Post(func() { items.Set([]task{{1, "a.zip", "上传中"}}) })
	app.WaitFor("text:上传中", time.Second)
	if app.Exists("text:等待") {
		t.Fatal("status did not update on item change")
	}
}

func TestNormalizeLang(t *testing.T) {
	cases := map[string]string{
		"zh-Hans": "zh", "zh_CN": "zh", "en-US": "en", "ja": "ja",
		"KO": "ko", "de-DE": "de", "fr": "fr", "pt-BR": "pt",
		"ru": "ru", "pl": "pl", "fa": "fa", "ar-EG": "ar", "es": "en", "": "en",
	}
	for in, want := range cases {
		if got := normalizeLang(in); got != want {
			t.Errorf("normalizeLang(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTranslate(t *testing.T) {
	if got := translate("zh", "action.upload"); got != "上传" {
		t.Errorf("zh action.upload = %q", got)
	}
	if got := translate("en", "action.upload"); got != "Upload" {
		t.Errorf("en action.upload = %q", got)
	}
	if got := translate("ja", "action.upload"); got != "アップロード" {
		t.Errorf("ja action.upload = %q", got)
	}
	if got := translate("ar", "action.upload"); got != "رفع" {
		t.Errorf("ar action.upload = %q", got)
	}
	if got := translate("en", "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key should fall back to the key, got %q", got)
	}
	if got := translate("xx", "action.upload"); got != "上传" {
		t.Errorf("unknown lang should fall back to the source, got %q", got)
	}
}

func TestCatalogComplete(t *testing.T) {
	if len(catalog) != len(appLanguages) {
		t.Fatalf("catalog has %d languages, want %d", len(catalog), len(appLanguages))
	}
	src := catalog[sourceLang]
	if len(src) == 0 {
		t.Fatal("source catalog is empty")
	}
	for _, l := range appLanguages {
		m := catalog[l.Tag]
		if len(m) != len(src) {
			t.Errorf("language %s has %d messages, want %d", l.Tag, len(m), len(src))
		}
		for k, v := range m {
			if k == "" || v == "" {
				t.Errorf("%s has an empty key or message", l.Tag)
			}
			if _, ok := src[k]; !ok {
				t.Errorf("%s has key %q not in the source", l.Tag, k)
			}
		}
	}
}

func TestSyncStateOf(t *testing.T) {
	cases := []struct {
		e      syncEntry
		byTime bool
		want   string
	}{
		{syncEntry{HasLocal: true}, false, "仅本地"},
		{syncEntry{HasRemote: true}, false, "仅远端"},
		{syncEntry{HasLocal: true, HasRemote: true, LocalSize: 1, RemoteSize: 2}, false, "不同"},
		{syncEntry{HasLocal: true, HasRemote: true, LocalSize: 5, RemoteSize: 5}, false, "相同"},
		{syncEntry{HasLocal: true, HasRemote: true, LocalSize: 5, RemoteSize: 5, LocalTime: 100, RemoteTime: 200}, true, "不同"},
		{syncEntry{HasLocal: true, HasRemote: true, LocalSize: 5, RemoteSize: 5, LocalTime: 100, RemoteTime: 101}, true, "相同"},
	}
	for _, c := range cases {
		if got := syncStateOf(c.e, c.byTime); got != c.want {
			t.Errorf("syncStateOf(%+v, byTime=%v) = %q, want %q", c.e, c.byTime, got, c.want)
		}
	}
}

func TestSyncFilters(t *testing.T) {
	if !syncMatch("a/b.jpg", "", "") {
		t.Error("no filters should match")
	}
	if syncMatch("a/b.jpg", "*.png", "") {
		t.Error("include *.png should not match b.jpg")
	}
	if !syncMatch("a/b.jpg", "*.jpg", "") {
		t.Error("include *.jpg should match b.jpg")
	}
	if syncMatch("a/b.tmp", "", "*.tmp") {
		t.Error("exclude *.tmp should drop b.tmp")
	}
	if !syncMatch("a/b.tmp", "", "*.log") {
		t.Error("exclude *.log should keep b.tmp")
	}
	if !hasHiddenSegment(".git/config") {
		t.Error(".git/config is hidden")
	}
	if hasHiddenSegment("a/b.txt") {
		t.Error("a/b.txt is not hidden")
	}
}
