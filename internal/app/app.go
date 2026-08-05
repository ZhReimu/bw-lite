// Package app 实现 bw-lite 的应用层逻辑与 Gio 原生 UI。
//
// 本文件定义 App 主结构，持有 Gio 窗口、Material 主题、UI 状态以及
// 与 Vaultwarden、SSH Agent、会话管理相关的业务对象。界面状态变更后
// 通过窗口失效通知触发重绘，窗口生命周期由 Gio 事件循环统一管理。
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
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/widget/material"

	"bw-lite/internal/logger"
	"bw-lite/internal/session"
	"bw-lite/internal/sshagent"
	"bw-lite/internal/vault"
)

// App 应用主结构，整合 Gio 窗口、UI 状态与业务对象。
type App struct {
	// window 是 Gio 主窗口；在 Run() 中创建。
	window *app.Window
	// theme 是 Material 主题，用于渲染 widget。
	theme *material.Theme
	// ui 持有所有 UI 输入控件与页面状态，仅由 UI goroutine 访问。
	ui *UIState
	// menu 持有菜单按钮等控件引用。
	menu *MenuRefs

	// 业务对象
	vault   *vault.Client
	agent   *sshagent.BwAgent
	sessMgr *session.Manager

	// 运行时状态
	socketPath string
	locked     bool
	remember   bool
	verbose    bool
	version    string
	forceClose atomic.Bool // 标记真正退出（而非隐藏到托盘）

	// 签名确认相关（跨 goroutine 访问，由 signMu 保护）
	signMu      sync.Mutex
	signPending bool
	signResult  chan bool
	signRequest *sshagent.SignRequest

	// SSH Agent 生命周期管理
	agentCtx    context.Context
	agentCancel context.CancelFunc

	// 生命周期回调由系统托盘初始化时注入。
	quitOnce     sync.Once
	shutdownOnce sync.Once
	trayStop     func()
	exitProcess  func(int)

	sessionLoadMu  sync.RWMutex
	sessionLoadErr error
}

// NewApp 创建应用实例。
func NewApp(version string) *App {
	return &App{
		sessMgr:     session.NewManager(),
		version:     version,
		signResult:  make(chan bool, 1),
		exitProcess: os.Exit,
	}
}

// SetVerbose 设置调试日志级别。
func (a *App) SetVerbose(verbose bool) {
	a.verbose = verbose
}

// Startup 在窗口创建前调用，用于初始化资源。
func (a *App) Startup() {
	logger.Info("bw-lite 服务启动")
}

// Shutdown 在窗口销毁后调用，用于清理资源。
func (a *App) Shutdown() {
	a.shutdownOnce.Do(func() {
		if a.socketPath != "" {
			sshagent.CleanupSocket(a.socketPath)
		}
		if a.agentCancel != nil {
			a.agentCancel()
			a.agentCancel = nil
			a.agentCtx = nil
		}
		logger.Info("bw-lite 服务关闭")
	})
}

// --- 前端兼容数据类型（保留以维持 API 稳定） ---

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
}

// TwoFactorProvider 二步验证方式信息
type TwoFactorProvider struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	SupportsCode bool   `json:"supportsCode"`
}

// KeyInfo SSH Key 信息（展示用）
type KeyInfo struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	PrivateKey  string `json:"privateKey"`
	Favorite    bool   `json:"favorite"`
}

// State 应用状态（同步用）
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

// GetSavedSession 获取保存的登录配置
func (a *App) GetSavedSession() *LoginRequest {
	saved, _ := a.LoadSavedSession()
	return saved
}

