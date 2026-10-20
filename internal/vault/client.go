package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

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

// TwoFactorProvider 二步验证方式信息
type TwoFactorProvider struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	SupportsCode bool   `json:"supportsCode"`
}

// TwoFactorAuth 二步验证登录参数
type TwoFactorAuth struct {
	Provider int
	Token    string
	Remember bool
}

// TwoFactorChallengeError 表示登录需要二步验证
type TwoFactorChallengeError struct {
	Providers []TwoFactorProvider
	Message   string
}

func (e *TwoFactorChallengeError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "需要二步验证"
}

// DefaultProvider 返回首个支持验证码输入的 provider；没有时返回首个 provider。
func (e *TwoFactorChallengeError) DefaultProvider() int {
	for _, provider := range e.Providers {
		if provider.SupportsCode {
			return provider.ID
		}
	}
	if len(e.Providers) > 0 {
		return e.Providers[0].ID
	}
	return TwoFactorProviderAuthenticator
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
	encryptedUserKey       string // 主密钥加密的用户密钥，用于生成离线缓存
}

// KDFConfig 描述 Bitwarden 主密钥派生参数。
type KDFConfig struct {
	Type        int
	Iterations  int
	Memory      uint32
	Parallelism uint32
}

// LoginMaterial 是离线解锁所需的服务端密文材料。
type LoginMaterial struct {
	KDF              KDFConfig
	Salt             string
	EncryptedUserKey string
}

// HTTPError 表示服务端返回的非成功状态码。
type HTTPError struct {
	StatusCode int
	Message    string
}

func (e *HTTPError) Error() string { return e.Message }

// IsOfflineEligible 判断错误是否允许使用本地缓存兜底。
func IsOfflineEligible(err error) bool {
	if err == nil {
		return false
	}
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode >= 500 && httpErr.StatusCode <= 599
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

var httpClient = func() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// 拨号时间需短于整个请求，避免不可达的 IP 耗尽请求时间。
	transport.DialContext = (&net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	transport.TLSHandshakeTimeout = 5 * time.Second
	return &http.Client{Transport: transport, Timeout: 20 * time.Second}
}()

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
	return c.login(email, password, nil)
}

// LoginWithTwoFactor 使用二步验证码登录 Vaultwarden
func (c *Client) LoginWithTwoFactor(email, password string, auth TwoFactorAuth) error {
	return c.login(email, password, &auth)
}

// SendTwoFactorEmailLogin 发送登录用邮箱二步验证码
func (c *Client) SendTwoFactorEmailLogin(email, password string) error {
	email, _, masterHash, err := c.preparePasswordLogin(email, password)
	if err != nil {
		return err
	}

	req := struct {
		Email              string `json:"email"`
		MasterPasswordHash string `json:"masterPasswordHash"`
	}{
		Email:              email,
		MasterPasswordHash: masterHash,
	}

	if err := c.doJSONRequest("POST", "/api/two-factor/send-email-login", req, nil, nil); err != nil {
		return fmt.Errorf("发送邮箱验证码失败: %w", err)
	}
	return nil
}

func (c *Client) preparePasswordLogin(email, password string) (string, []byte, string, error) {
	// Bitwarden 要求邮箱 trim + toLowerCase 作为 KDF 盐
	email = strings.TrimSpace(strings.ToLower(email))
	c.email = email

	// 1. Prelogin：获取 KDF 参数
	preloginReq := preloginRequest{Email: email}
	preloginResp := &preloginResponse{}
	err := c.doJSONRequest("POST", "/identity/accounts/prelogin", preloginReq, nil, preloginResp)
	if httpErr, ok := errors.AsType[*HTTPError](err); ok && httpErr.StatusCode == http.StatusNotFound {
		// 旧版服务端可能只提供 /api 下的 prelogin，其他错误直接返回。
		err = c.doJSONRequest("POST", "/api/accounts/prelogin", preloginReq, nil, preloginResp)
	}
	if err != nil {
		return "", nil, "", fmt.Errorf("prelogin 失败: %w", err)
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
		return "", nil, "", fmt.Errorf("不支持的 KDF 类型: %d", c.kdfType)
	}

	// 3. 派生主密码哈希（API 认证用）
	masterHash := crypto.DeriveMasterPasswordHash(masterKey, password)
	return email, masterKey, masterHash, nil
}

