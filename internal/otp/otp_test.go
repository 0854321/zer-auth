package otp

import (
	"encoding/base32"
	"strings"
	"testing"
	"time"
)

func TestRFC6238Vectors(t *testing.T) {
	// RFC 6238 Appendix B: all six timestamps and all three algorithms.
	secrets := []string{"12345678901234567890", "12345678901234567890123456789012", "1234567890123456789012345678901234567890123456789012345678901234"}
	algorithms := []string{"SHA1", "SHA256", "SHA512"}
	vectors := []struct {
		unix  int64
		codes [3]string
	}{
		{59, [3]string{"94287082", "46119246", "90693936"}},
		{1111111109, [3]string{"07081804", "68084774", "25091201"}},
		{1111111111, [3]string{"14050471", "67062674", "99943326"}},
		{1234567890, [3]string{"89005924", "91819424", "93441116"}},
		{2000000000, [3]string{"69279037", "90698825", "38618901"}},
		{20000000000, [3]string{"65353130", "77737706", "47863826"}},
	}
	for i, algorithm := range algorithms {
		a := Account{Name: "RFC", Secret: base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(secrets[i])), Algorithm: algorithm, Digits: 8, Period: 30}
		for _, v := range vectors {
			code, err := a.Code(time.Unix(v.unix, 0))
			if err != nil || code != v.codes[i] {
				t.Fatalf("%s at %d = %q, %v; want %s", algorithm, v.unix, code, err, v.codes[i])
			}
		}
	}
}

func TestProvisioningAndBoundaries(t *testing.T) {
	a, err := ParseURI("otpauth://totp/GitHub:zer%2Btest%40example.com?secret=jbswy3dpehpk3pxp&issuer=GitHub")
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "zer+test@example.com" || a.Algorithm != "SHA1" || a.Period != 30 || a.Digits != 6 || a.Secret != "JBSWY3DPEHPK3PXP" || a.ID == "" {
		t.Fatalf("defaults/encoding lost: %+v", a)
	}
	code, err := a.Code(time.Unix(59, 0))
	if err != nil || len(code) != 6 {
		t.Fatal("invalid six digit token", code, err)
	}
	if a.Remaining(time.Unix(59, 0)) != 1 || a.Remaining(time.Unix(60, 0)) != 30 {
		t.Fatal("wrong refresh boundary")
	}
	next, _ := a.Code(time.Unix(60, 0))
	if code == next {
		t.Fatal("code did not rotate")
	}
	if Group("012345") != "012 345" {
		t.Fatal("lost leading zero")
	}
}

func TestRejectInvalidImports(t *testing.T) {
	prefix := "otpauth://totp/Test:zer?secret=JBSWY3DPEHPK3PXP"
	for _, uri := range []string{
		strings.Replace(prefix, "totp", "hotp", 1), prefix + "&period=-1", prefix + "&period=0", prefix + "&period=NaN",
		prefix + "&digits=7", prefix + "&algorithm=MD5", prefix + "&issuer=Other", prefix + "&secret=ABCD",
		"otpauth://totp/Test?secret=BAD!", "otpauth://totp/?secret=JBSWY3DPEHPK3PXP", "https://example.com",
	} {
		if _, err := ParseURI(uri); err == nil {
			t.Errorf("accepted invalid URI %q", uri)
		}
	}
	if _, err := ParseURIs(prefix + "\nnot a link"); err == nil {
		t.Fatal("partially accepted invalid batch")
	}
}
