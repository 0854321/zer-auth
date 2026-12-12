import { Scroll, Text, View, signal } from "nsh";
import { Action, Feedback, Field } from "./controls";
import { errorText, type AppState } from "./state";

export function SecuritySuggestion(props: { app: AppState }) {
  const app = props.app;
  const reinstating = () => app.security()?.binding === "changed";
  return (
    <View testID="biometric-suggestion" class="gap-3 rounded-xl bg-muted p-4">
      <View class="gap-1">
        <Text class="text-sm font-semibold text-foreground">
          {reinstating() ? "重新启用生物识别解锁" : "启用生物识别解锁"}
        </Text>
        <Text class="text-[13px] text-muted-foreground">下次可以用这台设备的指纹快速解锁。</Text>
      </View>
      <View class="flex-row justify-end gap-2">
        <Action id="biometrics-later" label="稍后" variant="quiet" touch disabled={app.biometricBusy()}
          onPress={() => void app.dismissSecuritySuggestion()} />
        <Action id="biometrics-opt-in" label="启用" variant="primary" touch disabled={app.biometricBusy()}
          onPress={() => void app.enableBiometric().catch((error) => app.flash(errorText(error)))} />
      </View>
    </View>
  );
}

export function SecuritySettings(props: { app: AppState }) {
  const app = props.app;
  const verifying = signal(false);
  const password = signal("");
  const error = signal("");
  const status = () => app.security();
  const enabled = () => status()?.binding === "on";
  const needsRebind = () => status()?.binding === "changed";
  const description = () => {
    if (!status()) return "正在读取设备状态…";
    if (enabled()) return status()?.available ? "已启用 · 仅限此设备" : "已启用 · 暂不可用";
    if (needsRebind()) {
      return status()?.available ? "需重新绑定" : "需重新绑定。请先在系统设置中录入指纹。";
    }
    return status()?.available ? "未启用" : "需要 Android 11 或更新版本及受支持的指纹。";
  };

  async function verify() {
    if (app.biometricBusy()) return;
    const secret = password();
    if (!secret) {
      error.set("请输入主密码");
      return;
    }
    password.set("");
    error.set("");
    try {
      if (await app.enableBiometric(secret)) verifying.set(false);
    } catch (failure) {
      error.set(errorText(failure));
    }
  }

  return (
    <View testID="security-page" class="min-h-0 flex-1 bg-background pt-[env(safe-area-inset-top)]"
      style={{ paddingBottom: "env(keyboard-inset-height)" }}>
      <View class="shrink-0 flex-row items-center gap-2 px-4 pt-4 pb-1">
        <Action id="security-back" label="返回" glyph="‹" variant="quiet" touch onPress={app.closeForm} />
        <Text class="text-base font-semibold text-foreground">安全</Text>
      </View>
      <Scroll class="min-h-0 flex-1" keyboardDismissMode="on-drag">
        <View class="w-full max-w-[560px] self-center gap-5 p-5"
          style={{ marginBottom: "env(safe-area-inset-bottom)" }}>
          <View class="gap-4 rounded-xl border border-border p-4">
            <View class="flex-row items-center gap-3">
              <View class="min-w-0 flex-1 gap-1">
                <Text class="text-sm font-semibold text-foreground">生物识别解锁</Text>
                <Text class="text-[13px] text-muted-foreground">{description()}</Text>
              </View>
              <If when={enabled() || status()?.available}>
                <Action id="biometrics-manage" label={enabled() ? "关闭" : needsRebind() ? "重新启用" : "启用"}
                  disabled={app.biometricBusy() || verifying()} touch
                  variant={enabled() ? undefined : "primary"}
                  onPress={() => {
                    if (enabled()) void app.disableBiometric();
                    else verifying.set(true);
                  }} />
              </If>
            </View>
            <If when={verifying()}>
              <View class="gap-3 border-t border-border pt-4">
                <Field testID="security-password" label="验证主密码" placeholder="输入主密码"
                  value={password()} masked onChange={({ value }) => password.set(value)} onSubmit={verify} />
                <Feedback text={error()} />
                <View class="flex-row justify-end gap-2">
                  <Action id="cancel-biometrics-setup" label="取消" variant="quiet" touch disabled={app.biometricBusy()}
                    onPress={() => {
                      verifying.set(false);
                      password.set("");
                      error.set("");
                    }} />
                  <Action id="verify-biometrics-setup" label={app.biometricBusy() ? "正在验证…" : "验证"}
                    variant="primary" touch disabled={app.biometricBusy()} onPress={() => void verify()} />
                </View>
              </View>
            </If>
          </View>
          <View class="gap-1.5 rounded-xl border border-border p-4">
            <Text class="text-sm font-semibold text-foreground">自动锁定</Text>
            <Text class="text-[13px] text-muted-foreground">切到后台 30 秒后锁定。手机息屏时立即锁定。</Text>
          </View>
        </View>
      </Scroll>
    </View>
  );
}
