package window

import (
	"syscall"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/view"
)

func (a *app) show() {
	a.hidden = false
	user("ShowWindow", a.window, 9)
	user("SetForegroundWindow", a.window)
}

// tray puts the icon next to the clock, or brings it up to date.
func (a *app) tray(add bool) {
	n := notifyIcon{window: a.window, id: 1, flags: 1 | 2 | 4, reply: msgTray}
	n.size = uint32(unsafe.Sizeof(n))
	call(comctl32, "LoadIconWithScaleDown", call(kernel32, "GetModuleHandleW", 0), 1, a.px(16), a.px(16), ptr(&n.icon))
	if n.icon == 0 {
		n.icon = a.smallIcons[view.Fine]
	}
	tip, _ := syscall.UTF16FromString("lagbox")
	copy(n.tip[:], tip)
	what := uintptr(1)
	if add {
		what = 0
	}
	call(shell32, "Shell_NotifyIconW", what, ptr(&n))
}

// tellAboutTray says once where the window has gone.
func (a *app) tellAboutTray() {
	if a.settings.KnowsTray {
		return
	}
	a.settings.KnowsTray = true
	settings.Save(a.folder, a.settings) // not worth a message when it fails
	n := notifyIcon{window: a.window, id: 1, flags: 0x10, infoFlags: 1}
	n.size = uint32(unsafe.Sizeof(n))
	put := func(to []uint16, s string) {
		u, _ := syscall.UTF16FromString(s)
		copy(to[:len(to)-1], u)
	}
	put(n.infoTitle[:], a.tr("lagbox is still recording"))
	put(n.info[:], a.tr("Click this icon to open the window again."))
	call(shell32, "Shell_NotifyIconW", 1, ptr(&n))
}

func (a *app) trayMenu() {
	menu := user("CreatePopupMenu")
	user("AppendMenuW", menu, 0, cmdOpen, ptr(wide(a.tr("&Open lagbox"))))
	user("AppendMenuW", menu, 0x800, 0, 0)
	user("AppendMenuW", menu, 0, cmdExit, ptr(wide(a.tr("E&xit"))))
	user("SetMenuDefaultItem", menu, cmdOpen, 0)
	var at position
	user("GetCursorPos", ptr(&at))
	user("SetForegroundWindow", a.window) // otherwise the menu stays open when somebody clicks elsewhere
	user("TrackPopupMenu", menu, 0x2|0x20, uintptr(at.x), uintptr(at.y), 0, a.window, 0)
	user("DestroyMenu", menu)
}
