package main

import (
	"encoding/base32"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oneo-me/nsgo/nsgotest"
	"zer-auth/internal/app"
	"zer-auth/internal/otp"
	"zer-auth/internal/vault"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

var nativeTrayCheck func(*testing.T)

func TestNativeMenuBar(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("requires the macOS native test host")
	}
	if nativeTrayCheck == nil {
		t.Fatal("native tray test bridge was not linked")
	}
	nativeTrayCheck(t)
}

func waitFor(t *testing.T, ui *nsgotest.App, selector string) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		ui.Settle()
		if len(ui.Query(selector)) != 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s\n%s", selector, ui.Dump())
}

func TestCreateImportCopyAndLock(t *testing.T) {
	dir := t.TempDir()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: nsgotest.Target() == ""}), nsgotest.Size(480, 760))
	ui.Screenshot("01-welcome")
	ui.Type("id:password", "test passphrase")
	ui.Type("id:confirm-password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	ui.Press("id:add-account")
	ui.Press("id:tab-link")
	ui.Type("id:import-uri", "otpauth://totp/GitHub:zer%40example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub")
	ui.Press("id:save-account")
	ui.Find("text:GitHub")
	ui.Screenshot("02-accounts")
	v, err := vault.Open(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	a := v.Accounts()[0]
	v.Close()
	ui.Press("id:copy-" + a.ID)
	if len(ui.Clipboard) != 6 || strings.Contains(ui.Clipboard, " ") {
		t.Fatalf("copied invalid token %q", ui.Clipboard)
	}
	ui.Type("id:search", "missing")
	ui.Find("text:没有匹配的账号")
	ui.Clear("id:search")
	ui.Press("id:lock")
	ui.Find("id:password")
	if len(ui.Query("text:zer@example.com")) != 0 {
		t.Fatal("locked screen exposed account")
	}
	ui.Type("id:password", "incorrect password")
	ui.Press("id:unlock")
	waitFor(t, ui, "text:密码不正确")
	ui.Clear("id:password")
	ui.Type("id:password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:copy-"+a.ID)
}

func TestManualImportDuplicateAndRemove(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: true}))
	ui.Type("id:password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	ui.Press("id:add-account")
	ui.Press("id:tab-manual")
	ui.Press("id:provider-picker")
	ui.Press("id:provider-custom")
	ui.Type("id:issuer", "Example")
	ui.Type("id:account-name", "test@example.com")
	ui.Type("id:secret", "jbsw y3dp ehpk 3pxp")
	ui.Screenshot("03-manual-import")
	ui.Press("id:save-account")
	ui.Find("text:Example")
	ui.Press("id:add-account")
	ui.Press("id:tab-link")
	ui.Type("id:import-uri", "otpauth://totp/Example:test@example.com?secret=JBSWY3DPEHPK3PXP")
	ui.Press("id:save-account")
	ui.Find("text:此密钥已添加")
	ui.Press("id:back")
	v, err = vault.Open(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	id := v.Accounts()[0].ID
	v.Close()
	ui.Press("id:account-menu-" + id)
	ui.Press("id:remove-" + id)
	ui.Answer(0)
	ui.Find("id:copy-" + id)
	ui.Press("id:account-menu-" + id)
	ui.Press("id:remove-" + id)
	ui.Answer(1)
	ui.Find("text:暂无账号")
	ui.Screenshot("04-empty")
}

func TestPersistenceAfterRestart(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	a, err := otp.ParseURI("otpauth://totp/Google:zer@example.com?secret=JBSWY3DPEHPK3PXP&issuer=Google")
	if err != nil {
		t.Fatal(err)
	}
	if err = v.Save([]otp.Account{a}); err != nil {
		t.Fatal(err)
	}
	v.Close()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: true}), nsgotest.Size(390, 844))
	ui.Type("id:password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:copy-"+a.ID)
	ui.Screenshot("05-phone")
	ui.Press("id:copy-" + a.ID)
	if len(ui.Clipboard) != 6 {
		t.Fatal("restored account does not generate tokens")
	}
	if _, err := os.Stat(filepath.Join(dir, "accounts.vault")); err != nil {
		t.Fatal(err)
	}
}

func TestManualImportCanScrollToBottom(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: true}), nsgotest.Size(480, 600))
	ui.Type("id:password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	ui.Press("id:add-account")
	ui.Press("id:tab-manual")
	ui.Press("id:provider-picker")
	ui.Press("id:provider-custom")
	ui.Press("id:advanced-toggle")
	scroll := ui.Find("id:page-content")
	t.Logf("before scroll: viewport=%v content=%v offset=%v", scroll.Frame, scroll.Content, scroll.Offset)
	for range 4 {
		scroll = ui.Find("id:page-content")
		if scroll.Content.Height-scroll.Frame.Size.Height-scroll.Offset.Y <= 1 {
			break
		}
		ui.Scroll("id:page-content", 10000)
	}
	ui.Screenshot("06-import-scrolled")
	scroll = ui.Find("id:page-content")
	end := scroll.Content.Height - scroll.Frame.Size.Height
	if end <= 0 || scroll.Offset.Y < end-1 {
		t.Fatalf("cannot reach bottom: end=%v offset=%v", end, scroll.Offset)
	}
	position := scroll.Offset.Y
	deadline := time.Now().Add(1200 * time.Millisecond)
	for time.Now().Before(deadline) {
		ui.Settle()
		time.Sleep(25 * time.Millisecond)
	}
	if got := ui.Find("id:page-content").Offset.Y; got < position-1 {
		t.Fatalf("scroll jumped back from %v to %v", position, got)
	}
}

func TestAccountListCanScrollToBottom(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	var accounts []otp.Account
	for i := range 12 {
		a := otp.Account{Issuer: fmt.Sprintf("Service %02d", i), Name: "test@example.com",
			Secret: base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(fmt.Sprintf("test-account-%02d-secret", i)))}
		if err := a.Normalize(); err != nil {
			t.Fatal(err)
		}
		accounts = append(accounts, a)
	}
	if err := v.Save(accounts); err != nil {
		t.Fatal(err)
	}
	v.Close()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: true}), nsgotest.Size(390, 600))
	ui.Type("id:password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	scroll := ui.Find("id:accounts")
	if scroll.Frame.Size.Height >= 600 {
		t.Fatalf("account list expanded past the window: %v", scroll.Frame)
	}
	// Native trackpad events use whole-pixel deltas, so a long gesture
	// may stop a few pixels short. Continue swiping until the bottom.
	for range 4 {
		scroll = ui.Find("id:accounts")
		if scroll.Content.Height-scroll.Frame.Size.Height-scroll.Offset.Y <= 2 {
			break
		}
		ui.Scroll("id:accounts", 10000)
	}
	scroll = ui.Find("id:accounts")
	end := scroll.Content.Height - scroll.Frame.Size.Height
	if end <= 0 || scroll.Offset.Y < end-2 {
		t.Fatalf("cannot reach last account: end=%v offset=%v", end, scroll.Offset)
	}
	ui.Screenshot("07-accounts-scrolled")
	ui.Press("id:copy-" + accounts[len(accounts)-1].ID)
	if len(ui.Clipboard) != 6 {
		t.Fatal("cannot copy the last account's code")
	}
}
