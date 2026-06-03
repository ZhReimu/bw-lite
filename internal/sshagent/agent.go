package sshagent

import (
        "crypto/subtle"
        "fmt"
        "runtime"
        "strings"
        "sync"

        "bw-lite/internal/logger"
        "bw-lite/internal/vault"

        "golang.org/x/crypto/ssh"
        "golang.org/x/crypto/ssh/agent"
)

// SignRequest 签名请求信息（传递给回调）
type SignRequest struct {
        KeyName     string `json:"keyName"`
        Fingerprint string `json:"fingerprint"`
        SigType     string `json:"sigType"`
        Namespace   string `json:"namespace"`
}

// SignConfirmFunc 签名确认回调函数，返回 true 表示允许签名
type SignConfirmFunc func(req SignRequest) bool

// KeyEntry 内存中的密钥条目
type KeyEntry struct {
        ID           string        // Vault 条目 ID
        Name         string        // 显示名称
        PrivateKey   ssh.Signer    // SSH 签名器（锁定时为 nil）
        PublicKey    ssh.PublicKey // 公钥（始终保留）
        PublicKeyStr string        // 公钥原始文本（ssh-rsa AAAA...）
        PrivateKeyStr string       // 私钥原始文本（PEM 格式，锁定时清空）
        Comment      string        // 注释（用于 agent 列表显示）
        Fingerprint  string        // SHA256 指纹
        Favorite     bool
}

// BwAgent 实现 agent.ExtendedAgent 接口
type BwAgent struct {
        mu            sync.RWMutex
        keys          map[string]*KeyEntry // key = 公钥指纹
        vault         *vault.Client
        locked        bool
        rememberAllow bool            // 记住授权状态：允许过一次后自动允许
        autoApproved  map[string]bool // 已自动允许的密钥指纹
        confirmFunc   SignConfirmFunc // 签名确认回调（Wails 模式下使用）
}

// NewBwAgent 创建 Bitwarden SSH Agent
func NewBwAgent(vaultClient *vault.Client) *BwAgent {
        return &BwAgent{
                keys:         make(map[string]*KeyEntry),
                autoApproved: make(map[string]bool),
                vault:        vaultClient,
                confirmFunc:  defaultConfirmFunc,
        }
}

// SetRememberAllow 设置是否记住授权状态
func (a *BwAgent) SetRememberAllow(remember bool) {
        a.mu.Lock()
        defer a.mu.Unlock()
        a.rememberAllow = remember
        if !remember {
                a.autoApproved = make(map[string]bool)
        }
        logger.Info("记住授权状态: %v", remember)
}

// RememberAllow 获取是否记住授权状态
func (a *BwAgent) RememberAllow() bool {
        a.mu.RLock()
        defer a.mu.RUnlock()
        return a.rememberAllow
}

// SetConfirmFunc 设置签名确认回调
func (a *BwAgent) SetConfirmFunc(fn SignConfirmFunc) {
        a.mu.Lock()
        defer a.mu.Unlock()
        a.confirmFunc = fn
}

// defaultConfirmFunc 默认终端确认
func defaultConfirmFunc(req SignRequest) bool {
        fmt.Printf("\n🔑 签名请求: %s\n", req.SigType)
        fmt.Printf("   密钥: %s (%s)\n", req.KeyName, req.Fingerprint)
        if req.Namespace != "" {
                fmt.Printf("   用途: %s 签名\n", req.Namespace)
        }
        fmt.Printf("   允许签名？[Y/n] ")

        var answer string
        fmt.Scanln(&answer)
        answer = strings.TrimSpace(strings.ToLower(answer))
        if answer != "" && answer != "y" && answer != "yes" {
                fmt.Println("   ❌ 已拒绝")
                return false
        }
        fmt.Println("   ✅ 已允许")
        return true
}

// LoadKeys 从 Vault 加载 SSH 密钥
func (a *BwAgent) LoadKeys() error {
        a.mu.Lock()
        defer a.mu.Unlock()

        keys, err := a.vault.GetSSHKeys()
        if err != nil {
                return fmt.Errorf("获取 SSH Key 失败: %w", err)
        }

        a.keys = make(map[string]*KeyEntry)

        for _, k := range keys {
                entry, err := parseKeyEntry(&k)
                if err != nil {
                        logger.Warn("解析 SSH Key [%s] 失败: %v", k.Name, err)
                        continue
                }
                a.keys[entry.Fingerprint] = entry
                logger.Info("已加载 SSH Key: %s (%s)", entry.Name, entry.Fingerprint)
        }

        logger.Info("共加载 %d 个 SSH Key", len(a.keys))
        a.locked = false
        return nil
}

