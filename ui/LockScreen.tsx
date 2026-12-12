import { Scroll, Text, View, signal } from "nsh";
import { Action, Brand, Feedback, Field, FingerprintMark } from "./controls";
import { errorText, type AppState } from "./state";

export function LockScreen(props: { app: AppState }) {
  const app = props.app;
  const password = signal("");
  const confirm = signal("");
  const busy = signal(false);
  const error = signal("");
  const creating = () => app.exists() === false;
  const title = () => creating() ? "创建保险库" : "解锁保险库";
  const quickUnlock = () => !creating() && app.canUnlockBiometric() && !app.passwordMode();
  const hint = () => {
    if (creating()) return "";
    if (app.security()?.binding === "changed") return "指纹需要重新绑定。请先用主密码解锁。";
    if (app.security()?.binding === "on" && !app.canUnlockBiometric()) {
      return "生物识别暂不可用，可以用主密码解锁。";
    }
    return app.unlockMessage();
  };

  async function submit() {
    if (busy() || app.biometricBusy() || app.exists() === null) return;
    if (creating() && password() !== confirm()) {
      error.set("两次输入的密码不一致");
      return;
    }
    if (!password()) {
      error.set("请输入主密码");
      return;
    }
    busy.set(true);
    error.set("");
    app.passwordMode.set(true);
    const secret = password();
    password.set("");
    confirm.set("");
    try {
      await app.unlock(secret);
    } catch (failure) {
      error.set(errorText(failure));
    } finally {
      busy.set(false);
    }
  }

  return (
    <Scroll testID="lock-page" class="min-h-0 flex-1" keyboardDismissMode="on-drag"
      contentClass={quickUnlock() ? "grow" : undefined}
      style={{ marginBottom: "env(keyboard-inset-height)" }}>
      <View class="w-full max-w-[560px] self-center gap-5 p-6" classList={{ "flex-1": quickUnlock() }}
        style={{ marginTop: "env(safe-area-inset-top)", marginBottom: "env(safe-area-inset-bottom)" }}>
        <Brand />
        <If when={!app.fatal()} else={<Feedback text={app.fatal()} />}>
          <If when={app.exists() !== null} else={<Text class="text-[13px] text-muted-foreground">正在读取保险库…</Text>}>
            <If when={quickUnlock()} else={(
              <View class="gap-5 rounded-xl border border-border p-6">
                <View class="gap-1.5">
                  <Text class="text-lg font-semibold text-foreground">{title()}</Text>
                  <If when={hint()}>
                    <Text class="text-[13px] text-muted-foreground" android={{ accessibilityLiveRegion: "polite" }}>{hint()}</Text>
                  </If>
                </View>
                <Field testID="password" label="主密码" placeholder={creating() ? "至少 8 个字符" : "输入主密码"}
                  masked value={password()} onChange={({ value }) => {
                    password.set(value);
                    if (value) app.passwordMode.set(true);
                  }} onSubmit={submit} />
                <If when={creating()}>
                  <Field testID="confirm-password" label="确认密码" placeholder="再次输入主密码"
                    masked value={confirm()} onChange={({ value }) => confirm.set(value)} onSubmit={submit} />
                </If>
                <Feedback text={error()} />
                <Action id="unlock" label={busy() ? "正在解锁…" : title()} variant="primary" touch={app.android}
                  disabled={busy() || app.biometricBusy()} onPress={submit} />
                <If when={app.canUnlockBiometric()}>
                  <Action id="return-to-biometrics" label="返回生物识别解锁" variant="quiet" touch
                    disabled={busy()} onPress={() => {
                      password.set("");
                      error.set("");
                      app.passwordMode.set(false);
                    }} />
                </If>
                <If when={creating()}>
                  <Text class="text-xs text-muted-foreground">主密码无法找回，请妥善保存。</Text>
                </If>
              </View>
            )}>
              <View class="min-h-[280px] flex-1 justify-center gap-8 px-3 pb-5">
                <View class="items-center gap-4">
                  <FingerprintMark />
                  <Text class="text-2xl font-semibold text-foreground">解锁保险库</Text>
                </View>
                <View class="gap-2">
                  <Feedback text={app.unlockMessage()} />
                  <Action id="biometric-unlock" label={app.biometricBusy() ? "等待系统验证…" : "用生物识别解锁"}
                    variant="primary" touch disabled={app.biometricBusy()} onPress={() => void app.unlockBiometric()} />
                  <Action id="use-master-password" label="使用主密码" variant="quiet" touch disabled={app.biometricBusy()}
                    onPress={() => app.passwordMode.set(true)} />
                </View>
              </View>
            </If>
          </If>
        </If>
      </View>
    </Scroll>
  );
}