func (c *Client) login(email, password string, auth *TwoFactorAuth) error {
	email, masterKey, masterHash, err := c.preparePasswordLogin(email, password)
	if err != nil {
		return err
	}

	// 确保函数退出时清理敏感数据
	defer func() {
		// 清零 masterKey
		for i := range masterKey {
			masterKey[i] = 0
		}
		// masterHash 是 string，无法直接清零，但至少置空引用
		masterHash = ""
	}()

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

	if auth != nil {
		// 显式完成 2FA 时不继续保留可能已经失效的旧记住令牌；
		// 仅在服务端返回新令牌时重新保存。
		c.twoFactorRememberToken = ""
		token := strings.TrimSpace(auth.Token)
		if token == "" {
			return fmt.Errorf("二步验证码不能为空")
		}
		loginData.Set("twoFactorProvider", strconv.Itoa(auth.Provider))
		loginData.Set("twoFactorToken", token)
		if auth.Remember {
			loginData.Set("twoFactorRemember", "1")
		} else {
			loginData.Set("twoFactorRemember", "0")
		}
		logger.Debug("[login] 附带 2FA 验证码（provider=%d, remember=%v）", auth.Provider, auth.Remember)
	} else if c.twoFactorRememberToken != "" {
		// 如果有保存的 2FA 记住令牌，使用 twoFactorProvider=5 + twoFactorToken 方式跳过 2FA
		// 参考 Vaultwarden 源码: TwoFactorType::Remember = 5
		// 当 twoFactorProvider=5 且 twoFactorToken 匹配设备记录时，跳过 2FA
		loginData.Set("twoFactorProvider", strconv.Itoa(TwoFactorProviderRemember))
		loginData.Set("twoFactorToken", c.twoFactorRememberToken)
		logger.Debug("[login] 附带 2FA 记住令牌（provider=5）")
	}

	loginResp := &loginResponse{}
	err = c.doFormRequest("/identity/connect/token", loginData, loginResp)
	if err != nil {
		// 检测是否需要二步验证
		if tfErr := c.handleTwoFactor(err); tfErr != nil {
			return tfErr
		}
		return err
	}

	c.token = loginResp.AccessToken

	// 保存 2FA 记住令牌（如果有）
	if loginResp.TwoFactorToken != "" {
		c.twoFactorRememberToken = loginResp.TwoFactorToken
		logger.Debug("[login] 获得 2FA 记住令牌")
	}

	// 5. 解密对称加密密钥
	symKey, err := c.decryptUserKey(loginResp.Key, masterKey)
	if err != nil {
		return fmt.Errorf("解密加密密钥失败: %w", err)
	}

	c.encryptedUserKey = loginResp.Key
	return c.setUserKey(symKey)
}

func (c *Client) setUserKey(symKey []byte) error {
	switch len(symKey) {
	case 32:
		c.symKey = crypto.StretchKey(symKey)
		for i := range symKey {
			symKey[i] = 0
		}
	case 64:
		c.symKey = symKey
	default:
		return fmt.Errorf("解密后的密钥长度异常: %d", len(symKey))
	}
	return nil
}

