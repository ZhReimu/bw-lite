package vault

import (
        "bytes"
        "encoding/hex"
        "encoding/json"
        "fmt"
        "io"
        "net/http"
        "net/url"
        "strconv"
        "strings"

        "bw-lite/internal/crypto"
        "bw-lite/internal/logger"
)

// 二步验证提供者类型（与 Vaultwarden TwoFactorType 枚举对应）
const (
        TwoFactorProviderAuthenticator   = 0 // TOTP 验证器
        TwoFactorProviderEmail           = 1 // 邮箱
        TwoFactorProviderDuo             = 2 // Duo
        TwoFactorProviderYubiKey         = 3 // YubiKey
        TwoFactorProviderU2F             = 4 // U2F
        TwoFactorProviderRemember        = 5 // 记住设备
        TwoFactorProviderOrganizationDuo = 6 // 组织 Duo
        TwoFactorProviderWebAuthn        = 7 // WebAuthn
)

// twoFactorProviderName 二步验证提供者名称映射
var twoFactorProviderName = map[int]string{
        0: "TOTP 验证器",
        1: "邮箱验证",
        2: "Duo",
        3: "YubiKey",
        4: "U2F",
        5: "记住设备",
        6: "组织 Duo",
        7: "WebAuthn",
}

// Client Vaultwarden API 客户端
type Client struct {
        serverURL              string
        token                  string // access_token
        symKey                 []byte // 对称加密密钥（64 字节：32 AES + 32 HMAC）
        email                  string
        kdfType                int    // 0=PBKDF2, 1=Argon2id
        kdfIter                int    // PBKDF2 迭代次数 或 Argon2 迭代次数
        kdfMem                 uint32 // Argon2 内存（KB）
        kdfPara                uint32 // Argon2 并行度
        twoFactorRememberToken string // 2FA 记住令牌
}

// NewClient 创建 Vaultwarden 客户端
func NewClient(serverURL string) *Client {
        return &Client{
                serverURL: strings.TrimRight(serverURL, "/"),
        }
}

// preloginRequest Prelogin 请求
type preloginRequest struct {
        Email string `json:"email"`
}

// preloginResponse Prelogin 响应
type preloginResponse struct {
        KdfType        int    `json:"kdf"`
        KdfIterations  int    `json:"kdfIterations"`
        KdfMemory      uint32 `json:"kdfMemory"`
        KdfParallelism uint32 `json:"kdfParallelism"`
}

// loginResponse 登录响应
type loginResponse struct {
        AccessToken    string `json:"access_token"`
        ExpiresIn      int    `json:"expires_in"`
        TokenType      string `json:"token_type"`
        RefreshToken   string `json:"refresh_token"`
        Key            string `json:"Key"`            // 加密的对称密钥（EncString）
        PrivateKey     string `json:"PrivateKey"`     // 加密的私钥
        TwoFactorToken string `json:"TwoFactorToken"` // 2FA 记住令牌
}

// twoFactorError 二步验证错误响应
type twoFactorError struct {
        Error               string         `json:"error"`
        ErrorDescription    string         `json:"error_description"`
        TwoFactorProviders2 map[string]any `json:"TwoFactorProviders2"`
}

