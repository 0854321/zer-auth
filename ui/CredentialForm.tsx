import { Scroll, Text, View, cleanup, effect, lifecycle, signal } from "nsh";
import { Button } from "nsh/base";
import type { PasswordHistoryEntry } from "zerauth/native";
import { Action, Feedback, Field } from "./controls";
import { errorText, type AppState, type CredentialRoute } from "./state";

type PasswordSource = "current" | number;

export function CredentialForm(props: { app: AppState; route: CredentialRoute }) {
  const app = props.app;
  const route = props.route;
  const open = app.session();
  const id = route.id;
  const editing = id !== undefined;
  const existing = app.credentials().find((credential) => credential.id === id);
  const history = id ? open?.credentialHistory(id) ?? [] : [];
  const platform = signal(existing?.platform ?? "");
  const username = signal(existing?.username ?? "");
  const password = signal("");
  const revealed = signal<{ source: PasswordSource; value: string } | null>(null);
  const error = signal("");
  const active = () => app.session() === open && app.nav.routes().at(-1) === route;
  let hideTimer: ReturnType<typeof setTimeout> | undefined;

  function hide() {
    clearTimeout(hideTimer);
    revealed.set(null);
  }

  function preview(source: PasswordSource) {
    const current = revealed();
    return current?.source === source ? current.value : null;
  }

  function discardSecrets() {
    password.set("");
    hide();
  }

  effect(() => {
    if (!active()) discardSecrets();
    else if (lifecycle() !== "active") hide();
  });
  cleanup(discardSecrets);

  function close() {
    discardSecrets();
    app.closeForm();
  }

  function togglePassword(source: PasswordSource) {
    const wasVisible = revealed()?.source === source;
    hide();
    if (wasVisible) return;
    if (!open || !active() || lifecycle() !== "active") return;
    const draft = source === "current" ? password() : "";
    const value = draft || (id && open.credentialPassword(id, source === "current" ? undefined : source));
    if (!value) return;
    revealed.set({ source, value });
    hideTimer = setTimeout(hide, 15_000);
  }

  function submit() {
    if (!open || !active()) return;
    try {
      open.saveCredential(platform(), username(), password(), id);
      app.refreshCredentials(true);
      close();
      app.flash(editing ? "密码条目已保存" : "密码条目已添加");
    } catch (failure) {
      error.set(errorText(failure));
    }
  }

  return (
    <View testID="credential-form" class="min-h-0 flex-1 bg-background pt-[env(safe-area-inset-top)]"
      style={{ paddingBottom: "env(keyboard-inset-height)" }}>
      <View class="shrink-0 flex-row items-center gap-2 px-4 pt-4 pb-1">
        <Action id="credential-back" label="返回" glyph="‹" variant="quiet" onPress={close} />
        <Text class="text-base font-semibold text-foreground">{editing ? "编辑账号密码" : "添加账号密码"}</Text>
      </View>
      <Scroll testID="credential-content" class="min-h-0 flex-1" keyboardDismissMode="on-drag">
        <View class="w-full max-w-[560px] self-center gap-5 p-6">
          <Field testID="credential-platform" label="平台名称" placeholder="例如 GitHub 或 github.com"
            value={platform()} onChange={({ value }) => platform.set(value)} />
          <Field testID="credential-username" label="登录账号" placeholder="输入用户名或邮箱"
            value={username()} onChange={({ value }) => username.set(value)} />
          <View class="gap-2">
            <Field testID="credential-password" label="登录密码" masked autoComplete="off" maxLength={16 * 1024 + 1}
              placeholder={editing ? "留空保留当前密码" : "输入登录密码"}
              value={password()} onChange={({ value }) => { hide(); password.set(value); }} onSubmit={submit}
              accessory={<Action id="reveal-credential" label={preview("current") === null ? "显示密码" : "隐藏密码"}
                disabled={!editing && !password()} onPress={() => togglePassword("current")} />} />
            <If when={preview("current") !== null}>
              <Text testID="revealed-credential" class="rounded-md bg-muted p-3 font-mono text-sm text-foreground">{preview("current")}</Text>
            </If>
          </View>
          <Feedback text={error()} />
          <If when={id}>
            {(entryId) => <PasswordHistory history={history} preview={preview} toggle={togglePassword} hide={hide}
              copy={(index) => app.copyPassword(entryId(), index)} />}
          </If>
        </View>
      </Scroll>
      <View class="shrink-0 border-t border-border px-6 pt-4 pb-[env(safe-area-inset-bottom)]">
        <View class="pb-4">
          <Action id="save-credential" label={editing ? "保存" : "添加"} variant="primary" onPress={submit} />
        </View>
      </View>
    </View>
  );
}

function formatReplacementTime(seconds: number) {
  const date = new Date(seconds * 1000);
  if (!seconds || Number.isNaN(date.getTime())) return "更换时间未知";
  const pad = (value: number) => String(value).padStart(2, "0");
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`
    + ` ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

function PasswordHistory(props: {
  history: PasswordHistoryEntry[];
  preview: (index: number) => string | null;
  toggle: (index: number) => void;
  hide: () => void;
  copy: (index: number) => void;
}) {
  const expanded = signal(false);

  return (
    <View class="overflow-hidden rounded-lg border border-border">
      <Button testID="credential-history-toggle" accessibilityLabel="历史密码" selected={expanded()}
        class="min-h-11 flex-row items-center gap-2 px-3 py-2.5 hover:bg-muted active:opacity-75" onPress={() => {
          props.hide();
          expanded.set(!expanded());
        }}>
        <Text class="flex-1 text-[13px] font-medium text-foreground">历史密码</Text>
        <Text class="text-xs text-muted-foreground">{`${props.history.length} 条`}</Text>
        <Text class="text-xs text-muted-foreground">{expanded() ? "⌃" : "⌄"}</Text>
      </Button>
      <If when={expanded()}>
        <If when={props.history.length === 0}>
          <Text class="border-t border-border px-3 py-3 text-[13px] text-muted-foreground">暂无历史密码</Text>
        </If>
        <Each of={props.history} key={(entry) => entry.index}>
          {(entry) => (
            <View testID={`history-entry-${entry().index}`} class="gap-2 border-t border-border px-3 py-2.5">
              <View class="flex-row items-center gap-2">
                <Text class="min-w-0 flex-1 text-[12px] text-muted-foreground">{formatReplacementTime(entry().replacedAt)}</Text>
                <Action id={`history-reveal-${entry().index}`} label={props.preview(entry().index) === null ? "显示历史密码" : "隐藏历史密码"}
                  glyph={props.preview(entry().index) === null ? "显示" : "隐藏"} onPress={() => props.toggle(entry().index)} />
                <Action id={`history-copy-${entry().index}`} label="复制历史密码" glyph="复制" onPress={() => props.copy(entry().index)} />
              </View>
              <If when={props.preview(entry().index) !== null}>
                <Text testID={`history-value-${entry().index}`} class="rounded-md bg-muted p-2.5 font-mono text-sm text-foreground">
                  {props.preview(entry().index)}
                </Text>
              </If>
            </View>
          )}
        </Each>
      </If>
    </View>
  );
}
