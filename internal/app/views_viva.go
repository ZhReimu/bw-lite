package app

import (
	"fmt"

	native "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func (m *vivaUI) paint(f ui.C) {
	theme, bounds := f.Theme(), f.Bounds()
	ui.Column(f).Fill().Children(func() {
		m.menuBar(f)
		if !m.state.LoggedIn {
			ui.Scroll(f.Part("page-scroll")).Fill().Children(func() {
				ui.Column(f).FillWidth().MinHeight(bounds.Height - 32).Pad(24).Justify(ui.Center).Items(ui.Center).Children(func() {
					ui.Column(f).Width(360).MaxWidth(bounds.Width - 48).Gap(20).Children(func() {
						ui.Column(f).FillWidth().Gap(8).Items(ui.Center).MarginSides(0, 0, 12, 0).Children(func() {
							ui.Stack(f).Size(48, 48).MarginSides(0, 0, 8, 0).Children(func() {
								ui.Icon(f, shieldIcon).Size(48, 48).Color(gfx.RGB(211, 227, 253))
								ui.Icon(f, logoKeyIcon).Size(48, 48).Color(theme.Primary)
							})
							ui.Text(f, "bw-lite").FontSize(28)
							ui.Text(f, "轻量级 Bitwarden SSH Agent").Muted()
						})
						m.banner(f)
						m.authView(f)
					})
				})
			})
		} else {
			ui.Column(f).Fill().Pad(16).Gap(12).Children(func() {
				m.statusView(f)
				m.banner(f)
				ui.Scroll(f.Part("page-scroll")).Grow(1).Children(func() {
					ui.Column(f).FillWidth().Gap(12).Children(func() {
						if m.state.Locked {
							m.lockedView(f)
						} else {
							m.keysView(f)
						}
					})
				})
				if !m.state.Locked {
					ui.Row(f).Gap(8).Items(ui.Center).Children(func() {
						if vivaButton(f, vivaID("lock"), "锁定").Ghost().Small().Disabled(m.busy).Clicked() {
							m.lock()
						}
						remember := m.state.Remember
						if ui.Checkbox(f, &m.state.Remember, "").Label("记住授权").Disabled(m.busy).Clicked() {
							m.state.Remember = remember
							m.setRemember()
						}
						ui.Text(f, "记住授权").Small().Muted().Grow(1)
						if vivaButton(f, vivaID("logout"), "登出").Ghost().Small().Disabled(m.busy).Clicked() {
							m.logoutConfirm = true
						}
					})
				}
			})
		}
	})
	if m.refresh && m.signRequest == nil {
		m.refreshDialog(f)
	}
	if m.signRequest != nil {
		m.signDialog(f)
	}
	if m.logoutConfirm && m.signRequest == nil {
		m.logoutDialog(f)
	}
	if m.about && m.signRequest == nil {
		dialog := ui.Dialog(f, ui.DialogSpec{
			Title: "关于 bw-lite", Description: "bw-lite " + m.service.version + "\n轻量级 Bitwarden SSH Agent", Width: 360,
			Scope: vivaID("about-dialog"), DismissID: vivaID("dismiss-about"), CloseID: vivaID("close-about-icon"),
		})
		dialog.Footer(func() {
			if vivaButton(f, vivaID("close-about"), "关闭").Clicked() {
				m.about = false
			}
		})
		if dialog.Dismissed() {
			m.about = false
		}
	}
}

