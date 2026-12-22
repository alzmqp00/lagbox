package window

import (
	"sync"
	"syscall"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/view"
)

// colours are all colours of the window.
type colours struct {
	back, words, grey, head, line uintptr
	paper, empty, grid            uintptr // of the graph: recorded, not recorded, the lines behind
	frame, hover, edge            uintptr
	lanes                         [3]lane
	bands                         [4]uintptr // behind the lines, by degree
	hot                           uintptr    // a menu below the mouse
	hatched                       bool       // patterns instead of colours
}

type lane struct{ line, below uintptr }

// rgb turns the usual order of the colours around: Windows wants blue, green, red.
func rgb(c uintptr) uintptr { return c>>16&0xFF | c&0xFF00 | c&0xFF<<16 }

// The lines have the colours of the task manager, so nobody has to learn them.
func light() colours {
	return colours{
		back: user("GetSysColor", 5), words: user("GetSysColor", 8), grey: rgb(0x6D6D6D), line: rgb(0xDCDCDC),
		head:  rgb(0x003399), // what Windows uses for the main sentence of a dialog
		paper: rgb(0xFFFFFF), empty: rgb(0xF5F5F5), grid: rgb(0xDCDCDC),
		frame: rgb(0x404040), hover: rgb(0x808080), edge: rgb(0xB4B4B4),
		lanes: [3]lane{{rgb(0x117DBB), rgb(0xE2EDF7)}, {rgb(0x8B12AE), rgb(0xF1E6F4)}, {rgb(0x4DA60C), rgb(0xE4F2DD)}},
		bands: [4]uintptr{view.Slight: rgb(0xFFF6D9), view.Noticeable: rgb(0xFFDD9C), view.Severe: rgb(0xF7C6C9)},
	}
}

func dark() colours {
	return colours{
		back: rgb(0x202020), words: rgb(0xF0F0F0), grey: rgb(0xA6A6A6), line: rgb(0x3D3D3D),
		head:  rgb(0x8CC8F5),
		paper: rgb(0x181818), empty: rgb(0x272727), grid: rgb(0x393939),
		frame: rgb(0xD0D0D0), hover: rgb(0x8A8A8A), edge: rgb(0x707070),
		lanes: [3]lane{{rgb(0x4FB3E8), rgb(0x16313E)}, {rgb(0xC77DDB), rgb(0x33203A)}, {rgb(0x86C95F), rgb(0x22341A)}},
		bands: [4]uintptr{view.Slight: rgb(0x4C4427), view.Noticeable: rgb(0x735214), view.Severe: rgb(0x7A2F36)},
		hot:   rgb(0x3D3D3D),
	}
}

// contrast is for people who have chosen one of the contrast themes: only the colours
// that they have picked.
func contrast() colours {
	back, words, grey := user("GetSysColor", 5), user("GetSysColor", 8), user("GetSysColor", 17)
	c := colours{back: back, words: words, grey: words, head: words, line: words, paper: back, empty: back, grid: grey, frame: words, hover: words, edge: words, hatched: true}
	for i := range c.lanes {
		c.lanes[i] = lane{words, back}
	}
	for i := range c.bands {
		c.bands[i] = user("GetSysColor", 13)
	}
	return c
}

func highContrast() bool {
	c := struct {
		size, flags uint32
		name        *uint16
	}{}
	c.size = uint32(unsafe.Sizeof(c))
	const ask, on = 0x42, 1
	return user("SystemParametersInfoW", ask, c.size, ptr(&c), 0) != 0 && c.flags&on != 0
}

// darkSince is the first Windows with everything that is used below, of 2019.
const darkSince = 18362

