package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"bw-lite/internal/logger"
	"bw-lite/internal/session"
	"bw-lite/internal/sshagent"
	"bw-lite/internal/vault"
)

// SignConfirmFunc 是由界面层注入的签名确认回调。
type SignConfirmFunc func(req sshagent.SignRequest) bool

// Core 是不依赖具体 GUI 框架的应用业务核心。
type Core struct {
	mu sync.RWMutex

	vault   *vault.Client
	agent   *sshagent.BwAgent
	sessMgr *session.Manager

	socketPath string
	locked     bool
	remember   bool
	verbose    bool
	version    string

	agentCancel context.CancelFunc
	agentDone   chan struct{}

	signMu      sync.Mutex
	signPending bool
	signConfirm SignConfirmFunc
}

// NewCore 创建业务核心实例。
func NewCore(version string) *Core {
	return &Core{
		sessMgr: session.NewManager(),
		version: version,
	}
}

// SetSignConfirmFn 注入签名确认回调。
func (c *Core) SetSignConfirmFn(fn SignConfirmFunc) {
	c.signMu.Lock()
	defer c.signMu.Unlock()
	c.signConfirm = fn
}

// LoginRequest 登录请求。
type LoginRequest struct {
	ServerURL           string `json:"serverURL"`
	Email               string `json:"email"`
	Password            string `json:"password"`
	TwoFactorProvider   int    `json:"twoFactorProvider,omitempty"`
	TwoFactorToken      string `json:"twoFactorToken,omitempty"`
	RememberTwoFactor   bool   `json:"rememberTwoFactor,omitempty"`
	HasTwoFactorRequest bool   `json:"hasTwoFactorRequest,omitempty"`
}

