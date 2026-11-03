// Package otp implements RFC 6238 TOTP and the otpauth provisioning format.
package otp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type Account struct {
	ID        string `json:"id"`
	Issuer    string `json:"issuer"`
	Name      string `json:"name"`
	Secret    string `json:"secret"`
	Algorithm string `json:"algorithm"`
	Digits    int    `json:"digits"`
	Period    int    `json:"period"`
}

func cleanSecret(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '-' {
			return -1
		}
		return unicode.ToUpper(r)
	}, s)
	return strings.TrimRight(s, "=")
}

// Normalize validates every field before an account can enter the vault.
func (a *Account) Normalize() error {
	a.Issuer, a.Name = strings.TrimSpace(a.Issuer), strings.TrimSpace(a.Name)
	if a.Name == "" {
		return errors.New("请填写账号名称")
	}
	for _, s := range []string{a.Name, a.Issuer} {
		if len([]rune(s)) > 100 || strings.ContainsFunc(s, unicode.IsControl) {
			return errors.New("名称最多 100 字，不能包含控制字符")
		}
	}
	a.Secret = cleanSecret(a.Secret)
	if len(a.Secret) > 1024 {
		return errors.New("密钥过长")
	}
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(a.Secret)
	if err != nil || len(b) < 10 {
		return errors.New("请输入有效的 Base32 密钥（至少 80 位）")
	}
	a.Algorithm = strings.ToUpper(strings.TrimSpace(a.Algorithm))
	if a.Algorithm == "" {
		a.Algorithm = "SHA1"
	}
	if a.Algorithm != "SHA1" && a.Algorithm != "SHA256" && a.Algorithm != "SHA512" {
		return errors.New("仅支持 SHA1、SHA256 和 SHA512")
	}
	if a.Digits == 0 {
		a.Digits = 6
	}
	if a.Digits != 6 && a.Digits != 8 {
		return errors.New("验证码位数必须是 6 或 8")
	}
	if a.Period == 0 {
		a.Period = 30
	}
	if a.Period < 1 || a.Period > 300 {
		return errors.New("刷新周期必须在 1–300 秒之间")
	}
	if a.ID == "" {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return err
		}
		a.ID = hex.EncodeToString(b[:])
	}
	return nil
}

func ParseURI(raw string) (Account, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "otpauth" {
		return Account{}, errors.New("请输入 otpauth://totp/ 链接")
	}
	if u.Host != "totp" {
		return Account{}, errors.New("目前仅支持按时间刷新的 TOTP 验证码")
	}
	if u.User != nil || u.Fragment != "" {
		return Account{}, errors.New("无效的验证器链接")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return Account{}, errors.New("验证器链接参数无效")
	}
	for _, k := range []string{"secret", "issuer", "algorithm", "digits", "period"} {
		if len(q[k]) > 1 {
			return Account{}, errors.New("验证器链接含有重复参数")
		}
	}
	label := strings.TrimPrefix(u.Path, "/")
	issuer, name, found := strings.Cut(label, ":")
	if !found {
		name, issuer = label, ""
	}
	if qi := q.Get("issuer"); qi != "" {
		if issuer != "" && strings.TrimSpace(issuer) != strings.TrimSpace(qi) {
			return Account{}, errors.New("链接中的服务名称不一致")
		}
		issuer = qi
	}
	a := Account{Issuer: issuer, Name: name, Secret: q.Get("secret"), Algorithm: q.Get("algorithm")}
	for key, dst := range map[string]*int{"digits": &a.Digits, "period": &a.Period} {
		if text, ok := q[key]; ok {
			n, err := strconv.Atoi(text[0])
			if err != nil || n <= 0 {
				return Account{}, fmt.Errorf("%s 参数无效", key)
			}
			*dst = n
		}
	}
	if err := a.Normalize(); err != nil {
		return Account{}, err
	}
	return a, nil
}

// ParseURIs accepts one provisioning link per line; it never imports a partial batch.
func ParseURIs(raw string) ([]Account, error) {
	if len(raw) > 128<<10 {
		return nil, errors.New("导入内容过长")
	}
	var accounts []Account
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		a, err := ParseURI(line)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
		if len(accounts) > 200 {
			return nil, errors.New("每次最多导入 200 个账号")
		}
	}
	if len(accounts) == 0 {
		return nil, errors.New("请先粘贴验证器链接")
	}
	return accounts, nil
}

func (a Account) Label() string {
	if a.Issuer != "" {
		return a.Issuer
	}
	return a.Name
}

func (a Account) SameToken(b Account) bool {
	return a.Secret == b.Secret && a.Algorithm == b.Algorithm && a.Digits == b.Digits && a.Period == b.Period
}

func (a Account) Code(now time.Time) (string, error) {
	if a.Period < 1 || (a.Digits != 6 && a.Digits != 8) || now.Unix() < 0 {
		return "", errors.New("无效的 TOTP 参数")
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(a.Secret)
	if err != nil || len(secret) == 0 {
		return "", errors.New("无效的 TOTP 密钥")
	}
	var digest func() hash.Hash
	switch a.Algorithm {
	case "SHA1":
		digest = sha1.New
	case "SHA256":
		digest = sha256.New
	case "SHA512":
		digest = sha512.New
	default:
		return "", errors.New("不支持的 TOTP 算法")
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(now.Unix()/int64(a.Period)))
	mac := hmac.New(digest, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	n := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	mod := uint32(1_000_000)
	if a.Digits == 8 {
		mod = 100_000_000
	}
	return fmt.Sprintf("%0*d", a.Digits, n%mod), nil
}

func (a Account) Remaining(now time.Time) int { return a.Period - int(now.Unix()%int64(a.Period)) }

func Group(code string) string {
	if len(code) != 6 && len(code) != 8 {
		return code
	}
	return code[:len(code)/2] + " " + code[len(code)/2:]
}
