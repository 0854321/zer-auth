# Android 真机测试记录（2026-11-03）

本次通过 USB ADB 在 V2405A、Android 16、arm64-v8a 上测试 ZerAuth。原生测试结果为 **8 通过、2 失败、2 跳过**，尚不能判定 Android 全部验收通过。没有修改应用或测试代码。

## 环境与执行

- 分辨率：1260 × 2800；物理密度：560 dpi。
- 交付 APK：`dist/ZerAuth-0.2.1-android_arm64/ZerAuth.apk`，版本 0.2.1（4），minSdk 28，targetSdk 34。
- APK SHA-256：`d8b1e328166d83092bbcb8d7fedc80ffc53e33a61ee4ca3ed25e54741cb25d30`。
- 官方 Android platform-tools 下载至 `/tmp/zer-auth-adb/platform-tools`，ADB 版本 1.0.41 / 37.0.1；未修改系统 PATH。
- 手机授权 USB 调试后连接成功。测试前设备未安装 `dev.zer.auth`。
- 原生测试安装测试构建，每个测试使用临时保险库；随后覆盖安装上述交付 APK，补充 ADB 触摸检查。

```sh
PATH="/tmp/zer-auth-adb/platform-tools:$PATH" mise exec -- go tool nsgo test \
  -target android -device <adb设备序列号> \
  -junit .nsgo/test/reports/android-junit.xml
mise run test
```

## 原生测试结果

| 测试 | 结果 |
| --- | --- |
| TestCreateImportCopyAndLock | 通过：创建、链接导入、复制、搜索、锁定、错误密码、再次解锁 |
| TestManualImportDuplicateAndRemove | 通过：手动添加、重复密钥、取消/确认移除 |
| TestPersistenceAfterRestart | 通过：预置保险库读取与验证码生成；该测试本身未通过 ADB 杀进程重启交付 APK |
| TestGoogleNeedsOnlySecret | 通过 |
| TestPlatformGroupsFilterAndSearch | 通过 |
| TestManyPlatformFiltersCanScroll | 通过 |
| TestEditLegacyAccountKeepsOTPParameters | 通过 |
| TestLinkImportPreservesExplicitParameters | 通过 |
| TestManualImportCanScrollToBottom | 失败：理论最大偏移 127，实际 119.14286，相差约 7.86 个布局点 |
| TestAccountListCanScrollToBottom | 失败：理论最大偏移 1426，实际 1418，相差 8 个布局点 |
| TestNativeMenuBar | 跳过：仅适用 macOS |
| TestIdleKeepsVaultUnlocked | 跳过：仅无界面测试支持推进时钟 |

两项失败均来自滚动位置断言。表单失败截图中，周期输入框与底部添加按钮可见；交付 APK 的触摸滑动也能显示高级选项和添加按钮。尚未确认偏移差异来自 Android 滚动实现、测量或测试驱动，不能据此宣布没有问题，也未放宽断言。

## 交付 APK 补查与限制

- `adb install -r --user 0` 成功，`am start -W` 冷启动成功：TotalTime 132 ms，WaitTime 133 ms。
- 首次创建保险库界面、解锁后的空列表、添加页面、高级选项展开与触摸滚动均已检查。
- 输入框聚焦时，ADB 截图多次呈黑色，文本注入结果也不稳定。UIAutomator 后续出现 `could not get idle state`。因此，软键盘遮挡、返回键、交付 APK 的完整录入流程与系统图片选择器本次均未完成可靠验收。黑色截图不能直接证明用户看到黑屏。
- 本次读取的 Android crash buffer 为空；这只表示该日志中未发现崩溃，不能替代稳定性测试。
- `mise run test` 的 `go vet ./...` 与 `go test ./...` 全部通过。
- 测试后清理本次新建应用的数据，保留交付 APK 安装，恢复到创建保险库页面。
- 未覆盖真实二维码选择与解码、剪贴板 30 秒清除的系统行为、旋转、系统字体放大、长期后台恢复及多机型兼容性。

## 本地证据

以下文件位于 Git 忽略的 `.nsgo/` 目录，只保存在当前工作区：

- [JUnit 报告](../.nsgo/test/reports/android-junit.xml)
- [原生测试日志](../.nsgo/test/reports/android-native.log)
- [Go 检查日志](../.nsgo/test/reports/go-tests.log)
- [原生截图目录](../.nsgo/test/screenshots/android/)
- [表单滚动断言失败截图](../.nsgo/test/screenshots/android/06-import-scrolled.png)
- [交付 APK 高级选项滚动截图](../.nsgo/test/reports/release-advanced-scrolled.png)
- [交付 APK 初始页面](../.nsgo/test/reports/release-welcome.png)
- [崩溃缓冲区](../.nsgo/test/reports/crash-buffer.log)