// wantsDark is what the person has chosen here, or in the settings of Windows.
func (a *app) wantsDark() bool {
	if highContrast() || windowsBuild() < darkSince {
		return false
	}
	if a.settings.Look != "" {
		return a.settings.Look == "dark"
	}
	value, size := uint32(1), uint32(4)
	const currentUser, number = 0x80000001, 0x10
	key := `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	call(advapi32, "RegGetValueW", uintptr(currentUser), ptr(wide(key)), ptr(wide("AppsUseLightTheme")), number, 0, ptr(&value), ptr(&size))
	return value == 0
}

// windowsBuild is the build number of this Windows.
func windowsBuild() uint32 {
	var v struct {
		size, major, minor, build, platform uint32
		pack                                [128]uint16
	}
	v.size = uint32(unsafe.Sizeof(v))
	call(ntdll, "RtlGetVersion", ptr(&v))
	return v.build
}

// colour chooses the colours, and tells Windows about it as far as it wants to know.
func (a *app) colour() {
	a.dark = a.wantsDark()
	switch {
	case highContrast():
		a.colours = contrast()
	case a.dark:
		a.colours = dark()
	default:
		a.colours = light()
	}
	if a.brush != 0 {
		gdi("DeleteObject", a.brush)
	}
	a.brush = gdi("CreateSolidBrush", a.colours.back)
	if windowsBuild() < darkSince {
		return
	}
	on, mode := uint32(0), forceLight
	if a.dark {
		on, mode = 1, forceDark
	}
	const darkTitle = 20
	call(dwmapi, "DwmSetWindowAttribute", a.window, darkTitle, ptr(&on), 4)
	nameless(setAppMode, mode)
	nameless(allowWindow, a.window, on)
	nameless(flushMenus)
}

// Menus, buttons and lists only turn dark through functions of uxtheme.dll that have a
// number and no name. Every native program with a dark mode uses them, and the numbers
// have been the same since 2019.
const (
	allowWindow = 133
	setAppMode  = 135
	flushMenus  = 136

	forceDark  = 2
	forceLight = 3
)

func nameless(number int, args ...any) {
	if uxtheme.Load() != nil {
		return
	}
	if address := call(kernel32, "GetProcAddress", uxtheme.Handle(), number); address != 0 {
		invokeAt(address, args...)
	}
}

// wear gives the controls the right theme.
func (a *app) wear() {
	theme := func(control uintptr, light, dark string) {
		name, on := light, 0
		if a.dark {
			name, on = dark, 1
		}
		if windowsBuild() >= darkSince {
			nameless(allowWindow, control, on)
		}
		if name == "" {
			call(uxtheme, "SetWindowTheme", control, 0, 0)
		} else {
			call(uxtheme, "SetWindowTheme", control, ptr(wide(name)), 0)
		}
		const themeChanged = 0x31A
		user("SendMessageW", control, themeChanged, 0, 0)
	}
	theme(a.check, "", "DarkMode_Explorer")
	theme(a.back, "", "DarkMode_Explorer")
	theme(a.list, "Explorer", "DarkMode_Explorer")
	theme(user("SendMessageW", a.list, 0x101F, 0, 0), "", "DarkMode_ItemsView")
	theme(a.span, "", "DarkMode_CFD")
	box := struct {
		size               uint32
		item, button       rect
		state              uint32
		combo, edit, items uintptr
	}{}
	box.size = uint32(unsafe.Sizeof(box))
	if user("GetComboBoxInfo", a.span, ptr(&box)) != 0 {
		theme(box.items, "", "DarkMode_Explorer")
	}
	for _, set := range []int{0x1001, 0x1026} { // the background of the list and of its texts
		user("SendMessageW", a.list, set, 0, a.colours.back)
	}
	user("SendMessageW", a.list, 0x1024, 0, a.colours.words)
}

func (a *app) recolour() {
	a.colour()
	a.wear()
	user("DrawMenuBar", a.window)
	const everything = 0x1 | 0x4 | 0x80 | 0x400 // also the children and the frame
	user("RedrawWindow", a.window, 0, 0, everything)
}

// colourOf answers a control that asks how its text should look.
func (a *app) colourOf(dc, control uintptr) uintptr {
	colour := a.colours.words
	switch control {
	case a.words[partWhen]:
		colour = a.colours.grey
	case a.words[partHeadline]:
		colour = a.colours.head
	}
	gdi("SetTextColor", dc, colour)
	gdi("SetBkColor", dc, a.colours.back)
	return a.brush
}

// ---------------------------------------------- what Windows leaves white in the dark

var before = map[uintptr]uintptr{} // the own procedures of the controls below

// adopt lets us paint a control when it is dark. In the light it stays as it is.
func adopt(control uintptr) {
	const procedure = -4
	before[control] = user("SetWindowLongPtrW", control, procedure, painter())
}

// painter exists once, because Windows can only be given a limited number of these.
var painter = sync.OnceValue(func() uintptr { return syscall.NewCallback(paintControl) })

func paintControl(window uintptr, number uint32, w, l uintptr) uintptr {
	a := the
	other := func() uintptr { return user("CallWindowProcW", before[window], window, number, w, l) }
	if a == nil || !a.dark {
		return other()
	}
	switch {
	case window == a.list:
		if number != msgNotify {
			break
		}
		const custom = -12
		if h := (*customDraw)(*(*unsafe.Pointer)(unsafe.Pointer(&l))); h.code == custom { // the head of the list
			const start, item, tellItems = 1, 0x10001, 0x20
			switch h.stage {
			case start:
				return tellItems
			case item:
				gdi("SetTextColor", h.dc, a.colours.words)
				return 0
			}
		}
	case number == msgErase:
		return 1
	case number == msgPaint:
		var p painting
		dc := user("BeginPaint", window, ptr(&p))
		gdi("SetBkMode", dc, 1)
		if window == a.tabs {
			a.paintTabs(dc)
		} else {
			a.paintStatus(dc)
		}
		user("EndPaint", window, ptr(&p))
		return 0
	}
	return other()
}

func (a *app) paintTabs(dc uintptr) {
	var all rect
	user("GetClientRect", a.tabs, ptr(&all))
	fillRect(dc, all, a.colours.back)
	pane := all
	tabs := make([]rect, len(a.captions))
	for i := range tabs {
		user("SendMessageW", a.tabs, 0x130A, i, ptr(&tabs[i]))
		pane.top = max(pane.top, tabs[i].bottom)
	}
	outline(dc, pane, a.colours.line)
	for i, r := range tabs {
		colour := a.colours.grey
		if i == a.page {
			colour = a.colours.words
			sheet := rect{r.left - 1, r.top - 2, r.right + 1, pane.top + 1}
			outline(dc, sheet, a.colours.line)
			fillRect(dc, rect{sheet.left + 1, sheet.top + 1, sheet.right - 1, sheet.bottom}, a.colours.back)
			if user("GetFocus") == a.tabs {
				outline(dc, rect{r.left + 3, r.top + 2, r.right - 3, r.bottom - 2}, a.colours.grey)
			}
		}
		a.write(dc, a.fontBody, colour, a.captions[i], r, centred|middle|oneLine)
	}
}

func (a *app) paintStatus(dc uintptr) {
	var all rect
	user("GetClientRect", a.status, ptr(&all))
	fillRect(dc, all, a.colours.back)
	fillRect(dc, rect{all.left, all.top, all.right, all.top + 1}, a.colours.line)
	for i, s := range a.bar {
		var r rect
		user("SendMessageW", a.status, 0x40A, i, ptr(&r))
		if i > 0 {
			fillRect(dc, rect{r.left - 1, r.top + 2, r.left, r.bottom - 2}, a.colours.line)
		}
		r.left += int32(a.px(5))
		a.write(dc, a.fontBody, a.colours.grey, s, r, middle|oneLine)
	}
}

// The messages with which Windows lets a program paint its menu bar have no official
// name either.
type (
	menuBar struct { // UAHMENU
		menu, dc uintptr
		flags    uint32
	}
	menuItem struct { // UAHDRAWMENUITEM, as far as we need it
		draw struct { // DRAWITEMSTRUCT
			kind, control, item, action, state uint32
			window, dc                         uintptr
			area                               rect
			data                               uintptr
		}
		bar      menuBar
		position int32
	}
	menuInfo struct { // MENUITEMINFOW
		size, mask, kind, state, id uint32
		sub, on, off, data          uintptr
		text                        *uint16
		length                      uint32
		bitmap                      uintptr
	}
	barInfo struct { // MENUBARINFO
		size         uint32
		area         rect
		menu, window uintptr
		flags        uint32
	}
)

func (a *app) paintMenu(number uint32, l uintptr) {
	if number == msgMenuBar {
		m := (*menuBar)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		b := barInfo{}
		b.size = uint32(unsafe.Sizeof(b))
		const theBar = 0xFFFFFFFD
		user("GetMenuBarInfo", a.window, uint32(theBar), 0, ptr(&b))
		var w rect
		user("GetWindowRect", a.window, ptr(&w))
		fillRect(m.dc, rect{b.area.left - w.left, b.area.top - w.top, b.area.right - w.left, b.area.bottom - w.top + 1}, a.colours.back)
		return
	}
	m := (*menuItem)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
	var caption [128]uint16
	info := menuInfo{mask: 0x40, text: &caption[0], length: uint32(len(caption) - 1)}
	info.size = uint32(unsafe.Sizeof(info))
	user("GetMenuItemInfoW", m.bar.menu, m.position, 1, ptr(&info))
	const chosen, hot, noKeys = 0x1, 0x40, 0x100
	back := a.colours.back
	if m.draw.state&(chosen|hot) != 0 {
		back = a.colours.hot
	}
	fillRect(m.bar.dc, m.draw.area, back)
	flags := centred | middle | oneLine
	if m.draw.state&noKeys != 0 {
		flags |= 0x100000 // do not underline the keys
	}
	area := m.draw.area
	old := gdi("SelectObject", m.bar.dc, a.fontMenu)
	gdi("SetBkMode", m.bar.dc, 1)
	gdi("SetTextColor", m.bar.dc, a.colours.words)
	user("DrawTextW", m.bar.dc, ptr(&caption[0]), -1, ptr(&area), flags)
	gdi("SelectObject", m.bar.dc, old)
}

// hideMenuLine paints over the white line that Windows draws below the menu bar.
func (a *app) hideMenuLine() {
	var inside, all rect
	user("GetClientRect", a.window, ptr(&inside))
	user("MapWindowPoints", a.window, 0, ptr(&inside), 2)
	user("GetWindowRect", a.window, ptr(&all))
	dc := user("GetWindowDC", a.window)
	top := inside.top - all.top
	fillRect(dc, rect{inside.left - all.left, top - 1, inside.right - all.left, top}, a.colours.back)
	user("ReleaseDC", a.window, dc)
}
