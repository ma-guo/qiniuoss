package storage

import (
	"fmt"
	"mime"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// 应用管理的对象存储后端厂商码：七牛
// Kodo（自带 SDK）以及 S3 兼容的腾讯 COS、阿里 OSS。
const (
	ProviderQiniu   = "qiniu"
	ProviderTencent = "tencent"
	ProviderAliyun  = "aliyun"
)

// providerLabel 是厂商名称的翻译键；视图层
// 再用 s.t 取译文。
func ProviderLabel(p string) string {
	switch p {
	case ProviderTencent:
		return "provider.tencent"
	case ProviderAliyun:
		return "provider.aliyun"
	default:
		return "provider.qiniu"
	}
}

// providerCode 归一化存储的厂商取值，缺省为七牛。
func ProviderCode(p string) string {
	switch p {
	case ProviderTencent, ProviderAliyun:
		return p
	default:
		return ProviderQiniu
	}
}

// account 是某个对象存储厂商的一组凭证，并记录
// 应用为每个桶选用、用于预览与下载的 CDN 域名。
type Account struct {
	// Provider 取 qiniu（为空时缺省）、tencent 或 aliyun。
	Provider string            `json:"provider,omitempty"`
	Name     string            `json:"name"`
	AK       string            `json:"ak"`
	SK       string            `json:"sk"`
	Domains  map[string]string `json:"domains,omitempty"`
	// Region 是腾讯 COS 或阿里 OSS 账户的 S3 兼容地域
	// （如 ap-guangzhou / cn-hangzhou）；七牛则另行推导。
	Region string `json:"region,omitempty"`
	// Endpoint 覆盖厂商默认的 S3 兼容主机；留空则
	// 从 Region 推导。
	Endpoint string `json:"endpoint,omitempty"`
	// S3AccessKey 与 S3SecretKey 是 S3 兼容密钥（在
	// 七牛控制台创建），用于在没有绑定域名时读取对象。
	S3AccessKey string `json:"s3_ak,omitempty"`
	S3SecretKey string `json:"s3_sk,omitempty"`
	// S3Endpoint 与 S3Region 覆盖自动发现的七牛 S3 主机；
	// 留空则按桶的地域自动发现。
	S3Endpoint string `json:"s3_endpoint,omitempty"`
	S3Region   string `json:"s3_region,omitempty"`
}

// object 是桶列表中的一项。Dir 标记公共前缀或一个
// 以 “/” 结尾的目录占位对象。
type Object struct {
	Key     string
	Size    int64
	Hash    string
	Mime    string
	PutTime int64
	// Class 是厂商返回的存储类型标识：七牛为数字级别
	// 码（"0".."4"），OSS/COS 为类名（"Standard"、"STANDARD_IA"…）。
	Class   string
	EndUser string
	Dir     bool
}

func (o Object) Name() string {
	return BaseName(o.Key)
}

// childDirs 把列表结果里的公共前缀过滤为该前缀的直接子
// 目录，去掉前缀自身的占位、重复项以及
// 前缀之外的项，并排序。目录树与
// 文件列表都只在这里构造子目录。
func ChildDirs(prefix string, raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, p := range raw {
		if !InPrefix(p, prefix) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// baseName 是最后一段路径，忽略目录的结尾
// 斜杠："a/b/c.txt" 得 "c.txt"，"a/b/" 得 "b"。
func BaseName(key string) string {
	key = strings.TrimSuffix(key, "/")
	if key == "" {
		return ""
	}
	if i := strings.LastIndex(key, "/"); i >= 0 {
		return key[i+1:]
	}
	return key
}

func ParentPrefix(prefix string) string {
	p := strings.TrimSuffix(prefix, "/")
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i+1]
	}
	return ""
}

func JoinPrefix(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + key
}

func NormalizePrefix(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, "/")
	if p != "" && !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p
}

// humanSize 以 1024 进制单位书写字节数。
func HumanSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB", "PB"}
	v := float64(n)
	for _, u := range units {
		v /= 1024
		if v < 1024 {
			return fmt.Sprintf("%.2f %s", v, u)
		}
	}
	return fmt.Sprintf("%.2f EB", v/1024)
}

func DisplaySize(n int64, readable bool) string {
	if readable {
		return HumanSize(n)
	}
	return strconv.FormatInt(n, 10)
}

