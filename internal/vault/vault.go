// Package vault stores only an authenticated, password-encrypted account list.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"zer-auth/internal/otp"
)

const iterations = 600_000
const maxSize = 4 << 20

var ErrPassword = errors.New("密码不正确，或保险库已损坏")

type envelope struct {
	Version    int    `json:"version"`
	Iterations int    `json:"iterations"`
	Salt       []byte `json:"salt"`
	Nonce      []byte `json:"nonce"`
	Ciphertext []byte `json:"ciphertext"`
}

type Vault struct {
	path      string
	key, salt []byte
	accounts  []otp.Account
}

func Exists(path string) (bool, error) {
	s, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !s.Mode().IsRegular() {
		return false, errors.New("保险库路径不是文件")
	}
	return true, nil
}

func Create(path, password string) (*Vault, error) {
	if utf8.RuneCountInString(password) < 8 {
		return nil, errors.New("主密码至少需要 8 个字符")
	}
	if exists, err := Exists(path); err != nil {
		return nil, err
	} else if exists {
		return nil, errors.New("保险库已存在，请解锁")
	}
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	if err != nil {
		return nil, err
	}
	v := &Vault{path: path, key: key, salt: salt, accounts: []otp.Account{}}
	if err := v.Save(nil); err != nil {
		v.Close()
		return nil, err
	}
	return v, nil
}

func Open(path, password string) (*Vault, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || len(data) > maxSize {
		return nil, errors.New("无法读取保险库文件")
	}
	var e envelope
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, errors.New("保险库格式已损坏")
	}
	if e.Version != 1 || e.Iterations != iterations || len(e.Salt) != 32 || len(e.Nonce) != 12 {
		return nil, errors.New("不支持或已损坏的保险库格式")
	}
	key, err := pbkdf2.Key(sha256.New, password, e.Salt, e.Iterations, 32)
	if err != nil {
		return nil, err
	}
	v := &Vault{path: path, key: key, salt: e.Salt}
	block, err := aes.NewCipher(key)
	if err != nil {
		v.Close()
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		v.Close()
		return nil, err
	}
	plain, err := aead.Open(nil, e.Nonce, e.Ciphertext, []byte("ZerAuth vault v1"))
	if err != nil {
		v.Close()
		return nil, ErrPassword
	}
	defer clear(plain)
	if err := json.Unmarshal(plain, &v.accounts); err != nil {
		v.Close()
		return nil, errors.New("保险库内容无效")
	}
	if err := validate(v.accounts); err != nil {
		v.Close()
		return nil, err
	}
	return v, nil
}

func validate(accounts []otp.Account) error {
	if len(accounts) > 1000 {
		return errors.New("最多保存 1000 个账号")
	}
	ids := map[string]bool{}
	for i := range accounts {
		if err := accounts[i].Normalize(); err != nil {
			return fmt.Errorf("账号无效：%w", err)
		}
		if ids[accounts[i].ID] {
			return errors.New("账号 ID 重复")
		}
		ids[accounts[i].ID] = true
	}
	return nil
}

func (v *Vault) Accounts() []otp.Account { return slices.Clone(v.accounts) }

// Save writes and syncs a replacement before renaming it over the old file.
// The in-memory list changes only after persistence succeeds.
func (v *Vault) Save(accounts []otp.Account) error {
	if len(v.key) != 32 {
		return errors.New("保险库已锁定")
	}
	accounts = slices.Clone(accounts)
	if err := validate(accounts); err != nil {
		return err
	}
	plain, err := json.Marshal(accounts)
	if err != nil {
		return err
	}
	defer clear(plain)
	block, err := aes.NewCipher(v.key)
	if err != nil {
		return err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	e := envelope{1, iterations, v.salt, nonce, aead.Seal(nil, nonce, plain, []byte("ZerAuth vault v1"))}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(v.path), ".vault-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(f.Name(), v.path); err != nil {
		return err
	}
	v.accounts = accounts
	return nil
}

func (v *Vault) Close() {
	clear(v.key)
	v.key = nil
	clear(v.accounts)
	v.accounts = nil
}
