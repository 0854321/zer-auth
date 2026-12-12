import { Scroll, Text, View, computed } from "nsh";
import { Input, Menu, MenuItem } from "nsh/base";
import type { CredentialSummary } from "zerauth/native";
import { Action, backdropClass, menuItemClass, popupClass } from "./controls";
import type { AppState } from "./state";

export function CredentialList(props: { app: AppState }) {
  const app = props.app;
  const filtered = computed(() => {
    const query = app.credentialSearch().trim().toLowerCase();
    return app.credentials().filter(({ platform, username }) =>
      !query || `${platform} ${username}`.toLowerCase().includes(query));
  });

  return (
    <View class="min-h-0 flex-1">
      <View class="shrink-0 gap-3 px-5 pb-4">
        <Input testID="credential-search" accessibilityLabel="搜索平台或登录账号" placeholder="搜索平台或登录账号"
          autoCorrect={false} autoCapitalize="none" value={app.credentialSearch()}
          onChange={({ value }) => app.credentialSearch.set(value)}
          class="h-9 rounded-md border border-border px-3 text-[13px] text-foreground placeholder:text-muted-foreground focus:border-foreground" />
        <Text class="text-right text-xs text-muted-foreground">{`${filtered().length} 个密码条目`}</Text>
      </View>
      <Scroll testID="credentials" class="min-h-0 flex-1" keyboardDismissMode="on-drag">
        <View class="gap-3 px-5 pb-6" style={{ marginBottom: "env(safe-area-inset-bottom)" }}>
          <If when={filtered().length === 0}>
            <View class="items-center px-4 py-16">
              <Text class="text-[13px] text-muted-foreground">
                {app.credentialSearch().trim() ? "没有匹配的密码条目" : "暂无密码条目"}
              </Text>
            </View>
          </If>
          <Each of={filtered()} key={(credential) => credential.id}>
            {(credential) => <CredentialCard app={app} credential={credential()} />}
          </Each>
        </View>
      </Scroll>
    </View>
  );
}

function CredentialCard(props: { app: AppState; credential: CredentialSummary }) {
  const app = props.app;
  const credential = () => props.credential;

  return (
    <View testID={`credential-${credential().id}`} class="gap-3 rounded-lg border border-border p-3.5">
      <View class="flex-row items-start gap-2">
        <View class="min-w-0 flex-1 gap-1">
          <Text class="text-sm font-semibold text-foreground" style={{ numberOfLines: 1 }}>{credential().platform}</Text>
          <Text class="text-[13px] text-muted-foreground" style={{ numberOfLines: 1 }}>{credential().username}</Text>
        </View>
        <Menu align="end" offset={5} class="h-8 w-9 items-center justify-center rounded hover:bg-muted"
          popupClass={popupClass} backdropClass={backdropClass}
          trigger={<Text class="text-base text-muted-foreground" accessibilityLabel="密码条目操作">⋯</Text>}>
          <MenuItem class={menuItemClass} onSelect={() => app.openCredentialForm(credential().id)}>
            <Text class="text-[13px] text-foreground">查看或编辑</Text>
          </MenuItem>
          <MenuItem class={menuItemClass} onSelect={() => void app.removeCredential(credential())}>
            <Text class="text-[13px] text-destructive">移除</Text>
          </MenuItem>
        </Menu>
      </View>
      <View class="flex-row gap-2">
        <Action id={`copy-username-${credential().id}`} label="复制账号" onPress={() => app.copyUsername(credential())} />
        <Action id={`copy-password-${credential().id}`} label="复制密码" onPress={() => app.copyPassword(credential().id)} />
      </View>
    </View>
  );
}
