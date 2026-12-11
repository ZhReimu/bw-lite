package app

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"bw-lite/internal/vaultcache"

	native "github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func vivaDriver(t *testing.T, m *vivaUI) *native.Driver {
	t.Helper()
	var canvas gfx.Canvas
	driver, err := native.NewDriver(m.config(), &canvas)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func vivaClick(t *testing.T, driver *native.Driver, id gfx.ID) {
	t.Helper()
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == id {
			r := hit.Bounds
			if err := driver.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatalf("未找到控件 %v", id)
}

func vivaHasText(driver *native.Driver, value string) bool {
	for _, label := range driver.Snapshot().Labels {
		if strings.Contains(label.Value, value) {
			return true
		}
	}
	return false
}

func vivaWait(t *testing.T, m *vivaUI, driver *native.Driver) {
	t.Helper()
	m.workers.Wait()
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if m.busy {
		t.Fatal("后台操作完成后仍处于忙碌状态")
	}
}

func TestVivaLogin(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	driver := vivaDriver(t, m)
	if driver.Snapshot().Title != "bw-lite" || vivaHasText(driver, "Viva") || vivaHasText(driver, "退出") {
		t.Fatal("首页不应出现框架标识或退出按钮")
	}
	vivaClick(t, driver, vivaID("password"))
	if err := driver.Type("测试主密码"); err != nil {
		t.Fatal(err)
	}
	if m.password.Text() != "测试主密码" {
		t.Fatal("主密码输入未生效")
	}
	if vivaHasText(driver, "测试主密码") {
		t.Fatal("主密码被绘制为明文")
	}
	vivaClick(t, driver, vivaID("login"))
	vivaWait(t, m, driver)
	if !vivaHasText(driver, "不能为空") {
		t.Fatalf("未显示输入校验错误: %s", m.message)
	}
	if m.state.LoggedIn {
		t.Fatal("空邮箱不应通过登录")
	}
}

func TestNativeInputGeometry(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	driver := vivaDriver(t, m)
	for _, input := range []struct{ name, label string }{{"server", "服务器地址"}, {"email", "邮箱"}, {"password", "主密码"}} {
		name := input.name
		t.Run(input.label, func(t *testing.T) {
			count := 0
			for _, hit := range driver.Snapshot().Hits {
				if hit.ID == vivaID(name) {
					count++
				}
			}
			if count != 1 {
				t.Fatalf("输入框标识应唯一，实际有 %d 个", count)
			}
			vivaClick(t, driver, vivaID(name))
			editor := driver.Snapshot().Editor
			if editor == nil || editor.Bounds.Width <= 0 || editor.Bounds.Height <= 0 || editor.FontSize <= 0 {
				t.Fatalf("原生输入框尺寸或字号无效: %+v", editor)
			}
			if err := driver.Type("测试内容"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestVivaInputBackground(t *testing.T) {
	driver := vivaDriver(t, newVivaUI(NewApp("test")))
	frame := driver.Snapshot()
	for _, hit := range frame.Hits {
		if hit.ID != vivaID("server") {
			continue
		}
		x := hit.Bounds.X + hit.Bounds.Width/2
		y := hit.Bounds.Y + hit.Bounds.Height/2
		for _, shape := range slices.Backward(frame.Primitives) {
			r := shape.Bounds
			insideX := r.X < x && x < r.X+r.Width
			insideY := r.Y < y && y < r.Y+r.Height
			if shape.Kind == native.RectanglePrimitive && insideX && insideY {
				if shape.Color != desktopTheme().Input {
					t.Fatalf("输入框底色与输入区域主题色不一致: %+v", shape.Color)
				}
				return
			}
		}
	}
	t.Fatal("未找到输入框底色")
}

func TestVivaLoginTabOrder(t *testing.T) {
	driver := vivaDriver(t, newVivaUI(NewApp("test")))
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == vivaID("server-surface") {
			if err := driver.Click(hit.Bounds.X+12, hit.Bounds.Y+8); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if driver.Snapshot().Focused != vivaID("server") {
		t.Fatal("点击服务器地址输入区后，焦点未进入输入框")
	}
	for _, step := range []struct {
		modifiers gfx.Modifiers
		target    string
	}{
		{0, "email"},
		{0, "password"},
		{0, "show-password"},
		{0, "login"},
		{gfx.ModifierShift, "show-password"},
		{gfx.ModifierShift, "password"},
		{gfx.ModifierShift, "email"},
		{gfx.ModifierShift, "server"},
	} {
		if err := driver.Key(gfx.KeyTab, step.modifiers); err != nil {
			t.Fatal(err)
		}
		if frame := driver.Snapshot(); frame.Focused != vivaID(step.target) {
			t.Fatalf("焦点应移到 %s，实际为 %v", step.target, frame.Focused)
		}
	}
}

func TestVivaTwoFactorEscape(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.challenge = &LoginResponse{TwoFactorProviders: []TwoFactorProvider{
		{Name: "身份验证器", SupportsCode: true},
	}}
	m.token.SetText("123456")
	driver := vivaDriver(t, m)
	if vivaHasText(driver, "取消") {
		t.Fatal("二步验证页仍然显示底部取消按钮")
	}
	vivaClick(t, driver, vivaID("token"))
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if m.challenge != nil || m.token.Text() != "" || !vivaHasText(driver, "服务器地址") {
		t.Fatal("按 Esc 后未清除验证码并返回登录表单")
	}
}

func TestVivaPasswordVisibility(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	driver := vivaDriver(t, m)
	vivaClick(t, driver, vivaID("password"))
	if !driver.Transitioning() {
		t.Fatal("输入框获得焦点时缺少过渡动画")
	}
	if err := driver.Advance(200 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if driver.Transitioning() {
		t.Fatal("输入框动画未按时结束")
	}
	frame := driver.Snapshot()
	surface := gfx.Rect{}
	for _, hit := range frame.Hits {
		if hit.ID == vivaID("password-surface") {
			surface = hit.Bounds
			break
		}
	}
	focusLines := 0
	for _, shape := range frame.Primitives {
		if shape.Kind != native.RectanglePrimitive || shape.Color != desktopTheme().Primary {
			continue
		}
		r := shape.Bounds
		if r.Y < surface.Y || r.Y >= surface.Y+surface.Height || r.Width <= 2 {
			continue
		}
		focusLines++
		if r.X != surface.X || r.Width != surface.Width {
			t.Errorf("密码框出现额外的短焦点线: %+v", r)
		}
	}
	if focusLines != 1 {
		t.Fatalf("密码框应只有一条全宽焦点线，实际有 %d 条", focusLines)
	}
	if err := driver.Type("测试密码"); err != nil {
		t.Fatal(err)
	}
	for _, show := range []bool{true, false} {
		vivaClick(t, driver, vivaID("show-password"))
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		if m.showPassword != show || m.password.Secure == show {
			t.Fatal("密码显示状态未切换")
		}
		label := "显示主密码"
		if show {
			label = "隐藏主密码"
		}
		found := false
		for _, hit := range driver.Snapshot().Hits {
			if hit.ID == vivaID("show-password") && hit.Label == label {
				found = true
			}
		}
		if !found {
			t.Fatal("眼睛按钮的状态提示未更新")
		}
		if vivaHasText(driver, "测试密码") != show {
			t.Fatal("密码明文显示与按钮状态不一致")
		}
	}
}

func TestVivaMenuBar(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.state.LoggedIn = true
	driver := vivaDriver(t, m)
	vivaClick(t, driver, vivaID("file-menu"))
	for _, label := range []string{"锁定密码库", "记住授权", "刷新密钥列表", "登出", "退出"} {
		if !vivaHasText(driver, label) {
			t.Fatalf("文件菜单缺少%s", label)
		}
	}
	shortcut := "Ctrl+"
	if runtime.GOOS == "darwin" {
		shortcut = "⌘"
	}
	for _, key := range []string{"L", "R", "Q"} {
		if !vivaHasText(driver, shortcut+key) {
			t.Fatalf("文件菜单缺少快捷键 %s%s", shortcut, key)
		}
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if vivaHasText(driver, "刷新密钥列表") {
		t.Fatal("Escape 未关闭菜单")
	}
	vivaClick(t, driver, vivaID("file-menu"))
	if err := driver.Click(400, 400); err != nil {
		t.Fatal(err)
	}
	if vivaHasText(driver, "刷新密钥列表") {
		t.Fatal("点击外部未关闭菜单")
	}
	vivaClick(t, driver, vivaID("help-menu"))
	vivaClick(t, driver, vivaID("menu-about"))
	if !m.about || !vivaHasText(driver, "关于 bw-lite") {
		t.Fatal("关于对话框未打开")
	}
	vivaClick(t, driver, vivaID("close-about-icon"))
	if m.about || vivaHasText(driver, "关于 bw-lite") {
		t.Fatal("点击右上角关闭按钮后，关于对话框仍然打开")
	}
}

func TestVivaLockedActions(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.state.LoggedIn, m.state.Locked = true, true
	m.state.KeyCount = 4
	driver := vivaDriver(t, m)
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == vivaID("refresh") || hit.ID == vivaID("logout") {
			t.Fatalf("锁定页显示了额外操作 %s", hit.Label)
		}
	}
	if !vivaHasText(driver, "解锁密码库") {
		t.Fatal("锁定页缺少解锁按钮")
	}
	if vivaHasText(driver, "4 个密钥") {
		t.Fatal("锁定页仍然显示顶部状态栏")
	}
	if err := driver.Chord(gfx.ModifierControl, "r"); err != nil {
		t.Fatal(err)
	}
	if m.refresh || m.busy {
		t.Fatal("锁定时触发了刷新")
	}
	vivaClick(t, driver, vivaID("file-menu"))
	var labels []string
	for _, hit := range driver.Snapshot().Hits {
		if hit.Role == gfx.RoleMenuItem && hit.ID != vivaID("file-menu") && hit.ID != vivaID("help-menu") {
			labels = append(labels, hit.Label)
		}
	}
	if !slices.Equal(labels, []string{"登出", "退出"}) {
		t.Fatalf("锁定时文件菜单项不正确: %v", labels)
	}
	vivaClick(t, driver, vivaID("menu-logout"))
	if !vivaHasText(driver, "登出密码库？") {
		t.Fatal("锁定时无法从文件菜单打开登出确认")
	}
}

func TestVivaRefreshHover(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.state.LoggedIn = true
	driver := vivaDriver(t, m)
	id := vivaID("refresh")
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID != id {
			continue
		}
		r := hit.Bounds
		if err := driver.Move(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
			t.Fatal(err)
		}
		if err := driver.Advance(200 * time.Millisecond); err != nil {
			t.Fatal(err)
		}
		frame := driver.Snapshot()
		if frame.Hovered != id || frame.Cursor != native.CursorHand {
			t.Fatal("刷新按钮悬停时未显示手形光标")
		}
		theme := desktopTheme()
		for _, shape := range frame.Primitives {
			if shape.Bounds == r && shape.Color == theme.Accent.Mix(theme.Primary, 0.2) {
				return
			}
		}
		t.Fatal("刷新按钮悬停时未绘制高亮底色")
	}
	t.Fatal("未找到刷新按钮")
}

func TestVivaRefreshDialogClose(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.state.LoggedIn, m.state.Offline, m.refresh = true, true, true
	m.password.SetText("test")
	driver := vivaDriver(t, m)
	vivaClick(t, driver, vivaID("close-refresh"))
	if m.refresh || m.password.Text() != "" || vivaHasText(driver, "恢复在线同步") {
		t.Fatal("关闭在线同步对话框后未清除认证状态")
	}
}

func TestVivaRefreshChallengeOnlyAsksForCode(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.state.LoggedIn, m.state.Offline, m.refresh = true, true, true
	m.password.SetText("test")
	m.setTwoFactorChallenge(LoginResponse{TwoFactorProviders: []TwoFactorProvider{
		{Name: "身份验证器", SupportsCode: true},
	}})
	driver := vivaDriver(t, m)
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == vivaID("password") {
			t.Fatal("恢复在线同步的二步验证再次要求输入主密码")
		}
	}
	if !vivaHasText(driver, "验证码") {
		t.Fatal("恢复在线同步的二步验证缺少验证码输入")
	}
}

func TestVivaRefreshSpinsInStatus(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.state.LoggedIn = true
	m.busy, m.refreshing = true, true
	driver := vivaDriver(t, m)
	frame := driver.Snapshot()
	progress := 0
	for _, hit := range frame.Hits {
		if hit.Role == gfx.RoleProgressBar {
			progress++
			if hit.ID != vivaID("refreshing") {
				t.Fatal("刷新时仍然显示横向进度条")
			}
		}
	}
	if progress != 1 {
		t.Fatalf("刷新进度指示数量不正确: %d", progress)
	}
	if err := driver.Advance(125 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if slices.Equal(frame.Primitives, driver.Snapshot().Primitives) {
		t.Fatal("刷新图标未随时间旋转")
	}
}

func TestVivaCachedVault(t *testing.T) {
	service := NewApp("test")
	service.cacheMgr = vaultcache.NewManagerAt(filepath.Join(t.TempDir(), "cache"))
	const serverURL = "https://127.0.0.1:1"
	const email = "user@example.com"
	const password = "offline-password"
	if err := service.cacheMgr.Save(offlineTestCache(t, serverURL, email, password)); err != nil {
		t.Fatal(err)
	}
	client, cache, err := service.unlockCachedClient(serverURL, email, password)
	if err != nil {
		t.Fatal(err)
	}
	service.vault = client
	if err := service.installCachedKeys(cache); err != nil {
		t.Fatal(err)
	}
	// 使用状态占位值，界面测试不创建真实 SSH Agent 套接字。
	service.socketPath = "test-agent-socket"
	m := newVivaUI(service)
	driver := vivaDriver(t, m)
	if !vivaHasText(driver, "Socket 路径") || !vivaHasText(driver, "1 个密钥") {
		t.Fatal("未显示缓存密钥")
	}
	for _, label := range []string{"锁定", "记住授权", "登出"} {
		if vivaHasText(driver, label) {
			t.Fatalf("密钥页底部仍然展示 %s", label)
		}
	}
	key := m.state.Keys[0]
	vivaClick(t, driver, vivaKeyMenus.At(0))
	if err := driver.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if err := driver.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if driver.Clipboard() != key.PublicKey {
		t.Fatal("公钥复制不正确")
	}
	vivaClick(t, driver, vivaKeyRows.At(0))
	if !vivaHasText(driver, "复制指纹") {
		t.Fatal("点击密钥条目未打开操作菜单")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	if vivaHasText(driver, "复制指纹") {
		t.Fatal("Escape 未关闭密钥操作菜单")
	}
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == vivaKeyRows.At(0) {
			r := hit.Bounds
			if err := driver.ClickButton(r.X+r.Width/2, r.Y+r.Height/2, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if !vivaHasText(driver, "复制指纹") {
		t.Fatal("右键点击密钥条目未打开操作菜单")
	}
	if err := driver.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	vivaClick(t, driver, vivaID("file-menu"))
	vivaClick(t, driver, vivaID("menu-vault"))
	vivaWait(t, m, driver)
	if !m.state.Locked || !vivaHasText(driver, "密码库已锁定") {
		t.Fatal("锁定界面未更新")
	}
	if vivaHasText(driver, key.Fingerprint) {
		t.Fatal("锁定后仍显示密钥列表")
	}
	m.password.SetText("wrong")
	vivaClick(t, driver, vivaID("unlock"))
	vivaWait(t, m, driver)
	if !m.state.Locked {
		t.Fatal("错误主密码不应解锁")
	}
	m.password.SetText(password)
	vivaClick(t, driver, vivaID("unlock"))
	vivaWait(t, m, driver)
	if m.state.Locked || !vivaHasText(driver, "Socket 路径") {
		t.Fatalf("本地缓存解锁失败: %s", m.message)
	}
	if !m.state.Offline || m.refresh || !strings.Contains(m.message, "已解锁本地缓存，恢复在线同步失败") {
		t.Fatal("解锁后未自动尝试联网，或联网失败后未保留本地会话")
	}
	vivaClick(t, driver, vivaID("refresh"))
	vivaWait(t, m, driver)
	if m.refresh || len(m.refreshPassword) == 0 {
		t.Fatal("服务器仍不可用时未使用本次解锁凭据重试")
	}
	if m.password.Text() != "" {
		t.Fatal("解锁后未清空密码输入")
	}
	vivaClick(t, driver, vivaID("file-menu"))
	vivaClick(t, driver, vivaID("menu-vault"))
	vivaWait(t, m, driver)
	if !m.state.Locked || len(m.refreshPassword) != 0 {
		t.Fatal("重新锁定后未清除重试凭据")
	}
}

func TestVivaSignConfirmation(t *testing.T) {
	for _, approved := range []bool{false, true} {
		name := "拒绝签名"
		if approved {
			name = "允许签名"
		}
		t.Run(name, func(t *testing.T) {
			service := NewApp("test")
			service.signPending = true
			m := newVivaUI(service)
			m.signRequest = map[string]string{"keyName": "测试密钥", "fingerprint": "SHA256:test", "sigType": "SSHSIG", "namespace": "git"}
			driver := vivaDriver(t, m)
			if !vivaHasText(driver, "测试密钥") || !vivaHasText(driver, "git") {
				t.Fatal("签名确认未显示密钥或用途")
			}
			id := vivaID("deny-sign")
			if approved {
				id = vivaID("approve-sign")
			}
			vivaClick(t, driver, id)
			select {
			case got := <-service.signResult:
				if got != approved {
					t.Fatal("签名决定与用户选择不一致")
				}
			default:
				t.Fatal("签名决定未送达 SSH Agent")
			}
			if m.signRequest != nil {
				t.Fatal("签名决定后对话框未关闭")
			}
		})
	}
}

func TestVivaTwoFactorAndResize(t *testing.T) {
	m := newVivaUI(NewApp("test"))
	m.challenge = &LoginResponse{Needs2FA: true, TwoFactorProviders: []TwoFactorProvider{
		{ID: 1, Name: "邮箱验证码", SupportsCode: true},
		{ID: 0, Name: "身份验证器", SupportsCode: true},
	}}
	driver := vivaDriver(t, m)
	if !vivaHasText(driver, "发送邮箱验证码") {
		t.Fatal("缺少邮箱验证码入口")
	}
	if err := driver.Resize(420, 600); err != nil {
		t.Fatal(err)
	}
	if !vivaHasText(driver, "二步验证") {
		t.Fatal("调整窗口大小后验证表单消失")
	}
	m.token.SetText("123456")
	vivaClick(t, driver, vivaID("two-factor-provider"))
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "身份验证器" {
			vivaClick(t, driver, hit.ID)
			break
		}
	}
	if m.provider != 1 || m.token.Text() != "" || vivaHasText(driver, "发送邮箱验证码") {
		t.Fatal("切换验证方式后，验证码或邮箱验证入口未更新")
	}
	m.password.SetText("secret")
	m.token.SetText("123456")
	m.resetAuth()
	if m.password.Text() != "" || m.token.Text() != "" || m.challenge != nil {
		t.Fatal("取消验证后敏感输入未清理")
	}
}

func TestVivaTrayMenu(t *testing.T) {
	for _, tt := range []struct {
		name                   string
		loggedIn, locked, busy bool
		want                   string
	}{
		{name: "未登录"},
		{name: "已解锁", loggedIn: true, want: "锁定密码库"},
		{name: "已锁定", loggedIn: true, locked: true, want: "解锁密码库"},
		{name: "后台处理中", loggedIn: true, busy: true, want: "锁定密码库"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := newVivaUI(NewApp("test"))
			m.state.LoggedIn, m.state.Locked, m.busy = tt.loggedIn, tt.locked, tt.busy
			found := ""
			titles := []string{}
			for _, item := range m.trayMenu() {
				if !item.Separator {
					titles = append(titles, item.Title)
				}
				if item.Title != "锁定密码库" && item.Title != "解锁密码库" {
					continue
				}
				if found != "" {
					t.Fatal("托盘菜单同时展示了锁定和解锁")
				}
				found = item.Title
				if item.Disabled != tt.busy {
					t.Fatal("托盘操作可用状态与后台任务状态不一致")
				}
			}
			if found != tt.want {
				t.Fatalf("托盘操作 = %s，期望 %s", found, tt.want)
			}
			wantTitles := "打开主界面,退出"
			if tt.want != "" {
				wantTitles = "打开主界面," + tt.want + ",退出"
			}
			if strings.Join(titles, ",") != wantTitles {
				t.Fatalf("托盘混入了应用菜单项: %v", titles)
			}
		})
	}
}
