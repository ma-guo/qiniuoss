# OSS 管理（OSS Manager）

基于 [NSGo](https://nsgo.dev/zh/) 构建的多云对象存储桌面管理工具，支持 **七牛云 Kodo**、**腾讯云 COS**、**阿里云 OSS**。

- 安装显示名：**OSS 管理**（通过 `internal/i18n/locales/en.yaml` 的 `appName` 设置）
- 窗口标题：OSS 管理
- 包名 / Bundle ID：`com.maguo.qiniuoss`
- 产物文件名：`qiniuoss`（`nsgo.yaml` 的 `name`）
- 支持平台：NSGo 可打包的全部平台（macOS / Windows / Linux / iOS / Android / Web / TUI 等）

> 与官方客户端（七牛 Kodo Browser、腾讯 COSBrowser、阿里 ossbrowser）的功能对照与可完善项，见 [`docs/FEATURE-COMPARISON.md`](docs/FEATURE-COMPARISON.md)。

---

## 功能特性

### 账户与空间
- 多账户、多平台：添加账户时选择**账户类型**——**七牛云 Kodo / 腾讯云 COS / 阿里云 OSS**；AccessKey / SecretKey 仅保存在本机（应用存储）。
- 七牛走官方 SDK；腾讯云 COS 与阿里云 OSS 走各自**官方 SDK** 做管理操作；三者的下载/预览链接统一走各自的 **S3 兼容端点**（AWS Signature V4 预签名，虚拟主机风格）。
- 腾讯云 / 阿里云账户需选择**区域（Region）**：账户弹窗里是**可搜索下拉**（内置两地完整区域列表，阿里云可点「获取区域」用当前 AK/SK 调 OSS `DescribeRegions` 拉取最新列表），并可覆盖自定义端点。
- 存储空间（Bucket）列表与切换。
- **七牛 S3 密钥**：七牛账户可选配置 S3 AccessKey/SecretKey，在没有绑定域名时也能下载/预览（端点由七牛 `uc` 自动发现，可手动覆盖）。

### 文件浏览
- 目录 / 文件列表，列：名称、大小、类型、修改时间；按类型显示**彩色图标**。
- 单击选中（高亮），双击预览 / 进入目录；`Cmd/Ctrl/Shift+单击` 多选。
- 行首复选框 + 表头全选，支持批量操作。
- **右键**文件 / 文件夹行弹出操作菜单（桌面为右键，移动设备为**长按**，触屏下以底部弹层呈现；与操作栏一致：打开、预览、详情、下载、复制链接、在浏览器打开、重命名、复制到、移动到、删除）；行尾「…」按钮提供相同操作，高级搜索结果行同样支持。
- 面包屑路径、返回上一级、按名称快速过滤。
- 分页加载（“加载更多”）。

### 文件操作
- 上传：工具栏按钮或**拖拽文件**到列表；底部**上传列表**实时显示每个文件的等待/进度/完成/失败。
- 下载：单文件或批量（多选后选择目录）。
- 新建文件夹、重命名（含目录）。
- 复制到 / 移动到：目标空间 + 目标前缀**手动输入**，或从**目录树**中选取（懒加载）。
- 删除（目录递归删除，二次确认）。
- 复制链接（私有签名直链或 S3 预签名）、在浏览器打开。
- 文件详情（Key/大小/MIME/Hash/存储类型/上传时间/EndUser）。

### 预览
- 按类型预览：图片、视频、文本/代码、PDF（提示打开）、其它类型提示。
- **小于 10 MiB 的文件先下载到本地再预览**；大文件走远程流式。
- 预览取链接优先级：**S3 预签名**（若已配置 S3 密钥）→ 绑定域名的私有直链。

### 高级搜索
- 三家统一：基于 SDK 逐页列举后在本地过滤，**七牛 / 腾讯云 COS / 阿里云 OSS 都支持**。
- 前缀、后缀、MIME、**存储类型下拉多选**、大小区间、起止时间、是否包含目录等过滤条件。
- **存储类型随账户类型切换**：七牛用 0–4 级别码，腾讯云 COS 用 `STANDARD` / `STANDARD_IA` / `INTELLIGENT_TIERING` / `ARCHIVE` / `DEEP_ARCHIVE` / `MAZ_*`，阿里云 OSS 用 `Standard` / `IA` / `Archive` / `ColdArchive` / `DeepColdArchive`。
- 可开始 / 停止扫描，实时显示已扫描与匹配数量。
- 结果支持多选与全部文件操作；**导出**为制表符或逗号分隔（可选表头、可读大小）。

### 其它
- **多语言**：中文、English、日本語、한국어、Deutsch、Français、Português、Русский、Polski、فارسی、العربية；**默认跟随系统**，可在标题栏语言菜单切换（不做 RTL）。
- **自适应布局**：窄窗口时侧边栏收为抽屉，类型/时间列自动隐藏，操作栏自动换行。
- **调试面板**：记录切换目录/高级搜索时调用的 API 请求 URL 与原始响应，以及七牛/腾讯云/阿里云 SDK 的请求与错误（含 OSS/COS 的 ErrorCode、RequestId），便于排查 403 等问题。
- 文件类型图标按类别着色（图片/视频/音频/PDF/文档/表格/演示/压缩/字体/代码/数据库/证书等）。

---

## 存储类型（存储级别）速查

高级搜索的「存储类型」按账户类型使用各家自己的取值：

**七牛 Kodo**（数字级别码）：

| 值 | 含义 |
|---|---|
| 0 | 标准存储 |
| 1 | 低频存储 |
| 2 | 归档存储 |
| 3 | 深度归档存储 |
| 4 | 归档直读 |

**阿里云 OSS**：`Standard`、`IA`（低频）、`Archive`（归档）、`ColdArchive`（冷归档）、`DeepColdArchive`（深度冷归档）。

**腾讯云 COS**：`STANDARD`、`STANDARD_IA`、`INTELLIGENT_TIERING`、`ARCHIVE`、`DEEP_ARCHIVE`、`MAZ_STANDARD`、`MAZ_STANDARD_IA`。

---

## 环境与构建

要求：Go ≥ 1.27.3，安装 NSGo CLI。

```shell
# 安装 NSGo CLI（如未安装）
go install github.com/nsgo-dev/nsgo/cmd/nsgo@latest

# 查看本机可用目标
nsgo doctor

# 开发运行（热重载）
nsgo dev

# 运行单元测试
go test ./...

# 打包（示例：macOS arm64）
nsgo build -target macos_arm64 -output dist
```

Windows / Linux / iOS / Android / Web / TUI 等目标同理，`-target` 传入对应名称。

也可以用仓库自带的 `Makefile`（`make` 或 `make help` 查看全部命令）：

```shell
make dev        # 开发运行（热重载）
make check      # 格式检查 + go vet + 单元测试
make build      # 构建 macOS 运行包（默认 macos_arm64，可用 TARGET=... 覆盖）
make run        # 构建并打开 .app
make i18n       # 由 locales/*.yaml 重新生成 locales/catalog_gen.go
make clean      # 清理 dist/
```

---

## 使用说明

1. 打开应用 → 侧栏「账户」→ 选择**账户类型**（七牛云 Kodo / 腾讯云 COS / 阿里云 OSS），填写名称、AccessKey、SecretKey，保存。
   - 腾讯云 / 阿里云：**区域**从可搜索下拉中选择（阿里云可点旁边的「获取区域」自动拉取，需该 AK/SK 有 `oss:DescribeRegions` 权限）；一般无需填自定义端点。
2. 选择存储空间开始浏览。
3. **七牛没有绑定域名时**：展开「账户」填入七牛控制台创建的 **S3 密钥**，即可下载/预览（链接为 S3 预签名，默认有效期 1 小时）。
4. 预览取链接优先使用 S3 预签名（腾讯云 / 阿里云始终用预签名），否则使用绑定域名的私有直链。

> 私有空间的临时链接依赖签名；S3 预签名链接有有效期，过期需重新生成。

### macOS 首次打开（去隔离）
本应用未做 Apple 公证（notarization），从 DMG 安装后首次打开可能提示“已损坏 / 无法验证开发者”。把应用拖入「应用程序」后，执行以下命令移除隔离属性即可：

```shell
# -d 后是扩展属性名（隔离属性固定为 com.apple.quarantine）
# 路径是应用 .app 的实际文件名；本应用由 name: qiniuoss 生成 qiniuoss.app
sudo xattr -r -d com.apple.quarantine /Applications/qiniuoss.app
```

> `com.maguo.qiniuoss` 是应用的 **Bundle ID**，不是扩展属性名，不能放在 `-d` 后面。若安装后的 `.app` 文件名为 `com.maguo.qiniuoss.app`，才把路径改为 `/Applications/com.maguo.qiniuoss.app`。


---

## 目录结构

```
.
├── main.go          # 入口（nsgo.Run(ui.Root, …)）
├── nsgo.yaml        # 应用名 / id / 目标平台 / i18n 目录（id: com.maguo.qiniuoss）
├── Makefile         # 常用命令（build / dev / test / i18n / clean…）
├── docs/            # 文档（FEATURE-COMPARISON.md：与官方客户端的功能对照与路线图）
├── assets/          # 应用图标（Icon.png / AppIcon.icns）
└── internal/
    ├── ui/          # UI 与状态层
    │   ├── app.go         # 根布局、侧栏、标题栏、调试面板、账户编辑
    │   ├── views.go       # 浏览/搜索视图、文件列表、上传列表、响应式布局
    │   ├── dialogs.go     # 各类对话框（账户、桶、属性、迁移、预览、详情、删除…）
    │   ├── state.go       # 应用状态、选择/光标、上传队列、搜索扫描、目录树、取链
    │   ├── storage_bridge.go  # 存储层的类型别名/包装与客户端适配器
    │   ├── bucket_ui.go / object_props_ui.go / migrate_ui.go / image_ui.go / share_ui.go  # 各功能 UI
    │   ├── regions.go / storageclass.go  # 地域列表与存储类型
    │   └── i18n.go        # 多语言桥接（转到 internal/i18n）
    ├── storage/     # 对象存储后端与数据模型
    │   ├── model.go / client.go / storage.go  # 数据模型、后端接口、通用收发
    │   ├── qiniu.go / cos.go / oss.go         # 三家 SDK 封装
    │   ├── s3.go / cdn.go                     # S3 预签名、CDN 刷新
    │   └── bucket.go / object_props.go        # 桶管理、对象属性能力
    └── i18n/        # 多语言
        ├── i18n.go            # 加载/翻译（源语言 zh，回退链）
        ├── translations/      # 每种语言一个 YAML（en.yaml、ja.yaml…，key 为英文语义）
        └── locales/           # NSGo 目录：应用名 appName + 组件译文（生成 catalog_gen.go）
```

---

## 技术栈

- Go 1.27
- [NSGo](https://nsgo.dev/zh/)：跨平台 UI（`core` / `ui` / `lucide` 图标）
- [qiniu/go-sdk/v7](https://github.com/qiniu/go-sdk)：七牛存储 API
- [tencentyun/cos-go-sdk-v5](https://github.com/tencentyun/cos-go-sdk-v5)：腾讯云 COS 官方 SDK
- [aliyun/aliyun-oss-go-sdk](https://github.com/aliyun/aliyun-oss-go-sdk)：阿里云 OSS 官方 SDK
- 自实现 AWS Signature V4 预签名，通过各家的 S3 兼容端点生成下载/预览链接
- [go.yaml.in/yaml/v3](https://pkg.go.dev/go.yaml.in/yaml/v3)：加载 `translations/*.yaml` 多语言文件

---

## 备注

- 七牛已不再为新空间分配测试域名；无域名空间请使用 **S3 密钥**方案或自行绑定域名。
- 应用图标沿用七牛 logo。
- 密钥仅保存在本机应用存储中，请勿提交到版本库。
- 腾讯云 / 阿里云管理操作走官方 SDK，下载/预览链接走 S3 兼容端点的 SigV4 预签名；若某区域或自定义端点行为有差异，可在账户中覆盖端点。
