package ui

import "strings"

// storageClass 是厂商提供的一个存储层级：Token 是
// 厂商 API 返回值（存于 object.Class），Key 是它在
// 翻译中的名称。
type storageClass struct {
	Token string
	Key   string
}

// 七牛 Kodo 存储级别（SDK 返回的数字类型码）。
var qiniuStorageClasses = []storageClass{
	{"0", "storage.standard"},
	{"1", "storage.infrequent"},
	{"2", "storage.archive"},
	{"3", "storage.deepArchive"},
	{"4", "storage.archiveDirect"},
}

// 阿里 OSS 存储类型。
var ossStorageClasses = []storageClass{
	{"Standard", "storage.standard"},
	{"IA", "storage.ia"},
	{"Archive", "storage.archive"},
	{"ColdArchive", "storage.coldArchive"},
	{"DeepColdArchive", "storage.deepColdArchive"},
}

// 腾讯 COS 存储类型。
var cosStorageClasses = []storageClass{
	{"STANDARD", "storage.standard"},
	{"STANDARD_IA", "storage.infrequent"},
	{"INTELLIGENT_TIERING", "storage.intelligentTiering"},
	{"ARCHIVE", "storage.archive"},
	{"DEEP_ARCHIVE", "storage.deepArchive"},
	{"MAZ_STANDARD", "storage.mazStandard"},
	{"MAZ_STANDARD_IA", "storage.mazInfrequent"},
}

// currentProvider 是活动账户的厂商码，无
// 账户被选中时为七牛。
func (s *appState) currentProvider() string {
	if a, ok := s.current(); ok {
		return providerCode(a.Provider)
	}
	return providerQiniu
}

// storageClasses 是活动账户厂商的存储层级。
func (s *appState) storageClasses() []storageClass {
	switch s.currentProvider() {
	case providerTencent:
		return cosStorageClasses
	case providerAliyun:
		return ossStorageClasses
	default:
		return qiniuStorageClasses
	}
}

// storageClassLabel 为显示命名对象的存储类型，取自
// 活动厂商的列表，否则用原始标识。
func (s *appState) storageClassLabel(token string) string {
	if token == "" {
		return "-"
	}
	for _, c := range s.storageClasses() {
		if strings.EqualFold(c.Token, token) {
			return s.t(c.Key)
		}
	}
	return token
}