// Login 登录 Vaultwarden
func (c *Client) Login(email, password string) error {
        // Bitwarden 要求邮箱 trim + toLowerCase 作为 KDF 盐
        email = strings.TrimSpace(strings.ToLower(email))
        c.email = email

        // 1. Prelogin：获取 KDF 参数
        preloginReq := preloginRequest{Email: email}
        preloginResp := &preloginResponse{}
        if err := c.doJSONRequest("POST", "/api/accounts/prelogin", preloginReq, nil, preloginResp); err != nil {
                return fmt.Errorf("prelogin 失败: %w", err)
        }

        c.kdfType = preloginResp.KdfType
        c.kdfIter = preloginResp.KdfIterations
        c.kdfMem = preloginResp.KdfMemory
        c.kdfPara = preloginResp.KdfParallelism

        logger.Debug("KDF 参数: type=%d, iterations=%d, memory=%d, parallelism=%d",
                c.kdfType, c.kdfIter, c.kdfMem, c.kdfPara)

        // 2. 派生主密钥
        var masterKey []byte
        switch c.kdfType {
        case 0:
                masterKey = crypto.DeriveMasterKeyPBKDF2(password, email, c.kdfIter)
        case 1:
                masterKey = crypto.DeriveMasterKeyArgon2(password, email, c.kdfMem, uint32(c.kdfIter), c.kdfPara)
        default:
                return fmt.Errorf("不支持的 KDF 类型: %d", c.kdfType)
        }

        logger.Debug("[login] 主密钥(hex): %s", hex.EncodeToString(masterKey))

        // 3. 派生主密码哈希（API 认证用）
        masterHash := crypto.DeriveMasterPasswordHash(masterKey, password)

        // 4. 登录请求（OAuth2 标准要求 application/x-www-form-urlencoded）
        loginData := url.Values{}
        loginData.Set("grant_type", "password")
        loginData.Set("username", email)
        loginData.Set("password", masterHash)
        loginData.Set("scope", "api offline_access")
        loginData.Set("client_id", "cli")
        loginData.Set("deviceType", "14") // Linux
        loginData.Set("deviceName", "bw-lite")
        loginData.Set("deviceIdentifier", "bw-lite-ssh-agent")

        // 如果有保存的 2FA 记住令牌，使用 twoFactorProvider=5 + twoFactorToken 方式跳过 2FA
        // 参考 Vaultwarden 源码: TwoFactorType::Remember = 5
        // 当 twoFactorProvider=5 且 twoFactorToken 匹配设备记录时，跳过 2FA
        if c.twoFactorRememberToken != "" {
                loginData.Set("twoFactorProvider", strconv.Itoa(TwoFactorProviderRemember))
                loginData.Set("twoFactorToken", c.twoFactorRememberToken)
                logger.Debug("[login] 附带 2FA 记住令牌（provider=5, token=%s...）", safePrefix(c.twoFactorRememberToken, 20))
        }

        loginResp := &loginResponse{}
        err := c.doFormRequest("/identity/connect/token", loginData, loginResp)
        if err != nil {
                // 检测是否需要二步验证
                if tfErr := c.handleTwoFactor(err, loginData, loginResp); tfErr != nil {
                        return tfErr
                }
        }

        c.token = loginResp.AccessToken

        // 保存 2FA 记住令牌（如果有）
        if loginResp.TwoFactorToken != "" {
                c.twoFactorRememberToken = loginResp.TwoFactorToken
                logger.Debug("[login] 获得 2FA 记住令牌")
        }

        logger.Debug("[login] Key 字段: %s", safePrefix(loginResp.Key, 50))
        logger.Debug("[login] Key 字段长度: %d", len(loginResp.Key))

        // 5. 解密对称加密密钥
        symKey, err := c.decryptUserKey(loginResp.Key, masterKey)
        if err != nil {
                return fmt.Errorf("解密加密密钥失败: %w", err)
        }

        logger.Debug("[login] 解密后密钥长度: %d", len(symKey))
        logger.Debug("[login] 解密后密钥(hex): %s", hex.EncodeToString(symKey))

        if len(symKey) == 32 {
                c.symKey = crypto.StretchKey(symKey)
                logger.Debug("[login] 32字节密钥，已 StretchKey 扩展到 64 字节")
        } else if len(symKey) == 64 {
                c.symKey = symKey
                logger.Debug("[login] 64字节密钥，直接使用")
        } else {
                return fmt.Errorf("解密后的密钥长度异常: %d", len(symKey))
        }

        return nil
}

// decryptUserKey 解密用户密钥，自动尝试 HKDF 和 HMAC 两种 StretchKey 方式
func (c *Client) decryptUserKey(encKey string, masterKey []byte) ([]byte, error) {
        // 方式 1: HKDF-Expand（Bitwarden 新版 2024+）
        logger.Debug("[login] 尝试 HKDF-Expand 方式解密...")
        stretchedHKDF := crypto.StretchKey(masterKey)
        symKey, err := crypto.DecryptEncString(encKey, stretchedHKDF)
        if err == nil {
                logger.Debug("使用 HKDF-Expand 方式解密用户密钥成功")
                return symKey, nil
        }
        logger.Debug("HKDF-Expand 解密失败: %v，尝试 HMAC 方式", err)

        // 方式 2: HMAC-SHA-256（Bitwarden 旧版兼容）
        logger.Debug("[login] 尝试 HMAC-SHA-256 方式解密...")
        stretchedHMAC := crypto.StretchKeyHMAC(masterKey)
        symKey, err = crypto.DecryptEncString(encKey, stretchedHMAC)
        if err == nil {
                logger.Debug("使用 HMAC 方式解密用户密钥成功（旧版兼容）")
                return symKey, nil
        }

        return nil, fmt.Errorf("HKDF 和 HMAC 方式均失败: %w", err)
}

// safePrefix 安全地截取字符串前缀（用于日志）
func safePrefix(s string, n int) string {
        if len(s) <= n {
                return s
        }
        return s[:n] + "..."
}

