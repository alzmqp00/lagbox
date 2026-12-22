package window

import (
	"fmt"
	"slices"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

func (a *app) control(class, caption string, style, extended uintptr, id int) uintptr {
	return user("CreateWindowExW", extended, ptr(wide(class)), ptr(wide(caption)), childVisible|style, 0, 0, 10, 10, a.window, uintptr(id), 0, 0)
}

func (a *app) build() {
	const noPrefix = 0x80 // an & in the name of a program is just an &
	for i := range a.words {
		a.words[i] = a.control("STATIC", "", noPrefix, 0, 0)
	}
	a.check = a.control("BUTTON", "", tabStop, 0, cmdCheck)
	a.back = a.control("BUTTON", "", tabStop, 0, cmdBack)
	// A screen reader takes the text in front of a control for its name. These two are
	// empty in size, because everybody else can see what the controls are.
	a.labels[0] = a.control("STATIC", "", 0, 0, 0)
	a.span = a.control("COMBOBOX", "", tabStop|0x3, 0, idRange)
	a.labels[1] = a.control("STATIC", "", 0, 0, 0)
	const report, oneAtATime, keepSelection, noSort = 0x1, 0x4, 0x8, 0x8000
	a.list = a.control("SysListView32", "", tabStop|report|oneAtATime|keepSelection|noSort, 0, idList)
	a.tabs = a.control("SysTabControl32", "", tabStop|0x04000000, 0, idTabs) // after the list, because it lies behind it
	a.status = a.control("msctls_statusbar32", "", 0x100, 0, idStatus)
	const fullRow, tips, buffered = 0x20, 0x400, 0x10000
	user("SendMessageW", a.list, 0x1036, 0, fullRow|tips|buffered)
	for _, c := range a.labels[:2] {
		user("MoveWindow", c, 0, 0, 0, 0, 0)
	}
	for _, c := range []uintptr{a.tabs, a.status, a.list} {
		adopt(c)
	}
	a.dress()
	a.wear()
	a.name()
	a.layout()
}

// dress makes fonts and icons for the resolution of the screen.
func (a *app) dress() {
	for _, old := range []uintptr{a.fontBody, a.fontHead, a.fontSmall, a.fontMenu} {
		if old != 0 {
			gdi("DeleteObject", old)
		}
	}
	var m metrics
	m.size = uint32(unsafe.Sizeof(m))
	const nonClientMetrics = 0x29
	if user("SystemParametersInfoForDpi", nonClientMetrics, uintptr(m.size), ptr(&m), 0, uintptr(a.dpi)) == 0 {
		user("SystemParametersInfoW", nonClientMetrics, uintptr(m.size), ptr(&m), 0)
	}
	a.fontMenu = gdi("CreateFontIndirectW", ptr(&m.menu))
	f := m.message // the font that this Windows uses for its own messages
	a.fontBody = gdi("CreateFontIndirectW", ptr(&f))
	f.height = f.height * 4 / 3
	a.fontHead = gdi("CreateFontIndirectW", ptr(&f))
	f = m.message
	f.height = f.height * 11 / 12
	a.fontSmall = gdi("CreateFontIndirectW", ptr(&f))
	for _, c := range []uintptr{a.check, a.back, a.span, a.tabs, a.list, a.status} {
		user("SendMessageW", c, msgSetFont, a.fontBody, 1)
	}
	for i, c := range a.words {
		user("SendMessageW", c, msgSetFont, a.fontOf(i), 1)
	}
	for i, id := range []uintptr{view.Fine: 32516, view.Slight: 32516, view.Noticeable: 32515, view.Severe: 32513} { // the signs that every program shows
		for size, icons := range []*[4]uintptr{&a.smallIcons, &a.icons} {
			if icons[i] != 0 {
				user("DestroyIcon", icons[i])
			}
			icons[i] = 0
			call(comctl32, "LoadIconWithScaleDown", 0, id, a.px(16+16*size), a.px(16+16*size), ptr(&icons[i]))
		}
	}
	old := a.images
	a.images = call(comctl32, "ImageList_Create", a.px(16), a.px(16), 0x21, uintptr(len(a.smallIcons)), 0)
	for _, icon := range a.smallIcons {
		call(comctl32, "ImageList_ReplaceIcon", a.images, -1, icon)
	}
	user("SendMessageW", a.list, 0x1003, 1, a.images)
	if old != 0 {
		call(comctl32, "ImageList_Destroy", old)
	}
}

// entry is one line of a menu. Without a caption it is a line between others.
type entry struct {
	id      int
	caption string
	on      bool
	one     bool // only one of its group can be on
	more    []entry
}

func menuOf(entries []entry, menu uintptr) uintptr {
	for _, e := range entries {
		const popup, separator, checked, round = 0x10, 0x800, 0x8, 0x200
		flags, id := 0, uintptr(e.id)
		switch {
		case e.more != nil:
			flags, id = popup, menuOf(e.more, user("CreatePopupMenu"))
		case e.caption == "":
			flags = separator
		}
		if e.on {
			flags |= checked
		}
		if e.one {
			flags |= round
		}
		user("AppendMenuW", menu, flags, id, ptr(wide(e.caption)))
	}
	return menu
}

func (a *app) menu() uintptr {
	line := entry{}
	periods := []entry{}
	for i, minutes := range view.Spans {
		periods = append(periods, entry{id: cmdSpan + i, caption: a.spanName(minutes), on: i == a.spanIndex(), one: true})
	}
	look, language := a.settings.Look, a.settings.Language
	periods = append(periods, line,
		entry{id: cmdBack, caption: a.tr("&Back to the current state") + "\tEsc"}, line,
		entry{caption: a.tr("A&ppearance"), more: []entry{
			{id: cmdLookSystem, caption: a.tr("Like &Windows"), on: look == "", one: true},
			{id: cmdLookLight, caption: a.tr("&Light"), on: look == "light", one: true},
			{id: cmdLookDark, caption: a.tr("&Dark"), on: look == "dark", one: true},
		}},
		entry{id: cmdTray, caption: a.tr("Minimise to the notification &area"), on: !a.settings.TaskbarOnly},
		entry{id: cmdNotify, caption: a.tr("&Notify me after a severe slowdown"), on: !a.settings.Quiet})
	languages := []entry{{id: cmdSystemLanguage, caption: a.tr("&System language"), on: language == "", one: true}, line}
	for i, l := range speak.Languages() {
		languages = append(languages, entry{id: cmdLanguage + i, caption: l.Own, on: language == l.Tag, one: true})
	}
	return menuOf([]entry{
		{caption: a.tr("&File"), more: []entry{
			{id: cmdCheck, caption: a.tr("&Check now") + "\tF5"},
			{id: cmdCopy, caption: a.tr("Copy &report") + "\tCtrl+C"}, line,
			{id: cmdLogin, caption: a.tr("Start at &login...")}, line,
			{id: cmdForget, caption: a.tr("&Delete the record...")}, line,
			{id: cmdExit, caption: a.tr("E&xit")},
		}},
		{caption: a.tr("&View"), more: periods},
		{caption: a.tr("&Language"), more: languages},
		{caption: a.tr("&Help"), more: []entry{{id: cmdAbout, caption: a.tr("&About lagbox")}}},
	}, user("CreateMenu"))
}

// name writes every caption in the chosen language.
func (a *app) name() {
	menu := a.menu()
	old := user("GetMenu", a.window)
	user("SetMenu", a.window, menu)
	if old != 0 {
		user("DestroyMenu", old)
	}

	user("SetWindowTextW", a.check, ptr(wide(a.tr("&Check now"))))
	user("SetWindowTextW", a.back, ptr(wide(a.tr("&Back to now"))))
	user("SendMessageW", a.span, 0x14B, 0, 0)
	for _, minutes := range view.Spans {
		user("SendMessageW", a.span, 0x143, 0, ptr(wide(a.spanName(minutes))))
	}
	a.shownSpan = a.spanIndex()
	user("SendMessageW", a.span, 0x14E, uintptr(a.shownSpan), 0)
	user("SetWindowTextW", a.labels[0], ptr(wide(a.tr("Period shown"))))
	user("SendMessageW", a.tabs, 0x1309, 0, 0)
	a.captions = []string{a.tr("Recorded events"), a.tr("Measurements"), a.tr("Windows event log")}
	for i, caption := range a.captions {
		t := tabItem{mask: 1, text: wide(caption)}
		user("SendMessageW", a.tabs, 0x133E, uintptr(i), ptr(&t))
	}
	user("SendMessageW", a.tabs, 0x130C, uintptr(a.page), 0)
	a.columns()
	a.fill()
	a.statusLine()
}

func (a *app) spanIndex() int {
	chosen := a.settings.Minutes
	if !slices.Contains(view.Spans, chosen) {
		a.watcher.See(func(s *watch.State) { chosen = s.History.Span() })
	}
	return slices.Index(view.Spans, chosen)
}

func (a *app) spanName(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf(a.tr("Last %d minutes"), minutes)
	}
	if minutes == 60 {
		return a.tr("Last hour")
	}
	return fmt.Sprintf(a.tr("Last %d hours"), minutes/60)
}