// UnlockWithMaterial 使用本地缓存中的 KDF 和加密用户密钥离线解锁。
func (c *Client) UnlockWithMaterial(email, password string, material LoginMaterial) error {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || password == "" || material.EncryptedUserKey == "" {
		return fmt.Errorf("离线解锁参数不完整")
	}
	c.email = email
	c.kdfType = material.KDF.Type
	c.kdfIter = material.KDF.Iterations
	c.kdfMem = material.KDF.Memory
	c.kdfPara = material.KDF.Parallelism

	salt := strings.TrimSpace(strings.ToLower(material.Salt))
	if salt == "" {
		salt = email
	}
	var masterKey []byte
	switch c.kdfType {
	case 0:
		masterKey = crypto.DeriveMasterKeyPBKDF2(password, salt, c.kdfIter)
	case 1:
		masterKey = crypto.DeriveMasterKeyArgon2(password, salt, c.kdfMem, uint32(c.kdfIter), c.kdfPara)
	default:
		return fmt.Errorf("不支持的 KDF 类型: %d", c.kdfType)
	}
	defer func() {
		for i := range masterKey {
			masterKey[i] = 0
		}
	}()

	userKey, err := c.decryptUserKey(material.EncryptedUserKey, masterKey)
	if err != nil {
		return fmt.Errorf("主密码错误或缓存密钥无效: %w", err)
	}
	c.encryptedUserKey = material.EncryptedUserKey
	return c.setUserKey(userKey)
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

// handleTwoFactor 处理二步验证 challenge
func (c *Client) handleTwoFactor(originalErr error) error {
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
	var providerIDs []int
	for key := range tfResp.TwoFactorProviders2 {
		providerID, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		providerIDs = append(providerIDs, providerID)
	}
	sort.Ints(providerIDs)

	if len(providerIDs) == 0 {
		return originalErr
	}

	providers := make([]TwoFactorProvider, 0, len(providerIDs))
	for _, providerID := range providerIDs {
		provider := twoFactorProvider(providerID)
		providers = append(providers, provider)
		logger.Info("可用验证方式: [%d] %s", provider.ID, provider.Name)
	}

	return &TwoFactorChallengeError{
		Providers: providers,
		Message:   "需要二步验证",
	}
}

func twoFactorProvider(providerID int) TwoFactorProvider {
	name, ok := twoFactorProviderName[providerID]
	if !ok {
		name = fmt.Sprintf("未知 (%d)", providerID)
	}
	return TwoFactorProvider{
		ID:           providerID,
		Name:         name,
		SupportsCode: twoFactorProviderSupportsCode(providerID),
	}
}

func twoFactorProviderSupportsCode(providerID int) bool {
	switch providerID {
	case TwoFactorProviderAuthenticator, TwoFactorProviderEmail, TwoFactorProviderYubiKey:
		return true
	default:
		return false
	}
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
	ID             string      `json:"id"`
	OrganizationID string      `json:"organizationId,omitempty"`
	Type           int         `json:"type"` // 1=Login, 2=SecureNote, 3=Card, 4=Identity, 5=SshKey
	Name           string      `json:"name"`
	Notes          string      `json:"notes"`
	FolderID       string      `json:"folderId"`
	Favorite       bool        `json:"favorite"`
	Login          *LoginData  `json:"login,omitempty"`
	SshKey         *SshKeyData `json:"sshKey,omitempty"`
	RevisionDate   string      `json:"revisionDate"`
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

	return c.DecryptSSHKeys(syncResp.Ciphers)
}

// DecryptSSHKeys 严格解密个人 SSH Key；任何目标条目失败都不会返回部分结果。
func (c *Client) DecryptSSHKeys(ciphers []Cipher) ([]DecryptedSSHKey, error) {
	var keys []DecryptedSSHKey
	for _, cipher := range ciphers {
		if cipher.Type != 5 || cipher.SshKey == nil || cipher.OrganizationID != "" {
			continue
		}
		key, err := c.decryptSSHKey(cipher)
		if err != nil {
			return nil, fmt.Errorf("解密 SSH Key [%s] 失败: %w", cipher.ID, err)
		}
		keys = append(keys, *key)
	}
	return keys, nil
}

// PersonalSSHCiphers 筛选可由个人用户密钥解密的 SSH Key 密文。
func PersonalSSHCiphers(ciphers []Cipher) []Cipher {
	result := make([]Cipher, 0)
	for _, cipher := range ciphers {
		if cipher.Type == 5 && cipher.SshKey != nil && cipher.OrganizationID == "" {
			result = append(result, cipher)
		}
	}
	return result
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

// GetLoginMaterial 返回生成本地密文缓存所需的材料。
func (c *Client) GetLoginMaterial() LoginMaterial {
	return LoginMaterial{
		KDF: KDFConfig{
			Type:        c.kdfType,
			Iterations:  c.kdfIter,
			Memory:      c.kdfMem,
			Parallelism: c.kdfPara,
		},
		Salt:             c.email,
		EncryptedUserKey: c.encryptedUserKey,
	}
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
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", &url.Error{Op: "read", URL: req.URL.String(), Err: err})
	}

	logger.Debug("[http] %s %s → HTTP %d (bodyLen=%d)", req.Method, req.URL.Path, resp.StatusCode, len(respBody))

	// 400 可能是二步验证要求，需要保留完整 JSON 供上层解析
	if resp.StatusCode == 400 {
		bodyStr := string(respBody)
		if strings.Contains(bodyStr, "TwoFactorProviders") || strings.Contains(bodyStr, "Two factor required") {
			return &HTTPError{StatusCode: 400, Message: fmt.Sprintf("认证失败 (HTTP 400): %s", bodyStr)}
		}
		return &HTTPError{StatusCode: 400, Message: fmt.Sprintf("认证失败: %s", extractVaultError(resp.StatusCode, respBody))}
	}

	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return &HTTPError{StatusCode: resp.StatusCode, Message: fmt.Sprintf("认证失败: %s", extractVaultError(resp.StatusCode, respBody))}
	}

	if resp.StatusCode >= 400 {
		return &HTTPError{StatusCode: resp.StatusCode, Message: fmt.Sprintf("请求失败: %s", extractVaultError(resp.StatusCode, respBody))}
	}

	if result != nil {
		if err := json.Unmarshal(respBody, result); err != nil {
			return fmt.Errorf("解析响应失败: %w\n响应内容: %s", err, safePrefix(string(respBody), 200))
		}
	}

	return nil
}
