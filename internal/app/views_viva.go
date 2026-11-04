package app

import (
	"fmt"
	native "github.com/vivaui/viva/app"

	"github.com/vivaui/viva/flex"
	"github.com/vivaui/viva/ui"
)

func (m *vivaUI) paint(canvas *ui.Canvas, size ui.Size) {
	theme := desktopTheme()
	bounds := ui.Rect{Width: size.Width, Height: size.Height}
	canvas.Fill(bounds, ui.RGB(255, 255, 255))
	m.view.Draw(canvas, theme, bounds, func(f *flex.Frame) {
		f.Column().Fill().Children(func() {
			m.menuBar(f)
			if !m.state.LoggedIn {
				f.ScrollArea(vivaID("page-scroll")).Fill().Children(func() {
					f.Column().FillWidth().MinHeight(size.Height - 32).Pad(24).Justify(flex.Center).Items(flex.Center).Children(func() {
						f.Column().Width(360).MaxWidth(size.Width - 48).Gap(20).Children(func() {
							f.Column().FillWidth().Gap(8).Items(flex.Center).MarginSides(0, 0, 12, 0).Children(func() {
								f.Stack().Size(48, 48).MarginSides(0, 0, 8, 0).Children(func() {
									f.Icon(shieldIcon).Size(48, 48).Color(ui.RGB(211, 227, 253))
									f.Icon(logoKeyIcon).Size(48, 48).Color(theme.Primary)
								})
								f.Text("bw-lite").FontSize(28)
								f.Text("轻量级 Bitwarden SSH Agent").Muted()
							})
							m.banner(f)
							m.authView(f)
						})
					})
				})
			} else {
				f.Column().Fill().Pad(16).Gap(12).Children(func() {
					m.statusView(f)
					m.banner(f)
					f.ScrollArea(vivaID("page-scroll")).Grow(1).Children(func() {
						f.Column().FillWidth().Gap(12).Children(func() {
							if m.state.Locked {
								m.lockedView(f)
							} else {
								m.keysView(f)
							}
						})
					})
					if !m.state.Locked {
						f.Row().Gap(8).Items(flex.Center).Children(func() {
							if f.Button(vivaID("lock"), "锁定").Ghost().Small().Disabled(m.busy).Clicked() {
								m.lock()
							}
							if f.Checkbox(vivaID("remember"), m.state.Remember).Label("记住授权").Disabled(m.busy).Clicked() {
								m.setRemember()
							}
							f.Text("记住授权").Small().Muted().Grow(1)
							if f.Button(vivaID("logout"), "登出").Ghost().Small().Disabled(m.busy).Clicked() {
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
			dialog := f.Dialog(flex.DialogSpec{Title: "关于 bw-lite", Description: "bw-lite " + m.service.version + "\n轻量级 Bitwarden SSH Agent", Width: 360, Scope: vivaID("about-dialog"), DismissID: vivaID("dismiss-about")})
			dialog.Footer(func() {
				if f.Button(vivaID("close-about"), "关闭").Clicked() {
					m.about = false
				}
			})
			if dialog.Dismissed() {
				m.about = false
			}
		}
	})
}

func (m *vivaUI) menuBar(f *flex.Frame) {
	f.Row().FillWidth().Height(32).PadX(4).Gap(4).Background(f.Theme().Muted).Children(func() {
		for index, title := range []string{"文件", "帮助"} {
			trigger := f.Button(vivaMenus.At(index), title).Ghost().Small()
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
			f.Popup().BelowBox(trigger, 2, flex.Start).Width(164).Pad(4).Radius(6).Background(ui.RGB(255, 255, 255)).Border(1, f.Theme().Border).Shadow(ui.ShadowMD).Children(func() {
				for i, item := range items {
					if i > 0 && item.Title == "退出" {
						f.Slot().FillWidth().Height(1).MarginY(4).Background(f.Theme().Border)
					}
					row := f.Row().FillWidth().Height(28).PadX(6).Gap(6).Items(flex.Center).Radius(3).HitWith(vivaMenus.At(10+index*20+i), item.Title, ui.HitOptions{Role: ui.RoleMenuItem}).HoverBackground(f.Theme().Muted).Disabled(item.Disabled)
					row.Children(func() {
						check := ""
						if item.Checked {
							check = "✓"
						}
						f.Text(check).Width(12).FontSize(13)
						label := f.Text(item.Title).FontSize(13)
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

func (m *vivaUI) banner(f *flex.Frame) {
	if m.busy {
		f.Progress(0).Indeterminate()
	}
	if m.message != "" {
		f.Column().FillWidth().Pad(12).Radius(12).Background(ui.RGB(249, 222, 220)).Children(func() {
			f.Wrap(m.message).Color(ui.RGB(65, 14, 11))
		})
	}
}

func (m *vivaUI) statusView(f *flex.Frame) {
	theme := f.Theme()
	status, color := "运行中", theme.Success
	if m.state.Offline {
		status, color = "离线缓存", ui.RGB(160, 104, 0)
	}
	if m.state.Locked {
		status, color = "已锁定", ui.RGB(160, 104, 0)
	}
	f.Row().FillWidth().Pad(14).Gap(10).Radius(12).Background(theme.Muted).Items(flex.Center).Children(func() {
		f.Icon(lockIcon).Size(20, 20).Color(color)
		f.Text(status).Small().Color(color).Grow(1)
		if iconButton(f, vivaID("refresh"), refreshIcon, "刷新远端密钥").Disabled(m.busy).Clicked() {
			m.requestRefresh()
		}
		f.Text(fmt.Sprintf("%d 个密钥", m.state.KeyCount)).Small().Muted()
	})
	if m.state.Offline && m.state.LastSyncedAt != "" {
		f.Wrap("上次同步：" + m.state.LastSyncedAt).Small().Muted()
	}
}

func (m *vivaUI) authView(f *flex.Frame) {
	submitted := false
	if m.challenge == nil || m.refresh {
		if !m.refresh {
			m.field(f, &m.server, "server", "服务器地址")
			m.field(f, &m.email, "email", "邮箱")
		}
		submitted = m.field(f, &m.password, "password", "主密码")
	}
	if m.challenge != nil {
		f.Text("二步验证").FontSize(15).Weight(ui.WeightMedium)
		f.Wrap("输入 Vaultwarden 要求的验证码以完成登录。").Small().Muted()
		labels := make([]string, len(m.challenge.TwoFactorProviders))
		for i, provider := range m.challenge.TwoFactorProviders {
			labels[i] = provider.Name
		}
		if selected, ok := f.Select(vivaProviders, &m.providerMenu, labels, m.provider).Disabled(m.busy).Picked(); ok {
			m.provider = selected
			m.token.SetText("")
		}
		if m.provider >= 0 && m.provider < len(labels) {
			provider := m.challenge.TwoFactorProviders[m.provider]
			if provider.SupportsCode {
				submitted = m.field(f, &m.token, "token", "验证码") || submitted
				if provider.ID == 1 && f.Button(vivaID("send-email"), "发送邮箱验证码").Outline().Disabled(m.busy).Clicked() {
					m.sendEmail()
				}
			} else {
				f.Wrap("该方式需要外部交互，请选择支持验证码的验证方式。")
			}
		}
		f.Row().Gap(8).Items(flex.Center).Children(func() {
			if f.Checkbox(vivaID("remember-2fa"), m.remember2FA).Label("记住此设备").Clicked() {
				m.remember2FA = !m.remember2FA
			}
			f.Text("记住此设备").Small()
		})
	}
	label := "登录"
	if m.refresh {
		label = "同步密钥"
	} else if m.challenge != nil {
		label = "验证并登录"
	}
	clicked := f.Button(vivaID("login"), label).FillWidth().Height(44).Radius(22).FontSize(15).Disabled(m.busy).Clicked()
	if (clicked || submitted) && !m.busy {
		m.login(false)
	}
	if !m.refresh && m.challenge == nil {
		if f.Button(vivaID("import-edge"), "使用主密码从 Edge 缓存导入").Outline().FillWidth().Height(40).Radius(20).Disabled(m.busy).Clicked() {
			m.login(true)
		}
		if m.savedSession && f.Button(vivaID("clear-session"), "清除已保存的登录配置").Ghost().FillWidth().Disabled(m.busy).Clicked() {
			m.logoutConfirm = true
		}
	}
	if m.refresh || m.challenge != nil {
		if f.Button(vivaID("cancel-auth"), "取消").Ghost().Disabled(m.busy).Clicked() {
			m.resetAuth()
			m.message = ""
		}
	}
}

func (m *vivaUI) lockedView(f *flex.Frame) {
	f.Column().FillWidth().Pad(24).Gap(12).Items(flex.Center).Children(func() {
		f.Icon(lockIcon).Size(56, 56).Color(ui.RGB(232, 160, 0)).MarginY(12)
		f.Text("密码库已锁定").FontSize(20)
		f.Wrap("输入主密码以解锁密码库并重新加载私钥。").TextCenter().Muted()
		f.Column().FillWidth().Gap(20).MarginY(12).Children(func() {
			submitted := m.field(f, &m.password, "password", "主密码")
			if (f.Button(vivaID("unlock"), "解锁密码库").FillWidth().Height(44).Radius(22).Disabled(m.busy).Clicked() || submitted) && !m.busy {
				m.unlock()
			}
		})
		if f.Button(vivaID("logout"), "登出").Outline().Radius(20).Disabled(m.busy).Clicked() {
			m.logoutConfirm = true
		}
	})
}

func (m *vivaUI) keysView(f *flex.Frame) {
	theme := f.Theme()
	if m.state.SocketPath != "" {
		f.Column().FillWidth().Pad(14).Gap(6).Radius(12).Background(theme.Muted).Children(func() {
			f.Row().Items(flex.Center).Children(func() {
				f.Text("Socket 路径").Small().Muted().Grow(1)
				if iconButton(f, vivaID("copy-socket"), copyIcon, "复制 export 命令").Clicked() {
					m.copy("export SSH_AUTH_SOCK=" + m.state.SocketPath)
				}
			})
			f.Wrap(m.state.SocketPath).Mono().Small().Color(theme.Primary)
		})
	}
	f.Text("SSH Key 列表").Small().Muted().MarginSides(8, 0, 0, 0)
	if len(m.state.Keys) == 0 {
		f.Text("没有加载到 SSH Key").Muted().MarginY(24)
	}
	for i, key := range m.state.Keys {
		var trigger flex.Box
		f.Row().FillWidth().Pad(10).Gap(12).Radius(8).Border(1, theme.Border).Background(theme.Muted).Items(flex.Center).Children(func() {
			f.Stack().Size(40, 40).Radius(6).Background(ui.RGB(248, 249, 250)).Border(1, theme.Border).Children(func() {
				f.Icon(keyIcon).Size(20, 20).Self(flex.Center).Color(theme.Primary)
			})
			f.Column().Grow(1).Gap(3).Hit(vivaKeyRows.At(i), key.Name).Children(func() {
				name := key.Name
				if key.Favorite {
					name += " ★"
				}
				f.Text(name).Weight(ui.WeightMedium).Ellipsis()
				f.Text(key.Fingerprint).Small().Muted().Ellipsis()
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
			f.Popup().BelowBox(trigger, 4, flex.End).Width(176).Pad(4).Radius(8).Background(ui.RGB(255, 255, 255)).Border(1, theme.Border).Shadow(ui.ShadowMD).Children(func() {
				for j, action := range []struct{ label, value string }{{"复制公钥", key.PublicKey}, {"复制指纹", key.Fingerprint}, {"复制私钥", key.PrivateKey}} {
					if f.Button(vivaKeys.At(i*3+j), action.label).Ghost().FillWidth().Clicked() {
						m.copy(action.value)
						m.keyMenu = -1
					}
				}
			})
		}
	}
}

func (m *vivaUI) refreshDialog(f *flex.Frame) {
	dialog := f.Dialog(flex.DialogSpec{Title: "恢复在线同步", Width: 360, Scope: vivaID("refresh-dialog"), DismissID: vivaID("dismiss-refresh"), NoClose: true})
	dialog.Body(func() { f.Column().Gap(16).Children(func() { m.authView(f) }) })
	if dialog.Dismissed() && !m.busy {
		m.resetAuth()
	}
}

func (m *vivaUI) signDialog(f *flex.Frame) {
	request := m.signRequest
	dialog := f.Dialog(flex.DialogSpec{
		Title: "签名请求", Width: 360,
		Scope: vivaID("sign-dialog"), DismissID: vivaID("dismiss-sign"), InitialFocusID: vivaID("deny-sign"), NoClose: true,
	})
	dialog.Body(func() {
		f.Column().Gap(10).Children(func() {
			f.Text("密钥名称").Small().Muted()
			f.Wrap(request["keyName"])
			f.Text("指纹").Small().Muted()
			f.Wrap(request["fingerprint"]).Mono().Small()
			if request["namespace"] != "" {
				f.Text("用途").Small().Muted()
				f.Wrap(request["namespace"])
			}
			f.Text("类型").Small().Muted()
			f.Wrap(request["sigType"])
		})
	})
	dialog.Footer(func() {
		if f.Button(vivaID("deny-sign"), "拒绝").Outline().Clicked() {
			m.respondSign(false)
		}
		if f.Button(vivaID("approve-sign"), "允许").Clicked() {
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

func (m *vivaUI) logoutDialog(f *flex.Frame) {
	dialog := f.Dialog(flex.DialogSpec{
		Title: "登出密码库？", Description: "将停止 SSH Agent 并清除本地缓存。", Width: 390,
		Scope: vivaID("logout-dialog"), DismissID: vivaID("dismiss-logout"), InitialFocusID: vivaID("cancel-logout"), NoClose: true,
	})
	dialog.Footer(func() {
		if f.Button(vivaID("cancel-logout"), "取消").Outline().Clicked() {
			m.logoutConfirm = false
		}
		if f.Button(vivaID("confirm-logout"), "登出").Destructive().Disabled(m.busy).Clicked() {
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
