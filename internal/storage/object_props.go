package storage

import (
	"context"
	"fmt"
	"strconv"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/tencentyun/cos-go-sdk-v5"
)

// objectProps 是一个对象的可变属性：其存储类型、
// HTTP 头与 ACL。留空的字段不改动。
type ObjectProps struct {
	ContentType        string
	ContentDisposition string
	CacheControl       string
	StorageClass       string
	ACL                string
}

// objectAdmin 是存储客户端修改对象存储类型、
// HTTP 头与 ACL 的可选能力。
type ObjectAdmin interface {
	SetObjectProps(bucket, key string, p ObjectProps) error
}

// --- Qiniu Kodo ---

// setObjectProps 修改 Kodo 管理 API 允许的内容：MIME 类型
// （chgm）与存储级别（chtype）。自定义头与对象 ACL
// SDK 未建模。
func (c *qiniuClient) SetObjectProps(bucket, key string, p ObjectProps) error {
	c.logf("── 七牛 修改属性 %s/%s class=%s mime=%s", bucket, key, p.StorageClass, p.ContentType)
	if p.ContentType != "" {
		if err := c.bm.ChangeMime(bucket, key, p.ContentType); err != nil {
			c.logf("   ✗ 修改 MIME 失败：%v", err)
			return err
		}
	}
	if p.StorageClass != "" {
		t, err := strconv.Atoi(p.StorageClass)
		if err != nil {
			return fmt.Errorf("无效的存储类型：%s", p.StorageClass)
		}
		if err := c.bm.ChangeType(bucket, key, t); err != nil {
			c.logf("   ✗ 修改存储类型失败：%v", err)
			return err
		}
	}
	return nil
}

// --- Tencent COS ---

// setObjectProps 以元数据指令就地改写对象，
// 设置新的头/类型，并在同一次复制中应用 ACL。
func (c *cosClient) SetObjectProps(bucket, key string, p ObjectProps) error {
	c.logf("── COS 修改属性 %s/%s class=%s acl=%s", bucket, key, p.StorageClass, p.ACL)
	cl, err := c.bucketClient(bucket)
	if err != nil {
		return err
	}
	host := c.serviceHost(c.bucketRegion(bucket))
	if host == "" {
		return fmt.Errorf("请填写区域（Region）")
	}
	source := bucket + "." + host + "/" + key
	opt := &cos.ObjectCopyOptions{ObjectCopyHeaderOptions: &cos.ObjectCopyHeaderOptions{
		XCosMetadataDirective: "Replaced",
		ContentType:           p.ContentType,
		ContentDisposition:    p.ContentDisposition,
		CacheControl:          p.CacheControl,
		XCosStorageClass:      p.StorageClass,
	}}
	if p.ACL != "" {
		opt.ACLHeaderOptions = &cos.ACLHeaderOptions{XCosACL: p.ACL}
	}
	if _, _, err := cl.Object.Copy(context.Background(), key, source, opt); err != nil {
		c.logf("   ✗ 修改属性失败：%v", err)
		return err
	}
	return nil
}

// --- Alibaba OSS ---

// setObjectProps 把对象复制到自身，替换元数据并
// 应用新的存储类型，如给出 ACL 则一并应用。
func (c *ossClient) SetObjectProps(bucket, key string, p ObjectProps) error {
	c.logf("── OSS 修改属性 %s/%s class=%s acl=%s", bucket, key, p.StorageClass, p.ACL)
	b, err := c.bucket(bucket)
	if err != nil {
		return err
	}
	opts := []oss.Option{oss.MetadataDirective(oss.MetaReplace)}
	if p.ContentType != "" {
		opts = append(opts, oss.ContentType(p.ContentType))
	}
	if p.ContentDisposition != "" {
		opts = append(opts, oss.ContentDisposition(p.ContentDisposition))
	}
	if p.CacheControl != "" {
		opts = append(opts, oss.CacheControl(p.CacheControl))
	}
	if p.StorageClass != "" {
		opts = append(opts, oss.StorageClass(oss.StorageClassType(p.StorageClass)))
	}
	if _, err := b.CopyObject(key, key, opts...); err != nil {
		c.logf("   ✗ 修改属性失败：%v", err)
		return err
	}
	if p.ACL != "" {
		if err := b.SetObjectACL(key, oss.ACLType(p.ACL)); err != nil {
			c.logf("   ✗ 修改 ACL 失败：%v", err)
			return err
		}
	}
	return nil
}

// objectACLOptions 列出厂商的对象 ACL 选项。"keep"
// （空值）表示不改动 ACL。
func ObjectACLOptions(provider string) []AclOption {
	switch ProviderCode(provider) {
	case ProviderTencent, ProviderAliyun:
		return []AclOption{
			{"", "acl.keep"},
			{"private", "acl.private"},
			{"public-read", "acl.publicRead"},
		}
	default:
		return nil
	}
}