// parseKeyEntry 从解密后的 Vault SSH Key 创建 KeyEntry
func parseKeyEntry(k *vault.DecryptedSSHKey) (*KeyEntry, error) {
        entry := &KeyEntry{
                ID:            k.ID,
                Name:          k.Name,
                Fingerprint:   k.Fingerprint,
                Favorite:      k.Favorite,
                Comment:       k.Name,
                PublicKeyStr:  k.PublicKey,
                PrivateKeyStr: k.PrivateKey,
        }

        if k.PublicKey != "" {
                pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k.PublicKey))
                if err != nil {
                        return nil, fmt.Errorf("解析公钥失败: %w", err)
                }
                entry.PublicKey = pubKey
                entry.Fingerprint = ssh.FingerprintSHA256(pubKey)
                entry.Comment = k.Name
        }

        if k.PrivateKey != "" {
                signer, err := ssh.ParsePrivateKey([]byte(k.PrivateKey))
                if err != nil {
                        logger.Warn("SSH Key [%s] 的私钥无法解析（可能需要密码）: %v", k.Name, err)
                        return entry, nil
                }
                entry.PrivateKey = signer

                if entry.PublicKey == nil {
                        entry.PublicKey = signer.PublicKey()
                        entry.Fingerprint = ssh.FingerprintSHA256(signer.PublicKey())
                }
        }

        return entry, nil
}

// lockAgent 锁定 Agent（清空私钥，保留公钥）
func (a *BwAgent) lockAgent() {
        a.mu.Lock()
        defer a.mu.Unlock()

        for _, entry := range a.keys {
                entry.PrivateKey = nil
                entry.PrivateKeyStr = ""
        }
        a.locked = true
        a.autoApproved = make(map[string]bool)
        logger.Info("Agent 已锁定：私钥已清空，公钥保留")
}

// unlockAgent 解锁 Agent（重新从 Vault 加载私钥）
func (a *BwAgent) unlockAgent() error {
        return a.LoadKeys()
}

// IsLocked 是否锁定
func (a *BwAgent) IsLocked() bool {
        a.mu.RLock()
        defer a.mu.RUnlock()
        return a.locked
}

// --- agent.ExtendedAgent 接口实现 ---

// List 列出所有公钥
func (a *BwAgent) List() ([]*agent.Key, error) {
        a.mu.RLock()
        defer a.mu.RUnlock()

        var keys []*agent.Key
        for _, entry := range a.keys {
                if entry.PublicKey == nil {
                        continue
                }
                keys = append(keys, &agent.Key{
                        Format:  entry.PublicKey.Type(),
                        Blob:    entry.PublicKey.Marshal(),
                        Comment: entry.Comment,
                })
        }

        if keys == nil {
                keys = []*agent.Key{}
        }
        return keys, nil
}

// Sign 签名（默认标志）
func (a *BwAgent) Sign(key ssh.PublicKey, data []byte) (*ssh.Signature, error) {
        return a.SignWithFlags(key, data, 0)
}

// SignWithFlags 带标志的签名
func (a *BwAgent) SignWithFlags(key ssh.PublicKey, data []byte, flags agent.SignatureFlags) (*ssh.Signature, error) {
        a.mu.RLock()
        defer a.mu.RUnlock()

        fingerprint := ssh.FingerprintSHA256(key)

        entry, ok := a.keys[fingerprint]
        if !ok {
                return nil, fmt.Errorf("未找到密钥: %s", fingerprint)
        }

        if entry.PrivateKey == nil {
                return nil, fmt.Errorf("密钥已锁定: %s（请先解锁 Vault）", entry.Name)
        }

        // 检测 SSHSIG（git commit 签名等）
        sigType := "SSH 认证"
        namespace := ""
        if isSSHSIG(data) {
                ns, err := parseSSHSIGNamespace(data)
                if err == nil && ns != "" {
                        namespace = ns
                        sigType = fmt.Sprintf("SSHSIG 签名 (namespace=%s)", ns)
                }
        }

        // 检查是否可以自动允许（remember-allow 模式下，已允许过的密钥自动通过）
        if a.rememberAllow && a.autoApproved[fingerprint] {
                logger.Info("自动允许签名（已记住授权）: %s (%s)", entry.Name, fingerprint)
                return a.performSign(entry, data, flags)
        }

        // 调用确认回调
        req := SignRequest{
                KeyName:     entry.Name,
                Fingerprint: fingerprint,
                SigType:     sigType,
                Namespace:   namespace,
        }

        if a.confirmFunc != nil {
                if !a.confirmFunc(req) {
                        return nil, fmt.Errorf("用户拒绝签名")
                }
        }

        // 记住授权（remember-allow 模式下，用户允许后自动记住该密钥）
        if a.rememberAllow {
                a.autoApproved[fingerprint] = true
                logger.Info("已记住密钥授权: %s (%s)", entry.Name, fingerprint)
        }

        return a.performSign(entry, data, flags)
}

