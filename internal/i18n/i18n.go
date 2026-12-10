// Package i18n 负责应用的多语言：加载内嵌的 translations/*.yaml，
// 按语言查询消息。
package i18n

import (
	"embed"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed translations/*.yaml
var translationFiles embed.FS

// LangInfo 是应用可显示的一种语言：标签与自身的名称。
type LangInfo struct {
	Tag  string
	Name string
}

// AppLanguages 是应用支持的语言列表。每种语言对应一个
// translations/<tag>.yaml，键为代码里使用的英文语义键。
var AppLanguages = []LangInfo{
	{"zh", "中文"},
	{"en", "English"},
	{"ja", "日本語"},
	{"ko", "한국어"},
	{"de", "Deutsch"},
	{"fr", "Français"},
	{"pt", "Português"},
	{"ru", "Русский"},
	{"pl", "Polski"},
	{"fa", "فارسی"},
	{"ar", "العربية"},
}

// SourceLang 是消息的源语言，也是另一种语言缺少某键时的回退语言。
const SourceLang = "zh"

// NormalizeLang 把 BCP 47 标签映射到 AppLanguages 之一，不支持时返回 "en"。
func NormalizeLang(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(t, "-_"); i >= 0 {
		t = t[:i]
	}
	for _, l := range AppLanguages {
		if l.Tag == t {
			return t
		}
	}
	return "en"
}

// Translate 把消息键翻译成指定语言。请求的语言缺少该键时回退到源语言，
// 再回退到键本身。
func Translate(lang, key string) string {
	if m := catalog[lang]; m != nil {
		if v, ok := m[key]; ok && v != "" {
			return v
		}
	}
	if m := catalog[SourceLang]; m != nil {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return key
}

// Tf 先翻译再格式化；翻译文本里保留 fmt 的占位符。
func Tf(lang, key string, args ...any) string {
	return fmt.Sprintf(Translate(lang, key), args...)
}

// Catalog 返回已加载的目录（语言 → 键 → 译文），供测试与桥接使用。
func Catalog() map[string]map[string]string { return catalog }

// catalog 是 语言 → 消息键 → 译文，启动时从内嵌的 translations/*.yaml 读入。
var catalog = loadCatalog()

func loadCatalog() map[string]map[string]string {
	out := make(map[string]map[string]string)
	entries, err := translationFiles.ReadDir("translations")
	if err != nil {
		panic("i18n: " + err.Error())
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		lang := strings.TrimSuffix(e.Name(), ".yaml")
		data, err := translationFiles.ReadFile("translations/" + e.Name())
		if err != nil {
			panic("i18n: " + err.Error())
		}
		m := map[string]string{}
		if err := yaml.Unmarshal(data, &m); err != nil {
			panic(fmt.Sprintf("i18n: translations/%s: %v", e.Name(), err))
		}
		out[lang] = m
	}
	return out
}
