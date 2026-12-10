package storage

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	qstorage "github.com/qiniu/go-sdk/v7/storage"
	"github.com/tencentyun/cos-go-sdk-v5"
)

// bucketInfo 描述桶的元数据与用量。厂商无法上报的
// 字段留零；Objects 与 Size 未知时为 -1。
type BucketInfo struct {
	Name    string
	Region  string
	ACL     string
	Created int64 // 100-nanosecond epoch, 0 when unknown
	Objects int64 // -1 when unknown
	Size    int64 // -1 when unknown
	Domains []string
}

// bucketAdmin 是存储客户端创建、删除与描述桶的
// 可选能力。厂商在支持时实现它。
type BucketAdmin interface {
	CreateBucket(name, region, acl string) error
	DeleteBucket(name string) error
	BucketInfo(name string) (BucketInfo, error)
}

// qiniuZones 是可在其中新建桶的七牛地域 id，
// 配以可读标签（地域名很少变化）。
var QiniuZones = []struct{ ID, Label string }{
	{"z0", "华东-浙江"},
	{"cn-east-2", "华东-浙江2"},
	{"z1", "华北-河北"},
	{"z2", "华南-广东"},
	{"na0", "北美"},
	{"as0", "新加坡"},
	{"fog-cn-east-1", "华东-浙江（雾存储）"},
}

// --- Qiniu Kodo ---

func (c *qiniuClient) CreateBucket(name, region, acl string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("请填写空间名称")
	}
	rid := qstorage.RegionID(strings.TrimSpace(region))
	if rid == "" {
		rid = qstorage.RIDHuadong
	}
	c.logf("── 七牛 新建空间 %s（region=%s）", name, rid)
	if err := c.bm.CreateBucket(name, rid); err != nil {
		c.logf("   ✗ 新建空间失败：%v", err)
		return err
	}
	return nil
}

func (c *qiniuClient) DeleteBucket(name string) error {
	c.logf("── 七牛 删除空间 %s", name)
	if err := c.bm.DropBucket(name); err != nil {
		c.logf("   ✗ 删除空间失败：%v", err)
		return err
	}
	return nil
}

func (c *qiniuClient) BucketInfo(name string) (BucketInfo, error) {
	// Kodo 的管理 API 不上报桶的地域、ACL、大小或创建时间，
	// 只有绑定域名这一项可用。
	bi := BucketInfo{Name: name, Objects: -1, Size: -1}
	if ds, err := c.Domains(name); err == nil {
		bi.Domains = ds
	}
	return bi, nil
}

// --- Tencent COS ---

// cosHostForRegion 是某地域的 COS 服务主机，并兼顾自定义
// 端点（当账户设置时）。
func (c *cosClient) cosHostForRegion(region string) string {
	if ep := StripScheme(c.acc.Endpoint); ep != "" && strings.Contains(ep, ".") {
		return ep
	}
	region = NormalizeRegion(ProviderTencent, region)
	if region == "" {
		return ""
	}
	return "cos." + region + ".myqcloud.com"
}

func (c *cosClient) CreateBucket(name, region, acl string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("请填写空间名称")
	}
	// COS 桶名必须带 APPID 后缀（名称-APPID）；未带时用账户的 APPID 补全。
	if cosAppID(name) == "" {
		if c.appid == "" {
			return fmt.Errorf("腾讯 COS 桶名需带 APPID，形如 mybucket-1250000000")
		}
		name += "-" + c.appid
	}
	host := c.cosHostForRegion(region)
	if host == "" {
		return fmt.Errorf("请填写区域（Region）")
	}
	c.logf("── COS 新建空间 %s（region=%s）", name, region)
	u, err := url.Parse("https://" + name + "." + host)
	if err != nil {
		return err
	}
	cl := cos.NewClient(&cos.BaseURL{BucketURL: u}, c.http)
	if c.acc.Endpoint != "" {
		cl.DisableURLCheck()
	}
	opt := &cos.BucketPutOptions{}
	if acl != "" {
		opt.XCosACL = acl
	}
	if _, err := cl.Bucket.Put(context.Background(), opt); err != nil {
		c.logf("   ✗ 新建空间失败：%v", err)
		return err
	}
	return nil
}

