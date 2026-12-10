package main

import "strings"

// storageClass is one storage tier a provider offers: Token is what the
// provider's API returns (kept on object.Class) and Key names it in the
// translations.
type storageClass struct {
	Token string
	Key   string
}

// Qiniu Kodo storage levels (the numeric type code the SDK returns).
var qiniuStorageClasses = []storageClass{
	{"0", "storage.standard"},
	{"1", "storage.infrequent"},
	{"2", "storage.archive"},
	{"3", "storage.deepArchive"},
	{"4", "storage.archiveDirect"},
}

// Alibaba OSS storage classes.
var ossStorageClasses = []storageClass{
	{"Standard", "storage.standard"},
	{"IA", "storage.ia"},
	{"Archive", "storage.archive"},
	{"ColdArchive", "storage.coldArchive"},
	{"DeepColdArchive", "storage.deepColdArchive"},
}

// Tencent COS storage classes.
var cosStorageClasses = []storageClass{
	{"STANDARD", "storage.standard"},
	{"STANDARD_IA", "storage.infrequent"},
	{"INTELLIGENT_TIERING", "storage.intelligentTiering"},
	{"ARCHIVE", "storage.archive"},
	{"DEEP_ARCHIVE", "storage.deepArchive"},
	{"MAZ_STANDARD", "storage.mazStandard"},
	{"MAZ_STANDARD_IA", "storage.mazInfrequent"},
}

// currentProvider is the active account's provider code, Qiniu when no
// account is selected.
func (s *appState) currentProvider() string {
	if a, ok := s.current(); ok {
		return providerCode(a.Provider)
	}
	return providerQiniu
}

// storageClasses are the storage tiers of the active account's provider.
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

// storageClassLabel names an object's storage class for display, from the
// active provider's list, else the raw token.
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
