package main

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/oneo-me/nsgo/core"
	"github.com/oneo-me/nsgo/nsgotest"
	"zer-auth/internal/app"
	"zer-auth/internal/otp"
	"zer-auth/internal/vault"
)

func navigationApp(t *testing.T, opts ...nsgotest.Option) (*nsgotest.App, string, []otp.Account) {
	t.Helper()
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	var accounts []otp.Account
	for i := range 8 {
		accounts = append(accounts, exampleAccount(t, "Google", fmt.Sprintf("Account %02d", i), i+80))
	}
	if err := v.Save(accounts); err != nil {
		t.Fatal(err)
	}
	v.Close()
	options := append([]nsgotest.Option{nsgotest.Size(390, 600)}, opts...)
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: true}), options...)
	ui.Type("id:password", testPassword)
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	return ui, dir, accounts
}

func TestNavigationAddEditAndScrollRestoration(t *testing.T) {
	ui, dir, accounts := navigationApp(t)
	ui.Scroll("id:accounts", 170)
	list := ui.Find("id:accounts")
	oldID, offset := list.ID, list.Offset.Y
	ui.Press("id:add-account")
	ui.Find("text:添加账号")
	if len(ui.Query("id:accounts")) != 0 {
		t.Fatal("covered list remained visible to queries")
	}
	ui.Type("id:account-name", "cancelled draft")
	ui.Press("id:back")
	if len(ui.Query("id:secret")) != 0 {
		t.Fatal("form remained mounted after returning")
	}
	list = ui.Find("id:accounts")
	if list.ID != oldID || math.Abs(float64(list.Offset.Y-offset)) > 1 {
		t.Fatalf("list lost its position: id %v -> %v, offset %v -> %v", oldID, list.ID, offset, list.Offset.Y)
	}
	ui.Scroll("id:accounts", -10000)
	ui.Press("id:account-menu-" + accounts[0].ID)
	ui.Press("id:edit-" + accounts[0].ID)
	ui.Find("text:编辑账号")
	if got := ui.Find("id:account-name").Text; got != accounts[0].Name {
		t.Fatalf("edited wrong account: %q", got)
	}
	ui.Clear("id:account-name")
	ui.Type("id:account-name", "Edited account")
	ui.Press("id:save-account")
	ui.Find("text:Edited account")
	if len(ui.Query("id:secret")) != 0 {
		t.Fatal("saved form was not disposed")
	}
	saved := storedAccounts(t, dir)
	if len(saved) != len(accounts) {
		t.Fatal("editing duplicated an account")
	}
	found := false
	for _, a := range saved {
		if a.ID == accounts[0].ID {
			found = a.Name == "Edited account" && a.Secret == accounts[0].Secret
		}
	}
	if !found {
		t.Fatal("edited account did not persist")
	}
	ui.Screenshot("15-navigation-return")
}

func TestNavigationReverseAndImmediateLock(t *testing.T) {
	ui, _, _ := navigationApp(t, nsgotest.ManualFrames())
	ui.Press("id:add-account")
	ui.Find("id:navigation-blocker")
	ui.Advance(80 * time.Millisecond)
	x := ui.Find("id:form-page").Animated.TranslateX
	if x <= 0 || x >= 32 {
		t.Fatalf("expected an intermediate form frame, got x=%v", x)
	}
	ui.Back()
	ui.Advance(400 * time.Millisecond)
	if len(ui.Query("id:form-page")) != 0 || len(ui.Query("id:navigation-blocker")) != 0 {
		t.Fatal("reversed transition got stuck")
	}
	ui.Press("id:add-account")
	ui.Advance(80 * time.Millisecond)
	ui.Key("mod+l")
	ui.Find("id:password")
	if len(ui.Query("id:page-stack")) != 0 {
		t.Fatal("locking retained the moving account pages")
	}
	ui.Advance(time.Second)
	ui.Find("id:password")
	if len(ui.Query("id:secret")) != 0 {
		t.Fatal("old animation restored the form after locking")
	}
}

