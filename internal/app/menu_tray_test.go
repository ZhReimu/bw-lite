package app

import "testing"

func TestMenuStateTracksLoginAndRemember(t *testing.T) {
	menu := newMenuRefs()
	menu.setLoggedIn(true)
	menu.setRemember(true)
	loggedIn, remember := menu.state()
	if !loggedIn || !remember || !menu.rememberChk.Value {
		t.Fatalf("菜单状态未同步: loggedIn=%v remember=%v checkbox=%v", loggedIn, remember, menu.rememberChk.Value)
	}

	menu.setLoggedIn(false)
	loggedIn, remember = menu.state()
	if loggedIn || !remember {
		t.Fatalf("登出后的菜单状态错误: loggedIn=%v remember=%v", loggedIn, remember)
	}
}
