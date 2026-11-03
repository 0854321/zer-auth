package main

import (
	"encoding/base32"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/oneo-me/nsgo/nsgotest"
	"zer-auth/internal/app"
	"zer-auth/internal/otp"
	"zer-auth/internal/vault"
)

const testPassword = "test passphrase"

func TestIdleKeepsVaultUnlocked(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("advances the headless clock")
	}
	ui, _ := seededApp(t, nil)
	ui.Advance(16 * time.Minute)
	// Give the real ticker a chance to post its next clock update.
	time.Sleep(1200 * time.Millisecond)
	ui.Settle()
	ui.Find("id:add-account")
	if len(ui.Query("id:password")) != 0 {
		t.Fatal("idle time locked the vault")
	}
	ui.Press("id:lock")
	ui.Find("id:password")
}

func seededApp(t *testing.T, accounts []otp.Account) (*nsgotest.App, string) {
	t.Helper()
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Save(accounts); err != nil {
		t.Fatal(err)
	}
	v.Close()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir, DisableTray: true}), nsgotest.Size(480, 760))
	ui.Type("id:password", testPassword)
	ui.Press("id:unlock")
	waitFor(t, ui, "id:add-account")
	return ui, dir
}

func storedAccounts(t *testing.T, dir string) []otp.Account {
	t.Helper()
	v, err := vault.Open(filepath.Join(dir, "accounts.vault"), testPassword)
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	return v.Accounts()
}

func exampleAccount(t *testing.T, issuer, name string, n int) otp.Account {
	t.Helper()
	a := otp.Account{Issuer: issuer, Name: name, Secret: base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(fmt.Sprintf("fixture-account-%d-secret", n)))}
	if err := a.Normalize(); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestGoogleNeedsOnlySecret(t *testing.T) {
	ui, dir := seededApp(t, nil)
	ui.Press("id:add-account")
	ui.Press("id:provider-picker")
	ui.Press("id:provider-google")
	if len(ui.Query("id:sha1")) != 0 {
		t.Fatal("advanced options should be collapsed")
	}
	ui.Type("id:secret", "JBSWY3DPEHPK3PXP")
	ui.Screenshot("08-google-add")
	ui.Press("id:save-account")
	ui.Find("id:group-google")
	accounts := storedAccounts(t, dir)
	if len(accounts) != 1 {
		t.Fatalf("got %d accounts", len(accounts))
	}
	a := accounts[0]
	if a.Issuer != "Google" || a.Algorithm != "SHA1" || a.Digits != 6 || a.Period != 30 || a.Name != "账号 1" {
		t.Fatalf("wrong Google preset: issuer=%s name=%s algorithm=%s digits=%d period=%d", a.Issuer, a.Name, a.Algorithm, a.Digits, a.Period)
	}
}

func TestPlatformGroupsFilterAndSearch(t *testing.T) {
	g1 := exampleAccount(t, "Google", "个人账号", 1)
	g2 := exampleAccount(t, "Gmail", "工作账号", 2)
	gh := exampleAccount(t, "GitHub", "zer", 3)
	ms := exampleAccount(t, "Microsoft", "Outlook", 4)
	ui, _ := seededApp(t, []otp.Account{g1, g2, gh, ms})
	ui.Find("id:group-google")
	ui.Find("id:group-github")
	ui.Find("id:group-microsoft")
	ui.Screenshot("09-platform-groups")
	ui.Press("id:category-filter")
	ui.Press("id:filter-google")
	ui.Find("id:account-" + g1.ID)
	ui.Find("id:account-" + g2.ID)
	if len(ui.Query("id:group-github")) != 0 || len(ui.Query("id:account-"+gh.ID)) != 0 {
		t.Fatal("platform filter leaked another provider")
	}
	ui.Type("id:search", "工作")
	ui.Find("id:account-" + g2.ID)
	if len(ui.Query("id:account-"+g1.ID)) != 0 {
		t.Fatal("search did not combine with platform filter")
	}
	ui.Clear("id:search")
	ui.Press("id:category-filter")
	ui.Press("id:filter-all")
	ui.Find("id:group-github")
	ui.Press("id:category-filter")
	ui.Press("id:filter-microsoft")
	ui.Press("id:account-menu-" + ms.ID)
	ui.Press("id:remove-" + ms.ID)
	ui.Answer(1)
	ui.Find("id:group-google")
}

func TestManyPlatformFiltersCanScroll(t *testing.T) {
	var accounts []otp.Account
	for i := range 12 {
		accounts = append(accounts, exampleAccount(t, fmt.Sprintf("Service %02d", i), "test", i))
	}
	ui, _ := seededApp(t, accounts)
	ui.Press("id:category-filter")
	for range 4 {
		v := ui.Find("id:category-options")
		if v.Content.Height-v.Frame.Size.Height-v.Offset.Y <= 1 {
			break
		}
		ui.Scroll("id:category-options", 10000)
	}
	ui.Press("id:filter-custom:service 11")
	ui.Find("id:account-" + accounts[11].ID)
	if len(ui.Query("id:account-"+accounts[0].ID)) != 0 {
		t.Fatal("last category did not filter the list")
	}
}

func TestEditLegacyAccountKeepsOTPParameters(t *testing.T) {
	a := exampleAccount(t, "Gmail", "旧账号", 5)
	a.Algorithm, a.Digits, a.Period = "SHA256", 8, 60
	ui, dir := seededApp(t, []otp.Account{a})
	ui.Press("id:account-menu-" + a.ID)
	ui.Press("id:edit-" + a.ID)
	ui.Clear("id:account-name")
	ui.Type("id:account-name", "新的备注")
	ui.Press("id:save-account")
	ui.Find("text:新的备注")
	saved := storedAccounts(t, dir)[0]
	if saved.ID != a.ID || saved.Secret != a.Secret || saved.Algorithm != a.Algorithm || saved.Digits != a.Digits || saved.Period != a.Period {
		t.Fatal("editing changed legacy OTP settings")
	}
	before, _ := a.Code(time.Unix(1234567890, 0))
	after, _ := saved.Code(time.Unix(1234567890, 0))
	if before != after {
		t.Fatal("editing changed generated codes")
	}
	ui.Press("id:account-menu-" + a.ID)
	ui.Press("id:edit-" + a.ID)
	ui.Press("id:provider-picker")
	ui.Press("id:provider-github")
	ui.Press("id:save-account")
	ui.Find("id:group-github")
	if len(ui.Query("id:group-google")) != 0 {
		t.Fatal("edited account stayed in its previous group")
	}
	moved := storedAccounts(t, dir)[0]
	if moved.Algorithm != a.Algorithm || moved.Period != a.Period || moved.Digits != a.Digits {
		t.Fatal("changing category changed OTP parameters")
	}
}

func TestLinkImportPreservesExplicitParameters(t *testing.T) {
	ui, dir := seededApp(t, nil)
	ui.Press("id:add-account")
	ui.Press("id:tab-link")
	ui.Type("id:import-uri", "otpauth://totp/Google:imported?secret=JBSWY3DPEHPK3PXP&issuer=Google&algorithm=SHA512&digits=8&period=60")
	ui.Press("id:save-account")
	ui.Find("id:group-google")
	a := storedAccounts(t, dir)[0]
	if a.Algorithm != "SHA512" || a.Digits != 8 || a.Period != 60 {
		t.Fatal("provider preset overwrote imported parameters")
	}
}
