package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	"bw-lite/internal/logger"
	"bw-lite/internal/session"
	"bw-lite/internal/sshagent"
	"bw-lite/internal/vault"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// App Wails v3 服务结构
type App struct {
	app     *application.App
	window  *application.WebviewWindow
	vault   *vault.Client
	agent   *sshagent.BwAgent
	sessMgr *session.Manager

	socketPath string
	locked     bool
	remember   bool
	verbose    bool
	version    string

	// 签名确认相关
	signMu      sync.Mutex
	signPending bool
	signResult  chan bool
	signRequest *sshagent.SignRequest
}

// NewApp 创建应用实例
func NewApp(version string) *App {
	return &App{
		sessMgr:    session.NewManager(),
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
	ServerURL string `json:"serverURL"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

// LoginResponse 登录响应
type LoginResponse struct {
	Success  bool   `json:"success"`
	Error    string `json:"error,omitempty"`
	Needs2FA bool   `json:"needs2FA,omitempty"`
}

// KeyInfo SSH Key 信息（前端展示用）
type KeyInfo struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	PublicKey   string `json:"publicKey"`
	PrivateKey  string `json:"privateKey"`
	Favorite    bool   `json:"favorite"`
}

// AppState 应用状态（前端同步用）
type AppState struct {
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
	saved, err := a.sessMgr.Load()
	if err != nil || saved == nil {
		return nil
	}
	return &LoginRequest{
		ServerURL: saved.ServerURL,
		Email:     saved.Email,
	}
}

// Login 登录 Vaultwarden
func (a *App) Login(req LoginRequest) LoginResponse {
	if a.verbose {
		logger.SetLevel(logger.LevelDebug)
	} else {
		logger.SetLevel(logger.LevelNormal)
	}

	client := vault.NewClient(req.ServerURL)

	// 恢复 2FA 记住令牌
	saved, _ := a.sessMgr.Load()
	if saved != nil && saved.TwoFactorRememberToken != "" {
		client.SetTwoFactorRememberToken(saved.TwoFactorRememberToken)
	}

	err := client.Login(req.Email, req.Password)
	if err != nil {
		if is2FAError(err) {
			a.vault = client
			return LoginResponse{
				Success:  false,
				Needs2FA: true,
				Error:    extract2FAMessage(err),
			}
		}
		return LoginResponse{
			Success: false,
			Error:   err.Error(),
		}
	}

	a.vault = client
	a.completeLogin()
	return LoginResponse{Success: true}
}

// LoadKeys 加载 SSH Key
func (a *App) LoadKeys() *AppState {
	if a.vault == nil {
		return &AppState{LoggedIn: false, Version: a.version}
	}

	a.agent = sshagent.NewBwAgent(a.vault)
	a.agent.SetRememberAllow(a.remember)

	// 设置签名确认回调（弹出窗口询问用户）
	a.agent.SetConfirmFunc(a.confirmSign)

	if err := a.agent.LoadKeys(); err != nil {
		return &AppState{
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
func (a *App) StartAgent() *AppState {
	if a.agent == nil {
		return a.GetState()
	}

	if a.socketPath == "" {
		a.socketPath = os.Getenv("BW_SSH_AUTH_SOCK")
	}
	if a.socketPath == "" {
		a.socketPath = sshagent.DefaultSocketPath()
	}

	go func() {
		if err := sshagent.StartAgent(a.agent, a.socketPath); err != nil {
			logger.Info("启动 SSH Agent 失败: %v", err)
		}
	}()

	return a.GetState()
}

// LockVault 锁定密码库
func (a *App) LockVault() *AppState {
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
func (a *App) UnlockVault(req UnlockVaultRequest) *AppState {
	if a.vault == nil {
		return a.GetState()
	}

	// 使用保存的邮箱和服务器地址重新登录
	email := a.vault.GetEmail()
	serverURL := a.vault.GetServerURL()

	client := vault.NewClient(serverURL)
	client.SetEmail(email)

	// 恢复 2FA 记住令牌
	saved, _ := a.sessMgr.Load()
	if saved != nil && saved.TwoFactorRememberToken != "" {
		client.SetTwoFactorRememberToken(saved.TwoFactorRememberToken)
	}

	err := client.Login(email, req.Password)
	if err != nil {
		// 登录失败，通知前端
		a.app.Event.Emit("unlock-error", err.Error())
		return a.GetState()
	}

	// 登录成功，替换 vault 客户端
	a.vault = client

	// 重新创建 agent 并加载密钥
	a.agent = sshagent.NewBwAgent(a.vault)
	a.agent.SetRememberAllow(a.remember)
	a.agent.SetConfirmFunc(a.confirmSign)

	if err := a.agent.LoadKeys(); err != nil {
		a.app.Event.Emit("unlock-error", fmt.Sprintf("加载密钥失败: %v", err))
		return a.GetState()
	}

	a.locked = false
	a.emitTrayUpdate("lock-state", false)
	a.completeLogin()

	return a.GetState()
}

// SetRemember 设置记住授权
func (a *App) SetRemember(remember bool) *AppState {
	a.remember = remember
	if a.agent != nil {
		a.agent.SetRememberAllow(remember)
	}
	return a.GetState()
}

// SetVerbose 设置调试日志
func (a *App) SetVerbose(verbose bool) {
	a.verbose = verbose
}

// GetState 获取当前应用状态
func (a *App) GetState() *AppState {
	state := &AppState{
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
				PrivateKey:  k.PrivateKeyStr,
				Favorite:    k.Favorite,
			}
		}
	}

	return state
}

// Logout 登出
func (a *App) Logout() *AppState {
	if a.socketPath != "" {
		sshagent.CleanupSocket(a.socketPath)
	}
	a.vault = nil
	a.agent = nil
	a.locked = false
	a.socketPath = ""
	a.remember = false
	a.emitTrayUpdate("logged-in", false)
	return a.GetState()
}

// ClearSession 清除保存的登录配置
func (a *App) ClearSession() error {
	return a.sessMgr.Clear()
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
	a.app.Quit()
}

// ShowWindow 显示窗口
func (a *App) ShowWindow() {
	if a.window != nil {
		a.window.Show()
	}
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
		return false
	}
	a.signPending = true
	a.signRequest = &req
	a.signMu.Unlock()

	// 1. 将窗口弹出至前台
	a.window.Show()

	// 2. 发送事件给前端显示确认对话框
	reqJSON, _ := json.Marshal(map[string]string{
		"keyName":     req.KeyName,
		"fingerprint": req.Fingerprint,
		"sigType":     req.SigType,
		"namespace":   req.Namespace,
	})
	a.app.Event.Emit("sign-request", string(reqJSON))

	// 3. 等待用户回应
	result := <-a.signResult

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

// completeLogin 登录成功后的处理
func (a *App) completeLogin() {
	sess := &session.Session{
		ServerURL:              a.vault.GetServerURL(),
		Email:                  a.vault.GetEmail(),
		TwoFactorRememberToken: a.vault.GetTwoFactorRememberToken(),
	}
	if err := a.sessMgr.Save(sess); err != nil {
		logger.Debug("保存登录配置失败: %v", err)
	}
}

// is2FAError 检查是否需要二步验证
func is2FAError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Two factor required") || strings.Contains(msg, "TwoFactorProviders")
}

// extract2FAMessage 提取二步验证提示消息
func extract2FAMessage(err error) string {
	msg := err.Error()
	if found := strings.Contains(msg, "{"); found {
		return "需要二步验证"
	}
	return msg
}