// handleTwoFactor 处理二步验证流程
func (c *Client) handleTwoFactor(originalErr error, loginData url.Values, loginResp *loginResponse) error {
        // 尝试从错误信息中解析二步验证响应
        errMsg := originalErr.Error()
        if !strings.Contains(errMsg, "Two factor required") && !strings.Contains(errMsg, "TwoFactorProviders") {
                return originalErr
        }

        // 记住令牌已失效，清除它
        if c.twoFactorRememberToken != "" {
                c.twoFactorRememberToken = ""
                logger.Debug("[2FA] 记住令牌已失效，需要重新验证")
        }

        // 从错误消息中提取 JSON 部分
        jsonStart := strings.Index(errMsg, "{")
        if jsonStart == -1 {
                return originalErr
        }
        jsonBody := errMsg[jsonStart:]

        var tfResp twoFactorError
        if err := json.Unmarshal([]byte(jsonBody), &tfResp); err != nil {
                return originalErr
        }

        if tfResp.Error != "invalid_grant" || len(tfResp.TwoFactorProviders2) == 0 {
                return originalErr
        }

        // 显示可用的二步验证方式
        logger.Info("需要二步验证")
        var providers []int
        for key := range tfResp.TwoFactorProviders2 {
                providerID, err := strconv.Atoi(key)
                if err != nil {
                        continue
                }
                name, ok := twoFactorProviderName[providerID]
                if !ok {
                        name = fmt.Sprintf("未知 (%d)", providerID)
                }
                providers = append(providers, providerID)
                logger.Info("可用验证方式: [%d] %s", providerID, name)
        }

        // 二步验证需要 GUI 输入，当前不支持 CLI 模式下的交互
        // 返回错误让前端处理
        providerList := make([]string, 0, len(providers))
        for _, p := range providers {
                name, ok := twoFactorProviderName[p]
                if !ok {
                        name = fmt.Sprintf("未知 (%d)", p)
                }
                providerList = append(providerList, name)
        }
        return fmt.Errorf("需要二步验证，可用方式: %v（请在 GUI 中输入验证码）", providerList)
}

// SyncResponse 同步响应
// Vaultwarden /api/sync 返回的 JSON 使用 camelCase 键名（profile, ciphers, folders 等）
type SyncResponse struct {
        Profile Profile  `json:"profile"`
        Ciphers []Cipher `json:"ciphers"`
        Folders []Folder `json:"folders"`
}

// Profile 用户资料
type Profile struct {
        ID    string `json:"id"`
        Email string `json:"email"`
        Name  string `json:"name"`
}

// Folder 文件夹
type Folder struct {
        ID   string `json:"id"`
        Name string `json:"name"`
}

// Cipher 密码条目
// Vaultwarden sync 响应中的 cipher 对象字段全部使用 camelCase
// 与顶层 Profile/Ciphers/Folders 的 PascalCase 不同
type Cipher struct {
        ID           string      `json:"id"`
        Type         int         `json:"type"` // 1=Login, 2=SecureNote, 3=Card, 4=Identity, 5=SshKey
        Name         string      `json:"name"`
        Notes        string      `json:"notes"`
        FolderID     string      `json:"folderId"`
        Favorite     bool        `json:"favorite"`
        Login        *LoginData  `json:"login,omitempty"`
        SshKey       *SshKeyData `json:"sshKey,omitempty"`
        RevisionDate string      `json:"revisionDate"`
}

// LoginData 登录类型数据
type LoginData struct {
        Username string `json:"username"`
        Password string `json:"password"`
}

// SshKeyData SSH Key 类型数据
type SshKeyData struct {
        PrivateKey     string `json:"privateKey"`
        PublicKey      string `json:"publicKey"`
        KeyFingerprint string `json:"keyFingerprint"`
}

// Sync 同步 Vault 数据
func (c *Client) Sync() (*SyncResponse, error) {
        resp := &SyncResponse{}
        if err := c.doJSONRequest("GET", "/api/sync", nil, &c.token, resp); err != nil {
                return nil, fmt.Errorf("同步失败: %w", err)
        }
        return resp, nil
}

// DecryptedSSHKey 解密后的 SSH Key
type DecryptedSSHKey struct {
        ID          string
        Name        string
        PrivateKey  string
        PublicKey   string
        Fingerprint string
        FolderID    string
        Favorite    bool
}

