package edgecache

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"bw-lite/internal/localdata"
	"bw-lite/internal/vault"
	"bw-lite/internal/vaultcache"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
)

const SupportedVersion = "2026.7.0"

const accountsKey = "global_account_accounts"

type Reader struct {
	snapshotDir string
}

type Result struct {
	Cache               *vaultcache.Cache
	OrganizationSkipped int
}

func NewReader() *Reader {
	return NewReaderAt(filepath.Join(localdata.DefaultDir(), "edge-bitwarden-cache"))
}

func NewReaderAt(snapshotDir string) *Reader {
	return &Reader{snapshotDir: snapshotDir}
}

func (r *Reader) SnapshotDir() string { return r.snapshotDir }

// Read 只读打开 Edge 扩展快照，并提取指定账号的个人 SSH Key 密文。
func (r *Reader) Read(serverURL, email string) (*Result, error) {
	if err := r.validateManifest(); err != nil {
		return nil, err
	}
	db, err := leveldb.OpenFile(filepath.Join(r.snapshotDir, "leveldb"), &opt.Options{
		ReadOnly:       true,
		ErrorIfMissing: true,
	})
	if err != nil {
		return nil, fmt.Errorf("只读打开 Edge 缓存失败: %w", err)
	}
	defer db.Close()

	accountsRaw, err := getDecoded(db, accountsKey)
	if err != nil {
		return nil, err
	}
	var accounts map[string]struct {
		Email string `json:"email"`
	}
	if err := json.Unmarshal(accountsRaw, &accounts); err != nil {
		return nil, fmt.Errorf("解析 Edge 账号索引失败: %w", err)
	}
	normalizedEmail := strings.TrimSpace(strings.ToLower(email))
	matchedID := ""
	for userID, account := range accounts {
		if strings.TrimSpace(strings.ToLower(account.Email)) != normalizedEmail {
			continue
		}
		if matchedID != "" {
			return nil, fmt.Errorf("Edge 缓存中存在多个同邮箱账号，无法唯一匹配")
		}
		matchedID = userID
	}
	if matchedID == "" {
		return nil, fmt.Errorf("Edge 缓存中没有匹配邮箱的账号")
	}

	type edgeKDF struct {
		Iterations  int    `json:"iterations"`
		Type        int    `json:"kdfType"`
		Memory      uint32 `json:"memory"`
		Parallelism uint32 `json:"parallelism"`
	}
	var kdf edgeKDF
	masterPasswordSalt := normalizedEmail
	var encryptedUserKey string
	modernRaw, found, err := getDecodedOptional(db, userKey(matchedID, "masterPasswordUnlock_masterPasswordUnlockKey"))
	if err != nil {
		return nil, err
	}
	if found {
		var modern struct {
			Salt                    string  `json:"salt"`
			KDF                     edgeKDF `json:"kdf"`
			MasterKeyWrappedUserKey string  `json:"masterKeyWrappedUserKey"`
		}
		if err := json.Unmarshal(modernRaw, &modern); err != nil {
			return nil, fmt.Errorf("解析 Edge 新版主密码解锁材料失败: %w", err)
		}
		masterPasswordSalt = modern.Salt
		kdf = modern.KDF
		encryptedUserKey = modern.MasterKeyWrappedUserKey
	} else {
		kdfRaw, err := getDecoded(db, userKey(matchedID, "kdfConfig_kdfConfig"))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(kdfRaw, &kdf); err != nil {
			return nil, fmt.Errorf("解析 Edge KDF 参数失败: %w", err)
		}
		keyRaw, err := getDecoded(db, userKey(matchedID, "masterPassword_masterKeyEncryptedUserKey"))
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(keyRaw, &encryptedUserKey); err != nil {
			return nil, fmt.Errorf("解析 Edge 加密用户密钥失败: %w", err)
		}
	}

	ciphersRaw, err := getDecoded(db, userKey(matchedID, "ciphers_ciphers"))
	if err != nil {
		return nil, err
	}
	var cipherMap map[string]vault.Cipher
	if err := json.Unmarshal(ciphersRaw, &cipherMap); err != nil {
		return nil, fmt.Errorf("解析 Edge 密码条目失败: %w", err)
	}
	ciphers := make([]vault.Cipher, 0)
	organizationSkipped := 0
	for _, cipher := range cipherMap {
		if cipher.Type != 5 || cipher.SshKey == nil {
			continue
		}
		if cipher.OrganizationID != "" {
			organizationSkipped++
			continue
		}
		ciphers = append(ciphers, cipher)
	}
	if len(ciphers) == 0 {
		return nil, fmt.Errorf("Edge 缓存中没有可导入的个人 SSH Key")
	}

	lastSyncRaw, err := getDecoded(db, userKey(matchedID, "sync_lastSync"))
	if err != nil {
		return nil, err
	}
	var lastSyncString string
	if err := json.Unmarshal(lastSyncRaw, &lastSyncString); err != nil {
		return nil, fmt.Errorf("解析 Edge 最近同步时间失败: %w", err)
	}
	lastSync, err := time.Parse(time.RFC3339Nano, lastSyncString)
	if err != nil {
		return nil, fmt.Errorf("Edge 最近同步时间无效: %w", err)
	}

	cache := &vaultcache.Cache{
		Version:   vaultcache.CurrentVersion,
		ServerURL: strings.TrimRight(strings.TrimSpace(serverURL), "/"),
		Email:     normalizedEmail,
		UserID:    matchedID,
		SyncedAt:  lastSync.UTC(),
		Source:    vaultcache.SourceEdge,
		KDF: vaultcache.KDFConfig{
			Type:        kdf.Type,
			Iterations:  kdf.Iterations,
			Memory:      kdf.Memory,
			Parallelism: kdf.Parallelism,
		},
		MasterPasswordSalt: masterPasswordSalt,
		EncryptedUserKey:   encryptedUserKey,
		Ciphers:            ciphers,
	}
	if err := cache.Validate(); err != nil {
		return nil, fmt.Errorf("Edge 缓存材料无效: %w", err)
	}
	return &Result{Cache: cache, OrganizationSkipped: organizationSkipped}, nil
}

func (r *Reader) validateManifest() error {
	data, err := os.ReadFile(filepath.Join(r.snapshotDir, "manifest.json"))
	if err != nil {
		return fmt.Errorf("读取 Edge 扩展 manifest 失败: %w", err)
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("解析 Edge 扩展 manifest 失败: %w", err)
	}
	if manifest.Version != SupportedVersion {
		return fmt.Errorf("不支持的 Bitwarden Edge 扩展版本 %q，仅支持 %s", manifest.Version, SupportedVersion)
	}
	return nil
}

func userKey(userID, suffix string) string {
	return "user_" + userID + "_" + suffix
}

func getDecoded(db *leveldb.DB, key string) ([]byte, error) {
	value, found, err := getDecodedOptional(db, key)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("Edge 缓存缺少必要键 %q", key)
	}
	return value, nil
}

func getDecodedOptional(db *leveldb.DB, key string) ([]byte, bool, error) {
	value, err := db.Get([]byte(key), nil)
	if err != nil {
		if err == leveldb.ErrNotFound {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("读取 Edge 缓存键 %q 失败: %w", key, err)
	}
	var wrapper struct {
		JSON  bool   `json:"__json__"`
		Value string `json:"value"`
	}
	if err := json.Unmarshal(value, &wrapper); err == nil && wrapper.JSON {
		return []byte(wrapper.Value), true, nil
	}
	return value, true, nil
}