func (m *vivaUI) menuBar(f ui.C) {
	ui.Row(f).FillWidth().Height(32).PadX(4).Gap(4).Background(f.Theme().Muted).Children(func() {
		for index, title := range []string{"文件", "帮助"} {
			trigger := vivaButton(f, vivaMenus.At(index), title).Ghost().Small()
			if trigger.Clicked() {
				if m.menuOpen == index {
					m.menuOpen = -1
				} else {
					m.menuOpen = index
				}
			}
			if m.menuOpen != index {
				continue
			}
			items := []native.MenuItem{{Title: "关于 bw-lite", OnSelect: func() { m.about = true }}}
			if index == 0 {
				items = append(m.fileMenu(), native.MenuItem{Title: "退出", OnSelect: m.application.Quit})
			}
			height := 8 + 28*len(items)
			if index == 0 && len(items) > 1 {
				height += 9
			}
			ui.Overlay(f, ui.OverlaySpec{Band: ui.LayerPaneChrome}).BelowBox(trigger, 2, ui.Start).Size(164, float32(height)).Pad(4).Radius(6).Background(gfx.RGB(255, 255, 255)).Border(1, f.Theme().Border).Shadow(gfx.ShadowMD).Children(func() {
				for i, item := range items {
					if i > 0 && item.Title == "退出" {
						ui.Slot(f).FillWidth().Height(1).MarginY(4).Background(f.Theme().Border)
					}
					row := ui.Row(f).FillWidth().Height(28).PadX(6).Gap(6).Items(ui.Center).Radius(3).HitWith(vivaMenus.At(10+index*20+i), item.Title, gfx.HitOptions{Role: gfx.RoleMenuItem}).Hover(ui.Look{}.Background(f.Theme().Muted)).Disabled(item.Disabled)
					row.Children(func() {
						check := ""
						if item.Checked {
							check = "✓"
						}
						ui.Text(f, check).Width(12).FontSize(13)
						label := ui.Text(f, item.Title).FontSize(13)
						if item.Disabled {
							label.Muted()
						}
					})
					if row.Clicked() {
						m.menuOpen = -1
						item.OnSelect()
					}
				}
			})
		}
	})
}

func (m *vivaUI) banner(f ui.C) {
	if m.busy {
		ui.Progress(f, 0).Indeterminate()
	}
	if m.message != "" {
		ui.Column(f).FillWidth().Pad(12).Radius(12).Background(gfx.RGB(249, 222, 220)).Children(func() {
			ui.Wrap(f, m.message).Color(gfx.RGB(65, 14, 11))
		})
	}
}

func (m *vivaUI) statusView(f ui.C) {
	theme := f.Theme()
	status, color := "运行中", theme.Success
	if m.state.Offline {
		status, color = "离线缓存", gfx.RGB(160, 104, 0)
	}
	if m.state.Locked {
		status, color = "已锁定", gfx.RGB(160, 104, 0)
	}
	ui.Row(f).FillWidth().Pad(14).Gap(10).Radius(12).Background(theme.Muted).Items(ui.Center).Children(func() {
		ui.Icon(f, lockIcon).Size(20, 20).Color(color)
		ui.Text(f, status).Small().Color(color).Grow(1)
		if iconButton(f, vivaID("refresh"), refreshIcon, "刷新远端密钥").Disabled(m.busy).Clicked() {
			m.requestRefresh()
		}
		ui.Text(f, fmt.Sprintf("%d 个密钥", m.state.KeyCount)).Small().Muted()
	})
	if m.state.Offline && m.state.LastSyncedAt != "" {
		ui.Wrap(f, "上次同步："+m.state.LastSyncedAt).Small().Muted()
	}
}