func TestNavigationReducedMotionAndRepeatedOpen(t *testing.T) {
	ui, _, _ := navigationApp(t, nsgotest.ManualFrames(), nsgotest.Environment(core.Environment{ReduceMotion: true}))
	ui.Press("id:add-account")
	if len(ui.Query("id:navigation-blocker")) != 0 {
		t.Fatal("reduced motion waited for an animation")
	}
	if x := ui.Find("id:form-page").Animated.TranslateX; x != 0 {
		t.Fatalf("reduced motion translated the form: %v", x)
	}
	ui.Type("id:account-name", "Keep this draft")
	ui.Key("mod+n")
	if got := ui.Find("id:account-name").Text; got != "Keep this draft" {
		t.Fatal("repeated Add reset the form")
	}
	ui.SetEnvironment(core.Environment{ReduceMotion: false})
	if len(ui.Query("id:navigation-blocker")) != 0 {
		t.Fatal("changing a preference restarted a settled entry")
	}
	ui.Back()
	ui.Advance(300 * time.Millisecond)
	ui.Find("id:add-account")
	if len(ui.Query("id:secret")) != 0 {
		t.Fatal("reduced motion retained the closing form")
	}
	ui.SetEnvironment(core.Environment{ReduceMotion: true})
	ui.Press("id:add-account")
	if got := ui.Find("id:account-name").Text; got != "" {
		t.Fatal("new form retained a cancelled draft")
	}
}

func TestNavigationReducedMotionDuringEntry(t *testing.T) {
	ui, _, _ := navigationApp(t, nsgotest.ManualFrames())
	ui.Press("id:add-account")
	ui.Advance(80 * time.Millisecond)
	ui.SetEnvironment(core.Environment{ReduceMotion: true})
	if len(ui.Query("id:navigation-blocker")) != 0 {
		t.Fatal("enabling reduced motion did not settle entry")
	}
	if x := ui.Find("id:form-page").Animated.TranslateX; x != 0 {
		t.Fatal("form remained between pages")
	}
	ui.Back()
	ui.Find("id:add-account")
}

// Runs a paced, isolated fixture on Android for recording the actual motion.
// The host recorder listens only for these markers, never for account data.
func TestNavigationMotionPreview(t *testing.T) {
	if nsgotest.Target() != "android" {
		t.Skip("Android visual capture fixture")
	}
	ui, _, accounts := navigationApp(t)
	fmt.Println("ZERAUTH_MOTION_CAPTURE_START")
	time.Sleep(900 * time.Millisecond)
	ui.Press("id:add-account")
	ui.Find("text:添加账号")
	time.Sleep(500 * time.Millisecond)
	ui.Press("id:back")
	time.Sleep(500 * time.Millisecond)
	ui.Press("id:account-menu-" + accounts[0].ID)
	time.Sleep(300 * time.Millisecond)
	ui.Press("id:edit-" + accounts[0].ID)
	ui.Find("text:编辑账号")
	time.Sleep(600 * time.Millisecond)
	ui.Press("id:back")
	ui.Find("id:add-account")
	time.Sleep(500 * time.Millisecond)
	fmt.Println("ZERAUTH_MOTION_CAPTURE_END")
	time.Sleep(900 * time.Millisecond)
}

func TestNavigationIgnoresRepeatedSaveDuringExit(t *testing.T) {
	ui, dir, accounts := navigationApp(t, nsgotest.ManualFrames())
	ui.Press("id:add-account")
	ui.Advance(300 * time.Millisecond)
	ui.Type("id:secret", "JBSWY3DPEHPK3PXP")
	ui.Press("id:save-account")
	// The old form is still present for its exit, but its action must be inert.
	ui.Press("id:save-account")
	if got := len(storedAccounts(t, dir)); got != len(accounts)+1 {
		t.Fatalf("rapid save stored %d accounts", got)
	}
	ui.Advance(400 * time.Millisecond)
	if len(ui.Query("id:secret")) != 0 {
		t.Fatal("saved form did not leave")
	}
}
