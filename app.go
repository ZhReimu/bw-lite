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
	"bw-lite/internal/systray"
	"bw-lite/internal/vault"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
)

// App Wails 应用结构
type App struct {
	ctx        context.Context
	vault      *vault.Client
	agent      *sshagent.BwAgent
	sessMgr    *session.Manager
	tray       *systray.TrayManager
	trayStart  func()
	trayEnd    func()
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

// startup Wails 启动回调
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	// 初始化托盘（托盘仅保留：显示窗口、锁定/解锁、退出）
	a.tray = systray.NewTrayManager()
	a.tray.SetCallbacks(
		a.trayLock,
		a.trayUnlock,
		a.trayShow,
		a.trayQuit,
	)
	a.trayStart, a.trayEnd = a.tray.Init()
	a.trayStart()
}

// shutdown Wails 关闭回调
func (a *App) shutdown(ctx context.Context) {
	if a.trayEnd != nil {
		a.trayEnd()
	}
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
	a.tray.SetLoggedIn(true)
	a.tray.UpdateLockState(false)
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

		a.tray.UpdateLockState(true)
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
		wailsRuntime.EventsEmit(a.ctx, "unlock-error", err.Error())
		return a.GetState()
	}

	// 登录成功，替换 vault 客户端
	a.vault = client

	// 重新创建 agent 并加载密钥
	a.agent = sshagent.NewBwAgent(a.vault)
	a.agent.SetRememberAllow(a.remember)
	a.agent.SetConfirmFunc(a.confirmSign)

	if err := a.agent.LoadKeys(); err != nil {
		wailsRuntime.EventsEmit(a.ctx, "unlock-error", fmt.Sprintf("加载密钥失败: %v", err))
		return a.GetState()
	}

	a.locked = false
	a.tray.UpdateLockState(false)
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
	a.tray.SetLoggedIn(false)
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
	if a.trayEnd != nil {
		a.trayEnd()
	}
	if a.ctx != nil {
		wailsRuntime.Quit(a.ctx)
	}
}

// ShowWindow 显示窗口
func (a *App) ShowWindow() {
	if a.ctx != nil {
		wailsRuntime.WindowShow(a.ctx)
	}
}

// HideWindow 隐藏窗口
func (a *App) HideWindow() {
	if a.ctx != nil {
		wailsRuntime.WindowHide(a.ctx)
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
	wailsRuntime.WindowShow(a.ctx)

	// 2. 发送事件给前端显示确认对话框
	reqJSON, _ := json.Marshal(map[string]string{
		"keyName":     req.KeyName,
		"fingerprint": req.Fingerprint,
		"sigType":     req.SigType,
		"namespace":   req.Namespace,
	})
	wailsRuntime.EventsEmit(a.ctx, "sign-request", string(reqJSON))

	// 3. 等待用户回应
	result := <-a.signResult

	// 4. 通知前端关闭对话框
	wailsRuntime.EventsEmit(a.ctx, "sign-request-done")

	return result
}

// --- 托盘回调 ---

func (a *App) trayLock() {
	state := a.LockVault()
	wailsRuntime.EventsEmit(a.ctx, "state-changed", state)
}

func (a *App) trayUnlock() {
	// 解锁需要主密码，弹出窗口让用户输入
	wailsRuntime.WindowShow(a.ctx)
	wailsRuntime.EventsEmit(a.ctx, "request-unlock")
}

func (a *App) trayShow() {
	wailsRuntime.WindowShow(a.ctx)
}

func (a *App) trayLogout() {
	state := a.Logout()
	wailsRuntime.EventsEmit(a.ctx, "state-changed", state)
}

func (a *App) trayRefresh() {
	state := a.GetState()
	wailsRuntime.EventsEmit(a.ctx, "state-changed", state)
}

func (a *App) trayQuit() {
	a.QuitApp()
}

func (a *App) trayRemember(val bool) {
	a.remember = val
	if a.agent != nil {
		a.agent.SetRememberAllow(val)
	}
	state := a.GetState()
	wailsRuntime.EventsEmit(a.ctx, "state-changed", state)
}

// --- 内部方法 ---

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

// buildAppMenu 构建应用菜单
func buildAppMenu(app *App) *menu.Menu {
	appMenu := menu.NewMenu()

	fileMenu := appMenu.AddSubmenu("文件")
	fileMenu.AddText("锁定密码库", keys.CmdOrCtrl("l"), func(_ *menu.CallbackData) {
		app.trayLock()
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("记住授权", nil, func(_ *menu.CallbackData) {
		newVal := !app.remember
		app.SetRemember(newVal)
		wailsRuntime.EventsEmit(app.ctx, "state-changed", app.GetState())
	})
	fileMenu.AddText("刷新密钥列表", keys.CmdOrCtrl("r"), func(_ *menu.CallbackData) {
		app.trayRefresh()
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("登出", nil, func(_ *menu.CallbackData) {
		app.trayLogout()
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("退出", keys.CmdOrCtrl("q"), func(_ *menu.CallbackData) {
		app.QuitApp()
	})

	if runtime.GOOS == "darwin" {
		appMenu.Append(menu.EditMenu())
	}

	helpMenu := appMenu.AddSubmenu("帮助")
	helpMenu.AddText("关于", nil, func(_ *menu.CallbackData) {
		wailsRuntime.MessageDialog(app.ctx, wailsRuntime.MessageDialogOptions{
			Type:    wailsRuntime.InfoDialog,
			Title:   "关于 bw-lite",
			Message: fmt.Sprintf("bw-lite %s\n轻量级 Bitwarden SSH Agent", app.version),
		})
	})

	return appMenu
}
