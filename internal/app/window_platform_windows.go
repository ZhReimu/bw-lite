//go:build windows

package app

import (
	"encoding/binary"
	"sync"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
	"golang.org/x/sys/windows"
)

const (
	gwlpWndProc    = ^uintptr(3)
	wmClose        = 0x0010
	wmSetIcon      = 0x0080
	iconSmall      = 0
	iconBig        = 1
	swHide         = 0
	swRestore      = 9
	swpNoSize      = 0x0001
	swpNoZOrder    = 0x0004
	smCXIcon       = 11
	smCYIcon       = 12
	smCXSmIcon     = 49
	smCYSmIcon     = 50
	monitorNearest = 2
)

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procCallWindowProcW     = user32.NewProc("CallWindowProcW")
	procCreateIconFromResEx = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon         = user32.NewProc("DestroyIcon")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procGetSystemMetrics    = user32.NewProc("GetSystemMetrics")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procGetWindowLongW      = user32.NewProc("GetWindowLongW")
	procGetWindowRect       = user32.NewProc("GetWindowRect")
	procIsIconic            = user32.NewProc("IsIconic")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procSetWindowLongW      = user32.NewProc("SetWindowLongW")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procShowWindow          = user32.NewProc("ShowWindow")
)

type platformWindowState struct {
	mu           sync.RWMutex
	hwnd         uintptr
	largeIcon    uintptr
	smallIcon    uintptr
	centered     bool
	initializing bool
}

type windowBinding struct {
	app        *App
	oldWndProc uintptr
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfo struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

// nativeWindowState is kept outside App so non-Windows builds do not carry Win32 types.
var (
	nativeWindows    sync.Map // map[*App]*platformWindowState
	windowsByHandle  sync.Map // map[uintptr]*windowBinding
	sharedWindowProc = windows.NewCallback(platformWindowProc)
)

func (a *App) nativeWindow() *platformWindowState {
	state, _ := nativeWindows.LoadOrStore(a, &platformWindowState{})
	return state.(*platformWindowState)
}

func (a *App) handlePlatformEvent(e event.Event) {
	view, ok := e.(app.Win32ViewEvent)
	if !ok || view.HWND == 0 {
		return
	}
	state := a.nativeWindow()
	state.mu.Lock()
	if state.hwnd == view.HWND || state.initializing {
		state.mu.Unlock()
		return
	}
	state.hwnd = view.HWND
	state.initializing = true
	state.mu.Unlock()

	// Win32ViewEvent 由原生窗口线程同步投递。跨线程窗口 API 可能发送同步消息，
	// 因此必须在事件处理返回后再配置，避免与 Gio 的事件确认互相等待。
	go a.configurePlatformWindow(state, view.HWND)
}

func (a *App) configurePlatformWindow(state *platformWindowState, hwnd uintptr) {
	a.installWindowIcons(state)
	centerWindow(hwnd)
	oldWndProc := getWindowLongPtr(hwnd, gwlpWndProc)
	if oldWndProc == 0 {
		state.mu.Lock()
		state.initializing = false
		state.mu.Unlock()
		return
	}
	windowsByHandle.Store(hwnd, &windowBinding{app: a, oldWndProc: oldWndProc})
	setWindowLongPtr(hwnd, gwlpWndProc, sharedWindowProc)
	state.mu.Lock()
	state.centered = true
	state.initializing = false
	state.mu.Unlock()
}

func platformWindowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	value, ok := windowsByHandle.Load(hwnd)
	if !ok {
		return 0
	}
	binding := value.(*windowBinding)
	if msg == wmClose && !binding.app.forceClose.Load() {
		procShowWindow.Call(hwnd, swHide)
		return 0
	}
	result, _, _ := procCallWindowProcW.Call(binding.oldWndProc, hwnd, uintptr(msg), wParam, lParam)
	return result
}

