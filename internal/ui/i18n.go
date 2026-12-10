package ui

import (
	appi18n "com.maguo.qiniuoss/internal/i18n"
)

// 多语言逻辑在 internal/i18n；这里用别名与包装把原名字保留给 UI 代码。

// langInfo 是应用可显示的一种语言。
type langInfo = appi18n.LangInfo

// appLanguages 是应用支持的语言列表。
var appLanguages = appi18n.AppLanguages

// sourceLang 是消息的源语言与回退语言。
const sourceLang = appi18n.SourceLang

// normalizeLang 把 BCP 47 标签映射到应用支持的语言，不支持时为 "en"。
func normalizeLang(tag string) string { return appi18n.NormalizeLang(tag) }

// translate 是 t 的无状态版本，供测试使用。
func translate(lang, key string) string { return appi18n.Translate(lang, key) }

// t 把消息键翻译成当前语言。
func (s *appState) t(key string) string { return appi18n.Translate(s.lang.Get(), key) }

// tf 先翻译再格式化；译文里保留 fmt 占位符。
func (s *appState) tf(key string, args ...any) string { return appi18n.Tf(s.lang.Get(), key, args...) }

// catalog 是 语言 → 键 → 译文，供测试读取。
var catalog = appi18n.Catalog()