// LoadSavedSession 读取保存的登录配置，并将读取错误交给界面反馈。
func (a *App) LoadSavedSession() (*LoginRequest, error) {
	saved, err := a.sessMgr.Load()
	a.sessionLoadMu.Lock()
	a.sessionLoadErr = err
	a.sessionLoadMu.Unlock()
	if err != nil {
		return nil, err
	}
	if saved == nil {
		return nil, nil
	}
	return &LoginRequest{
		ServerURL: saved.ServerURL,
		Email:     saved.Email,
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
	saved, _ := a.sessMgr.Load()
	if saved != nil && saved.TwoFactorRememberToken != "" {
		client.SetTwoFactorRememberToken(saved.TwoFactorRememberToken)
	}

	var err error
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
		return LoginResponse{
			Success: false,
			Error:   extractErrorMessage(err),
		}
	}

	a.vault = client
	sessionErr := a.completeLogin()
	a.emitMenuUpdate(true)

	resp = LoginResponse{Success: true}
	if sessionErr != nil {
		resp.Error = "登录成功，但保存登录配置失败: " + sessionErr.Error()
	}
	return resp
}

// twoFactorLoginResponse 构造二步验证登录响应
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
	}()

	if a.vault == nil {
		return &State{LoggedIn: false, Version: a.version}
	}

	a.agent = sshagent.NewBwAgent(a.vault)
	a.agent.SetRememberAllow(a.remember)

	// 设置签名确认回调（弹出窗口询问用户）
	a.agent.SetConfirmFunc(a.confirmSign)

	if err := a.agent.LoadKeys(); err != nil {
		logger.Error("加载密钥失败: %v", err)
		return &State{
			LoggedIn: true,
			Locked:   true,
			Version:  a.version,
		}
	}

	a.locked = false
	a.emitTrayUpdate("lock-state", false)
	a.emitTrayUpdate("logged-in", true)
	return a.GetState()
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
			a.setUnlockError(fmt.Sprintf("解锁异常: %v", r))
			state = a.GetState()
		}
	}()

	if a.vault == nil {
		return a.GetState()
	}

	// 使用保存的邮箱和服务器地址重新登录
	email := a.vault.GetEmail()
	serverURL := a.vault.GetServerURL()

	if email == "" || serverURL == "" {
		logger.Error("解锁失败：缺少邮箱或服务器地址")
		a.setUnlockError("解锁失败：会话信息不完整，请重新登录")
		return a.GetState()
	}

	client := vault.NewClient(serverURL)
	client.SetEmail(email)

	// 恢复 2FA 记住令牌
	saved, _ := a.sessMgr.Load()
	if saved != nil && saved.TwoFactorRememberToken != "" {
		client.SetTwoFactorRememberToken(saved.TwoFactorRememberToken)
	}

	err := client.Login(email, req.Password)
	if err != nil {
		// 登录失败，通知 UI（只显示友好的错误消息）
		a.setUnlockError(extractErrorMessage(err))
		return a.GetState()
	}

	// 登录成功，替换 vault 客户端
	a.vault = client

	// 重新创建 agent 并加载密钥
	a.agent = sshagent.NewBwAgent(a.vault)
	a.agent.SetRememberAllow(a.remember)
	a.agent.SetConfirmFunc(a.confirmSign)

	if err := a.agent.LoadKeys(); err != nil {
		a.setUnlockError(fmt.Sprintf("加载密钥失败: %v", err))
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
func (a *App) SetRemember(remember bool) *State {
	a.remember = remember
	if a.agent != nil {
		a.agent.SetRememberAllow(remember)
	}
	// 同步更新菜单勾选状态
	if a.menu != nil {
		a.menu.setRemember(remember)
	}
	return a.GetState()
}

// GetState 获取当前应用状态
func (a *App) GetState() *State {
	state := &State{
		LoggedIn:   a.vault != nil,
		Locked:     a.locked,
		Remember:   a.remember,
		SocketPath: a.socketPath,
		Version:    a.version,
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
				PrivateKey:  string(k.PrivateKeyStr),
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
	a.emitTrayUpdate("logged-in", false)
	a.emitMenuUpdate(false)
	return a.GetState()
}

// ClearSession 清除保存的登录配置
func (a *App) ClearSession() error {
	if err := a.sessMgr.Clear(); err != nil {
		return err
	}
	a.sessionLoadMu.Lock()
	a.sessionLoadErr = nil
	a.sessionLoadMu.Unlock()
	return nil
}

func (a *App) hasSessionLoadError() bool {
	a.sessionLoadMu.RLock()
	defer a.sessionLoadMu.RUnlock()
	return a.sessionLoadErr != nil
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
	a.quitOnce.Do(func() {
		// 设置 forceClose 标志，使 Windows 关闭钩子不再将窗口隐藏到托盘。
		a.forceClose.Store(true)
		a.Shutdown()
		if a.window != nil {
			a.window.Perform(system.ActionClose)
		}
		if a.trayStop != nil {
			a.trayStop()
			return
		}
		a.exitProcess(0)
	})
}

// ShowWindow 显示窗口并将其置于前台
func (a *App) ShowWindow() {
	if a.window == nil {
		return
	}
	if a.showPlatformWindow() {
		return
	}
	a.window.Perform(system.ActionRaise)
}

// HideWindow 隐藏窗口；平台不支持真正隐藏时降级为最小化。
func (a *App) HideWindow() {
	if a.window != nil && !a.hidePlatformWindow() {
		a.window.Perform(system.ActionMinimize)
	}
}

// RespondSignRequest UI 回应签名请求
func (a *App) RespondSignRequest(approved bool) {
	a.signMu.Lock()
	defer a.signMu.Unlock()

	if a.signPending {
		a.signResult <- approved
		a.signPending = false
	}
}

// --- 签名确认回调 ---

// confirmSign 签名确认回调（从 SSH Agent 的 goroutine 调用）。
// 设置 signRequest 后触发 UI 重绘，等待用户在 UI 上点击同意/拒绝。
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
		a.signRequest = nil
		a.signMu.Unlock()
	}()

	// 将窗口弹出至前台并触发重绘以显示确认对话框
	a.ShowWindow()
	a.invalidate()

	// 等待用户回应（带超时保护，防止 channel 永久阻塞）
	var result bool
	select {
	case result = <-a.signResult:
		logger.Info("用户已响应签名请求: %v", result)
	case <-time.After(120 * time.Second):
		logger.Warn("签名确认超时（120秒），自动拒绝: %s", req.KeyName)
		result = false
	}

	// 触发重绘以关闭对话框
	a.invalidate()
	return result
}