// GetSSHKeys 获取并解密所有 SSH Key 条目
func (c *Client) GetSSHKeys() ([]DecryptedSSHKey, error) {
        syncResp, err := c.Sync()
        if err != nil {
                return nil, err
        }

        logger.Debug("同步完成: 共 %d 个条目", len(syncResp.Ciphers))

        // 调试：统计各类型条目数量
        typeCounts := make(map[int]int)
        for _, cipher := range syncResp.Ciphers {
                typeCounts[cipher.Type]++
        }
        for t, count := range typeCounts {
                logger.Debug("类型 %d: %d 个条目", t, count)
        }

        var keys []DecryptedSSHKey
        for _, cipher := range syncResp.Ciphers {
                logger.Debug("条目 %s: type=%d, sshKey=%v", cipher.ID, cipher.Type, cipher.SshKey != nil)

                if cipher.Type != 5 || cipher.SshKey == nil {
                        continue
                }

                logger.Debug("发现 SSH Key 条目: %s", cipher.ID)

                key, err := c.decryptSSHKey(cipher)
                if err != nil {
                        logger.Warn("解密 SSH Key [%s] 失败: %v", cipher.ID, err)
                        continue
                }

                keys = append(keys, *key)
        }

        return keys, nil
}

// decryptSSHKey 解密单个 SSH Key 条目
func (c *Client) decryptSSHKey(cipher Cipher) (*DecryptedSSHKey, error) {
        name, err := crypto.DecryptEncString(cipher.Name, c.symKey)
        if err != nil {
                return nil, fmt.Errorf("解密名称失败: %w", err)
        }

        privateKey, err := crypto.DecryptEncString(cipher.SshKey.PrivateKey, c.symKey)
        if err != nil {
                return nil, fmt.Errorf("解密私钥失败: %w", err)
        }

        publicKey, err := crypto.DecryptEncString(cipher.SshKey.PublicKey, c.symKey)
        if err != nil {
                return nil, fmt.Errorf("解密公钥失败: %w", err)
        }

        fingerprint, err := crypto.DecryptEncString(cipher.SshKey.KeyFingerprint, c.symKey)
        if err != nil {
                return nil, fmt.Errorf("解密指纹失败: %w", err)
        }

        return &DecryptedSSHKey{
                ID:          cipher.ID,
                Name:        string(name),
                PrivateKey:  string(privateKey),
                PublicKey:   string(publicKey),
                Fingerprint: string(fingerprint),
                FolderID:    cipher.FolderID,
                Favorite:    cipher.Favorite,
        }, nil
}

// ClearSensitiveData 清除内存中的敏感数据（锁定时调用）
func (c *Client) ClearSensitiveData() {
        if c.symKey != nil {
                for i := range c.symKey {
                        c.symKey[i] = 0
                }
                c.symKey = nil
        }
        c.token = ""
        logger.Info("已清除 Vault 客户端敏感数据")
}

// IsLoggedIn 是否已登录
func (c *Client) IsLoggedIn() bool {
        return c.token != "" && c.symKey != nil
}

// GetToken 获取当前 access_token
func (c *Client) GetToken() string {
        return c.token
}

// GetSymKey 获取当前对称加密密钥
func (c *Client) GetSymKey() []byte {
        return c.symKey
}

// GetEmail 获取当前登录邮箱
func (c *Client) GetEmail() string {
        return c.email
}

// GetServerURL 获取服务器地址
func (c *Client) GetServerURL() string {
        return c.serverURL
}

// GetTwoFactorRememberToken 获取 2FA 记住令牌
func (c *Client) GetTwoFactorRememberToken() string {
        return c.twoFactorRememberToken
}

// SetToken 设置 access_token
func (c *Client) SetToken(token string) {
        c.token = token
}

// SetSymKey 设置对称加密密钥
func (c *Client) SetSymKey(key []byte) {
        c.symKey = key
}

// SetEmail 设置邮箱
func (c *Client) SetEmail(email string) {
        c.email = email
}

// SetTwoFactorRememberToken 设置 2FA 记住令牌
func (c *Client) SetTwoFactorRememberToken(token string) {
        c.twoFactorRememberToken = token
}

// doJSONRequest 发送 JSON HTTP 请求（用于 /api/* 端点）
func (c *Client) doJSONRequest(method, path string, body any, authToken *string, result any) error {
        var bodyReader io.Reader
        if body != nil {
                jsonBody, err := json.Marshal(body)
                if err != nil {
                        return fmt.Errorf("序列化请求体失败: %w", err)
                }
                bodyReader = bytes.NewReader(jsonBody)
        }

        req, err := http.NewRequest(method, c.serverURL+path, bodyReader)
        if err != nil {
                return fmt.Errorf("创建请求失败: %w", err)
        }

        req.Header.Set("Content-Type", "application/json")
        req.Header.Set("Accept", "application/json")
        req.Header.Set("Device-Type", "14")
        // Vaultwarden 要求客户端版本 >= 2024.12.0 才返回 SSH Key（type=5）条目
        // 否则会过滤掉所有 SSH Key 类型的 cipher
        req.Header.Set("Bitwarden-Client-Version", "2024.12.0")

        if authToken != nil && *authToken != "" {
                req.Header.Set("Authorization", "Bearer "+*authToken)
        }

        return c.doHTTPRequest(req, result)
}

