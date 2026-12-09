package main

import (
	"embed"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed translations/*.yaml
var translationFiles embed.FS

// langInfo is a language the app can show, with its tag and native name.
type langInfo struct {
	Tag  string
	Name string
}

// appLanguages are the languages the app supports. Each has a
// translations/<tag>.yaml file keyed by the English message keys the code
// uses.
var appLanguages = []langInfo{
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

// sourceLang is the language the messages are authored in and the fallback
// when another language lacks a key.
const sourceLang = "zh"

// normalizeLang maps a BCP 47 tag to one of appLanguages, or "en" when
// the language is not supported.
func normalizeLang(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(t, "-_"); i >= 0 {
		t = t[:i]
	}
	for _, l := range appLanguages {
		if l.Tag == t {
			return t
		}
	}
	return "en"
}

// t translates a message key into the current language.
func (s *appState) t(key string) string { return translate(s.lang.Get(), key) }

// translate is t without the app state, for tests. A key missing from the
// requested language falls back to the source language, then to the key.
func translate(lang, key string) string {
	if m := catalog[lang]; m != nil {
		if v, ok := m[key]; ok && v != "" {
			return v
		}
	}
	if m := catalog[sourceLang]; m != nil {
		if v, ok := m[key]; ok {
			return v
		}
	}
	return key
}

// tf translates then formats; the translations keep the fmt verbs.
func (s *appState) tf(key string, args ...any) string {
	return fmt.Sprintf(s.t(key), args...)
}

// catalog is lang → message key → translation, loaded once at start from
// the embedded translations/*.yaml files.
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
