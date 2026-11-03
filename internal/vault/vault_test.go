package vault

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"zer-auth/internal/otp"
)

func TestEncryptedRoundTripAndTamperDetection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.vault")
	v, err := Create(path, "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	a := otp.Account{Issuer: "GitHub", Name: "test@example.com", Secret: "JBSWY3DPEHPK3PXP"}
	if err := a.Normalize(); err != nil {
		t.Fatal(err)
	}
	if err := v.Save([]otp.Account{a}); err != nil {
		t.Fatal(err)
	}
	v.Close()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(a.Secret)) || bytes.Contains(data, []byte(a.Name)) {
		t.Fatal("sensitive data stored in plaintext")
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("unsafe permissions %o", info.Mode().Perm())
	}
	opened, err := Open(path, "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if got := opened.Accounts(); len(got) != 1 || got[0] != a {
		t.Fatalf("round trip failed: %+v", got)
	}
	opened.Close()
	if _, err := Open(path, "incorrect password"); err != ErrPassword {
		t.Fatalf("wrong password accepted: %v", err)
	}
	if _, err := Create(path, "other password"); err == nil {
		t.Fatal("overwrote existing vault")
	}
	var e envelope
	if err := json.Unmarshal(data, &e); err != nil {
		t.Fatal(err)
	}
	e.Ciphertext[0] ^= 1
	tampered, _ := json.Marshal(e)
	if err := os.WriteFile(path, tampered, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path, "test passphrase"); err != ErrPassword {
		t.Fatalf("tamper accepted: %v", err)
	}
}

func TestFailedSavePreservesAccounts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.vault")
	v, err := Create(path, "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	defer v.Close()
	before, _ := os.ReadFile(path)
	if err := v.Save([]otp.Account{{Name: "invalid", Secret: "!"}}); err == nil {
		t.Fatal("invalid secret saved")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) || len(v.Accounts()) != 0 {
		t.Fatal("failed save changed vault")
	}
	if _, err := Create(filepath.Join(t.TempDir(), "new.vault"), "short"); err == nil {
		t.Fatal("weak master password accepted")
	}
}
