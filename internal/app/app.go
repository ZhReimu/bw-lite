package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"bw-lite/internal/edgecache"
	"bw-lite/internal/logger"
	"bw-lite/internal/sshagent"
	"bw-lite/internal/vault"
	"bw-lite/internal/vaultcache"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// App Wails v3 服务结构
type App struct {
	app        *application.App
	window     *application.WebviewWindow
	vault      *vault.Client
	agent      *sshagent.BwAgent
	cacheMgr   *vaultcache.Manager
	edgeReader *edgecache.Reader
	menu       *MenuRefs

	socketPath              string
	locked                  bool
	remember                bool
	verbose                 bool
	version                 string
	offline                 bool
	cacheSource             string
	lastSyncedAt            time.Time
	lightweightMode         bool
	forceClose              bool // 标记真正退出（而非隐藏到托盘）
	lightweightCloseMu      sync.Mutex
	lightweightCloseWindows map[*application.WebviewWindow]struct{}

	// 签名确认相关
	signMu      sync.Mutex
	signPending bool
	signResult  chan bool
	signRequest *sshagent.SignRequest

	// SSH Agent 生命周期管理
	agentCtx    context.Context
	agentCancel context.CancelFunc
}

// NewApp 创建应用实例
func NewApp(version string) *App {
	return &App{
		cacheMgr:   vaultcache.NewManager(),
		edgeReader: edgecache.NewReader(),
		version:    version,
		signResult: make(chan bool, 1),
	}
}

// SetApp 设置 Wails 应用引用
func (a *App) SetApp(app *application.App) {
	a.app = app
}

// SetWindow 设置主窗口引用
func (a *App) SetWindow(window *application.WebviewWindow) {
	a.window = window
}

// SetMenu 设置菜单引用
func (a *App) SetMenu(refs *MenuRefs) {
	a.menu = refs
}

// SetLightweightMode 设置轻量模式
func (a *App) SetLightweightMode(enabled bool) {
	a.lightweightMode = enabled
	if a.menu != nil {
		a.menu.setLightweight(enabled)
	}
}

// EnterLightweightMode 进入轻量模式，关闭主窗口以释放 WebView2 资源
func (a *App) EnterLightweightMode() {
	a.SetLightweightMode(true)
	if a.window == nil {
		return
	}

	window := a.window
	a.lightweightCloseMu.Lock()
	if a.lightweightCloseWindows == nil {
		a.lightweightCloseWindows = make(map[*application.WebviewWindow]struct{})
	}
	a.lightweightCloseWindows[window] = struct{}{}
	a.lightweightCloseMu.Unlock()

	window.Close()
	if a.window == window {
		a.window = nil
	}
}

func (a *App) consumeLightweightCloseWindow(window *application.WebviewWindow) bool {
	a.lightweightCloseMu.Lock()
	defer a.lightweightCloseMu.Unlock()

	if _, ok := a.lightweightCloseWindows[window]; !ok {
		return false
	}
	delete(a.lightweightCloseWindows, window)
	return true
}

// ServiceStartup Wails v3 服务启动回调
func (a *App) ServiceStartup(ctx context.Context, options application.ServiceOptions) error {
	logger.Info("bw-lite 服务启动")
	return nil
}

// ServiceShutdown Wails v3 服务关闭回调
func (a *App) ServiceShutdown() error {
	if a.socketPath != "" {
		sshagent.CleanupSocket(a.socketPath)
	}
	logger.Info("bw-lite 服务关闭")
	return nil
}

// --- 前端绑定方法 ---

// LoginRequest 登录请求
type LoginRequest struct {
	ServerURL           string `json:"serverURL"`
	Email               string `json:"email"`
	Password            string `json:"password"`
	TwoFactorProvider   int    `json:"twoFactorProvider,omitempty"`
	TwoFactorToken      string `json:"twoFactorToken,omitempty"`
	RememberTwoFactor   bool   `json:"rememberTwoFactor,omitempty"`
	HasTwoFactorRequest bool   `json:"hasTwoFactorRequest,omitempty"`
}

