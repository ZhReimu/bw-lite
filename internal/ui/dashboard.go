package ui

import (
	"fmt"
	"image/color"
	"runtime"

	appcore "bw-lite/internal/app"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// DashboardView 展示当前 Agent 状态和密钥列表。
// 视觉设计参考 Apple iOS 设置应用：
//   - 顶部状态卡片：左侧绿色徽章 + 状态文字，右侧密钥数
//   - 设置卡片：记住授权开关 + Socket 路径
//   - 密钥列表：分组白底卡片，每行展示密钥名 + 指纹 + 操作按钮
type DashboardView struct {
	controller *Controller
	state      *appcore.State
}

func NewDashboardView(controller *Controller, state *appcore.State) *DashboardView {
	return &DashboardView{controller: controller, state: state}
}

func (v *DashboardView) Build() fyne.CanvasObject {
	if v.state == nil {
		return pageBackground(container.NewCenter(widget.NewLabel("正在读取应用状态...")))
	}
	if v.state.Locked {
		return pageBackground(v.buildLocked())
	}
	return pageBackground(v.buildUnlocked())
}

func (v *DashboardView) buildLocked() fyne.CanvasObject {
	description := widget.NewLabelWithStyle(
		"输入主密码以重新认证并加载私钥。SSH Agent 在解锁前会拒绝签名。",
		fyne.TextAlignCenter,
		fyne.TextStyle{},
	)
	description.Wrapping = fyne.TextWrapWord

	password := widget.NewPasswordEntry()
	password.SetPlaceHolder("主密码")
	unlock := widget.NewButtonWithIcon("解锁密码库", theme.LoginIcon(), func() {
		if password.Text == "" {
			dialog.ShowError(fmt.Errorf("请输入主密码"), v.controller.window)
			return
		}
		v.controller.unlockVault(password.Text)
	})
	unlock.Importance = widget.HighImportance

	account := v.state.Email
	if account == "" {
		account = "当前账户"
	}

	formCard := card(container.NewPadded(container.NewVBox(
		description,
		fixedWidth(password, 320),
	)))

	content := container.NewVBox(
		container.NewPadded(formCard),
		container.NewPadded(unlock),
	)

	logout := widget.NewButton("注销", v.controller.logout)
	logout.Importance = widget.LowImportance
	content.Add(logout)

	header := brandHeader("密码库已锁定", "私钥已从内存中安全清除", 64)
	body := container.NewVBox(
		container.NewPadded(header),
		cardWithTitle("解锁 bw-lite", account, container.NewPadded(content)),
	)
	return container.NewPadded(container.NewVScroll(container.NewCenter(body)))
}

func (v *DashboardView) buildUnlocked() fyne.CanvasObject {
	// 顶部状态卡片：左侧绿色徽章 + 运行中文字，右侧密钥数
	badge := statusBadge("运行中",
		successContainerColor(), color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})

	statusText := canvas.NewText("SSH Agent 已就绪", foregroundColor)
	statusText.TextSize = 15
	statusText.TextStyle = fyne.TextStyle{Bold: true}

	accountLabel := canvas.NewText(v.state.Email, foregroundVariant)
	accountLabel.TextSize = 12

	statusLeft := container.NewVBox(
		container.NewPadded(statusText),
		accountLabel,
	)

	statusHeader := container.NewBorder(
		nil, nil,
		badge,
		nil,
		statusLeft,
	)

	keyCountLabel := canvas.NewText(fmt.Sprintf("%d 个密钥", v.state.KeyCount), foregroundVariant)
	keyCountLabel.TextSize = 13
	keyCountLabel.Alignment = fyne.TextAlignTrailing

	statusCard := card(container.NewPadded(container.NewBorder(
		nil, nil,
		statusHeader,
		keyCountLabel,
	)))

	// 设置卡片：记住授权 + Socket
	remember := widget.NewCheck("记住已允许的密钥授权", func(checked bool) {
		if checked != v.state.Remember {
			v.controller.setRemember(checked)
		}
	})
	remember.SetChecked(v.state.Remember)

	var socketContent fyne.CanvasObject = infoRow(theme.WarningIcon(), "Agent socket", "尚未启动")
	if v.state.SocketPath != "" {
		copySocket := widget.NewButtonWithIcon("复制环境变量", theme.ContentCopyIcon(), func() {
			command := fmt.Sprintf("export SSH_AUTH_SOCK=%q", v.state.SocketPath)
			if runtime.GOOS == "windows" {
				command = fmt.Sprintf("$env:SSH_AUTH_SOCK=%q", v.state.SocketPath)
			}
			v.controller.copyToClipboard(command, "SSH_AUTH_SOCK 命令")
		})
		copySocket.Importance = widget.LowImportance
		socketContent = container.NewBorder(
			nil, nil,
			infoRow(theme.ComputerIcon(), "Agent socket", v.state.SocketPath),
			copySocket,
		)
	}

	// 设置卡片内部：remember 顶部，分隔线，socket 底部
	settingsBody := container.NewVBox(
		remember,
		container.NewPadded(divider()),
		socketContent,
	)
	settingsCard := card(container.NewPadded(settingsBody))

	// 密钥列表
	keys := v.buildKeyList()

	// 小节标题
	sectionTitle := sectionHeader("SSH Key")

	top := container.NewVBox(
		container.NewPadded(statusCard),
		container.NewPadded(settingsCard),
		container.NewPadded(sectionTitle),
	)

	footer := widget.NewLabelWithStyle("版本 "+v.state.Version, fyne.TextAlignTrailing, fyne.TextStyle{})
	footer.Importance = widget.LowImportance

	return container.NewPadded(container.NewBorder(top, footer, nil, nil, keys))
}

