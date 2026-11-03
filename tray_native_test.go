//go:build nsgotest && darwin && !ios

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/oneo-me/nsgo/nsgotest"
	"zer-auth/internal/app"
	"zer-auth/internal/otp"
	"zer-auth/internal/tray"
	"zer-auth/internal/vault"
)

func init() { nativeTrayCheck = checkNativeTray }

func checkNativeTray(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Create(filepath.Join(dir, "accounts.vault"), "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	a, err := otp.ParseURI("otpauth://totp/GitHub:zer@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Save([]otp.Account{a}); err != nil {
		t.Fatal(err)
	}
	v.Close()
	ui := nsgotest.Start(t, app.Root(app.Config{DataDir: dir}), nsgotest.Size(480, 760))
	titles, err := tray.InspectForTesting("")
	if err != nil || !strings.Contains(strings.Join(titles, "\n"), "已锁定") {
		t.Fatalf("missing locked menu: %v, %v", titles, err)
	}
	ui.Type("id:password", "test passphrase")
	ui.Press("id:unlock")
	waitFor(t, ui, "id:copy-"+a.ID)
	titles, err = tray.InspectForTesting("zer@example.com")
	if err != nil {
		t.Fatalf("missing account menu: %v, %v", titles, err)
	}
	waitFor(t, ui, "text:已复制")
	if len(ui.Clipboard) != 6 {
		t.Fatalf("native menu did not copy token: %q", ui.Clipboard)
	}
	if _, err := tray.InspectForTesting("锁定保险库"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, ui, "id:password")
	titles, err = tray.InspectForTesting("")
	if err != nil || strings.Contains(strings.Join(titles, "\n"), "GitHub") {
		t.Fatalf("locked tray exposed account: %v, %v", titles, err)
	}
}