func getWindowLongPtr(hwnd, index uintptr) uintptr {
	if unsafe.Sizeof(uintptr(0)) == 4 {
		result, _, _ := procGetWindowLongW.Call(hwnd, index)
		return result
	}
	result, _, _ := procGetWindowLongPtrW.Call(hwnd, index)
	return result
}

func setWindowLongPtr(hwnd, index, value uintptr) uintptr {
	if unsafe.Sizeof(uintptr(0)) == 4 {
		result, _, _ := procSetWindowLongW.Call(hwnd, index, value)
		return result
	}
	result, _, _ := procSetWindowLongPtrW.Call(hwnd, index, value)
	return result
}

func (a *App) installWindowIcons(state *platformWindowState) {
	largeWidth, _, _ := procGetSystemMetrics.Call(smCXIcon)
	largeHeight, _, _ := procGetSystemMetrics.Call(smCYIcon)
	smallWidth, _, _ := procGetSystemMetrics.Call(smCXSmIcon)
	smallHeight, _, _ := procGetSystemMetrics.Call(smCYSmIcon)
	state.largeIcon = createIconFromICO(trayIconBytes, int(largeWidth), int(largeHeight))
	state.smallIcon = createIconFromICO(trayIconBytes, int(smallWidth), int(smallHeight))
	if state.largeIcon != 0 {
		procPostMessageW.Call(state.hwnd, wmSetIcon, iconBig, state.largeIcon)
	}
	if state.smallIcon != 0 {
		procPostMessageW.Call(state.hwnd, wmSetIcon, iconSmall, state.smallIcon)
	}
}

func createIconFromICO(data []byte, width, height int) uintptr {
	if len(data) < 6 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	bestOffset, bestSize, bestScore := 0, 0, int(^uint(0)>>1)
	for i := 0; i < count; i++ {
		entry := 6 + i*16
		if entry+16 > len(data) {
			break
		}
		entryWidth, entryHeight := int(data[entry]), int(data[entry+1])
		if entryWidth == 0 {
			entryWidth = 256
		}
		if entryHeight == 0 {
			entryHeight = 256
		}
		size := int(binary.LittleEndian.Uint32(data[entry+8 : entry+12]))
		offset := int(binary.LittleEndian.Uint32(data[entry+12 : entry+16]))
		if size <= 0 || offset < 0 || offset+size > len(data) {
			continue
		}
		score := abs(entryWidth-width) + abs(entryHeight-height)
		if score < bestScore {
			bestOffset, bestSize, bestScore = offset, size, score
		}
	}
	if bestSize == 0 {
		return 0
	}
	icon, _, _ := procCreateIconFromResEx.Call(
		uintptr(unsafe.Pointer(&data[bestOffset])), uintptr(bestSize), 1, 0x00030000,
		uintptr(width), uintptr(height), 0,
	)
	return icon
}

func centerWindow(hwnd uintptr) {
	var rect winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return
	}
	monitor, _, _ := procMonitorFromWindow.Call(hwnd, monitorNearest)
	if monitor == 0 {
		return
	}
	info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return
	}
	width, height := rect.Right-rect.Left, rect.Bottom-rect.Top
	x := info.Work.Left + (info.Work.Right-info.Work.Left-width)/2
	y := info.Work.Top + (info.Work.Bottom-info.Work.Top-height)/2
	procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder)
}

func (a *App) showPlatformWindow() bool {
	state := a.nativeWindow()
	state.mu.RLock()
	hwnd := state.hwnd
	state.mu.RUnlock()
	if hwnd == 0 {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, 5)
	}
	procSetForegroundWindow.Call(hwnd)
	return true
}

func (a *App) hidePlatformWindow() bool {
	state := a.nativeWindow()
	state.mu.RLock()
	hwnd := state.hwnd
	state.mu.RUnlock()
	if hwnd == 0 {
		return false
	}
	procShowWindow.Call(hwnd, swHide)
	return true
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
