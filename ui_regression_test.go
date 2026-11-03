package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/oneo-me/nsgo/core"
	"github.com/oneo-me/nsgo/nsgotest"
	"zer-auth/internal/app"
	"zer-auth/internal/otp"
	"zer-auth/internal/vault"
)

func TestImportNoticeExpiresAfterLeavingForm(t *testing.T) {
	ui, _ := seededApp(t, nil)
	ui.Press("id:add-account")
	ui.Type("id:secret", "JBSWY3DPEHPK3PXP")
	ui.Press("id:save-account")
	ui.Find("text:已添加 1 个账号")
	ui.Advance(3100 * time.Millisecond)
	if len(ui.Query("id:notice")) != 0 {
		t.Fatal("add notice remained after 3 seconds")
	}
}

func TestPasteSecretExplainsEmptyClipboard(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	v.Close()
	var setClipboard func(string)
	ui := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		setClipboard = func(value string) { cx.Post(func() { cx.SetClipboard(value) }) }
		return app.Root(app.Config{DataDir: dir, DisableTray: true})(cx)
	})
	ui.Type("id:password", testPassword)
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	ui.Press("id:add-account")
	setClipboard("")
	ui.Settle()
	ui.Press("id:paste-secret")
	waitFor(t, ui, "text:剪贴板中没有可粘贴的文本")
	setClipboard("  JBSWY3DPEHPK3PXP  ")
	ui.Settle()
	ui.Press("id:paste-secret")
	waitFor(t, ui, "text:已粘贴密钥")
	if got := ui.Find("id:secret").Text; got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("pasted %q", got)
	}
	ui.Press("id:save-account")
	ui.Find("id:group-google")
}

func TestRepeatedNoticeGetsFullLifetime(t *testing.T) {
	a := exampleAccount(t, "Google", "test", 42)
	ui, _ := seededApp(t, []otp.Account{a})
	ui.Press("id:copy-" + a.ID)
	ui.Advance(2 * time.Second)
	ui.Press("id:copy-" + a.ID)
	ui.Advance(1100 * time.Millisecond)
	ui.Find("text:已复制")
	ui.Advance(2 * time.Second)
	if len(ui.Query("id:notice")) != 0 {
		t.Fatal("repeated notice did not expire")
	}
}

func TestAppearanceSwitchKeepsFormValues(t *testing.T) {
	ui, _ := seededApp(t, nil)
	ui.Press("id:add-account")
	ui.Type("id:secret", "JBSWY3DPEHPK3PXP")
	ui.Type("id:account-name", "theme test")
	ui.Press("id:advanced-toggle")
	env := core.Environment{Dark: true}
	ui.SetEnvironment(env)
	ui.Find("id:sha256")
	if got := ui.Find("id:account-name").Text; got != "theme test" {
		t.Fatalf("lost name: %q", got)
	}
	if got := ui.Find("id:secret").Text; got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("lost secret: %q", got)
	}
	if got := ui.Find("id:save-account").Style.Background; got != core.RGB(0xfafafa) {
		t.Fatalf("dark button fill=%v", got)
	}
	if got := ui.Find("id:app-root").Style.Background; got != core.RGB(0x09090b) {
		t.Fatalf("dark page fill=%v", got)
	}
	if !ui.Find("id:secret").Input.Masked {
		t.Fatal("appearance switch removed the secret mask")
	}
	ui.Screenshot("12-dark-form")
	env.Dark = false
	ui.SetEnvironment(env)
	if got := ui.Find("id:save-account").Style.Background; got != core.RGB(0x18181b) {
		t.Fatalf("light button fill=%v", got)
	}
	ui.Press("id:save-account")
	ui.Find("text:theme test")
	env.Dark = true
	ui.SetEnvironment(env)
	if got := ui.Find("id:search").Parent.Style.BorderColor; got != core.RGB(0x3f3f46) {
		t.Fatalf("dark search border=%v", got)
	}
	ui.Screenshot("13-dark-list")
	ui.Press("id:category-filter")
	ui.Find("id:filter-google")
	ui.Screenshot("14-dark-menu")
}
