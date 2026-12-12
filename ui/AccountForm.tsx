import { Clipboard, Scroll, Text, View, signal } from "nsh";
import { Button, Menu, MenuItem } from "nsh/base";
import { Auth, type Preset } from "zerauth/native";
import { Action, Feedback, Field, Mark, backdropClass, menuItemClass, popupClass } from "./controls";
import { errorText, type AppState, type FormRoute } from "./state";

const algorithms = ["SHA1", "SHA256", "SHA512"];
const lengths = [6, 8];

export function AccountForm(props: { app: AppState; route: FormRoute }) {
  const app = props.app;
  const route = props.route;
  const open = app.session();
  const existing = route.id ? open?.fields(route.id) : null;
  const editing = route.id !== undefined;
  const presets = Auth.providers();
  const provider = signal(existing ? Auth.providerForIssuer(existing.issuer) : "google");
  const preset = () => presets.find((option) => option.id === provider()) ?? presets[0];
  const mode = signal<"manual" | "link">("manual");
  const uri = signal("");
  const issuer = signal(existing?.issuer ?? "");
  const name = signal(existing?.name ?? "");
  const secret = signal(existing?.secret ?? "");
  const algorithm = signal(existing?.algorithm ?? "SHA1");
  const digits = signal(existing?.digits ?? 6);
  const period = signal(String(existing?.period ?? 30));
  const advanced = signal(false);
  const qrBusy = signal(false);
  const error = signal("");
  const active = () => app.session() === open && app.nav.routes().at(-1) === route;

  function changeMode(next: "manual" | "link") {
    mode.set(next);
    error.set("");
  }

  function choose(option: Preset) {
    if (option.id !== provider()) {
      provider.set(option.id);
      if (!editing) {
        algorithm.set("SHA1");
        digits.set(6);
        period.set("30");
      }
    }
    error.set("");
  }

  async function paste(to: "secret" | "link") {
    let value: string;
    try {
      value = await Clipboard.readText();
    } catch {
      if (active()) error.set("无法读取剪贴板");
      return;
    }
    if (!active()) return;
    if (!value.trim()) {
      error.set("剪贴板中没有可粘贴的文本");
      return;
    }
    if (to === "secret") secret.set(value.trim());
    else uri.set(value);
    error.set("");
    app.flash(to === "secret" ? "已粘贴密钥" : "已粘贴链接");
  }

  async function pickQr() {
    if (qrBusy()) return;
    qrBusy.set(true);
    error.set("");
    try {
      const link = await Auth.pickQr();
      if (active() && link) uri.set(link);
    } catch (failure) {
      if (active()) error.set(errorText(failure));
    } finally {
      if (active()) qrBusy.set(false);
    }
  }

  function submit() {
    if (!open || !active() || qrBusy()) return;
    try {
      let added = 1;
      if (mode() === "link") {
        added = open.importLinks(uri());
      } else {
        const seconds = Number(period());
        if (!/^\+?\d+$/.test(period()) || !Number.isSafeInteger(seconds) || seconds < 1) {
          error.set("请输入有效的刷新周期");
          return;
        }
        if (seconds > 300) {
          error.set("刷新周期必须在 1–300 秒之间");
          return;
        }
        open.saveAccount({ issuer: provider() === "custom" ? issuer() : preset().name,
          name: name(), secret: secret(), algorithm: algorithm(), digits: digits(), period: seconds }, route.id);
      }
      app.refresh(true);
      app.closeForm();
      app.flash(editing ? "已保存" : `已添加 ${added} 个账号`);
    } catch (failure) {
      error.set(errorText(failure));
    }
  }

  return (
    <View testID="form-page" class="min-h-0 flex-1 bg-background pt-[env(safe-area-inset-top)]"
      style={{ paddingBottom: "env(keyboard-inset-height)" }}>
      <View class="shrink-0 flex-row items-center gap-2 px-4 pt-4 pb-1">
        <Action id="back" label="返回" glyph="‹" variant="quiet" onPress={app.closeForm} />
        <Text class="text-base font-semibold text-foreground">{editing ? "编辑账号" : "添加账号"}</Text>
      </View>
      <Scroll testID="page-content" class="min-h-0 flex-1" keyboardDismissMode="on-drag">
        <View class="w-full max-w-[560px] self-center gap-5 p-6">
          <If when={!editing}>
            <View class="flex-row gap-1 rounded-lg bg-muted p-1">
              <Action id="tab-manual" label="密钥" variant="choice" selected={mode() === "manual"} onPress={() => changeMode("manual")} />
              <Action id="tab-link" label="链接 / 二维码" variant="choice" selected={mode() === "link"} onPress={() => changeMode("link")} />
            </View>
          </If>
          <If when={mode() === "manual"} else={(
            <View class="gap-4">
              <Field testID="import-uri" label="验证器链接" placeholder="otpauth://totp/…" multiline maxLength={128 << 10}
                value={uri()} onChange={({ value }) => uri.set(value)} />
              <View class="flex-row items-center gap-2">
                <Action id="paste-uri" label="粘贴" onPress={() => void paste("link")} />
                <Action id="import-qr" label="二维码图片" disabled={qrBusy()} onPress={pickQr} />
              </View>
              <If when={qrBusy()}>
                <Text class="text-xs text-muted-foreground">正在识别…</Text>
              </If>
            </View>
          )}>
            <View class="gap-5">
              <View class="gap-2">
                <Text class="text-[13px] font-medium text-foreground">平台</Text>
                <Menu placement="bottom" offset={5} margin={12}
                  class="h-10 flex-row items-center gap-2 rounded-md border border-border px-3"
                  popupClass={`${popupClass} min-w-[220px]`} backdropClass={backdropClass}
                  trigger={(
                    <View testID="provider-picker" class="flex-1 flex-row items-center gap-2">
                      <Mark value={preset().mark} />
                      <Text class="flex-1 text-sm text-foreground" accessibilityLabel={`选择平台 · ${preset().name}`}>{preset().name}</Text>
                      <Text class="text-muted-foreground">⌄</Text>
                    </View>
                  )}>
                  <Each of={presets}>
                    {(option) => (
                      <MenuItem testID={`provider-${option().id}`} class={menuItemClass} onSelect={() => choose(option())}>
                        <Mark value={option().mark} />
                        <Text class="flex-1 text-sm text-foreground">{option().name}</Text>
                        <If when={provider() === option().id}><Text class="text-xs text-foreground">✓</Text></If>
                      </MenuItem>
                    )}
                  </Each>
                </Menu>
              </View>
              <If when={provider() === "custom"}>
                <Field testID="issuer" label="平台名称" placeholder="自定义平台"
                  value={issuer()} onChange={({ value }) => issuer.set(value)} />
              </If>
              <Field testID="secret" label="密钥" placeholder="输入设置密钥" masked value={secret()}
                onChange={({ value }) => secret.set(value)} onSubmit={submit}
                accessory={<Action id="paste-secret" label="粘贴" onPress={() => void paste("secret")} />} />
              <Field testID="account-name" label="备注（可选）" placeholder="邮箱或账号名称"
                value={name()} onChange={({ value }) => name.set(value)} />
              <Button testID="advanced-toggle" accessibilityLabel="高级选项" selected={advanced()}
                class="h-9 flex-row items-center justify-between active:opacity-75" onPress={() => advanced.set(!advanced())}>
                <Text class="text-xs font-medium text-muted-foreground">高级选项</Text>
                <Text class="text-xs text-muted-foreground">{advanced() ? "⌃" : "⌄"}</Text>
              </Button>
              <If when={advanced()}>
                <View class="gap-4 rounded-lg bg-muted p-4">
                  <Text class="text-xs font-medium text-foreground">算法</Text>
                  <View class="flex-row gap-1.5">
                    <Each of={algorithms}>
                      {(value) => <Action id={value().toLowerCase()} label={value()} variant="choice"
                        selected={algorithm() === value()} onPress={() => algorithm.set(value())} />}
                    </Each>
                  </View>
                  <Text class="text-xs font-medium text-foreground">位数</Text>
                  <View class="flex-row gap-1.5">
                    <Each of={lengths}>
                      {(value) => <Action id={`digits${value()}`} label={`${value()} 位`} variant="choice"
                        selected={digits() === value()} onPress={() => digits.set(value())} />}
                    </Each>
                  </View>
                  <Field testID="period" label="刷新周期（秒）" placeholder="30" keyboardType="number-pad"
                    value={period()} onChange={({ value }) => period.set(value)} />
                </View>
              </If>
            </View>
          </If>
          <Feedback text={error()} />
        </View>
      </Scroll>
      <View class="shrink-0 border-t border-border px-6 pt-4 pb-[env(safe-area-inset-bottom)]">
        <View class="pb-4">
          <Action id="save-account" label={editing ? "保存" : "添加"} variant="primary" disabled={qrBusy()} onPress={submit} />
        </View>
      </View>
    </View>
  );
}
