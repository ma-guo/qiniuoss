package ui

import (
	"sort"

	"github.com/nsgo-dev/nsgo/ui"
)

// regionEntry 为账户对话框的下拉命名一个对象存储地域。
// ID 是账户存储的取值。
type regionEntry struct {
	ID   string
	Name string
}

// ossRegions 是阿里云 OSS 的公共地域，取自官方
// “地域与端点”列表。当账户能连通服务时，
// 由 DescribeRegions 刷新。
var ossRegions = []regionEntry{
	{"cn-hangzhou", "Hangzhou"},
	{"cn-shanghai", "Shanghai"},
	{"cn-qingdao", "Qingdao"},
	{"cn-beijing", "Beijing"},
	{"cn-zhangjiakou", "Zhangjiakou"},
	{"cn-huhehaote", "Hohhot"},
	{"cn-wulanchabu", "Ulanqab"},
	{"cn-shenzhen", "Shenzhen"},
	{"cn-heyuan", "Heyuan"},
	{"cn-guangzhou", "Guangzhou"},
	{"cn-chengdu", "Chengdu"},
	{"cn-zhongwei", "Zhongwei"},
	{"cn-hongkong", "Hong Kong"},
	{"ap-northeast-1", "Tokyo"},
	{"ap-northeast-2", "Seoul"},
	{"ap-southeast-1", "Singapore"},
	{"ap-southeast-3", "Kuala Lumpur"},
	{"ap-southeast-5", "Jakarta"},
	{"ap-southeast-6", "Manila"},
	{"ap-southeast-7", "Bangkok"},
	{"ap-southeast-8", "Johor"},
	{"sa-east-1", "São Paulo"},
	{"eu-central-1", "Frankfurt"},
	{"eu-west-1", "London"},
	{"eu-west-2", "Paris"},
	{"us-west-1", "Silicon Valley"},
	{"us-east-1", "Virginia"},
	{"na-south-1", "Mexico"},
	{"me-east-1", "Dubai"},
	{"me-central-1", "Riyadh"},
}

// cosRegions 是腾讯云 COS 的地域，取自官方“地域
// 与访问域名”列表。
var cosRegions = []regionEntry{
	{"ap-beijing", "Beijing"},
	{"ap-beijing-1", "Beijing 1"},
	{"ap-nanjing", "Nanjing"},
	{"ap-shanghai", "Shanghai"},
	{"ap-guangzhou", "Guangzhou"},
	{"ap-chengdu", "Chengdu"},
	{"ap-chongqing", "Chongqing"},
	{"ap-shenzhen-fsi", "Shenzhen (Finance)"},
	{"ap-shanghai-fsi", "Shanghai (Finance)"},
	{"ap-beijing-fsi", "Beijing (Finance)"},
	{"ap-hongkong", "Hong Kong"},
	{"ap-singapore", "Singapore"},
	{"ap-jakarta", "Jakarta"},
	{"ap-seoul", "Seoul"},
	{"ap-bangkok", "Bangkok"},
	{"ap-tokyo", "Tokyo"},
	{"ap-osaka", "Osaka"},
	{"me-saudi-arabia", "Riyadh"},
	{"na-siliconvalley", "Silicon Valley"},
	{"na-ashburn", "Virginia"},
	{"sa-saopaulo", "São Paulo"},
	{"eu-frankfurt", "Frankfurt"},
}

// regionEntries 返回厂商内置的地域列表。
func regionEntries(provider string) []regionEntry {
	switch provider {
	case providerTencent:
		return cosRegions
	case providerAliyun:
		return ossRegions
	}
	return nil
}

// regionOptions 为厂商构建可搜索下拉的选项：
// 内置列表，加上从服务拉取到的地域 id，加上
// 账户当前值（即使它不在前两者中也保留）。标签带
// 地域 id 与其城市，输入任一项即可过滤。
func regionOptions(provider, current string, fetched []string) []ui.Option[string] {
	names := make(map[string]string)
	for _, e := range regionEntries(provider) {
		names[e.ID] = e.Name
	}
	for _, id := range fetched {
		if id = normalizeRegion(provider, id); id != "" {
			if _, ok := names[id]; !ok {
				names[id] = ""
			}
		}
	}
	if cur := normalizeRegion(provider, current); cur != "" {
		if _, ok := names[cur]; !ok {
			names[cur] = ""
		}
	}
	ids := make([]string, 0, len(names))
	for id := range names {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	opts := make([]ui.Option[string], 0, len(ids))
	for _, id := range ids {
		label := id
		if names[id] != "" {
			label = id + " · " + names[id]
		}
		opts = append(opts, ui.Option[string]{Value: id, Label: label})
	}
	return opts
}
