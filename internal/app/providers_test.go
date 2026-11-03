package app

import (
	"reflect"
	"testing"

	"zer-auth/internal/otp"
)

func TestCategoriesRecognizeLegacyIssuers(t *testing.T) {
	accounts := []otp.Account{{Issuer: "Gmail", Name: "personal"}, {Issuer: "Google", Name: "work"}, {Issuer: "github.com", Name: "dev"}, {Issuer: "Linear", Name: "design"}, {Name: "legacy"}}
	before := append([]otp.Account(nil), accounts...)
	categories := categoriesOf(accounts)
	counts := map[string]int{}
	for _, c := range categories {
		counts[c.ID] = c.Count
	}
	if counts["google"] != 2 || counts["github"] != 1 || counts["custom:linear"] != 1 || counts["uncategorized"] != 1 {
		t.Fatalf("wrong categories: %+v", categories)
	}
	if !reflect.DeepEqual(before, accounts) {
		t.Fatal("classifying modified stored accounts")
	}
	if got := providerForIssuer("google.example.com").ID; got != "custom" {
		t.Fatal("guessed a provider from a partial match")
	}
	if nextAccountName([]otp.Account{{Issuer: "Gmail", Name: "账号 1"}}, "Google") != "账号 2" {
		t.Fatal("generated a duplicate default label")
	}
}