func (m *vivaUI) authView(f ui.C) {
	submitted := false
	if m.challenge == nil || m.refresh {
		if !m.refresh {
			m.field(f, &m.server, "server", "服务器地址")
			m.field(f, &m.email, "email", "邮箱")
		}
		submitted = m.field(f, &m.password, "password", "主密码")
	}
	if m.challenge != nil {
		ui.Text(f, "二步验证").FontSize(15).Weight(gfx.WeightMedium)
		ui.Wrap(f, "输入 Vaultwarden 要求的验证码以完成登录。").Small().Muted()
		providers := m.challenge.TwoFactorProviders
		choices := make([]int, len(providers))
		for i := range choices {
			choices[i] = i
		}
		if ui.Select(f, &m.provider, choices, func(i int) string { return providers[i].Name }, ui.WithID(vivaID("two-factor-provider"))).Disabled(m.busy).Changed() {
			m.token.SetText("")
		}
		if m.provider >= 0 && m.provider < len(providers) {
			provider := providers[m.provider]
			if provider.SupportsCode {
				submitted = m.field(f, &m.token, "token", "验证码") || submitted
				if provider.ID == 1 && vivaButton(f, vivaID("send-email"), "发送邮箱验证码").Outline().Disabled(m.busy).Clicked() {
					m.sendEmail()
				}
			} else {
				ui.Wrap(f, "该方式需要外部交互，请选择支持验证码的验证方式。")
			}
		}
		ui.Row(f).Gap(8).Items(ui.Center).Children(func() {
			ui.Checkbox(f, &m.remember2FA, "").Label("记住此设备")
			ui.Text(f, "记住此设备").Small()
		})
	}
	label := "登录"
	if m.refresh {
		label = "同步密钥"
	} else if m.challenge != nil {
		label = "验证并登录"
	}
	clicked := vivaButton(f, vivaID("login"), label).FillWidth().Height(44).Radius(22).FontSize(15).Disabled(m.busy).Clicked()
	if (clicked || submitted) && !m.busy {
		m.login(false)
	}
	if !m.refresh && m.challenge == nil {
		if vivaButton(f, vivaID("import-edge"), "使用主密码从 Edge 缓存导入").Outline().FillWidth().Height(40).Radius(20).Disabled(m.busy).Clicked() {
			m.login(true)
		}
		if m.savedSession && vivaButton(f, vivaID("clear-session"), "清除已保存的登录配置").Ghost().FillWidth().Disabled(m.busy).Clicked() {
			m.logoutConfirm = true
		}
	}
	if m.refresh || m.challenge != nil {
		if vivaButton(f, vivaID("cancel-auth"), "取消").Ghost().Disabled(m.busy).Clicked() {
			m.resetAuth()
			m.message = ""
		}
	}
}

func (m *vivaUI) lockedView(f ui.C) {
	ui.Column(f).FillWidth().Pad(24).Gap(12).Items(ui.Center).Children(func() {
		ui.Icon(f, lockIcon).Size(56, 56).Color(gfx.RGB(232, 160, 0)).MarginY(12)
		ui.Text(f, "密码库已锁定").FontSize(20)
		ui.Wrap(f, "输入主密码以解锁密码库并重新加载私钥。").TextCenter().Muted()
		ui.Column(f).FillWidth().Gap(20).MarginY(12).Children(func() {
			submitted := m.field(f, &m.password, "password", "主密码")
			if (vivaButton(f, vivaID("unlock"), "解锁密码库").FillWidth().Height(44).Radius(22).Disabled(m.busy).Clicked() || submitted) && !m.busy {
				m.unlock()
			}
		})
		if vivaButton(f, vivaID("logout"), "登出").Outline().Radius(20).Disabled(m.busy).Clicked() {
			m.logoutConfirm = true
		}
	})
}

func (m *vivaUI) keysView(f ui.C) {
	theme := f.Theme()
	if m.state.SocketPath != "" {
		ui.Column(f).FillWidth().Pad(14).Gap(6).Radius(12).Background(theme.Muted).Children(func() {
			ui.Row(f).Items(ui.Center).Children(func() {
				ui.Text(f, "Socket 路径").Small().Muted().Grow(1)
				if iconButton(f, vivaID("copy-socket"), copyIcon, "复制 export 命令").Clicked() {
					m.copy("export SSH_AUTH_SOCK=" + m.state.SocketPath)
				}
			})
			ui.Wrap(f, m.state.SocketPath).Mono().Small().Color(theme.Primary)
		})
	}
	ui.Text(f, "SSH Key 列表").Small().Muted().MarginSides(8, 0, 0, 0)
	if len(m.state.Keys) == 0 {
		ui.Text(f, "没有加载到 SSH Key").Muted().MarginY(24)
	}
	for i, key := range m.state.Keys {
		var trigger ui.Box
		ui.Row(f).FillWidth().Pad(10).Gap(12).Radius(8).Border(1, theme.Border).Background(theme.Muted).Items(ui.Center).Children(func() {
			ui.Stack(f).Size(40, 40).Radius(6).Background(gfx.RGB(248, 249, 250)).Border(1, theme.Border).Children(func() {
				ui.Icon(f, keyIcon).Size(20, 20).Self(ui.Center).Color(theme.Primary)
			})
			ui.Column(f).Grow(1).Gap(3).Hit(vivaKeyRows.At(i), key.Name).Children(func() {
				name := key.Name
				if key.Favorite {
					name += " ★"
				}
				ui.Text(f, name).Weight(gfx.WeightMedium).Ellipsis()
				ui.Text(f, key.Fingerprint).Small().Muted().Ellipsis()
			})
			trigger = iconButton(f, vivaKeyMenus.At(i), moreIcon, "更多操作").Disabled(m.busy)
			if trigger.Clicked() || f.Canvas().Clicked(vivaKeyRows.At(i)) {
				if m.keyMenu == i {
					m.keyMenu = -1
				} else {
					m.keyMenu = i
				}
			}
		})
		if m.keyMenu == i {
			ui.Overlay(f, ui.OverlaySpec{Band: ui.LayerPaneChrome}).BelowBox(trigger, 4, ui.End).Size(176, 8+3*theme.Metrics.ControlHeight).Pad(4).Radius(8).Background(gfx.RGB(255, 255, 255)).Border(1, theme.Border).Shadow(gfx.ShadowMD).Children(func() {
				for j, action := range []struct{ label, value string }{{"复制公钥", key.PublicKey}, {"复制指纹", key.Fingerprint}, {"复制私钥", key.PrivateKey}} {
					if vivaButton(f, vivaKeys.At(i*3+j), action.label).Ghost().FillWidth().Clicked() {
						m.copy(action.value)
						m.keyMenu = -1
					}
				}
			})
		}
	}
}

