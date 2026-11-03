# ZerAuth 0.2.2：提示、粘贴与深色模式

2026-11-03，版本 0.2.2（5）。Android 与 macOS arm64 交付包已构建。

## 修复内容

- 添加、保存、复制等结果提示在 3 秒后自动消失。旧定时器由按钮所在页面拥有，添加完成后页面销毁会取消定时器；现在由应用根作用域中的响应式 effect 管理。连续触发相同提示会重新计时。
- 密钥右上角原有剪贴板图标用于粘贴密钥。原实现遇到空剪贴板只写入空字符串，没有反馈。现在显示“粘贴”文字，剪贴板无文本时提示，成功后显示“已粘贴密钥”；链接粘贴也增加结果反馈。
- 删除固定浅色配置，登录页、添加页、账号列表、搜索、菜单、图标和提示均跟随系统深浅色。表单信号保留在原页面作用域，切换主题不会丢失已经填写的值。
- 真机验证发现 NSGo Android 在刷新密码输入框样式时会重置密码掩码。对带掩码的输入框，主题切换时仅重建该输入框并保留表单值，避免密钥显示为明文。最终真机截图已确认圆点遮蔽。

## 验证

- `mise run test`：`go vet ./...` 与 `go test ./...` 全部通过。
- Android V2405A / Android 16 / arm64：四项新增回归测试全部通过，包括真实剪贴板读取与主题切换截图。
- macOS 原生：相同四项回归测试全部通过。
- Android 全套回归：12 通过、2 失败、2 跳过。两项失败仍为既有滚动位置断言，表单偏移差约 7.86、列表偏移差 8 个布局点。本次未修改断言。之后补齐搜索框边框和密码框兼容处理，重新执行上述四项原生回归全部通过。
- `go test -race ./...` 已在本次修复过程中通过；最后的输入框兼容调整通过普通全套测试与两平台原生回归。
- 测试使用临时保险库。更新采用覆盖安装，不清除现有应用账号数据。

## 产物与本地证据

- Android：`dist/ZerAuth-0.2.2-android_arm64/ZerAuth.apk`。
- Android APK SHA-256：`44531ae27cbc915be3cbe702c07778eabd8cfdb3d24c533c94bed9890447a1b6`。
- macOS：`dist/ZerAuth-0.2.2-macos_arm64/ZerAuth.app`。
- [Android 最终回归日志](../.nsgo/test/reports/ui-fixes-android-final.log)、[JUnit](../.nsgo/test/reports/ui-fixes-android-final-junit.xml)。
- [macOS 最终回归日志](../.nsgo/test/reports/ui-fixes-macos-final.log)。
- [Android 全套回归日志](../.nsgo/test/reports/ui-fixes-android-native.log)。
- [Go 检查日志](../.nsgo/test/reports/ui-fixes-go-tests.log)。
- [深色表单截图](../.nsgo/test/screenshots/android/12-dark-form.png)、[深色列表截图](../.nsgo/test/screenshots/android/13-dark-list.png)、[深色菜单截图](../.nsgo/test/screenshots/android/14-dark-menu.png)。

`.nsgo/` 与 `dist/` 为 Git 忽略的本地文件。
