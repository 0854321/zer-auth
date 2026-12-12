import { Scroll, Text, View, computed } from "nsh";
import { Button, Input, Menu, MenuItem } from "nsh/base";
import type { AccountSummary } from "zerauth/native";
import { Mark, backdropClass, menuItemClass, popupClass } from "./controls";
import { SecuritySuggestion } from "./SecuritySettings";
import type { AppState } from "./state";

export function AccountList(props: { app: AppState }) {
  const app = props.app;
  const filtered = computed(() => {
    const query = app.search().trim().toLowerCase();
    const selection = app.category();
    return app.groups().filter((group) => !selection || group.id === selection)
      .map((group) => ({ ...group, accounts: group.accounts.filter((account) =>
        !query || `${account.issuer} ${account.name} ${group.name}`.toLowerCase().includes(query)) }))
      .filter((group) => group.accounts.length > 0);
  });
  const count = computed(() => filtered().reduce((total, group) => total + group.accounts.length, 0));

  return (
    <View class="min-h-0 flex-1">
      <View class="shrink-0 gap-3 px-5 pb-4">
        <Input testID="search" accessibilityLabel="搜索账号" placeholder="搜索账号" autoCorrect={false}
          autoCapitalize="none" value={app.search()} onChange={({ value }) => app.search.set(value)}
          class="h-9 rounded-md border border-border px-3 text-[13px] text-foreground placeholder:text-muted-foreground focus:border-foreground" />
        <View class="flex-row items-center justify-between gap-2">
          <CategoryFilter app={app} />
          <Text class="shrink-0 text-xs text-muted-foreground">{`${count()} 个账号`}</Text>
        </View>
      </View>
      <Scroll testID="accounts" class="min-h-0 flex-1" keyboardDismissMode="on-drag">
        <View class="gap-6 px-5 pb-6" style={{ marginBottom: "env(safe-area-inset-bottom)" }}>
          <If when={app.showSecuritySuggestion()}>
            <SecuritySuggestion app={app} />
          </If>
          <If when={count() === 0}>
            <View class="items-center px-4 py-16">
              <Text class="text-[13px] text-muted-foreground">
                {app.search().trim() || app.category() ? "没有匹配的账号" : "暂无账号"}
              </Text>
            </View>
          </If>
          <Each of={filtered()} key={(group) => group.id}>
            {(group) => (
              <View testID={`group-${group().id}`} class="gap-2.5">
                <View class="flex-row items-center gap-2">
                  <Mark value={group().mark} />
                  <Text class="text-[13px] font-semibold text-foreground">{group().name}</Text>
                  <Text class="text-[11px] text-muted-foreground">{group().accounts.length}</Text>
                </View>
                <View class="overflow-hidden rounded-lg border border-border">
                  <Each of={group().accounts} key={(account) => account.id}>
                    {(account, index) => <AccountCard app={app} account={account()} divided={index() > 0} />}
                  </Each>
                </View>
              </View>
            )}
          </Each>
        </View>
      </Scroll>
    </View>
  );
}

function CategoryFilter(props: { app: AppState }) {
  const app = props.app;
  const label = () => app.groups().find((group) => group.id === app.category())?.name ?? "全部平台";
  return (
    <Menu offset={5} margin={12}
      class="h-8 max-w-[72%] flex-row items-center gap-2 rounded-md border border-border px-2.5"
      popupClass={popupClass} backdropClass={backdropClass}
      trigger={(
        <View testID="category-filter" class="flex-row items-center gap-1.5">
          <Text class="min-w-0 shrink text-xs text-foreground" accessibilityLabel={`筛选平台 · ${label()}`}
            style={{ numberOfLines: 1 }}>{label()}</Text>
          <Text class="text-xs text-muted-foreground">⌄</Text>
        </View>
      )}>
      <MenuItem testID="filter-all" class={menuItemClass} onSelect={() => app.category.set("")}>
        <Text class="text-[13px] font-medium text-foreground">全部平台</Text>
      </MenuItem>
      <Each of={app.groups()} key={(group) => group.id}>
        {(group) => (
          <MenuItem testID={`filter-${group().id}`} class={menuItemClass} onSelect={() => app.category.set(group().id)}>
            <Mark value={group().mark} />
            <Text class="min-w-0 flex-1 text-[13px] text-foreground" style={{ numberOfLines: 1 }}>{group().name}</Text>
            <Text class="text-[11px] text-muted-foreground">{group().accounts.length}</Text>
          </MenuItem>
        )}
      </Each>
    </Menu>
  );
}

function AccountCard(props: { app: AppState; account: AccountSummary; divided: boolean }) {
  const account = () => props.account;
  const code = () => props.app.codes().get(account().id);
  const ending = () => (code()?.remaining ?? account().period) <= 5;
  return (
    <View testID={`account-${account().id}`} class="gap-2 p-3.5" classList={{ "border-t border-border": props.divided }}>
      <View class="flex-row items-center gap-2">
        <Text class="min-w-0 flex-1 text-[13px] text-muted-foreground" style={{ numberOfLines: 1 }}>{account().name}</Text>
        <Menu align="end" offset={5}
          class="h-6 w-8 items-center justify-center rounded hover:bg-muted"
          popupClass={popupClass} backdropClass={backdropClass}
          trigger={<Text testID={`account-menu-${account().id}`} class="text-base text-muted-foreground" accessibilityLabel="账号操作">⋯</Text>}>
          <MenuItem testID={`edit-${account().id}`} class={menuItemClass} onSelect={() => props.app.openForm(account().id)}>
            <Text class="text-[13px] text-foreground">编辑</Text>
          </MenuItem>
          <MenuItem testID={`remove-${account().id}`} class={menuItemClass} onSelect={() => void props.app.remove(account())}>
            <Text class="text-[13px] text-destructive">移除</Text>
          </MenuItem>
        </Menu>
      </View>
      <Button testID={`copy-${account().id}`} accessibilityLabel={`复制 ${account().name} 验证码`}
        class="h-9 flex-row items-center gap-2.5 active:opacity-70" onPress={() => void props.app.copy(account().id)}>
        <Text testID={`code-${account().id}`} class="flex-1 font-mono text-[28px] font-semibold tracking-wider text-foreground"
          classList={{ "text-destructive": ending() }}>{code()?.value ?? ""}</Text>
        <Text class="font-mono text-[11px] text-muted-foreground">{`${code()?.remaining ?? account().period}s`}</Text>
        <Text class="text-xs text-muted-foreground">复制</Text>
      </Button>
      <View class="h-0.5 overflow-hidden rounded-full bg-muted">
        <View class="h-full bg-primary" classList={{ "bg-destructive": ending() }}
          style={{ width: `${((code()?.remaining ?? account().period) / account().period) * 100}%` }} />
      </View>
    </View>
  );
}