// performSign 执行实际签名操作
func (a *BwAgent) performSign(entry *KeyEntry, data []byte, flags agent.SignatureFlags) (*ssh.Signature, error) {
        signer := entry.PrivateKey

        if flags != 0 {
                algoSigner, ok := signer.(ssh.AlgorithmSigner)
                if ok {
                        if flags&agent.SignatureFlagRsaSha256 != 0 {
                                return algoSigner.SignWithAlgorithm(randZero, data, "rsa-sha2-256")
                        }
                        if flags&agent.SignatureFlagRsaSha512 != 0 {
                                return algoSigner.SignWithAlgorithm(randZero, data, "rsa-sha2-512")
                        }
                }
        }

        return signer.Sign(randZero, data)
}

// randZero 用于 ssh.Signer.Sign 的随机源
var randZero = zeroReader{}

type zeroReader struct{}

func (z zeroReader) Read(p []byte) (int, error) {
        for i := range p {
                p[i] = 0
        }
        return len(p), nil
}

// Add 添加密钥（不支持）
func (a *BwAgent) Add(key agent.AddedKey) error {
        return fmt.Errorf("不支持添加密钥（请通过 Vaultwarden 管理）")
}

// Remove 移除密钥（不支持）
func (a *BwAgent) Remove(key ssh.PublicKey) error {
        return fmt.Errorf("不支持移除密钥（请通过 Vaultwarden 管理）")
}

// RemoveAll 移除所有密钥（不支持）
func (a *BwAgent) RemoveAll() error {
        return fmt.Errorf("不支持移除密钥（请通过 Vaultwarden 管理）")
}

// Lock 锁定 Agent（agent.Agent 接口方法）
func (a *BwAgent) Lock(passphrase []byte) error {
        a.lockAgent()
        return nil
}

// Unlock 解锁 Agent（agent.Agent 接口方法）
func (a *BwAgent) Unlock(passphrase []byte) error {
        return a.unlockAgent()
}

// Signers 返回签名器列表
func (a *BwAgent) Signers() ([]ssh.Signer, error) {
        a.mu.RLock()
        defer a.mu.RUnlock()

        var signers []ssh.Signer
        for _, entry := range a.keys {
                if entry.PrivateKey != nil {
                        signers = append(signers, entry.PrivateKey)
                }
        }
        return signers, nil
}

// Extension 处理扩展请求
func (a *BwAgent) Extension(extensionType string, contents []byte) ([]byte, error) {
        switch extensionType {
        case "session-bind@openssh.com":
                logger.Debug("检测到 agent forwarding 连接")
                return nil, nil
        default:
                return nil, agent.ErrExtensionUnsupported
        }
}

// --- SSHSIG 检测 ---

var sshsigMagic = []byte("SSHSIG")

// isSSHSIG 检测数据是否为 SSHSIG 格式
func isSSHSIG(data []byte) bool {
        if len(data) < 6 {
                return false
        }
        return subtle.ConstantTimeCompare(data[:6], sshsigMagic) == 1
}

// parseSSHSIGNamespace 从 SSHSIG 数据中提取 namespace
func parseSSHSIGNamespace(data []byte) (string, error) {
        if len(data) < 10 {
                return "", fmt.Errorf("数据太短")
        }
        offset := 10
        if offset+4 > len(data) {
                return "", fmt.Errorf("数据太短，无法读取 namespace 长度")
        }
        nsLen := int(data[offset])<<24 | int(data[offset+1])<<16 | int(data[offset+2])<<8 | int(data[offset+3])
        offset += 4
        if offset+nsLen > len(data) {
                return "", fmt.Errorf("数据太短，无法读取 namespace")
        }
        return string(data[offset : offset+nsLen]), nil
}

// --- 统计 ---

// KeyCount 密钥数量
func (a *BwAgent) KeyCount() int {
        a.mu.RLock()
        defer a.mu.RUnlock()
        return len(a.keys)
}

// KeyList 密钥列表（用于显示）
func (a *BwAgent) KeyList() []KeyEntry {
        a.mu.RLock()
        defer a.mu.RUnlock()

        var list []KeyEntry
        for _, entry := range a.keys {
                list = append(list, *entry)
        }
        return list
}

// StartAgent 启动 SSH Agent 服务
func StartAgent(a *BwAgent, socketPath string) error {
        CleanupSocket(socketPath)

        l, err := listenUnix(socketPath)
        if err != nil {
                return fmt.Errorf("监听失败: %w", err)
        }
        defer CleanupSocket(socketPath)

        setSocketPermissions(socketPath)

        logger.Info("SSH Agent 已启动: %s", socketPath)
        fmt.Printf("SSH Agent 已启动: %s\n", socketPath)

        if runtime.GOOS == "windows" {
                fmt.Printf("Windows 下 OpenSSH 会自动使用 \\.\\pipe\\openssh-ssh-agent\n")
        } else {
                fmt.Printf("export SSH_AUTH_SOCK=%s\n", socketPath)
        }

        for {
                conn, err := l.Accept()
                if err != nil {
                        logger.Warn("接受连接失败: %v", err)
                        continue
                }
                go agent.ServeAgent(a, conn)
        }
}