func (m *vivaUI) refreshDialog(f ui.C) {
	dialog := ui.Dialog(f, ui.DialogSpec{Title: "恢复在线同步", Width: 360, Scope: vivaID("refresh-dialog"), DismissID: vivaID("dismiss-refresh"), NoClose: true})
	dialog.Body(func() { ui.Column(f).Gap(16).Children(func() { m.authView(f) }) })
	if dialog.Dismissed() && !m.busy {
		m.resetAuth()
	}
}

func (m *vivaUI) signDialog(f ui.C) {
	request := m.signRequest
	dialog := ui.Dialog(f, ui.DialogSpec{
		Title: "签名请求", Width: 360,
		Scope: vivaID("sign-dialog"), DismissID: vivaID("dismiss-sign"), InitialFocusID: vivaID("deny-sign"), NoClose: true,
	})
	dialog.Body(func() {
		ui.Column(f).Gap(10).Children(func() {
			ui.Text(f, "密钥名称").Small().Muted()
			ui.Wrap(f, request["keyName"])
			ui.Text(f, "指纹").Small().Muted()
			ui.Wrap(f, request["fingerprint"]).Mono().Small()
			if request["namespace"] != "" {
				ui.Text(f, "用途").Small().Muted()
				ui.Wrap(f, request["namespace"])
			}
			ui.Text(f, "类型").Small().Muted()
			ui.Wrap(f, request["sigType"])
		})
	})
	dialog.Footer(func() {
		if vivaButton(f, vivaID("deny-sign"), "拒绝").Outline().Clicked() {
			m.respondSign(false)
		}
		if vivaButton(f, vivaID("approve-sign"), "允许").Clicked() {
			m.respondSign(true)
		}
	})
	if dialog.Dismissed() {
		m.respondSign(false)
	}
}

func (m *vivaUI) respondSign(approved bool) {
	m.service.RespondSignRequest(approved)
	m.signRequest = nil
}

func (m *vivaUI) logoutDialog(f ui.C) {
	dialog := ui.Dialog(f, ui.DialogSpec{
		Title: "登出密码库？", Description: "将停止 SSH Agent 并清除本地缓存。", Width: 390,
		Scope: vivaID("logout-dialog"), DismissID: vivaID("dismiss-logout"), InitialFocusID: vivaID("cancel-logout"), NoClose: true,
	})
	dialog.Footer(func() {
		if vivaButton(f, vivaID("cancel-logout"), "取消").Outline().Clicked() {
			m.logoutConfirm = false
		}
		if vivaButton(f, vivaID("confirm-logout"), "登出").Destructive().Disabled(m.busy).Clicked() {
			m.run(func() func() {
				state := m.service.Logout()
				return func() {
					m.state = state
					m.logoutConfirm = false
					m.savedSession = false
					m.server.SetText("")
					m.email.SetText("")
					m.resetAuth()
				}
			})
		}
	})
	if dialog.Dismissed() {
		m.logoutConfirm = false
	}
}
