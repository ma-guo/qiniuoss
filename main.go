// Command qiniuoss 是基于 NSGo 构建的多云对象存储桌面管理工具，
// 支持七牛云 Kodo、腾讯云 COS、阿里云 OSS。UI 在 internal/ui。
package main

import (
	"github.com/nsgo-dev/nsgo"

	"com.maguo.qiniuoss/internal/ui"
)

func main() { nsgo.Run(ui.Root, nsgo.WindowSize(1180, 780)) }