// SendTwoFactorEmailRequest 发送邮箱二步验证码请求
type SendTwoFactorEmailRequest struct {
	ServerURL string `json:"serverURL"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

// LoginResponse 登录响应
type LoginResponse struct {
	Success                  bool                `json:"success"`
	Error                    string              `json:"error,omitempty"`
	Needs2FA                 bool                `json:"needs2FA,omitempty"`
	TwoFactorProviders       []TwoFactorProvider `json:"twoFactorProviders,omitempty"`
	DefaultTwoFactorProvider int                 `json:"defaultTwoFactorProvider,omitempty"`
	ImportedKeys             int                 `json:"importedKeys,omitempty"`
	OrganizationSkipped      int                 `json:"organizationSkipped,omitempty"`
}

// TwoFactorProvider 二步验证方式信息
type TwoFactorProvider struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	SupportsCode bool   `json:"supportsCode"`
}

// KeyInfo SSH Key 信息（前端展示用）
type KeyInfo struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	PrivateKey  string `json:"privateKey"`
	Favorite    bool   `json:"favorite"`
}

// State 应用状态（前端同步用）
type State struct {
	LoggedIn     bool      `json:"loggedIn"`
	Locked       bool      `json:"locked"`
	Remember     bool      `json:"remember"`
	SocketPath   string    `json:"socketPath"`
	KeyCount     int       `json:"keyCount"`
	Keys         []KeyInfo `json:"keys"`
	ServerURL    string    `json:"serverURL,omitempty"`
	Email        string    `json:"email,omitempty"`
	Version      string    `json:"version"`
	Offline      bool      `json:"offline"`
	CacheSource  string    `json:"cacheSource,omitempty"`
	LastSyncedAt string    `json:"lastSyncedAt,omitempty"`
}

// GetSavedSession 获取保存的登录配置
func (a *App) GetSavedSession() (*LoginRequest, error) {
	cache, err := a.cacheMgr.Load()
	if err != nil {
		return nil, err
	}
	if cache == nil {
		return nil, nil
	}
	a.applyCacheSettings(cache)
	return &LoginRequest{
		ServerURL: cache.ServerURL,
		Email:     cache.Email,
	}, nil
}

// Login 登录 Vaultwarden
func (a *App) Login(req LoginRequest) (resp LoginResponse) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("Login panic: %v\nStack:\n%s", r, string(buf[:n]))
			resp = LoginResponse{Success: false, Error: fmt.Sprintf("登录异常: %v", r)}
		}
	}()

	if a.verbose {
		logger.SetLevel(logger.LevelDebug)
	} else {
		logger.SetLevel(logger.LevelNormal)
	}

	// 参数校验
	if req.ServerURL == "" || req.Email == "" || req.Password == "" {
		return LoginResponse{Success: false, Error: "服务器地址、邮箱和密码不能为空"}
	}

	client := vault.NewClient(req.ServerURL)

	// 恢复 2FA 记住令牌
	savedCache, err := a.cacheMgr.Load()
	if err != nil {
		return LoginResponse{Success: false, Error: err.Error()}
	}
	if cacheMatchesAccount(savedCache, req.ServerURL, req.Email) {
		a.applyCacheSettings(savedCache)
		client.SetTwoFactorRememberToken(savedCache.TwoFactorRememberToken)
	}

	if req.HasTwoFactorRequest || strings.TrimSpace(req.TwoFactorToken) != "" {
		err = client.LoginWithTwoFactor(req.Email, req.Password, vault.TwoFactorAuth{
			Provider: req.TwoFactorProvider,
			Token:    req.TwoFactorToken,
			Remember: req.RememberTwoFactor,
		})
	} else {
		err = client.Login(req.Email, req.Password)
	}
	if err != nil {
		if challenge, ok := errors.AsType[*vault.TwoFactorChallengeError](err); ok {
			return twoFactorLoginResponse(challenge)
		}
		cachedClient, cache, cacheErr := a.unlockCachedClient(req.ServerURL, req.Email, req.Password)
		if cacheErr == nil {
			a.vault = cachedClient
			a.offline = true
			a.cacheSource = cache.Source
			a.lastSyncedAt = cache.SyncedAt
			profileErr := a.completeLogin()
			resp = LoginResponse{Success: true}
			if profileErr != nil {
				resp.Error = "离线登录成功，但保存登录配置失败: " + profileErr.Error()
			}
			return resp
		}
		logger.Warn("在线登录失败且无法使用本地缓存: %v", cacheErr)
		return LoginResponse{
			Success: false,
			Error:   extractErrorMessage(err),
		}
	}

	a.vault = client
	a.offline = false
	a.cacheSource = vaultcache.SourceRemote
	profileErr := a.completeLogin()

	resp = LoginResponse{Success: true}
	if profileErr != nil {
		resp.Error = "登录成功，但保存登录配置失败: " + profileErr.Error()
	}
	return resp
}

// ImportEdgeCache 从固定快照目录只读导入 Bitwarden Edge 2026.7.0 缓存。
func (a *App) ImportEdgeCache(req LoginRequest) LoginResponse {
	if strings.TrimSpace(req.ServerURL) == "" || strings.TrimSpace(req.Email) == "" || req.Password == "" {
		return LoginResponse{Success: false, Error: "服务器地址、邮箱和主密码不能为空"}
	}
	result, err := a.edgeReader.Read(req.ServerURL, req.Email)
	if err != nil {
		return LoginResponse{Success: false, Error: err.Error()}
	}
	existing, err := a.cacheMgr.Load()
	if err != nil {
		return LoginResponse{Success: false, Error: err.Error()}
	}
	if existing != nil {
		if !strings.EqualFold(strings.TrimSpace(existing.Email), strings.TrimSpace(result.Cache.Email)) ||
			strings.TrimRight(strings.TrimSpace(existing.ServerURL), "/") != strings.TrimRight(strings.TrimSpace(result.Cache.ServerURL), "/") {
			return LoginResponse{Success: false, Error: "已有其他账号的 bw-lite 缓存，拒绝覆盖"}
		}
		if !result.Cache.SyncedAt.After(existing.SyncedAt) {
			return LoginResponse{Success: false, Error: "Edge 缓存不比现有 bw-lite 缓存新，已保留现有缓存"}
		}
	}

	client := vault.NewClient(result.Cache.ServerURL)
	if existing != nil {
		result.Cache.TwoFactorRememberToken = existing.TwoFactorRememberToken
		result.Cache.RememberAllow = existing.RememberAllow
	}
	a.applyCacheSettings(result.Cache)
	client.SetTwoFactorRememberToken(result.Cache.TwoFactorRememberToken)
	err = client.UnlockWithMaterial(result.Cache.Email, req.Password, vault.LoginMaterial{
		KDF: vault.KDFConfig{
			Type:        result.Cache.KDF.Type,
			Iterations:  result.Cache.KDF.Iterations,
			Memory:      result.Cache.KDF.Memory,
			Parallelism: result.Cache.KDF.Parallelism,
		},
		Salt:             result.Cache.MasterPasswordSalt,
		EncryptedUserKey: result.Cache.EncryptedUserKey,
	})
	if err != nil {
		logger.Warn("Edge 缓存解锁失败: %v", err)
		return LoginResponse{
			Success: false,
			Error:   "无法解锁 Edge 缓存。请确认输入的是该 Bitwarden/Vaultwarden 账号的登录主密码，而不是 Edge PIN、Windows Hello、验证码或系统密码；如果主密码确认无误，请完全退出 Edge 后重新复制最新缓存快照。",
		}
	}
	keys, err := client.DecryptSSHKeys(result.Cache.Ciphers)
	if err != nil {
		return LoginResponse{Success: false, Error: err.Error()}
	}
	testAgent := sshagent.NewBwAgent(client)
	if err := testAgent.ReplaceKeys(keys); err != nil {
		return LoginResponse{Success: false, Error: err.Error()}
	}
	if err := a.cacheMgr.Save(result.Cache); err != nil {
		return LoginResponse{Success: false, Error: err.Error()}
	}

	a.vault = client
	a.agent = nil
	a.offline = true
	a.cacheSource = vaultcache.SourceEdge
	a.lastSyncedAt = result.Cache.SyncedAt
	if err := a.completeLogin(); err != nil {
		return LoginResponse{Success: true, Error: "导入成功，但保存登录配置失败: " + err.Error(), ImportedKeys: len(keys), OrganizationSkipped: result.OrganizationSkipped}
	}
	return LoginResponse{Success: true, ImportedKeys: len(keys), OrganizationSkipped: result.OrganizationSkipped}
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
		Success:                  false,
		Needs2FA:                 true,
		Error:                    challenge.Error(),
		TwoFactorProviders:       providers,
		DefaultTwoFactorProvider: challenge.DefaultProvider(),
	}
}

// SendTwoFactorEmail 发送邮箱二步验证码
func (a *App) SendTwoFactorEmail(req SendTwoFactorEmailRequest) error {
	if req.ServerURL == "" || req.Email == "" || req.Password == "" {
		return fmt.Errorf("服务器地址、邮箱和密码不能为空")
	}
	client := vault.NewClient(req.ServerURL)
	return client.SendTwoFactorEmailLogin(req.Email, req.Password)
}

// LoadKeys 加载 SSH Key
func (a *App) LoadKeys() (state *State) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("LoadKeys panic: %v\nStack:\n%s", r, string(buf[:n]))
			state = &State{LoggedIn: true, Locked: true, Version: a.version}
		}
		if a.vault != nil {
			a.emitMenuUpdate(true)
		}
	}()

	if a.vault == nil {
		return &State{LoggedIn: false, Version: a.version}
	}

	if err := a.loadKeys(); err != nil {
		logger.Error("加载密钥失败: %v", err)
		a.locked = true
		return a.GetState()
	}

	a.locked = false
	a.emitTrayUpdate("lock-state", false)
	a.emitTrayUpdate("logged-in", true)
	return a.GetState()
}

// RefreshKeys 从远端重新同步密钥。离线会话需要通过 req 重新认证。
func (a *App) RefreshKeys(req LoginRequest) LoginResponse {
	if a.vault == nil {
		return LoginResponse{Success: false, Error: "尚未登录"}
	}

	if a.offline || !a.vault.IsLoggedIn() || strings.TrimSpace(req.Password) != "" {
		if strings.TrimSpace(req.Password) == "" {
			return LoginResponse{Success: false, Error: "需要输入主密码以恢复在线同步"}
		}
		req.ServerURL = a.vault.GetServerURL()
		req.Email = a.vault.GetEmail()
		client := vault.NewClient(req.ServerURL)
		cache, err := a.cacheMgr.Load()
		if err != nil {
			return LoginResponse{Success: false, Error: err.Error()}
		}
		if cacheMatchesAccount(cache, req.ServerURL, req.Email) {
			client.SetTwoFactorRememberToken(cache.TwoFactorRememberToken)
		}
		if req.HasTwoFactorRequest || strings.TrimSpace(req.TwoFactorToken) != "" {
			err = client.LoginWithTwoFactor(req.Email, req.Password, vault.TwoFactorAuth{
				Provider: req.TwoFactorProvider,
				Token:    req.TwoFactorToken,
				Remember: req.RememberTwoFactor,
			})
		} else {
			err = client.Login(req.Email, req.Password)
		}
		if err != nil {
			if challenge, ok := errors.AsType[*vault.TwoFactorChallengeError](err); ok {
				return twoFactorLoginResponse(challenge)
			}
			return LoginResponse{Success: false, Error: extractErrorMessage(err)}
		}
		a.vault = client
	}

	if err := a.syncRemoteKeys(); err != nil {
		if vault.IsOfflineEligible(err) {
			a.offline = true
		}
		return LoginResponse{Success: false, Error: extractErrorMessage(err)}
	}
	if err := a.completeLogin(); err != nil {
		return LoginResponse{Success: true, Error: "刷新成功，但保存登录配置失败: " + err.Error()}
	}
	a.emitTrayUpdate("lock-state", false)
	if a.app != nil {
		a.app.Event.Emit("state-changed", a.GetState())
	}
	return LoginResponse{Success: true}
}

// StartAgent 启动 SSH Agent
func (a *App) StartAgent() (state *State) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("StartAgent panic: %v\nStack:\n%s", r, string(buf[:n]))
			state = a.GetState()
		}
	}()

	if a.agent == nil {
		return a.GetState()
	}

	if a.socketPath == "" {
		a.socketPath = os.Getenv("BW_SSH_AUTH_SOCK")
	}
	if a.socketPath == "" {
		a.socketPath = sshagent.DefaultSocketPath()
	}

	// 创建可取消的 context
	a.agentCtx, a.agentCancel = context.WithCancel(context.Background())

	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.Error("SSH Agent goroutine panic: %v", r)
			}
		}()
		if err := sshagent.StartAgent(a.agentCtx, a.agent, a.socketPath); err != nil {
			logger.Error("启动 SSH Agent 失败: %v", err)
		}
	}()

	return a.GetState()
}

// LockVault 锁定密码库
func (a *App) LockVault() *State {
	if a.agent != nil {
		a.agent.Lock(nil)
		a.locked = true

		// 清除 vault 客户端中的敏感信息（token、symKey）
		if a.vault != nil {
			a.vault.ClearSensitiveData()
		}

		a.emitTrayUpdate("lock-state", true)
	}
	return a.GetState()
}

// UnlockVaultRequest 解锁请求（需要主密码）
type UnlockVaultRequest struct {
	Password string `json:"password"`
}

// UnlockVault 解锁密码库（需要主密码重新认证）
func (a *App) UnlockVault(req UnlockVaultRequest) (state *State) {
	defer func() {
		if r := recover(); r != nil {
			buf := make([]byte, 4096)
			n := runtime.Stack(buf, false)
			logger.Error("UnlockVault panic: %v\nStack:\n%s", r, string(buf[:n]))
			if a.app != nil {
				a.app.Event.Emit("unlock-error", fmt.Sprintf("解锁异常: %v", r))
			}
			state = a.GetState()
		}
	}()

	if a.vault == nil {
		return a.GetState()
	}

	// 使用保存的邮箱和服务器地址优先从本地缓存解锁。
	email := a.vault.GetEmail()
	serverURL := a.vault.GetServerURL()

	if email == "" || serverURL == "" {
		logger.Error("解锁失败：缺少邮箱或服务器地址")
		if a.app != nil {
			a.app.Event.Emit("unlock-error", "解锁失败：会话信息不完整，请重新登录")
		}
		return a.GetState()
	}

	if client, cache, err := a.unlockCachedClient(serverURL, email, req.Password); err == nil {
		a.vault = client
		if err := a.installCachedKeys(cache); err != nil {
			a.emitUnlockError(fmt.Sprintf("加载本地缓存失败: %v", err))
			return a.GetState()
		}
		a.locked = false
		a.emitTrayUpdate("lock-state", false)
		return a.GetState()
	}

	client := vault.NewClient(serverURL)
	client.SetEmail(email)

	// 恢复 2FA 记住令牌
	cache, cacheErr := a.cacheMgr.Load()
	if cacheErr != nil {
		a.emitUnlockError(cacheErr.Error())
		return a.GetState()
	}
	if cacheMatchesAccount(cache, serverURL, email) {
		client.SetTwoFactorRememberToken(cache.TwoFactorRememberToken)
	}

	err := client.Login(email, req.Password)
	if err != nil {
		// 登录失败，通知前端（只显示友好的错误消息）
		if a.app != nil {
			a.app.Event.Emit("unlock-error", extractErrorMessage(err))
		}
		return a.GetState()
	}

	// 登录成功，替换 vault 客户端
	a.vault = client

	if err := a.loadKeys(); err != nil {
		if a.app != nil {
			a.app.Event.Emit("unlock-error", fmt.Sprintf("加载密钥失败: %v", err))
		}
		return a.GetState()
	}

	a.locked = false
	a.emitTrayUpdate("lock-state", false)

	// 尝试保存会话配置，失败不影响解锁
	if err := a.completeLogin(); err != nil {
		logger.Warn("解锁成功，但保存登录配置失败: %v", err)
	}

	return a.GetState()
}

// SetRemember 设置记住授权
func (a *App) SetRemember(remember bool) (*State, error) {
	previous := a.remember
	a.remember = remember
	if a.agent != nil {
		a.agent.SetRememberAllow(remember)
	}
	// 同步更新菜单勾选状态
	if a.menu != nil {
		a.menu.setRemember(remember)
	}
	if err := a.persistCacheProfile(); err != nil {
		a.remember = previous
		if a.agent != nil {
			a.agent.SetRememberAllow(previous)
		}
		if a.menu != nil {
			a.menu.setRemember(previous)
		}
		return a.GetState(), err
	}
	return a.GetState(), nil
}

// SetVerbose 设置调试日志
func (a *App) SetVerbose(verbose bool) {
	a.verbose = verbose
}

// GetState 获取当前应用状态
func (a *App) GetState() *State {
	state := &State{
		LoggedIn:    a.vault != nil,
		Locked:      a.locked,
		Remember:    a.remember,
		SocketPath:  a.socketPath,
		Version:     a.version,
		Offline:     a.offline,
		CacheSource: a.cacheSource,
	}
	if !a.lastSyncedAt.IsZero() {
		state.LastSyncedAt = a.lastSyncedAt.Format(time.RFC3339)
	}

	if a.vault != nil {
		state.ServerURL = a.vault.GetServerURL()
		state.Email = a.vault.GetEmail()
	}

	if a.agent != nil {
		state.KeyCount = a.agent.KeyCount()
		keys := a.agent.KeyList()
		state.Keys = make([]KeyInfo, len(keys))
		for i, k := range keys {
			state.Keys[i] = KeyInfo{
				Name:        k.Name,
				Fingerprint: k.Fingerprint,
				PublicKey:   k.PublicKeyStr,
				PrivateKey:  string(k.PrivateKeyStr), // 转换 []byte 为 string 用于前端显示
				Favorite:    k.Favorite,
			}
		}
	}

	return state
}

// Logout 登出
func (a *App) Logout() *State {
	// 优雅关闭 SSH Agent
	if a.agentCancel != nil {
		logger.Info("正在停止 SSH Agent...")
		a.agentCancel()
		a.agentCancel = nil
		a.agentCtx = nil
	}

	if a.socketPath != "" {
		sshagent.CleanupSocket(a.socketPath)
	}
	a.vault = nil
	a.agent = nil
	a.locked = false
	a.socketPath = ""
	a.remember = false
	a.offline = false
	a.cacheSource = ""
	a.lastSyncedAt = time.Time{}
	if err := a.cacheMgr.Clear(); err != nil {
		logger.Warn("清除密码库缓存失败: %v", err)
	}
	a.emitTrayUpdate("logged-in", false)
	a.emitMenuUpdate(false)
	return a.GetState()
}

// ClearSession 清除保存的登录配置
func (a *App) ClearSession() error {
	return a.cacheMgr.Clear()
}

// GetVersion 获取版本号
func (a *App) GetVersion() string {
	return a.version
}

// GetPlatform 获取当前平台
func (a *App) GetPlatform() string {
	return runtime.GOOS
}

// QuitApp 退出应用
func (a *App) QuitApp() {
	if a.socketPath != "" {
		sshagent.CleanupSocket(a.socketPath)
	}

	// 设置 forceClose 标志，使 WindowClosing hook 不再拦截关闭
	a.forceClose = true

	if a.app != nil {
		a.app.Quit()
	}
}

// ShowWindow 显示窗口
func (a *App) ShowWindow() {
	window := a.EnsureWindow()
	if window != nil {
		window.Show()
	}
}

// ActivateWindow 恢复并置前主窗口，用于响应重复启动请求。
func (a *App) ActivateWindow() {
	a.SetLightweightMode(false)
	window := a.EnsureWindow()
	if window == nil {
		return
	}
	window.Show()
	window.UnMinimise()
	window.Focus()
}

// EnsureWindow 确保主窗口存在，不存在时重新创建
func (a *App) EnsureWindow() *application.WebviewWindow {
	if a.window != nil {
		return a.window
	}
	if a.app == nil {
		return nil
	}
	return createWindow(a.app, a)
}

// HideWindow 隐藏窗口
func (a *App) HideWindow() {
	if a.window != nil {
		a.window.Hide()
	}
}

// RespondSignRequest 前端回应签名请求
func (a *App) RespondSignRequest(approved bool) {
	a.signMu.Lock()
	defer a.signMu.Unlock()

	if a.signPending {
		a.signResult <- approved
		a.signPending = false
	}
}

// --- 签名确认回调 ---

// confirmSign 签名确认回调（从 agent 的 goroutine 调用）
func (a *App) confirmSign(req sshagent.SignRequest) bool {
	a.signMu.Lock()
	if a.signPending {
		a.signMu.Unlock()
		logger.Warn("签名请求被拒绝：已有待处理的签名请求")
		return false
	}
	a.signPending = true
	a.signRequest = &req
	a.signMu.Unlock()

	// 确保在函数退出时清理 signPending 状态
	defer func() {
		a.signMu.Lock()
		a.signPending = false
		a.signMu.Unlock()
	}()

	// 1. 将窗口弹出至前台
	recreated := a.window == nil
	a.SetLightweightMode(false)
	a.ShowWindow()
	if recreated {
		time.Sleep(300 * time.Millisecond)
	}

	// 2. 发送事件给前端显示确认对话框
	reqJSON, _ := json.Marshal(map[string]string{
		"keyName":     req.KeyName,
		"fingerprint": req.Fingerprint,
		"sigType":     req.SigType,
		"namespace":   req.Namespace,
	})
	a.app.Event.Emit("sign-request", string(reqJSON))

	// 3. 等待用户回应（带超时保护，防止 channel 永久阻塞）
	var result bool
	select {
	case result = <-a.signResult:
		logger.Info("用户已响应签名请求: %v", result)
	case <-time.After(120 * time.Second):
		logger.Warn("签名确认超时（120秒），自动拒绝: %s", req.KeyName)
		result = false
	}

	// 4. 通知前端关闭对话框
	a.app.Event.Emit("sign-request-done")

	return result
}

// --- 内部方法 ---

// emitTrayUpdate 通过事件通知前端和托盘更新状态
func (a *App) emitTrayUpdate(event string, data ...interface{}) {
	// 托盘状态更新通过自定义事件通知
	if a.app != nil {
		a.app.Event.Emit("tray-"+event, data...)
	}
}

// emitMenuUpdate 根据登录状态更新菜单项可见性
func (a *App) emitMenuUpdate(loggedIn bool) {
	if a.menu != nil {
		a.menu.setLoggedIn(loggedIn)
		if a.window != nil {
			if loggedIn {
				a.window.SetMenu(a.menu.appMenu)
				a.window.ShowMenuBar()
			} else {
				a.window.HideMenuBar()
			}
		}
	}
}

func (a *App) applyCacheSettings(cache *vaultcache.Cache) {
	if cache == nil {
		return
	}
	a.remember = cache.RememberAllow
	if a.agent != nil {
		a.agent.SetRememberAllow(a.remember)
	}
	if a.menu != nil {
		a.menu.setRemember(a.remember)
	}
}

func (a *App) persistCacheProfile() error {
	if a.vault == nil {
		return fmt.Errorf("尚未登录")
	}
	cache, err := a.cacheMgr.Load()
	if err != nil {
		return err
	}
	serverURL := a.vault.GetServerURL()
	email := a.vault.GetEmail()
	if !cacheMatchesAccount(cache, serverURL, email) {
		cache = &vaultcache.Cache{Version: vaultcache.CurrentVersion}
	}
	cache.ServerURL = serverURL
	cache.Email = email
	cache.TwoFactorRememberToken = a.vault.GetTwoFactorRememberToken()
	cache.RememberAllow = a.remember
	return a.cacheMgr.Save(cache)
}

// completeLogin 登录成功后将账号配置合并写入密码库缓存。
func (a *App) completeLogin() error {
	return a.persistCacheProfile()
}

func (a *App) unlockCachedClient(serverURL, email, password string) (*vault.Client, *vaultcache.Cache, error) {
	cache, err := a.cacheMgr.Load()
	if err != nil {
		return nil, nil, err
	}
	if cache == nil {
		return nil, nil, fmt.Errorf("没有可用的本地密码库缓存")
	}
	if !cache.HasVaultData() {
		return nil, nil, fmt.Errorf("本地缓存不包含可用的密码库数据")
	}
	if strings.TrimRight(strings.TrimSpace(cache.ServerURL), "/") != strings.TrimRight(strings.TrimSpace(serverURL), "/") ||
		!strings.EqualFold(strings.TrimSpace(cache.Email), strings.TrimSpace(email)) {
		return nil, nil, fmt.Errorf("本地缓存与当前服务器或邮箱不匹配")
	}
	client := vault.NewClient(cache.ServerURL)
	client.SetTwoFactorRememberToken(cache.TwoFactorRememberToken)
	err = client.UnlockWithMaterial(cache.Email, password, vault.LoginMaterial{
		KDF: vault.KDFConfig{
			Type:        cache.KDF.Type,
			Iterations:  cache.KDF.Iterations,
			Memory:      cache.KDF.Memory,
			Parallelism: cache.KDF.Parallelism,
		},
		Salt:             cache.MasterPasswordSalt,
		EncryptedUserKey: cache.EncryptedUserKey,
	})
	if err != nil {
		return nil, nil, err
	}
	return client, cache, nil
}

func (a *App) loadKeys() error {
	if a.offline {
		cache, err := a.cacheMgr.Load()
		if err != nil {
			return err
		}
		if cache == nil {
			return fmt.Errorf("没有可用的本地密码库缓存")
		}
		if !cache.HasVaultData() {
			return fmt.Errorf("本地缓存不包含可用的密码库数据")
		}
		return a.installCachedKeys(cache)
	}

	if err := a.syncRemoteKeys(); err != nil {
		if !vault.IsOfflineEligible(err) {
			return err
		}
		cache, cacheErr := a.cacheMgr.Load()
		if cacheErr != nil || cache == nil || !cache.HasVaultData() {
			return err
		}
		if !a.cacheMatchesCurrentAccount(cache) {
			return fmt.Errorf("远端同步失败，且本地缓存属于其他账号: %w", err)
		}
		logger.Warn("远端同步不可用，使用本地缓存: %v", err)
		return a.installCachedKeys(cache)
	}
	return nil
}

func (a *App) syncRemoteKeys() error {
	syncResp, err := a.vault.Sync()
	if err != nil {
		return err
	}
	ciphers := vault.PersonalSSHCiphers(syncResp.Ciphers)
	keys, err := a.vault.DecryptSSHKeys(ciphers)
	if err != nil {
		return err
	}
	tempAgent := a.newConfiguredAgent()
	if err := tempAgent.ReplaceKeys(keys); err != nil {
		return err
	}

	material := a.vault.GetLoginMaterial()
	syncedAt := time.Now().UTC()
	cache := &vaultcache.Cache{
		Version:                vaultcache.CurrentVersion,
		ServerURL:              a.vault.GetServerURL(),
		Email:                  a.vault.GetEmail(),
		TwoFactorRememberToken: a.vault.GetTwoFactorRememberToken(),
		RememberAllow:          a.remember,
		SyncedAt:               syncedAt,
		Source:                 vaultcache.SourceRemote,
		KDF: vaultcache.KDFConfig{
			Type:        material.KDF.Type,
			Iterations:  material.KDF.Iterations,
			Memory:      material.KDF.Memory,
			Parallelism: material.KDF.Parallelism,
		},
		MasterPasswordSalt: material.Salt,
		EncryptedUserKey:   material.EncryptedUserKey,
		Ciphers:            ciphers,
	}
	if err := a.cacheMgr.Save(cache); err != nil {
		return err
	}
	if a.agent == nil {
		a.agent = tempAgent
	} else if err := a.agent.ReplaceKeys(keys); err != nil {
		return err
	}
	a.offline = false
	a.cacheSource = vaultcache.SourceRemote
	a.lastSyncedAt = syncedAt
	a.locked = false
	return nil
}

func (a *App) installCachedKeys(cache *vaultcache.Cache) error {
	keys, err := a.vault.DecryptSSHKeys(cache.Ciphers)
	if err != nil {
		return err
	}
	tempAgent := a.newConfiguredAgent()
	if err := tempAgent.ReplaceKeys(keys); err != nil {
		return err
	}
	if a.agent == nil {
		a.agent = tempAgent
	} else if err := a.agent.ReplaceKeys(keys); err != nil {
		return err
	}
	a.offline = true
	a.cacheSource = cache.Source
	a.lastSyncedAt = cache.SyncedAt
	a.locked = false
	return nil
}

func (a *App) newConfiguredAgent() *sshagent.BwAgent {
	agent := sshagent.NewBwAgent(a.vault)
	agent.SetRememberAllow(a.remember)
	agent.SetConfirmFunc(a.confirmSign)
	return agent
}

func (a *App) emitUnlockError(message string) {
	if a.app != nil {
		a.app.Event.Emit("unlock-error", message)
	}
}

func (a *App) cacheMatchesCurrentAccount(cache *vaultcache.Cache) bool {
	if cache == nil || a.vault == nil {
		return false
	}
	return cacheMatchesAccount(cache, a.vault.GetServerURL(), a.vault.GetEmail())
}

func cacheMatchesAccount(cache *vaultcache.Cache, serverURL, email string) bool {
	if cache == nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(cache.Email), strings.TrimSpace(email)) &&
		strings.TrimRight(strings.TrimSpace(cache.ServerURL), "/") == strings.TrimRight(strings.TrimSpace(serverURL), "/")
}

// extractErrorMessage 从错误信息中提取用户友好的消息
// 处理 Vaultwarden 返回的 JSON 格式错误，只显示 message 字段
func extractErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()

	// 尝试从错误消息中提取 JSON 部分
	jsonStart := strings.Index(msg, "{")
	if jsonStart == -1 {
		return msg
	}

	jsonBody := msg[jsonStart:]

	// 尝试解析为 Vaultwarden 标准错误格式
	var errResp struct {
		Message          string              `json:"message"`
		ErrorDescription string              `json:"error_description"`
		Error            string              `json:"error"`
		ValidationErrors map[string][]string `json:"validationErrors"`
	}

	if jsonErr := json.Unmarshal([]byte(jsonBody), &errResp); jsonErr == nil {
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

	// JSON 解析失败，返回原始消息（去掉 HTTP 状态码前缀）
	// 格式类似 "认证失败 (HTTP 400): {...}"
	if jsonStart > 0 {
		prefix := strings.TrimSpace(msg[:jsonStart])
		// 去掉尾部冒号和空格
		prefix = strings.TrimRight(prefix, ": ")
		// 去掉 HTTP 状态码部分
		if idx := strings.Index(prefix, "(HTTP"); idx > 0 {
			prefix = strings.TrimSpace(prefix[:idx])
		}
		return prefix
	}

	return msg
}
