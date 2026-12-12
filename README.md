# ZerAuth

ZerAuth 是本地 2FA 验证器和账号密码保险库。界面使用 Native Shell（NSH）的 TSX 原生组件，保险库、TOTP 和二维码识别由 Rust 模块实现。可打包为 macOS Apple Silicon 应用和 Android arm64 APK。

## 使用

打开 `dist/macos-arm64/ZerAuth.app`，或在 Android 上安装 `dist/android-arm64/ZerAuth.apk`。首次使用设置至少 8 个字符的主密码。

在「账号密码」点「添加」，填写平台名称、登录账号和密码。可以用平台名称或登录账号搜索，直接复制账号或密码，或从条目菜单查看、编辑和移除。编辑时密码留空会保留当前密码。

保存不同的新密码时，当前密码会加入「历史密码」。在条目的「查看或编辑」页面展开这一区域，可按更换顺序查看和复制旧密码，最近换下的排在最前。手动显示的密码在 15 秒后或应用失去焦点时隐藏。移除整个条目时，其密码历史也会移除。

在「验证码」点「添加」设置 2FA。

- 选择 Google、GitHub、Microsoft 或其他平台，输入 Base32 密钥。备注可留空。
- 粘贴 `otpauth://totp/…` 链接。每行一个链接可以批量导入。
- 从系统图片选择器选取二维码截图，确认识别出的链接后再添加。
- 展开「高级选项」可更改算法、位数和周期。导入和编辑会保留账号已有的验证码参数。

验证码按平台分组。「全部平台」筛选与搜索可以同时使用。点击验证码即可复制，右侧菜单可编辑或确认移除账号。界面跟随系统深浅色和减少动态效果设置，退出表单时保留账号列表的滚动位置。

Android 11 或更新版本支持用设备的强生物识别解锁。用主密码打开保险库后可选择启用，也可在「设置 → 安全」启用或关闭。启用后，冷启动会唤起一次 Android 系统验证。「使用主密码」随时可用，系统指纹绑定失效时可用它重新进入并绑定。

macOS 关闭窗口后，菜单栏图标仍可打开验证码面板。面板支持查看和复制验证码、重新打开窗口、锁定及退出。`⌘N` 在当前标签页添加条目，`⌘L` 锁定，`⌘Q` 退出。

## 升级已有安装

应用标识仍是 `dev.zer.auth`。第 1 版和第 2 版保险库可用原主密码直接打开，首次成功保存变更时升级到第 3 版。升级后的文件需用支持第 3 版保险库的 ZerAuth 打开。

- macOS 用新版替换应用。保险库位于 `~/Library/Application Support/dev.zer.auth/accounts.vault`。
- Android 用**同一签名证书**对应的 APK 覆盖安装。应用的 `files/accounts.vault` 会保留。已安装的旧版无需卸载。
- 自己打包旧版时，如果使用的是旧项目的调试签名，可以在本机把原 PEM 转成 PKCS#12，再用 NSH 签名。`NSH_KEYSTORE_PASSWORD` 需先设为该 PKCS#12 容器的密码。

  ```sh
  mkdir -p .nsh
  umask 077
  openssl pkcs12 -export -inkey .nsgo/android/debug.pem \
    -in .nsgo/android/debug.pem -name zerauth-legacy \
    -out .nsh/zerauth-legacy.p12 -passout env:NSH_KEYSTORE_PASSWORD
  mise run android -- --keystore .nsh/zerauth-legacy.p12 --key-alias zerauth-legacy
  ```

## 开发

使用 `nsh` 0.8.1、Rust 1.97 或更新版本和 mise。NSH CLI 与项目内固定的框架版本对应。macOS 构建需要 Xcode Command Line Tools。Android 还需要 JDK、Android SDK Platform 35、Build Tools、NDK，以及 `rustup target add aarch64-linux-android`。[NSH 0.8.1 发布说明](https://github.com/longbridge/nsh/releases/tag/v0.8.1)

```sh
mise run dev          # 运行 macOS 应用，TSX 支持热更新
mise run check        # 检查 Rust 格式和 TSX 类型
mise run test         # Rust 单元测试和 NSH 界面回归
mise run build        # 打包两端
mise run mac          # 打包并打开 macOS 应用
mise run android      # 打包 Android arm64 APK
```

`nsh check` 生成 `.nsh/types/` 中的编辑器声明。Android 构建需设置 `ANDROID_HOME` 和 `JAVA_HOME`，构建产物面向 Android 8（API 26）及以上版本的 arm64 设备。macOS 应用面向 Apple Silicon，最低系统版本为 macOS 14。

测试使用临时保险库，覆盖 RFC 6238 的 18 个向量、旧版保险库升级、篡改拒绝、二维码识别、账号密码的保存与重新解锁，以及 TSX 中的导入、编辑、复制、搜索、移除和锁定流程。0.2.x 的验证记录保留在 `docs/`。

## 数据

平台、登录账号、当前密码、历史密码和 TOTP 条目一起用 AES-256-GCM 加密。主密码经 PBKDF2-HMAC-SHA256、32 字节随机盐及 600,000 次迭代派生密钥。保存时更换 nonce，先同步权限为 `0600` 的临时文件，再原子替换。备份需要保留加密的 `accounts.vault` 和主密码。

Android 会隐藏最近任务中的验证码预览，息屏时立即锁库，切到后台 30 秒后锁库。生物识别绑定由需逐次认证的 Android Keystore 密钥保护，只保存在当前设备上。换设备后使用主密码打开备份。

macOS 解锁持续到主动锁定或退出。

登录密码复制到系统剪贴板时会加敏感标记。应用在 30 秒后尝试清除仍在剪贴板上的对应密码副本、账号或验证码。账号保存在各自设备。

| 路径 | 内容 |
| --- | --- |
| `App.tsx`、`ui/` | NSH TSX 界面、导航、筛选和 macOS 菜单栏 |
| `src/` | NSH Rust 模块、TOTP、二维码和加密保险库 |
| `android/src/` | Android 生物识别、Keystore 和保险库自动锁定 |
| `tests/` | NSH 界面回归和旧版数据夹具 |
| `nsh.json`、`mise.toml` | 应用元数据、构建和测试命令 |
| `examples/icon.rs` | 几何图标生成器 |

运行 `cargo run --example icon` 可重新生成图标。依赖版本见 `Cargo.lock`，授权见 `THIRD_PARTY_NOTICES.md`。
