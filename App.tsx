import { View, lifecycle, mount, reduceMotion } from "nsh";
import { NavPage, NavStack } from "nsh/base";
import { AccountList } from "./ui/AccountList";
import { AccountForm } from "./ui/AccountForm";
import { CredentialList } from "./ui/CredentialList";
import { CredentialForm } from "./ui/CredentialForm";
import { LockScreen } from "./ui/LockScreen";
import { SecuritySettings } from "./ui/SecuritySettings";
import { Action, Brand, Notice } from "./ui/controls";
import { createAppState, type AppState } from "./ui/state";
import { installMenuBar } from "./ui/menu-bar";

function App() {
  const app = createAppState();
  installMenuBar(app);

  return (
    <View testID="app-root" class="relative min-h-0 flex-1 bg-background">
      <If when={app.session()} else={<LockScreen app={app} />}>
        <NavStack state={app.nav} testID="page-stack" class="min-h-0 flex-1">
          {(route) => (
            <NavPage headerVisible={false} animation={reduceMotion() ? "none" : "slide"} class="bg-background">
              {route.page === "form" ? <AccountForm app={app} route={route} />
                : route.page === "credential-form" ? <CredentialForm app={app} route={route} />
                : route.page === "security" ? <SecuritySettings app={app} /> : <VaultHome app={app} />}
            </NavPage>
          )}
        </NavStack>
      </If>
      <Notice text={app.notice()} />
      <If when={app.android && lifecycle() === "background"}>
        <View class="absolute inset-0 z-20 bg-background" />
      </If>
    </View>
  );
}

function VaultHome(props: { app: AppState }) {
  const app = props.app;
  const codes = () => app.section() === "codes";

  return (
    <View testID="list-page" class="w-full min-h-0 max-w-[720px] flex-1 self-center pt-[env(safe-area-inset-top)]">
      <View class="shrink-0 gap-3 px-5 pt-5 pb-3">
        <View class="flex-row items-center gap-2">
          <Brand />
          <View class="flex-1" />
          <If when={app.android}>
            <Action id="security" label="设置" glyph="⚙︎" variant="quiet" touch onPress={app.openSecurity} />
          </If>
          <Action id="lock" label="锁定" onPress={app.lock} />
          <If when={codes()} else={
            <Action id="add-credential" label="添加" variant="primary" onPress={() => app.openCredentialForm()} />
          }>
            <Action id="add-account" label="添加" variant="primary" onPress={() => app.openForm()} />
          </If>
        </View>
        <View class="flex-row gap-1 rounded-lg bg-muted p-1">
          <Action id="section-codes" label="验证码" variant="choice" selected={codes()} onPress={() => app.switchSection("codes")} />
          <Action id="section-credentials" label="账号密码" variant="choice" selected={!codes()} onPress={() => app.switchSection("credentials")} />
        </View>
      </View>
      <If when={codes()} else={<CredentialList app={app} />}>
        <AccountList app={app} />
      </If>
    </View>
  );
}

mount(App);
