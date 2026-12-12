import { Clipboard, Keyboard, cleanup, computed, effect, keymap, lifecycle, platform, signal, untracked, type ClipboardWrite } from "nsh";
import { AlertDialog, createNavStack } from "nsh/base";
import { Auth, type AccountGroup, type AccountSummary, type BiometricSettings, type CredentialSummary, type Session } from "zerauth/native";

export type FormRoute = { page: "form"; id?: string };
export type CredentialRoute = { page: "credential-form"; id?: string };
type Route = { page: "list" | "security" } | FormRoute | CredentialRoute;
type Section = "codes" | "credentials";
type ClipboardCopy = { result: ClipboardWrite; clear?: (current: () => boolean) => Promise<void> };

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : String(error);
}

function unixNow() {
  return Math.floor(Date.now() / 1000);
}

export function createAppState() {
  const android = platform.os === "android";
  const session = signal<Session | null>(null);
  const exists = signal<boolean | null>(null);
  const security = signal<BiometricSettings | null>(null);
  const biometricBusy = signal(false);
  const passwordMode = signal(false);
  const unlockMessage = signal("");
  const passwordVerified = signal(false);
  const suggestionDismissed = signal(false);
  const fatal = signal("");
  const section = signal<Section>("codes");
  const groups = signal<AccountGroup[]>([]);
  const category = signal("");
  const search = signal("");
  const credentials = signal<CredentialSummary[]>([]);
  const credentialSearch = signal("");
  const notice = signal("");
  const unix = signal(unixNow());
  const nav = createNavStack<Route>([{ page: "list" }]);
  let noticeTimer: ReturnType<typeof setTimeout> | undefined;
  let clipboardTimer: ReturnType<typeof setTimeout> | undefined;
  let copyAttempt = 0;
  let clipboardSequence = 0;
  let unlockAttempt = 0;
  let settingsRequest = 0;
  let coldPromptHandled = false;
  let disposed = false;

  const clock = setInterval(() => {
    const open = session();
    if (!open) return;
    if (android && !open.isOpen()) {
      lock();
      return;
    }
    const now = unixNow();
    if (now !== unix()) unix.set(now);
  }, 250);

  cleanup(() => {
    disposed = true;
    clearInterval(clock);
    clearTimeout(noticeTimer);
    clearTimeout(clipboardTimer);
    session()?.close();
  });

  Auth.vaultExists().then((present) => {
    if (!disposed) exists.set(present);
  }).catch((error) => {
    if (!disposed) fatal.set(errorText(error));
  });

  const showSecuritySuggestion = computed(() => {
    const current = security();
    return passwordVerified() && !suggestionDismissed() && current?.suggest === true;
  });
  const canUnlockBiometric = () => security()?.binding === "on" && security()?.available === true;

  async function refreshSecurity() {
    const request = ++settingsRequest;
    try {
      const current = await Auth.biometricSettings();
      if (!disposed && request === settingsRequest) security.set(current);
    } catch {
      if (!disposed && request === settingsRequest && !security()) {
        security.set({ binding: "off", available: false, suggest: false });
      }
    }
  }

  if (android) {
    effect(() => {
      if (lifecycle() !== "active") return;
      untracked(() => {
        const open = session();
        if (open && !open.isOpen()) lock();
        if (!biometricBusy()) void refreshSecurity();
      });
    });
    effect(() => {
      if (coldPromptHandled || lifecycle() !== "active" || exists() !== true || !security()) return;
      coldPromptHandled = true;
      untracked(() => {
        if (!passwordMode()) void unlockBiometric();
      });
    });
  }

  const codes = computed(() => {
    const open = session();
    // Mutations replace the summaries and refresh codes even within one tick.
    const accounts = groups();
    return new Map((open && accounts.length ? open.codes(unix()) : []).map((code) => [code.id, code]));
  });

  function refresh(resetFilters = false) {
    const updated = session()?.groups() ?? [];
    groups.set(updated);
    if (resetFilters) search.set("");
    if (resetFilters || !updated.some((group) => group.id === category())) category.set("");
  }

  function refreshCredentials(resetSearch = false) {
    credentials.set(session()?.credentials() ?? []);
    if (resetSearch) credentialSearch.set("");
  }

  async function unlock(password: string) {
    coldPromptHandled = true;
    const attempt = ++unlockAttempt;
    const open = await Auth.unlock(password, exists() === false);
    acceptUnlock(open, attempt, true);
  }

  function acceptUnlock(open: Session, attempt: number, verifiedByPassword: boolean) {
    if (disposed || attempt !== unlockAttempt || !open.isOpen()) {
      open.close();
      return;
    }
    Keyboard.dismiss();
    exists.set(true);
    unix.set(unixNow());
    passwordVerified.set(verifiedByPassword);
    session.set(open);
    refresh();
    refreshCredentials();
    if (android && verifiedByPassword && !security()?.available) void refreshSecurity();
  }

  async function unlockBiometric() {
    if (!canUnlockBiometric() || biometricBusy() || session() || lifecycle() !== "active") return;
    const attempt = ++unlockAttempt;
    unlockMessage.set("");
    biometricBusy.set(true);
    try {
      const open = await Auth.unlockBiometric();
      if (open) acceptUnlock(open, attempt, false);
    } catch (error) {
      if (disposed || attempt !== unlockAttempt) return;
      const code = error instanceof Error && "code" in error ? error.code : undefined;
      if (code === "BIOMETRIC_CHANGED") {
        const current = security();
        if (current) security.set({ ...current, binding: "changed" });
        passwordMode.set(true);
      } else if (code === "BIOMETRIC_USE_PASSWORD") {
        passwordMode.set(true);
      } else {
        unlockMessage.set(errorText(error));
      }
    } finally {
      if (!disposed) biometricBusy.set(false);
    }
  }

  async function dismissSecuritySuggestion() {
    suggestionDismissed.set(true);
    await Auth.dismissBiometricSuggestion().catch(() => {});
  }

  async function enableBiometric(password?: string) {
    const open = session();
    if (!open || biometricBusy()) return false;
    biometricBusy.set(true);
    Keyboard.dismiss();
    try {
      const result = await open.enableBiometric(password);
      if (disposed || session() !== open || !open.isOpen()) return false;
      if (result === "canceled") return false;
      if (result !== "done") throw new Error("暂时无法启用生物识别，请稍后再试");
      suggestionDismissed.set(false);
      await refreshSecurity();
      if (session() === open) flash("已启用生物识别解锁");
      return true;
    } finally {
      if (!disposed) biometricBusy.set(false);
    }
  }

  async function disableBiometric() {
    const open = session();
    if (!open || biometricBusy()) return;
    biometricBusy.set(true);
    try {
      const result = await AlertDialog.show({
        title: "关闭生物识别解锁？",
        description: "下次请用保险库主密码解锁。",
        closeOnEscape: true,
        closeOnBackdropPress: true,
        actions: [
          { id: "cancel", label: "取消", role: "cancel" },
          { id: "disable", label: "关闭", role: "destructive" },
        ],
      });
      if (result.action !== "disable" || session() !== open || !open.isOpen()) return;
      await open.disableBiometric();
      await refreshSecurity();
      if (session() === open) flash("已关闭生物识别解锁");
    } catch (error) {
      if (session() === open) flash(errorText(error));
    } finally {
      if (!disposed) biometricBusy.set(false);
    }
  }

  function flash(message: string) {
    clearTimeout(noticeTimer);
    notice.set(message);
    noticeTimer = setTimeout(() => notice.set(""), 3000);
  }

  function lock() {
    const open = session();
    coldPromptHandled = true;
    ++unlockAttempt;
    passwordMode.set(false);
    unlockMessage.set("");
    if (!open) return;
    Keyboard.dismiss();
    open.close();
    passwordVerified.set(false);
    session.set(null);
    nav.popToRoot();
    refresh(true);
    refreshCredentials(true);
    clearTimeout(noticeTimer);
    notice.set("");
  }

  function openForm(id?: string) {
    if (!session() || nav.routes().length !== 1) return;
    Keyboard.dismiss();
    nav.push({ page: "form", id });
  }

  function openCredentialForm(id?: string) {
    if (!session() || nav.routes().length !== 1) return;
    Keyboard.dismiss();
    nav.push({ page: "credential-form", id });
  }

  function switchSection(next: Section) {
    if (section() === next) return;
    Keyboard.dismiss();
    section.set(next);
  }

  function openSecurity() {
    if (!session() || nav.routes().length !== 1) return;
    Keyboard.dismiss();
    nav.push({ page: "security" });
    if (!biometricBusy()) void refreshSecurity();
  }

  function closeForm() {
    Keyboard.dismiss();
    nav.popToRoot();
  }

  function copy(id: string) {
    const open = session();
    const code = open?.code(id, unixNow());
    if (open && code) void copyValue(open, () => writeText(code));
  }

  function copyUsername(credential: CredentialSummary) {
    const open = session();
    if (open?.isOpen()) void copyValue(open, () => writeText(credential.username));
  }

  function copyPassword(id: string, historyIndex?: number) {
    const open = session();
    if (!open) return;
    void copyValue(open, async () => {
      const marker = await open.copyCredentialPassword(id, historyIndex);
      if (marker) {
        setTimeout(() => void Auth.clearPasswordCopy(marker).catch(() => {}), 30_000);
        return { result: "written" };
      }
      const password = session() === open ? open.credentialPassword(id, historyIndex) : null;
      return password ? writeText(password) : null;
    });
  }

  async function writeText(value: string): Promise<ClipboardCopy> {
    const result = await Clipboard.writeText(value);
    return {
      result,
      clear: async (current) => {
        if ((await Clipboard.readText()) === value && current()) {
          await Clipboard.writeText("");
        }
      },
    };
  }

  async function copyValue(open: Session, write: () => Promise<ClipboardCopy | null>) {
    const sequence = ++copyAttempt;
    try {
      const copy = await write();
      if (!copy || disposed) return;
      if (copy.result === "failed") throw new Error("无法写入剪贴板");
      if (sequence < clipboardSequence) return;
      clipboardSequence = sequence;
      clearTimeout(clipboardTimer);
      if (session() === open) flash(copy.result === "written" ? "已复制" : "已请求复制");
      const clear = copy.clear;
      if (clear) {
        const current = () => sequence === clipboardSequence;
        clipboardTimer = setTimeout(() => {
          if (current()) void clear(current).catch(() => {});
        }, 30_000);
      }
    } catch (error) {
      if (!disposed && sequence === copyAttempt && session() === open) flash(errorText(error));
    }
  }

  async function confirmRemoval(title: string, description: string, remove: (open: Session) => void, message: string) {
    const open = session();
    if (!open) return;
    try {
      const result = await AlertDialog.show({
        title,
        description,
        closeOnEscape: true,
        closeOnBackdropPress: true,
        actions: [
          { id: "cancel", label: "取消", role: "cancel" },
          { id: "remove", label: "移除", role: "destructive" },
        ],
      });
      if (result.action !== "remove" || session() !== open) return;
      remove(open);
      flash(message);
    } catch (error) {
      if (session() === open) flash(`移除失败：${errorText(error)}`);
    }
  }

  function remove(account: AccountSummary) {
    return confirmRemoval("移除账号？", `${account.issuer || account.name} · ${account.name}`, (open) => {
      open.removeAccount(account.id);
      refresh();
    }, "账号已移除");
  }

  function removeCredential(credential: CredentialSummary) {
    return confirmRemoval("移除密码条目？", `${credential.platform} · ${credential.username}`, (open) => {
      open.removeCredential(credential.id);
      refreshCredentials();
    }, "密码条目已移除");
  }

  keymap.bind("mod+l", lock, { when: "always" });
  keymap.bind("mod+n", () => section() === "codes" ? openForm() : openCredentialForm(), { when: "always" });

  return { android, session, exists, fatal, groups, category, search, notice, codes, nav, unlock, refresh,
    lock, openForm, closeForm, copy, remove, flash, security, biometricBusy, passwordMode, unlockMessage,
    showSecuritySuggestion, canUnlockBiometric, unlockBiometric, dismissSecuritySuggestion,
    enableBiometric, disableBiometric, openSecurity, section, switchSection, credentials, credentialSearch,
    refreshCredentials, openCredentialForm, copyUsername, copyPassword, removeCredential };
}

export type AppState = ReturnType<typeof createAppState>;
