package app

import (
	"fmt"
	"slices"
	"strings"

	"zer-auth/internal/otp"
)

// Presets affect new manual entries only. Imported and existing accounts
// always retain their own algorithm, digits and period.
type provider struct {
	ID, Name, Mark, Algorithm string
	Digits, Period            int
	Aliases                   []string
}

var providers = []provider{
	{ID: "google", Name: "Google", Mark: "G", Algorithm: "SHA1", Digits: 6, Period: 30,
		Aliases: []string{"google", "google.com", "google accounts", "gmail", "gmail.com", "谷歌"}},
	{ID: "github", Name: "GitHub", Mark: "GH", Algorithm: "SHA1", Digits: 6, Period: 30,
		Aliases: []string{"github", "github.com"}},
	{ID: "microsoft", Name: "Microsoft", Mark: "M", Algorithm: "SHA1", Digits: 6, Period: 30,
		Aliases: []string{"microsoft", "microsoft account", "microsoft.com", "outlook", "outlook.com", "hotmail", "hotmail.com", "微软"}},
	{ID: "custom", Name: "其他", Mark: "", Algorithm: "SHA1", Digits: 6, Period: 30},
}

func providerByID(id string) provider {
	for _, p := range providers {
		if p.ID == id {
			return p
		}
	}
	return providers[len(providers)-1]
}

func providerForIssuer(issuer string) provider {
	key := strings.ToLower(strings.TrimSpace(issuer))
	for _, p := range providers {
		if slices.Contains(p.Aliases, key) {
			return p
		}
	}
	return providerByID("custom")
}

type category struct {
	ID, Name string
	Count    int
}

func categoryOf(a otp.Account) category {
	p := providerForIssuer(a.Issuer)
	if p.ID != "custom" {
		return category{ID: p.ID, Name: p.Name}
	}
	name := strings.TrimSpace(a.Issuer)
	if name == "" {
		return category{ID: "uncategorized", Name: "未分类"}
	}
	return category{ID: "custom:" + strings.ToLower(name), Name: name}
}

func categoriesOf(accounts []otp.Account) []category {
	var out []category
	for _, a := range accounts {
		c := categoryOf(a)
		i := slices.IndexFunc(out, func(existing category) bool { return existing.ID == c.ID })
		if i < 0 {
			c.Count = 1
			out = append(out, c)
		} else {
			out[i].Count++
		}
	}
	slices.SortFunc(out, func(a, b category) int {
		if a.ID == b.ID {
			return 0
		}
		if a.ID == "uncategorized" {
			return 1
		}
		if b.ID == "uncategorized" {
			return -1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

func sortAccounts(accounts []otp.Account) []otp.Account {
	accounts = slices.Clone(accounts)
	slices.SortStableFunc(accounts, func(a, b otp.Account) int {
		ca, cb := categoryOf(a), categoryOf(b)
		if ca.ID != cb.ID {
			if ca.ID == "uncategorized" {
				return 1
			}
			if cb.ID == "uncategorized" {
				return -1
			}
			return strings.Compare(strings.ToLower(ca.Name), strings.ToLower(cb.Name))
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return accounts
}

func nextAccountName(accounts []otp.Account, issuer string) string {
	group := categoryOf(otp.Account{Issuer: issuer}).ID
	for n := 1; ; n++ {
		name := fmt.Sprintf("账号 %d", n)
		if !slices.ContainsFunc(accounts, func(a otp.Account) bool { return categoryOf(a).ID == group && a.Name == name }) {
			return name
		}
	}
}