// SendTwoFactorEmailRequest 发送邮箱二步验证码请求。
type SendTwoFactorEmailRequest struct {
	ServerURL string `json:"serverURL"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

// LoginResponse 登录响应。
type LoginResponse struct {
	Success                  bool                `json:"success"`
	Error                    string              `json:"error,omitempty"`
	Needs2FA                 bool                `json:"needs2FA,omitempty"`
	TwoFactorProviders       []TwoFactorProvider `json:"twoFactorProviders,omitempty"`
	DefaultTwoFactorProvider int                 `json:"defaultTwoFactorProvider,omitempty"`
}

// TwoFactorProvider 二步验证方式信息。
type TwoFactorProvider struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	SupportsCode bool   `json:"supportsCode"`
}

// KeyInfo 是供界面展示的 SSH Key 信息。
type KeyInfo struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	PrivateKey  string `json:"privateKey"`
	Favorite    bool   `json:"favorite"`
}

// State 是界面消费的应用状态快照。
type State struct {
	LoggedIn   bool      `json:"loggedIn"`
	Locked     bool      `json:"locked"`
	Remember   bool      `json:"remember"`
	SocketPath string    `json:"socketPath"`
	KeyCount   int       `json:"keyCount"`
	Keys       []KeyInfo `json:"keys"`
	ServerURL  string    `json:"serverURL,omitempty"`
	Email      string    `json:"email,omitempty"`
	Version    string    `json:"version"`
}

// UnlockVaultRequest 解锁请求。
type UnlockVaultRequest struct {
	Password string `json:"password"`
}

// GetSavedSession 获取保存的登录配置。
func (c *Core) GetSavedSession() *LoginRequest {
	saved, err := c.sessMgr.Load()
	if err != nil || saved == nil || !saved.HasProfile() {
		return nil
	}
	return &LoginRequest{ServerURL: saved.ServerURL, Email: saved.Email}
}

// Login 登录 Vaultwarden。
func (c *Core) Login(req LoginRequest) (resp LoginResponse) {
	defer func() {
		if recovered := recover(); recovered != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("Login panic: %v\nStack:\n%s", recovered, string(buf[:n]))
			resp = LoginResponse{Error: fmt.Sprintf("登录异常: %v", recovered)}
		}
	}()

	if strings.TrimSpace(req.ServerURL) == "" || strings.TrimSpace(req.Email) == "" || req.Password == "" {
		return LoginResponse{Error: "服务器地址、邮箱和密码不能为空"}
	}

	client := vault.NewClient(strings.TrimSpace(req.ServerURL))
	if saved, _ := c.sessMgr.Load(); saved != nil && saved.TwoFactorRememberToken != "" {
		client.SetTwoFactorRememberToken(saved.TwoFactorRememberToken)
	}

	var err error
	if req.HasTwoFactorRequest || strings.TrimSpace(req.TwoFactorToken) != "" {
		err = client.LoginWithTwoFactor(strings.TrimSpace(req.Email), req.Password, vault.TwoFactorAuth{
			Provider: req.TwoFactorProvider,
			Token:    strings.TrimSpace(req.TwoFactorToken),
			Remember: req.RememberTwoFactor,
		})
	} else {
		err = client.Login(strings.TrimSpace(req.Email), req.Password)
	}
	if err != nil {
		if challenge, ok := errors.AsType[*vault.TwoFactorChallengeError](err); ok {
			return twoFactorLoginResponse(challenge)
		}
		return LoginResponse{Error: extractErrorMessage(err)}
	}

	c.mu.Lock()
	c.vault = client
	c.locked = false
	c.mu.Unlock()

	resp.Success = true
	if err := c.saveSession(client); err != nil {
		resp.Error = "登录成功，但保存登录配置失败: " + err.Error()
	}
	return resp
}

func twoFactorLoginResponse(challenge *vault.TwoFactorChallengeError) LoginResponse {
	providers := make([]TwoFactorProvider, len(challenge.Providers))
	for i, provider := range challenge.Providers {
		providers[i] = TwoFactorProvider{
			ID:           provider.ID,
			Name:         provider.Name,
			SupportsCode: provider.SupportsCode,
		}
	}
	return LoginResponse{
		Error:                    challenge.Error(),
		Needs2FA:                 true,
		TwoFactorProviders:       providers,
		DefaultTwoFactorProvider: challenge.DefaultProvider(),
	}
}

// SendTwoFactorEmail 发送邮箱二步验证码。
func (c *Core) SendTwoFactorEmail(req SendTwoFactorEmailRequest) error {
	if strings.TrimSpace(req.ServerURL) == "" || strings.TrimSpace(req.Email) == "" || req.Password == "" {
		return fmt.Errorf("服务器地址、邮箱和密码不能为空")
	}
	return vault.NewClient(strings.TrimSpace(req.ServerURL)).SendTwoFactorEmailLogin(
		strings.TrimSpace(req.Email), req.Password,
	)
}

// LoadKeys 从密码库加载 SSH Key。首次调用会创建 Agent，刷新时复用正在监听的实例。
func (c *Core) LoadKeys() (state *State, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("LoadKeys panic: %v\nStack:\n%s", recovered, string(buf[:n]))
			err = fmt.Errorf("加载密钥异常: %v", recovered)
			state = c.GetState()
		}
	}()

	c.mu.RLock()
	client := c.vault
	agentInstance := c.agent
	remember := c.remember
	c.mu.RUnlock()
	if client == nil {
		return c.GetState(), fmt.Errorf("尚未登录密码库")
	}

	if agentInstance == nil {
		agentInstance = sshagent.NewBwAgent(client)
		agentInstance.SetRememberAllow(remember)
		agentInstance.SetConfirmFunc(c.confirmSign)
	}
	if err := agentInstance.LoadKeys(); err != nil {
		logger.Error("加载密钥失败: %v", err)
		client.ClearSensitiveData()
		c.mu.Lock()
		if c.vault == client {
			c.locked = true
		}
		c.mu.Unlock()
		return c.GetState(), err
	}

	c.mu.Lock()
	if c.vault != client {
		c.mu.Unlock()
		return c.GetState(), fmt.Errorf("登录状态已变化，请重试")
	}
	c.agent = agentInstance
	c.locked = false
	c.mu.Unlock()
	return c.GetState(), nil
}

// StartAgent 启动 SSH Agent。重复调用不会创建多个监听器。
func (c *Core) StartAgent() *State {
	c.mu.Lock()
	if c.agent == nil || c.agentCancel != nil {
		c.mu.Unlock()
		return c.GetState()
	}

	if c.socketPath == "" {
		c.socketPath = os.Getenv("BW_SSH_AUTH_SOCK")
		if c.socketPath == "" {
			c.socketPath = sshagent.DefaultSocketPath()
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	agentInstance := c.agent
	socketPath := c.socketPath
	c.agentCancel = cancel
	c.agentDone = done
	c.mu.Unlock()

	go func() {
		defer close(done)
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("SSH Agent goroutine panic: %v", recovered)
			}
			c.mu.Lock()
			if c.agentDone == done {
				c.agentCancel = nil
				c.agentDone = nil
			}
			c.mu.Unlock()
		}()
		if err := sshagent.StartAgent(ctx, agentInstance, socketPath); err != nil {
			logger.Error("启动 SSH Agent 失败: %v", err)
		}
	}()

	return c.GetState()
}

// LockVault 锁定密码库并清除内存中的敏感数据。
func (c *Core) LockVault() *State {
	c.mu.Lock()
	agentInstance := c.agent
	client := c.vault
	if agentInstance != nil {
		c.locked = true
	}
	c.mu.Unlock()

	if agentInstance != nil {
		_ = agentInstance.Lock(nil)
	}
	if client != nil {
		client.ClearSensitiveData()
	}
	return c.GetState()
}

// UnlockVault 使用主密码重新认证、加载密钥并重启 Agent 监听器。
func (c *Core) UnlockVault(req UnlockVaultRequest) (state *State, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("UnlockVault panic: %v\nStack:\n%s", recovered, string(buf[:n]))
			err = fmt.Errorf("解锁异常: %v", recovered)
			state = c.GetState()
		}
	}()
	if req.Password == "" {
		return c.GetState(), fmt.Errorf("请输入主密码")
	}

	c.mu.RLock()
	currentClient := c.vault
	remember := c.remember
	c.mu.RUnlock()
	if currentClient == nil {
		return c.GetState(), fmt.Errorf("尚未登录密码库")
	}

	email := currentClient.GetEmail()
	serverURL := currentClient.GetServerURL()
	if email == "" || serverURL == "" {
		return c.GetState(), fmt.Errorf("会话信息不完整，请重新登录")
	}

	client := vault.NewClient(serverURL)
	if saved, _ := c.sessMgr.Load(); saved != nil && saved.TwoFactorRememberToken != "" {
		client.SetTwoFactorRememberToken(saved.TwoFactorRememberToken)
	}
	if err := client.Login(email, req.Password); err != nil {
		return c.GetState(), fmt.Errorf("%s", extractErrorMessage(err))
	}

	agentInstance := sshagent.NewBwAgent(client)
	agentInstance.SetRememberAllow(remember)
	agentInstance.SetConfirmFunc(c.confirmSign)
	if err := agentInstance.LoadKeys(); err != nil {
		return c.GetState(), fmt.Errorf("加载密钥失败: %w", err)
	}

	c.stopAgent()
	c.mu.Lock()
	c.vault = client
	c.agent = agentInstance
	c.locked = false
	c.mu.Unlock()
	if err := c.saveSession(client); err != nil {
		logger.Warn("解锁成功，但保存登录配置失败: %v", err)
	}
	return c.StartAgent(), nil
}

// SetRemember 设置是否记住已允许的密钥授权。
func (c *Core) SetRemember(remember bool) *State {
	c.mu.Lock()
	c.remember = remember
	agentInstance := c.agent
	c.mu.Unlock()
	if agentInstance != nil {
		agentInstance.SetRememberAllow(remember)
	}
	return c.GetState()
}

// SetVerbose 设置日志详细程度。
func (c *Core) SetVerbose(verbose bool) {
	c.mu.Lock()
	c.verbose = verbose
	c.mu.Unlock()
	if verbose {
		logger.SetLevel(logger.LevelDebug)
	} else {
		logger.SetLevel(logger.LevelNormal)
	}
}

// GetState 获取应用状态快照。
func (c *Core) GetState() *State {
	c.mu.RLock()
	client := c.vault
	agentInstance := c.agent
	state := &State{
		LoggedIn:   client != nil,
		Locked:     c.locked,
		Remember:   c.remember,
		SocketPath: c.socketPath,
		Version:    c.version,
		Keys:       []KeyInfo{},
	}
	c.mu.RUnlock()

	if client != nil {
		state.ServerURL = client.GetServerURL()
		state.Email = client.GetEmail()
	}
	if agentInstance != nil {
		keys := agentInstance.KeyList()
		state.Keys = make([]KeyInfo, 0, len(keys))
		for _, key := range keys {
			state.Keys = append(state.Keys, KeyInfo{
				Name:        key.Name,
				Fingerprint: key.Fingerprint,
				PublicKey:   key.PublicKeyStr,
				PrivateKey:  string(key.PrivateKeyStr),
				Favorite:    key.Favorite,
			})
		}
		sort.Slice(state.Keys, func(i, j int) bool {
			if state.Keys[i].Favorite != state.Keys[j].Favorite {
				return state.Keys[i].Favorite
			}
			if state.Keys[i].Name != state.Keys[j].Name {
				return state.Keys[i].Name < state.Keys[j].Name
			}
			return state.Keys[i].Fingerprint < state.Keys[j].Fingerprint
		})
		state.KeyCount = len(state.Keys)
	}
	return state
}

// Logout 注销并停止 SSH Agent；保存的账户配置仍保留用于下次预填。
func (c *Core) Logout() *State {
	c.stopAgent()
	c.mu.Lock()
	socketPath := c.socketPath
	c.vault = nil
	c.agent = nil
	c.locked = false
	c.socketPath = ""
	c.remember = false
	c.mu.Unlock()
	if socketPath != "" {
		sshagent.CleanupSocket(socketPath)
	}
	return c.GetState()
}

// ClearSession 清除保存的账户配置和 2FA 记住令牌。
func (c *Core) ClearSession() error {
	return c.sessMgr.Clear()
}

// GetVersion 获取版本号。
func (c *Core) GetVersion() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version
}

// GetPlatform 获取当前平台。
func (c *Core) GetPlatform() string {
	return runtime.GOOS
}

// Cleanup 清理退出前的运行时资源。
func (c *Core) Cleanup() {
	c.stopAgent()
	c.mu.RLock()
	socketPath := c.socketPath
	c.mu.RUnlock()
	if socketPath != "" {
		sshagent.CleanupSocket(socketPath)
	}
}

func (c *Core) stopAgent() {
	c.mu.Lock()
	cancel := c.agentCancel
	done := c.agentDone
	c.agentCancel = nil
	c.agentDone = nil
	c.mu.Unlock()
	if cancel == nil {
		return
	}

	logger.Info("正在停止 SSH Agent...")
	cancel()
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			logger.Warn("等待 SSH Agent 停止超时")
		}
	}
}

func (c *Core) confirmSign(req sshagent.SignRequest) bool {
	c.signMu.Lock()
	if c.signPending {
		c.signMu.Unlock()
		logger.Warn("签名请求被拒绝：已有待处理的签名请求")
		return false
	}
	c.signPending = true
	confirmFn := c.signConfirm
	c.signMu.Unlock()

	defer func() {
		c.signMu.Lock()
		c.signPending = false
		c.signMu.Unlock()
	}()
	if confirmFn == nil {
		logger.Warn("签名确认回调未设置，默认拒绝: %s", req.KeyName)
		return false
	}
	return confirmFn(req)
}

func (c *Core) saveSession(client *vault.Client) error {
	sess := &session.Session{
		ServerURL:              client.GetServerURL(),
		Email:                  client.GetEmail(),
		TwoFactorRememberToken: client.GetTwoFactorRememberToken(),
	}
	if err := c.sessMgr.Save(sess); err != nil {
		logger.Warn("保存登录配置失败: %v", err)
		return err
	}
	return nil
}

func extractErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	jsonStart := strings.Index(msg, "{")
	if jsonStart == -1 {
		return msg
	}

	var errResp struct {
		Message          string              `json:"message"`
		ErrorDescription string              `json:"error_description"`
		Error            string              `json:"error"`
		ValidationErrors map[string][]string `json:"validationErrors"`
	}
	if jsonErr := json.Unmarshal([]byte(msg[jsonStart:]), &errResp); jsonErr == nil {
		switch {
		case errResp.Message != "":
			return errResp.Message
		case errResp.ErrorDescription != "":
			return errResp.ErrorDescription
		case errResp.Error != "":
			return errResp.Error
		default:
			for _, messages := range errResp.ValidationErrors {
				if len(messages) > 0 && messages[0] != "" {
					return messages[0]
				}
			}
		}
	}

	prefix := strings.TrimRight(strings.TrimSpace(msg[:jsonStart]), ": ")
	if idx := strings.Index(prefix, "(HTTP"); idx > 0 {
		prefix = strings.TrimSpace(prefix[:idx])
	}
	if prefix != "" {
		return prefix
	}
	return msg
}

// GetAppIconBytes 返回应用图标字节。
func GetAppIconBytes() []byte {
	return appIconBytes
}

// GetTrayIconBytes 返回托盘图标字节。
func GetTrayIconBytes() []byte {
	return trayIconBytes
}