// formatPutTime 以本地时间格式化七牛的 100 纳秒时间戳。
func FormatPutTime(putTime int64) string {
	if putTime <= 0 {
		return "-"
	}
	t := time.Unix(putTime/10_000_000, 0)
	return t.Format("2006-01-02 15:04:05")
}

// parseTime 解析几种常见日期/时间写法。只有日期没有时间时
// 视为当天零时。
func ParseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	layouts := []string{
		"2006-01-02-15-04-05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法识别的时间 %q，请使用 yyyy-mm-dd-hh-MM-ss 或 yyyy-mm-dd", s)
}

// parseSize 解析字节数，或带 K/M/G/T 的数字（1024 进制）。
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, nil
	}
	mult := int64(1)
	if i := strings.IndexAny(s, "kmgt"); i >= 0 {
		switch s[i] {
		case 'k':
			mult = 1 << 10
		case 'm':
			mult = 1 << 20
		case 'g':
			mult = 1 << 30
		case 't':
			mult = 1 << 40
		}
		s = strings.TrimSpace(s[:i] + s[i+1:])
	}
	s = strings.TrimSuffix(s, "b")
	n, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("无法识别的大小 %q", s)
	}
	return int64(n * float64(mult)), nil
}

func SplitList(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == '，' || r == '\n' || r == ' ' || r == '\t'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func MatchMime(pattern, mime string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	m := strings.ToLower(mime)
	if p == "" {
		return true
	}
	switch {
	case p == "*" || p == "*/*":
		return true
	case strings.HasSuffix(p, "/*"):
		return strings.HasPrefix(m, strings.TrimSuffix(p, "*"))
	case strings.HasSuffix(p, "/"):
		return strings.HasPrefix(m, p)
	default:
		return m == p || strings.Contains(m, p)
	}
}

type SearchFilters struct {
	Prefix      string
	Suffixes    []string
	Mimes       []string
	Classes     []string
	MinSize     int64
	MaxSize     int64
	Start       time.Time
	End         time.Time
	IncludeDirs bool
}

func (f SearchFilters) Match(o Object) bool {
	if o.Dir && !f.IncludeDirs {
		return false
	}
	if f.Prefix != "" && !strings.HasPrefix(o.Key, f.Prefix) {
		return false
	}
	if len(f.Suffixes) > 0 {
		lower := strings.ToLower(o.Key)
		ok := false
		for _, s := range f.Suffixes {
			s = strings.ToLower(strings.TrimSpace(s))
			s = strings.TrimPrefix(s, ".")
			if s == "" {
				continue
			}
			if strings.HasSuffix(lower, "."+s) || strings.HasSuffix(lower, s) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if len(f.Mimes) > 0 {
		ok := false
		for _, p := range f.Mimes {
			if MatchMime(p, o.Mime) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if len(f.Classes) > 0 {
		ok := false
		for _, c := range f.Classes {
			if strings.EqualFold(c, o.Class) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if f.MinSize > 0 && o.Size < f.MinSize {
		return false
	}
	if f.MaxSize > 0 && o.Size > f.MaxSize {
		return false
	}
	if !f.Start.IsZero() || !f.End.IsZero() {
		t := time.Unix(o.PutTime/10_000_000, 0)
		if !f.Start.IsZero() && t.Before(f.Start) {
			return false
		}
		if !f.End.IsZero() && !t.Before(f.End) {
			return false
		}
	}
	return true
}

// buildListText 把结果渲染为制表符分隔的行（可选
// 表头），供导出使用。
func BuildListText(results []Object, sep string, readable, header bool) string {
	if sep == "" {
		sep = "\t"
	}
	var b strings.Builder
	if header {
		b.WriteString(strings.Join([]string{"Key", "FileSize", "Hash", "PutTime", "MimeType", "StorageClass", "EndUser"}, sep))
		b.WriteString("\n")
	}
	for _, o := range results {
		fields := []string{
			o.Key,
			DisplaySize(o.Size, readable),
			o.Hash,
			strconv.FormatInt(o.PutTime, 10),
			o.Mime,
			o.Class,
			o.EndUser,
		}
		b.WriteString(strings.Join(fields, sep))
		b.WriteString("\n")
	}
	return b.String()
}

func NormalizeDomain(d string) string {
	d = strings.TrimSpace(d)
	d = strings.TrimSuffix(d, "/")
	if d == "" {
		return ""
	}
	if !strings.HasPrefix(d, "http://") && !strings.HasPrefix(d, "https://") {
		d = "https://" + d
	}
	return d
}

// guessMime 按键的扩展名推断媒体类型。那些
// 列表结果不带内容类型的厂商（腾讯 COS、阿里 OSS）用它
// 填充文件列表的类型列；它不是服务端存储的类型。
func GuessMime(key string) string {
	if key == "" || strings.HasSuffix(key, "/") {
		return ""
	}
	if t := mime.TypeByExtension(strings.ToLower(filepath.Ext(key))); t != "" {
		if i := strings.IndexByte(t, ';'); i >= 0 {
			t = strings.TrimSpace(t[:i])
		}
		return t
	}
	return ""
}

// objectKind 把对象归入一个文件类别，用于挑选
// 其图标与预览。先看扩展名，再看 MIME 类型。
func ObjectKind(o Object) string {
	if k := ExtKind(o.Key); k != "other" {
		return k
	}
	if k := MimeKind(o.Mime); k != "other" {
		return k
	}
	return "other"
}

// isTextKind 报告某类别的内容是否为可内联显示的文本。
func IsTextKind(kind string) bool {
	switch kind {
	case "text", "code", "json", "xml", "markdown", "config", "log", "script":
		return true
	}
	return false
}

// isInlineKind 报告某类别能否在对话框内预览。
func IsInlineKind(kind string) bool {
	return kind == "image" || kind == "video" || IsTextKind(kind)
}

// isPreviewText 报告预览是否把对象当作文本显示：
// 文本类扩展名、text/* 媒体类型，或纯文本表格
// （CSV/TSV），即使其类别并非恰为 "text"。
func IsPreviewText(o Object) bool {
	if o.Dir {
		return false
	}
	if IsTextKind(ObjectKind(o)) {
		return true
	}
	if strings.HasPrefix(strings.ToLower(o.Mime), "text/") {
		return true
	}
	switch strings.ToLower(filepath.Ext(o.Key)) {
	case ".csv", ".tsv":
		return true
	}
	return false
}

func ExtKind(key string) string {
	key = strings.ToLower(key)
	i := strings.LastIndex(key, ".")
	if i < 0 {
		return "other"
	}
	switch key[i:] {
	// 图片
	case ".jpg", ".jpeg", ".jpe", ".png", ".gif", ".webp", ".avif", ".bmp", ".tif", ".tiff",
		".svg", ".svgz", ".ico", ".heic", ".heif", ".apng", ".ai":
		return "image"
	// 视频
	case ".mp4", ".mp4v", ".m4v", ".webm", ".ogv", ".mov", ".avi", ".mkv", ".wmv", ".flv",
		".mpeg", ".mpg", ".3gp", ".3g2", ".m2ts", ".mts":
		return "video"
	// 音频
	case ".mp3", ".wav", ".ogg", ".oga", ".opus", ".m4a", ".aac", ".flac", ".mid", ".midi",
		".weba", ".amr", ".aiff", ".aif", ".wma":
		return "audio"
	case ".pdf":
		return "pdf"
	// json
	case ".json", ".jsonld", ".geojson", ".map":
		return "json"
	// xml / 标记
	case ".xml", ".html", ".htm", ".xhtml", ".xhtm", ".rss", ".atom":
		return "xml"
	// 代码
	case ".css", ".scss", ".sass", ".less", ".js", ".mjs", ".cjs", ".jsx", ".ts", ".tsx", ".vue",
		".go", ".py", ".pyw", ".rb", ".php", ".java", ".kt", ".kts", ".scala", ".rs", ".c", ".h",
		".cc", ".cpp", ".cxx", ".hpp", ".hxx", ".cs", ".swift", ".m", ".mm", ".lua", ".dart", ".r",
		".pl", ".pm", ".ex", ".exs", ".erl", ".hrl", ".hs", ".clj", ".cljs", ".groovy", ".sql",
		".proto", ".graphql", ".gql", ".asm", ".s", ".vb", ".pas", ".fs", ".fsi", ".fsx",
		".zig", ".nim", ".nims", ".cr", ".jl", ".elm", ".purs", ".sol", ".v", ".sv", ".svh",
		".vhd", ".vhdl", ".raku", ".rakumod", ".p6", ".tcl", ".awk", ".lisp", ".lsp", ".cl",
		".el", ".scm", ".ss", ".rkt", ".ml", ".mli", ".mll", ".mly", ".d", ".di", ".gleam",
		".odin", ".nu", ".nushell", ".ahk", ".applescript", ".f90", ".f95", ".f03", ".f08",
		".for", ".cob", ".cbl", ".ada", ".adb", ".ads", ".pp", ".q", ".ktm",
		".cshtml", ".razor", ".svelte", ".astro", ".mermaid", ".mmd", ".tla":
		return "code"
	// 表格
	case ".csv", ".tsv", ".xls", ".xlsx", ".ods", ".numbers":
		return "spreadsheet"
	// 文档
	case ".doc", ".docx", ".odt", ".rtf", ".pages", ".wps", ".dot", ".ps", ".eps", ".one":
		return "doc"
	// 演示
	case ".ppt", ".pptx", ".odp", ".dps":
		return "presentation"
	// 电子书
	case ".epub", ".mobi", ".azw", ".azw3", ".fb2":
		return "ebook"
	// 压缩包 / 磁盘镜像
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".bz2", ".tbz2", ".xz", ".txz", ".zst",
		".lz4", ".iso", ".cab", ".dmg":
		return "archive"
	// 字体
	case ".ttf", ".otf", ".woff", ".woff2", ".eot", ".ttc", ".fon":
		return "font"
	// 可执行文件 / 运行时
	case ".exe", ".msi", ".apk", ".ipa", ".deb", ".rpm", ".pkg", ".bin", ".jar", ".war",
		".class", ".wasm", ".appimage":
		return "app"
	case ".db", ".sqlite", ".sqlite3", ".mdb", ".accdb":
		return "database"
	case ".p12", ".pfx", ".gpg", ".der":
		return "key"
	case ".ini", ".conf", ".cfg", ".toml", ".yaml", ".yml", ".env", ".properties", ".plist", ".lock",
		".tf", ".tfvars", ".hcl", ".nix", ".gradle", ".cmake", ".editorconfig", ".bicep", ".mk", ".mak",
		".gitignore", ".gitattributes", ".dockerignore":
		return "config"
	case ".log":
		return "log"
	case ".sh", ".bash", ".zsh", ".fish", ".bat", ".cmd", ".ps1", ".psm1", ".vbs":
		return "script"
	case ".md", ".markdown", ".mdx":
		return "markdown"
	case ".ics", ".ical":
		return "calendar"
	case ".vcf", ".vcard":
		return "contact"
	case ".txt", ".text", ".nfo", ".srt", ".vtt", ".cue",
		".tex", ".latex", ".bib", ".rst", ".org", ".adoc", ".asciidoc", ".textile", ".ipynb",
		".pem", ".key", ".crt", ".cer", ".csr", ".pub", ".asc":
		return "text"
	}
	return "other"
}

func MimeKind(mime string) string {
	m := strings.ToLower(strings.TrimSpace(mime))
	if m == "" {
		return "other"
	}
	switch {
	case strings.HasPrefix(m, "image/"):
		return "image"
	case strings.HasPrefix(m, "video/"):
		return "video"
	case strings.HasPrefix(m, "audio/"):
		return "audio"
	case strings.Contains(m, "json"):
		return "json"
	case strings.Contains(m, "pdf"):
		return "pdf"
	case strings.Contains(m, "zip"), strings.Contains(m, "compress"), strings.Contains(m, "tar"),
		strings.Contains(m, "rar"), strings.Contains(m, "7z"):
		return "archive"
	case strings.Contains(m, "word"), strings.Contains(m, "opendocument.text"), strings.Contains(m, "rtf"):
		return "doc"
	case strings.Contains(m, "excel"), strings.Contains(m, "spreadsheet"), strings.Contains(m, "csv"):
		return "spreadsheet"
	case strings.Contains(m, "presentation"), strings.Contains(m, "powerpoint"):
		return "presentation"
	case strings.HasPrefix(m, "font/"), strings.Contains(m, "font"):
		return "font"
	case strings.Contains(m, "xml"), strings.Contains(m, "html"):
		return "xml"
	case strings.Contains(m, "javascript"), strings.Contains(m, "ecmascript"):
		return "code"
	case strings.HasPrefix(m, "text/"):
		return "text"
	default:
		return "other"
	}
}

func SortObjects(objs []Object) {
	sort.SliceStable(objs, func(i, j int) bool {
		a, b := objs[i], objs[j]
		if a.Dir != b.Dir {
			return a.Dir
		}
		return strings.ToLower(a.Key) < strings.ToLower(b.Key)
	})
}