func (v *DashboardView) buildKeyList() fyne.CanvasObject {
	if len(v.state.Keys) == 0 {
		empty := widget.NewLabelWithStyle(
			"没有加载到 SSH Key",
			fyne.TextAlignCenter,
			fyne.TextStyle{},
		)
		empty.Importance = widget.LowImportance
		return container.NewCenter(empty)
	}

	// iOS 风格分组列表：所有密钥放在一张白底卡片里，行之间用分隔线分开
	rows := make([]fyne.CanvasObject, 0, len(v.state.Keys)*2-1)
	for i, key := range v.state.Keys {
		name := key.Name
		if key.Favorite {
			name = "★ " + name
		}
		copyPublic := widget.NewButtonWithIcon("复制公钥", theme.ContentCopyIcon(), func() {
			v.controller.copyToClipboard(key.PublicKey, "公钥")
		})
		copyPublic.Importance = widget.LowImportance
		more := widget.NewButtonWithIcon("更多", theme.MoreHorizontalIcon(), func() {
			v.showKeyActions(key)
		})
		more.Importance = widget.LowImportance

		accessory := container.NewHBox(copyPublic, more)
		row := listRow(theme.StorageIcon(), name, key.Fingerprint, accessory)
		rows = append(rows, row)
		// 行间分隔线（最后一行不加分隔线）
		if i < len(v.state.Keys)-1 {
			rows = append(rows, container.NewPadded(divider()))
		}
	}

	listCard := card(container.NewPadded(container.NewVBox(rows...)))
	return container.NewVScroll(container.NewPadded(listCard))
}

func (v *DashboardView) showKeyActions(key appcore.KeyInfo) {
	var keyDialog dialog.Dialog
	copyAndClose := func(value, label string) {
		v.controller.copyToClipboard(value, label)
		if keyDialog != nil {
			keyDialog.Hide()
		}
	}
	content := container.NewVBox(
		widget.NewLabel("密钥："+key.Name),
		widget.NewLabel("指纹："+key.Fingerprint),
		widget.NewSeparator(),
		widget.NewButtonWithIcon("复制公钥", theme.ContentCopyIcon(), func() {
			copyAndClose(key.PublicKey, "公钥")
		}),
		widget.NewButtonWithIcon("复制指纹", theme.ContentCopyIcon(), func() {
			copyAndClose(key.Fingerprint, "指纹")
		}),
		widget.NewButtonWithIcon("复制私钥", theme.ContentCopyIcon(), func() {
			copyAndClose(key.PrivateKey, "私钥")
		}),
	)
	keyDialog = dialog.NewCustom("密钥操作", "关闭", content, v.controller.window)
	keyDialog.Show()
}

// successContainerColor 用于状态徽章背景，等价于 systemGreen 的 12% 透明叠加。
func successContainerColor() color.Color {
	return color.NRGBA{R: 0x34, G: 0xc7, B: 0x59, A: 0x1f}
}
