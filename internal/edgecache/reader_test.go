package edgecache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"bw-lite/internal/vault"

	"github.com/syndtr/goleveldb/leveldb"
)

func TestReaderExtractsKnownKeysWithoutWritingSnapshot(t *testing.T) {
	root := createSnapshot(t, SupportedVersion, time.Date(2026, 8, 1, 2, 3, 4, 0, time.UTC))
	before := snapshotHashes(t, root)
	result, err := NewReaderAt(root).Read("https://vault.example/", "USER@example.com")
	if err != nil {
		t.Fatal(err)
	}
	after := snapshotHashes(t, root)
	if len(result.Cache.Ciphers) != 1 || result.Cache.UserID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("导入结果不正确: %#v", result)
	}
	if result.OrganizationSkipped != 1 {
		t.Fatalf("组织密钥统计不正确: %d", result.OrganizationSkipped)
	}
	if result.Cache.MasterPasswordSalt != "custom-salt" || result.Cache.KDF.Iterations != 700000 || result.Cache.EncryptedUserKey != "2.new|wrapped|key" {
		t.Fatalf("未优先使用新版主密码解锁材料: %#v", result.Cache)
	}
	if len(before) != len(after) {
		t.Fatal("只读操作改变了快照文件数量")
	}
	for name, hash := range before {
		if after[name] != hash {
			t.Fatalf("只读操作修改了文件 %s", name)
		}
	}
}

func TestReaderRejectsUnsupportedVersion(t *testing.T) {
	root := createSnapshot(t, "2026.8.0", time.Now().UTC())
	if _, err := NewReaderAt(root).Read("https://vault.example", "user@example.com"); err == nil {
		t.Fatal("预期拒绝未知扩展版本")
	}
}

func createSnapshot(t *testing.T, version string, syncedAt time.Time) string {
	t.Helper()
	root := t.TempDir()
	manifest, _ := json.Marshal(map[string]any{"version": version})
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := leveldb.OpenFile(filepath.Join(root, "leveldb"), nil)
	if err != nil {
		t.Fatal(err)
	}
	userID := "11111111-1111-1111-1111-111111111111"
	values := map[string]any{
		accountsKey:                            map[string]any{userID: map[string]any{"email": "user@example.com"}},
		userKey(userID, "kdfConfig_kdfConfig"): map[string]any{"iterations": 600000, "kdfType": 0},
		userKey(userID, "masterPassword_masterKeyEncryptedUserKey"): "2.a|b|c",
		userKey(userID, "masterPasswordUnlock_masterPasswordUnlockKey"): map[string]any{
			"salt":                    "custom-salt",
			"kdf":                     map[string]any{"iterations": 700000, "kdfType": 0},
			"masterKeyWrappedUserKey": "2.new|wrapped|key",
		},
		userKey(userID, "ciphers_ciphers"): map[string]vault.Cipher{
			"personal": {ID: "personal", Type: 5, Name: "encrypted", SshKey: &vault.SshKeyData{PrivateKey: "p", PublicKey: "q", KeyFingerprint: "f"}},
			"org":      {ID: "org", Type: 5, OrganizationID: "org-id", SshKey: &vault.SshKeyData{PrivateKey: "p"}},
		},
		userKey(userID, "sync_lastSync"): syncedAt.Format(time.RFC3339Nano),
	}
	for key, value := range values {
		inner, _ := json.Marshal(value)
		outer, _ := json.Marshal(map[string]any{"__json__": true, "value": string(inner)})
		if err := db.Put([]byte(key), outer, nil); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return root
}

func snapshotHashes(t *testing.T, root string) map[string]string {
	t.Helper()
	paths := make([]string, 0)
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			paths = append(paths, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	result := make(map[string]string, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		relative, _ := filepath.Rel(root, path)
		result[relative] = hex.EncodeToString(sum[:])
	}
	return result
}