// --- 内部方法 ---

// invalidate 触发窗口重绘。对并发调用安全。
func (a *App) invalidate() {
	if a.window != nil {
		a.window.Invalidate()
	}
}

// setUnlockError 设置解锁错误信息并触发重绘
func (a *App) setUnlockError(msg string) {
	if a.ui != nil {
		a.ui.unlockError = msg
	}
	a.invalidate()
}

// setPage 切换 UI 页面并触发重绘
func (a *App) setPage(p Page) {
	if a.ui != nil {
		a.ui.page = p
	}
	a.invalidate()
}

// emitTrayUpdate 同步系统托盘中的登录和锁定状态。
func (a *App) emitTrayUpdate(event string, data ...interface{}) {
	if a.menu != nil && len(data) > 0 {
		if value, ok := data[0].(bool); ok {
			switch event {
			case "lock-state":
				a.menu.setLocked(value)
			case "logged-in":
				a.menu.setLoggedIn(value)
				if value {
					a.menu.setLocked(a.locked)
				}
			}
		}
	}
	a.invalidate()
}

// emitMenuUpdate 根据登录状态更新菜单项可见性
func (a *App) emitMenuUpdate(loggedIn bool) {
	if a.menu != nil {
		a.menu.setLoggedIn(loggedIn)
	}
	a.invalidate()
}

// completeLogin 登录成功后的处理，返回会话保存错误（不中断登录）
func (a *App) completeLogin() error {
	a.sessionLoadMu.RLock()
	loadErr := a.sessionLoadErr
	a.sessionLoadMu.RUnlock()
	if loadErr != nil {
		return fmt.Errorf("原会话配置无法解析，请先清除保存的登录配置")
	}
	sess := &session.Session{
		ServerURL:              a.vault.GetServerURL(),
		Email:                  a.vault.GetEmail(),
		TwoFactorRememberToken: a.vault.GetTwoFactorRememberToken(),
	}
	if err := a.sessMgr.Save(sess); err != nil {
		logger.Warn("保存登录配置失败: %v", err)
		return err
	}
	return nil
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