// doFormRequest 发送 form-urlencoded HTTP 请求（用于 /identity/* OAuth2 端点）
func (c *Client) doFormRequest(path string, data url.Values, result any) error {
        req, err := http.NewRequest("POST", c.serverURL+path, strings.NewReader(data.Encode()))
        if err != nil {
                return fmt.Errorf("创建请求失败: %w", err)
        }

        req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
        req.Header.Set("Accept", "application/json")
        req.Header.Set("Device-Type", "14")
        req.Header.Set("Bitwarden-Client-Version", "2024.12.0")

        return c.doHTTPRequest(req, result)
}

// vaultErrorResponse Vaultwarden 标准错误响应格式
type vaultErrorResponse struct {
        Message          string              `json:"message"`
        ValidationErrors map[string][]string `json:"validationErrors"`
        ErrorModel       *vaultErrorModel    `json:"errorModel"`
        Error            string              `json:"error"`
        ErrorDescription string              `json:"error_description"`
}

// vaultErrorModel Vaultwarden 错误模型
type vaultErrorModel struct {
        Message string `json:"message"`
        Object  string `json:"object"`
}

// extractVaultError 从 HTTP 响应体中提取用户友好的错误消息
// 优先提取 message 字段，避免将完整 JSON 原始内容展示给用户
func extractVaultError(statusCode int, body []byte) string {
        bodyStr := string(body)

        // 尝试解析为 Vaultwarden 标准错误格式
        var errResp vaultErrorResponse
        if err := json.Unmarshal(body, &errResp); err == nil {
                // 优先使用 message 字段
                if errResp.Message != "" {
                        return errResp.Message
                }
                // 其次使用 error_description
                if errResp.ErrorDescription != "" {
                        return errResp.ErrorDescription
                }
                // 再次使用 error 字段
                if errResp.Error != "" {
                        return errResp.Error
                }
                // 最后尝试 validationErrors
                for _, msgs := range errResp.ValidationErrors {
                        if len(msgs) > 0 && msgs[0] != "" {
                                return msgs[0]
                        }
                }
        }

        // JSON 解析失败，检查是否是二步验证相关的响应（需要保留完整 JSON 供上层解析）
        if strings.Contains(bodyStr, "TwoFactorProviders") || strings.Contains(bodyStr, "Two factor required") {
                return bodyStr
        }

        // 无法解析的 JSON，返回简短提示
        return fmt.Sprintf("请求失败 (HTTP %d)", statusCode)
}

// doHTTPRequest 执行 HTTP 请求并解析响应
func (c *Client) doHTTPRequest(req *http.Request, result any) error {
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
                return fmt.Errorf("请求失败: %w", err)
        }
        defer resp.Body.Close()

        respBody, err := io.ReadAll(resp.Body)
        if err != nil {
                return fmt.Errorf("读取响应失败: %w", err)
        }

        logger.Debug("[http] %s %s → HTTP %d (bodyLen=%d)", req.Method, req.URL.Path, resp.StatusCode, len(respBody))

        // 400 可能是二步验证要求，需要保留完整 JSON 供上层解析
        if resp.StatusCode == 400 {
                bodyStr := string(respBody)
                if strings.Contains(bodyStr, "TwoFactorProviders") || strings.Contains(bodyStr, "Two factor required") {
                        return fmt.Errorf("认证失败 (HTTP 400): %s", bodyStr)
                }
                return fmt.Errorf("认证失败: %s", extractVaultError(resp.StatusCode, respBody))
        }

        if resp.StatusCode == 401 || resp.StatusCode == 403 {
                return fmt.Errorf("认证失败: %s", extractVaultError(resp.StatusCode, respBody))
        }

        if resp.StatusCode >= 400 {
                return fmt.Errorf("请求失败: %s", extractVaultError(resp.StatusCode, respBody))
        }

        if result != nil {
                if err := json.Unmarshal(respBody, result); err != nil {
                        return fmt.Errorf("解析响应失败: %w\n响应内容: %s", err, safePrefix(string(respBody), 200))
                }
        }

        return nil
}