// cosAppID 返回 COS 桶名结尾的 -<数字> APPID，非该形式时返回 ""。
func cosAppID(name string) string {
	i := strings.LastIndex(name, "-")
	if i <= 0 || i == len(name)-1 {
		return ""
	}
	suffix := name[i+1:]
	for _, r := range suffix {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return suffix
}

func (c *cosClient) DeleteBucket(name string) error {
	c.logf("── COS 删除空间 %s", name)
	cl, err := c.bucketClient(name)
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	if _, err := cl.Bucket.Delete(context.Background()); err != nil {
		c.logf("   ✗ 删除空间失败：%v", err)
		return err
	}
	return nil
}

func (c *cosClient) BucketInfo(name string) (BucketInfo, error) {
	bi := BucketInfo{Name: name, Objects: -1, Size: -1}
	cl, err := c.bucketClient(name)
	if err != nil {
		return bi, err
	}
	if loc, _, err := cl.Bucket.GetLocation(context.Background()); err == nil {
		bi.Region = loc.Location
	}
	if ds, err := c.Domains(name); err == nil {
		bi.Domains = ds
	}
	return bi, nil
}

// --- Alibaba OSS ---

func (c *ossClient) CreateBucket(name, region, acl string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("请填写空间名称")
	}
	cl, err := c.clientFor(region)
	if err != nil {
		return err
	}
	c.logf("── OSS 新建空间 %s（region=%s）", name, region)
	var opts []oss.Option
	if acl != "" {
		opts = append(opts, oss.ACL(oss.ACLType(acl)))
	}
	if err := cl.CreateBucket(name, opts...); err != nil {
		c.logf("   ✗ 新建空间失败：%v", err)
		return err
	}
	return nil
}

func (c *ossClient) DeleteBucket(name string) error {
	c.logf("── OSS 删除空间 %s", name)
	cl, err := c.clientFor(c.bucketRegion(name))
	if err != nil {
		c.logf("   ✗ %v", err)
		return err
	}
	if err := cl.DeleteBucket(name); err != nil {
		c.logf("   ✗ 删除空间失败：%v", err)
		return err
	}
	return nil
}

func (c *ossClient) BucketInfo(name string) (BucketInfo, error) {
	bi := BucketInfo{Name: name, Objects: -1, Size: -1}
	cl, err := c.clientFor(c.bucketRegion(name))
	if err != nil {
		return bi, err
	}
	if info, err := cl.GetBucketInfo(name); err == nil {
		bi.Region = info.BucketInfo.Location
		bi.ACL = info.BucketInfo.ACL
		if !info.BucketInfo.CreationDate.IsZero() {
			bi.Created = info.BucketInfo.CreationDate.Unix() * 10_000_000
		}
	}
	if st, err := cl.GetBucketStat(name); err == nil {
		bi.Objects = st.ObjectCount
		bi.Size = st.Storage
	}
	if ds, err := c.Domains(name); err == nil {
		bi.Domains = ds
	}
	return bi, nil
}

// aclOption 是一个桶 ACL 选项：厂商取值与
// 其标签的翻译键。
type AclOption struct{ Value, Label string }

// aclOptions 列出厂商接受的桶 ACL 取值。七牛在此不
// 建模桶 ACL，因此只给一个缺省项。
func AclOptions(provider string) []AclOption {
	switch ProviderCode(provider) {
	case ProviderTencent, ProviderAliyun:
		return []AclOption{
			{"private", "acl.private"},
			{"public-read", "acl.publicRead"},
			{"public-read-write", "acl.publicReadWrite"},
		}
	default:
		return []AclOption{{"", "acl.default"}}
	}
}

// bucketCreatedTime 格式化 bucketInfo 的创建时间。
func BucketCreatedTime(v int64) string {
	if v <= 0 {
		return "—"
	}
	return time.Unix(v/10_000_000, 0).Format("2006-01-02 15:04:05")
}
