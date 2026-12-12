import { Scroll, Text, View, cleanup, effect, platform } from "nsh";
import { Button } from "nsh/base";
import { Application, Tray, Window, currentWindow, displays, type TrayClickEvent } from "nsh/desktop";
import appIcon from "../assets/icon.png";
import { Action, Brand } from "./controls";
import type { AppState } from "./state";

const popupId = "zerauth-codes";

export function installMenuBar(app: AppState) {
  if (platform.os !== "macos") return;
  const main = currentWindow();
  const showMain = () => main.focus();
  const stop = main.on("closePress", () => main.hide());

  function toggleMenu({ bounds }: TrayClickEvent) {
    const opened = Window.get(popupId);
    if (opened) {
      opened.close();
      return;
    }
    const width = 330;
    const rows = app.groups().reduce((count, group) => count + group.accounts.length, 0);
    const height = Math.min(480, 154 + rows * 34 + app.groups().length * 24);
    const screen = bounds && displays().find(({ bounds: screenBounds }) => {
      const x = bounds.origin.x;
      return x >= screenBounds.origin.x && x < screenBounds.origin.x + screenBounds.size.width
        && bounds.origin.y >= screenBounds.origin.y && bounds.origin.y < screenBounds.origin.y + screenBounds.size.height;
    })?.visibleBounds;
    const position = bounds && screen ? {
      x: Math.max(screen.origin.x, Math.min(bounds.origin.x + bounds.size.width - width, screen.origin.x + screen.size.width - width)),
      y: Math.max(screen.origin.y, bounds.origin.y + bounds.size.height),
    } : "center";
    Window.open(() => <CodeMenu app={app} showMain={showMain} />, {
      id: popupId,
      title: "ZerAuth 验证码",
      kind: "popup",
      defaultSize: { width, height },
      defaultPosition: position,
      closeOnBlur: true,
      closeOnEscape: true,
    });
  }

  effect(() => {
    Tray.set({ icon: appIcon, tooltip: "ZerAuth · 点击查看验证码", onClick: toggleMenu, menu: [
      { label: "打开 ZerAuth", onSelect: showMain },
      app.session() && { label: "锁定保险库", onSelect: app.lock },
      { type: "separator" },
      { label: "退出 ZerAuth", role: "quit" },
    ] });
  });
  cleanup(() => {
    stop();
    Tray.set(null);
  });
}

function CodeMenu(props: { app: AppState; showMain: () => void }) {
  const app = props.app;
  const window = currentWindow();
  function openApp() {
    window.close();
    props.showMain();
  }
  return (
    <View testID="menu-bar-codes" class="min-h-0 flex-1 gap-2 bg-background p-3">
      <Brand />
      <Scroll class="min-h-0 flex-1">
        <View class="gap-2">
          <If when={app.session()} else={
            <Action id="tray-unlock" label="已锁定 · 打开解锁" onPress={openApp} />
          }>
            <If when={app.groups().length === 0}>
              <Text class="p-2 text-[13px] text-muted-foreground">暂无账号</Text>
            </If>
            <Each of={app.groups()} key={(group) => group.id}>
              {(group) => (
                <View>
                  <Text class="px-2 py-1 text-xs font-medium text-muted-foreground">{group().name}</Text>
                  <Each of={group().accounts} key={(account) => account.id}>
                    {(account) => (
                      <Button testID={`tray-copy-${account().id}`} accessibilityLabel={`复制 ${account().name} 验证码`}
                        class="min-h-8 flex-row items-center gap-2 rounded px-2 hover:bg-muted active:opacity-75"
                        onPress={() => { void app.copy(account().id); window.close(); }}>
                        <Text class="min-w-0 flex-1 text-[13px] text-foreground" style={{ numberOfLines: 1 }}>{account().name}</Text>
                        <Text class="font-mono text-xs font-medium text-foreground">{app.codes().get(account().id)?.value ?? ""}</Text>
                        <Text class="w-9 text-right font-mono text-[11px] text-muted-foreground">{`${app.codes().get(account().id)?.remaining ?? account().period}s`}</Text>
                      </Button>
                    )}
                  </Each>
                </View>
              )}
            </Each>
          </If>
        </View>
      </Scroll>
      <View class="shrink-0 flex-row gap-2 border-t border-border pt-2">
        <Action id="tray-open" label="打开 ZerAuth" onPress={openApp} />
        <If when={app.session()}>
          <Action id="tray-lock" label="锁定" onPress={() => { app.lock(); window.close(); }} />
        </If>
        <Action id="tray-quit" label="退出" onPress={() => Application.quit()} />
      </View>
    </View>
  );
}
