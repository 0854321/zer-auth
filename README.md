# ZerAuth

用 NSGo 编写的本地 2FA 验证器，当前交付 macOS Apple Silicon 应用和 Android arm64 APK。界面和业务逻辑共享 Go 代码，macOS 菜单栏通过 AppKit 实现。

## 使用

打开 `dist/ZerAuth-0.2.3-macos_arm64/ZerAuth.app`。首次使用设置至少 8 个字符的主密码，然后添加账号：

- 粘贴 `otpauth://totp/…` 链接，支持每行一个链接批量导入。
- 选择二维码截图，识别并确认添加。
- 默认使用密钥添加：选择 Google、GitHub、Microsoft 或其他平台，输入密钥即可；备注可以留空。
- 算法、位数和周期收在“高级选项”，可按服务要求调整。平台预设只用于新建手动账号，链接和二维码中的明确参数会原样保留。

界面采用接近 shadcn/ui 的黑白灰配色、细边框和紧凑布局，使用 NSGo 原生视图，支持跟随系统切换深色/浅色模式。验证码按平台分组，“全部平台”下拉菜单用于筛选，也可结合搜索。Gmail 与 Google 等已知别名会自动归到同一平台。

添加与编辑页面使用短距离滑动与淡入淡出过渡，返回时保留列表滚动位置；按钮带轻量按压反馈，跟随系统“减少动画”设置。详见 [0.2.3 动效设计与验证](docs/motion-0.2.3.md)。

添加、保存与复制结果提示会在 3 秒后自动消失。添加页面密钥旁的“粘贴”按钮用于读取剪贴板文本，剪贴板无文本时会提示。

点击验证码或 macOS 菜单栏中的账号即可复制。账号右侧的 `…` 菜单可以编辑平台、备注和密钥，或确认后移除；更改已有账号的分类和备注会保留其验证码算法、位数和周期。

macOS 菜单栏也按平台分组。关闭窗口后仍保留菜单栏；菜单可打开窗口、复制验证码、锁定或退出。快捷键：`⌘N` 添加账号，`⌘L` 锁定，`⌘Q` 退出。

Android 安装 `dist/ZerAuth-0.2.3-android_arm64/ZerAuth.apk`。当前 APK 面向 arm64 真机，最低 Android 9；二维码导入使用系统图片选择器。此版本没有相机扫描和 Google Authenticator `otpauth-migration://` 专有迁移格式。

## 开发

Go 由 mise 管理，项目固定为 **1.27.3**。NSGo 版本固定在 `go.mod`，没有本机目录替换。首次安装依赖时使用项目内配置的 `https://goproxy.cn`，模块校验保持开启。

```sh
cd /Users/zer/Desktop/ZerProjects/zer-auth
mise install
mise run dev       # 原生运行，修改后重新编译并重启
mise run mac       # 构建并打开 macOS App
mise run android   # 构建 Android arm64 APK
mise run build     # 构建两个平台
mise run test      # go vet + go test
```

macOS 和 Android arm64 打包使用 Go 和现有的 Apple Command Line Tools，不需要另外安装 Android Studio。连接 Android 真机进行开发时，需要另外配置 `adb`，再运行 `mise exec -- go tool nsgo dev -target android`。x86_64 Android 模拟器还需要 NDK，当前默认构建不包含它。

当前 macOS App 采用本机临时签名，APK 采用 NSGo 的项目调试签名。对外发布前在 `nsgo.yaml` 中配置自己的发布签名。

## 数据与密码

密钥只写入经过 AES-256-GCM 认证加密的保险库。加密密钥通过 PBKDF2-HMAC-SHA256、随机 32 字节盐和 600,000 次迭代从主密码派生，每次保存使用新的随机 nonce。文件先写入临时文件并同步，再原子替换；权限为 `0600`。

- macOS：`~/Library/Application Support/dev.zer.auth/accounts.vault`。
- Android：应用私有数据目录中的 `accounts.vault`。
- 密码不写入磁盘；忘记主密码无法恢复密钥。请保留服务的恢复码。
- 解锁后持续保持解锁；仅手动锁定或重新启动应用后需要再次输入主密码。
- 复制的验证码在 30 秒后仍为当前剪贴板内容时自动清除。
- 本版仍使用第 1 版数据格式，通过既有 `issuer` 字段分类；旧账号可直接读取，无需迁移。
- 两台设备各自保存账号，此版本没有云同步。手动备份时保留加密的 `accounts.vault` 和主密码；更新代码或重建应用不会主动清除账号。

## 验证

```sh
mise exec -- go test -race ./...
mise exec -- go tool nsgo test -target macos
```

测试覆盖 RFC 6238 全部 18 个标准向量、链接参数与时间边界、保险库加解密/错误密码/篡改/文件权限、二维码识别，以及创建、导入、复制、搜索、移除、锁定和重新加载流程。测试还覆盖只输入密钥添加 Google、平台分组与搜索组合、长分类菜单滚动、编辑旧账号保留验证码参数，以及链接导入不被预设覆盖。回归测试检查小窗口中的手动导入表单和多账号列表能滚动到底部，并在刷新后保持位置。macOS 原生测试还直接检查 AppKit 菜单项并执行其复制、锁定动作；截图位于 `.nsgo/test/screenshots/macos/`。测试使用独立临时目录，不写入正式账号数据。

Android 已于 2026-11-03 在 V2405A（Android 16、arm64）上通过 ADB 验证安装和启动。0.2.2 的提示自动消失、剪贴板粘贴、重复提示计时和深浅色切换四项原生回归全部通过；全套回归中仍有 2 项既有滚动位置断言失败。详见 [0.2.2 修复与验证](docs/ui-fixes-0.2.2.md) 和 [首次真机测试记录](docs/android-device-test-2026-11-03.md)。

## 代码

| 路径 | 内容 |
| --- | --- |
| `internal/app/` | 共享页面、状态、平台预设与分类、导入和编辑 |
| `internal/otp/` | TOTP 与 otpauth 解析 |
| `internal/vault/` | 加密和原子保存 |
| `internal/tray/` | macOS 原生菜单栏及其他平台空实现 |
| `tools/icon/` | 可重新生成的几何应用图标 |
| `nsgo.yaml` | 平台、版本和打包配置 |
| `mise.toml` | Go 版本和常用命令 |

重新生成图标：`mise exec -- go run ./tools/icon`。

NSGo、purego 和 gozxing 的许可证见 `THIRD_PARTY_NOTICES.md`；完整依赖版本见 `go.mod` 和 `go.sum`。
