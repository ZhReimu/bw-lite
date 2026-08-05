package ui

import (
	"bw-lite/internal/sshagent"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// ConfirmSign 将 Agent goroutine 的确认请求切换到 Fyne 主线程，并等待用户选择。
// 对话框使用居中卡片样式，对应 master 分支 Vue 端的 .dialog-card。
func (c *Controller) ConfirmSign(req sshagent.SignRequest) bool {
	result := make(chan bool, 1)
	fyne.Do(func() {
		c.showMainWindow()
		items := []fyne.CanvasObject{
			infoRow(theme.StorageIcon(), "密钥", req.KeyName),
			infoRow(theme.ConfirmIcon(), "指纹", req.Fingerprint),
			infoRow(theme.DocumentIcon(), "签名类型", req.SigType),
		}
		if req.Namespace != "" {
			items = append(items, infoRow(theme.InfoIcon(), "Namespace", req.Namespace))
		}
		items = append(items, divider(), widget.NewLabelWithStyle(
			"请核对以上信息后选择允许或拒绝",
			fyne.TextAlignCenter,
			fyne.TextStyle{Bold: true},
		))
		content := pageCard("SSH 签名确认", "此操作将使用你的私钥完成签名", container.NewVBox(items...))
		dialog.ShowCustomConfirm(
			"SSH 签名请求",
			"允许",
			"拒绝",
			content,
			func(approved bool) { result <- approved },
			c.window,
		)
	})
	return <-result
}
