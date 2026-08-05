package ui

import (
	"fmt"
	"strings"

	appcore "bw-lite/internal/app"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// LoginView 管理登录和二步验证流程中的临时表单状态。
type LoginView struct {
	controller *Controller

	serverURL string
	email     string
	password  string
	hasSaved  bool
	status    string

	pending          *appcore.LoginRequest
	challenge        *appcore.LoginResponse
	selectedProvider int
	twoFactorToken   string
	rememberDevice   bool
	sendingEmail     bool
}

func NewLoginView(controller *Controller, saved *appcore.LoginRequest) *LoginView {
	view := &LoginView{
		controller:     controller,
		serverURL:      "https://vault.bitwarden.com",
		rememberDevice: true,
	}
	if saved != nil {
		view.serverURL = saved.ServerURL
		view.email = saved.Email
		view.hasSaved = saved.ServerURL != "" && saved.Email != ""
	}
	return view
}

func (v *LoginView) Build() fyne.CanvasObject {
	if v.challenge != nil {
		return pageBackground(v.buildTwoFactor())
	}
	return pageBackground(v.buildCredentials())
}

func (v *LoginView) buildCredentials() fyne.CanvasObject {
	serverEntry := widget.NewEntry()
	serverEntry.SetPlaceHolder("https://vault.bitwarden.com")
	serverEntry.SetText(v.serverURL)
	emailEntry := widget.NewEntry()
	emailEntry.SetPlaceHolder("your@email.com")
	emailEntry.SetText(v.email)
	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetPlaceHolder("主密码")
	passwordEntry.SetText(v.password)

	if v.hasSaved {
		serverEntry.Disable()
		emailEntry.Disable()
	}

	loginButton := widget.NewButtonWithIcon("登录", theme.LoginIcon(), func() {
		v.serverURL = strings.TrimSpace(serverEntry.Text)
		v.email = strings.TrimSpace(emailEntry.Text)
		v.password = passwordEntry.Text
		v.submitCredentials()
	})
	loginButton.Importance = widget.HighImportance

	// iOS 风格分组表单：白底卡片包裹三个输入字段
	form := widget.NewForm(
		widget.NewFormItem("服务器", fixedWidth(serverEntry, 320)),
		widget.NewFormItem("邮箱", fixedWidth(emailEntry, 320)),
		widget.NewFormItem("主密码", fixedWidth(passwordEntry, 320)),
	)

	formCard := card(container.NewPadded(form))

	content := container.NewVBox(
		formCard,
		container.NewPadded(loginButton),
	)
	if v.status != "" {
		content.Add(errorBanner(v.status))
	}
	if v.hasSaved {
		otherAccount := widget.NewButton("使用其他账户", func() {
			if err := v.controller.backend.ClearSession(); err != nil {
				dialog.ShowError(fmt.Errorf("清除登录配置失败: %w", err), v.controller.window)
				return
			}
			v.serverURL = "https://vault.bitwarden.com"
			v.email = ""
			v.password = ""
			v.hasSaved = false
			v.status = ""
			v.controller.showLogin(v)
		})
		otherAccount.Importance = widget.LowImportance
		content.Add(otherAccount)
	}

	// 底部弱化提示
	content.Add(hintLabel("密码不会保存到磁盘，每次启动需重新输入"))

	header := brandHeader("bw-lite", "轻量级 Bitwarden SSH Agent", 64)
	body := container.NewVBox(
		container.NewPadded(header),
		container.NewPadded(content),
	)
	return container.NewPadded(container.NewVScroll(container.NewCenter(body)))
}

func (v *LoginView) submitCredentials() {
	if v.serverURL == "" || v.email == "" || v.password == "" {
		v.status = "请填写服务器地址、邮箱和主密码"
		v.controller.showLogin(v)
		return
	}

	req := appcore.LoginRequest{
		ServerURL: v.serverURL,
		Email:     v.email,
		Password:  v.password,
	}
	v.status = "正在登录..."
	v.controller.showLogin(v)
	go func() {
		response := v.controller.backend.Login(req)
		fyne.Do(func() {
			v.handleLoginResponse(req, response)
		})
	}()
}

func (v *LoginView) handleLoginResponse(req appcore.LoginRequest, response appcore.LoginResponse) {
	switch {
	case response.Success:
		v.status = "登录成功，正在加载密钥..."
		v.controller.finishLogin(response.Error)
	case response.Needs2FA:
		v.pending = &req
		v.challenge = &response
		v.selectedProvider = response.DefaultTwoFactorProvider
		if v.providerByID(v.selectedProvider) == nil && len(response.TwoFactorProviders) > 0 {
			v.selectedProvider = response.TwoFactorProviders[0].ID
		}
		v.status = "请选择验证方式并输入验证码"
		v.controller.showLogin(v)
		if v.selectedProvider == 1 {
			v.sendEmailCode()
		}
	default:
		v.status = response.Error
		if v.status == "" {
			v.status = "登录失败"
		}
		v.controller.showLogin(v)
	}
}

func (v *LoginView) buildTwoFactor() fyne.CanvasObject {
	providerOptions := make([]string, 0, len(v.challenge.TwoFactorProviders))
	providerIDs := make(map[string]int, len(v.challenge.TwoFactorProviders))
	selectedLabel := ""
	for _, provider := range v.challenge.TwoFactorProviders {
		label := fmt.Sprintf("%s (%d)", provider.Name, provider.ID)
		providerOptions = append(providerOptions, label)
		providerIDs[label] = provider.ID
		if provider.ID == v.selectedProvider {
			selectedLabel = label
		}
	}

	providerSelect := widget.NewSelect(providerOptions, func(label string) {
		providerID, ok := providerIDs[label]
		if !ok || providerID == v.selectedProvider {
			return
		}
		v.selectedProvider = providerID
		v.twoFactorToken = ""
		v.status = ""
		v.controller.showLogin(v)
		if providerID == 1 {
			v.sendEmailCode()
		}
	})
	if selectedLabel != "" {
		providerSelect.SetSelected(selectedLabel)
	}

	tokenEntry := widget.NewEntry()
	tokenEntry.SetPlaceHolder("验证码")
	tokenEntry.SetText(v.twoFactorToken)
	provider := v.providerByID(v.selectedProvider)
	if provider == nil || !provider.SupportsCode {
		tokenEntry.Disable()
	}

	rememberCheck := widget.NewCheck("记住此设备，下次登录复用 2FA 令牌", func(checked bool) {
		v.rememberDevice = checked
	})
	rememberCheck.SetChecked(v.rememberDevice)

	verifyButton := widget.NewButton("完成登录", func() {
		v.twoFactorToken = strings.TrimSpace(tokenEntry.Text)
		v.submitTwoFactor()
	})
	verifyButton.Importance = widget.HighImportance
	if provider == nil || !provider.SupportsCode {
		verifyButton.Disable()
	}

	form := widget.NewForm(
		widget.NewFormItem("验证方式", fixedWidth(providerSelect, 320)),
		widget.NewFormItem("验证码", fixedWidth(tokenEntry, 320)),
	)

	formCard := card(container.NewPadded(form))

	// 账户信息卡片
	accountInfo := card(container.NewPadded(container.NewVBox(
		infoRow(theme.StorageIcon(), "服务器", v.serverURL),
		divider(),
		infoRow(theme.AccountIcon(), "账户", v.email),
	)))

	content := container.NewVBox(
		container.NewPadded(accountInfo),
		formCard,
	)
	if v.selectedProvider == 1 {
		emailButton := widget.NewButton("发送邮箱验证码", v.sendEmailCode)
		if v.sendingEmail {
			emailButton.Disable()
			emailButton.SetText("发送中...")
		}
		emailButton.Importance = widget.LowImportance
		content.Add(container.NewPadded(emailButton))
	}
	content.Add(rememberCheck)
	content.Add(container.NewPadded(verifyButton))
	if v.status != "" {
		content.Add(errorBanner(v.status))
	}

	back := widget.NewButton("返回登录", func() {
		v.challenge = nil
		v.pending = nil
		v.twoFactorToken = ""
		v.status = ""
		v.controller.showLogin(v)
	})
	back.Importance = widget.LowImportance
	content.Add(back)

	header := brandHeader("验证你的身份", "完成二步验证后即可启动 SSH Agent", 64)
	body := container.NewVBox(
		container.NewPadded(header),
		container.NewPadded(content),
	)
	return container.NewPadded(container.NewVScroll(container.NewCenter(body)))
}

func (v *LoginView) submitTwoFactor() {
	provider := v.providerByID(v.selectedProvider)
	if v.pending == nil || provider == nil || !provider.SupportsCode || v.twoFactorToken == "" {
		v.status = "请输入有效的二步验证码"
		v.controller.showLogin(v)
		return
	}

	req := *v.pending
	req.HasTwoFactorRequest = true
	req.TwoFactorProvider = v.selectedProvider
	req.TwoFactorToken = v.twoFactorToken
	req.RememberTwoFactor = v.rememberDevice
	v.status = "正在验证..."
	v.controller.showLogin(v)
	go func() {
		response := v.controller.backend.Login(req)
		fyne.Do(func() {
			v.handleLoginResponse(req, response)
		})
	}()
}

func (v *LoginView) sendEmailCode() {
	if v.pending == nil || v.sendingEmail {
		return
	}
	v.sendingEmail = true
	v.status = "正在发送邮箱验证码..."
	v.controller.showLogin(v)
	req := appcore.SendTwoFactorEmailRequest{
		ServerURL: v.pending.ServerURL,
		Email:     v.pending.Email,
		Password:  v.pending.Password,
	}
	go func() {
		err := v.controller.backend.SendTwoFactorEmail(req)
		fyne.Do(func() {
			v.sendingEmail = false
			if err != nil {
				v.status = "发送邮箱验证码失败: " + err.Error()
			} else {
				v.status = "验证码已发送到邮箱"
			}
			v.controller.showLogin(v)
		})
	}()
}

func (v *LoginView) providerByID(id int) *appcore.TwoFactorProvider {
	if v.challenge == nil {
		return nil
	}
	for i := range v.challenge.TwoFactorProviders {
		if v.challenge.TwoFactorProviders[i].ID == id {
			return &v.challenge.TwoFactorProviders[i]
		}
	}
	return nil
}
