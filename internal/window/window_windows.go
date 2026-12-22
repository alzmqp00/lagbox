package window

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/look"
	"github.com/alzmqp00/lagbox/internal/notes"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

var className = "lagbox" // the tests use another one, because lagbox may be running

var taskbarIsNew uint32 // the message that Windows sends when the taskbar has been started again

// Commands of the menu and numbers of the controls.
const (
	cmdCheck = 100 + iota
	cmdCopy
	cmdForget
	cmdExit
	cmdTray
	cmdSystemLanguage
	cmdAbout
	cmdOpen
	cmdBack
	cmdLookSystem
	cmdLookLight
	cmdLookDark
	cmdNotify
	cmdLogin
	cmdSpan     = 150 // followed by one for each span
	cmdLanguage = 170 // followed by one for each language
)

const (
	idRange = 200 + iota
	idTabs
	idList
	idStatus
)

const (
	pageEpisodes = iota
	pageValues
	pageEvents
)

// app is the one window of this program.
type app struct {
	folder, version string
	settings        settings.Settings
	text            view.Text

	window, check, back, span, tabs, list, status uintptr
	focus                                         uintptr    // the control that had the keyboard last
	words, labels                                 [5]uintptr // the answer; names for screen readers
	said                                          [5]string  // what the words are at the moment
	captions                                      []string   // of the tabs
	bar                                           [2]string  // the texts of the status bar
	fontBody, fontHead, fontSmall, fontMenu       uintptr
	icons, smallIcons                             [4]uintptr // by view.Degree
	images                                        uintptr
	dpi                                           int
	dark                                          bool
	colours                                       colours
	brush                                         uintptr     // paints the background
	sign                                          view.Degree // of the answer that is shown
	graph                                         rect        // where the lines are, in pixels
	hover                                         int         // the pixel below the mouse, or -1
	hidden                                        bool
	shownSpan                                     int // the index of the span in the box

	page      int
	filling   bool // the list is being filled, so its messages are not from a person
	checking  bool
	rows      []diagnose.Episode // what the list shows
	current   []diagnose.Verdict // of the last check
	checked   time.Time
	failed    error             // why there is no answer yet
	selection *diagnose.Episode // an episode of the past instead of the current state
	warned    time.Time         // slowdowns until then need no message any more
	told      *diagnose.Episode // what the last message was about

	watcher *watch.Watcher // measures and records all the time

	mu          sync.Mutex // guards what follows; it comes from other goroutines
	notes       []notes.Note
	notesRead   time.Time
	notesFailed bool
	news        news
}

// news is what has arrived since the window was painted.
type news struct {
	history, notes bool
	verdicts       []diagnose.Verdict
	last           sample.Snapshot // that belongs to the verdicts
	failed         error
}

var the *app

// Run shows the window until somebody closes it. Hidden starts it next to the clock.
func Run(folder, version string, hidden bool) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	call(kernel32, "FreeConsole") // the one that Windows opened for a double click
	const perMonitor = -4
	user("SetProcessDpiAwarenessContext", perMonitor)
	if other := user("FindWindowW", ptr(wide(className)), 0); other != 0 {
		if !hidden { // a start at login must not open a window
			var process uint32
			user("GetWindowThreadProcessId", other, ptr(&process))
			user("AllowSetForegroundWindow", uintptr(process)) // otherwise it may open behind the others
			user("PostMessageW", other, msgShow, 0, 0)
		}
		return nil
	}

	a := &app{folder: folder, version: version, settings: settings.Load(folder), hover: -1, warned: time.Now()}
	taskbarIsNew = uint32(user("RegisterWindowMessageW", ptr(wide("TaskbarCreated"))))
	the = a
	a.speak()
	controls := struct{ size, which uint32 }{8, 1 | 4 | 8} // lists, status bars, tabs
	call(comctl32, "InitCommonControlsEx", ptr(&controls))
	instance := call(kernel32, "GetModuleHandleW", 0)
	icon := user("LoadIconW", instance, 1)
	if icon == 0 {
		icon = user("LoadIconW", 0, 32512)
	}
	class := windowClass{
		procedure: syscall.NewCallback(procedure), instance: instance, icon: icon,
		cursor: user("LoadCursorW", 0, 32512), name: wide(className),
	}
	class.size = uint32(unsafe.Sizeof(class))
	if user("RegisterClassExW", ptr(&class)) == 0 {
		return errors.New("Windows did not accept the window")
	}
	defer user("UnregisterClassW", ptr(wide(className)), instance)
	const overlapped, clipChildren, anywhere = 0x00CF0000, 0x02000000, 0x80000000
	a.window = user("CreateWindowExW", 0, ptr(wide(className)), ptr(wide("lagbox")), overlapped|clipChildren, anywhere, anywhere, 100, 100, 0, 0, instance, 0)
	if a.window == 0 {
		return errors.New("Windows did not open the window")
	}
	a.dpi = max(int(user("GetDpiForWindow", a.window)), 96)
	a.place()
	a.watcher = watch.Start(folder, func() {
		a.mu.Lock()
		a.news.history = true
		a.mu.Unlock()
		a.tell()
	})
	a.dress()
	a.colour()
	a.build()
	if !a.tray(true) { // the taskbar may still be starting, just as we do
		user("SetTimer", a.window, trayTimer, 3000, 0)
	}
	a.hidden = hidden && !a.settings.TaskbarOnly
	if !a.hidden {
		show := uintptr(1)
		if hidden {
			show = 7 // minimised, without taking the keyboard away from anybody
		}
		user("ShowWindow", a.window, show)
	}

	go a.readNotes()
	a.startCheck()

	var m message
	for int32(user("GetMessageW", ptr(&m), 0, 0, 0)) > 0 {
		if m.number == msgKeyDown && a.key(m.w) {
			continue
		}
		if user("IsDialogMessageW", a.window, ptr(&m)) == 0 {
			user("TranslateMessage", ptr(&m))
			user("DispatchMessageW", ptr(&m))
		}
	}
	a.watcher.Stop()
	return nil
}

func (a *app) px(n int) int { return n * a.dpi / 96 }

// room is the part of the screen that the taskbar leaves free.
func (a *app) room() rect {
	screen := struct {
		size      uint32
		all, free rect
		flags     uint32
	}{size: 40}
	const nearest = 2
	if user("GetMonitorInfoW", user("MonitorFromWindow", a.window, nearest), ptr(&screen)) == 0 {
		return rect{0, 0, 1 << 14, 1 << 14}
	}
	return screen.free
}

// place gives the window its size, which a small screen with large letters may not have.
func (a *app) place() {
	room := a.room()
	var r rect
	user("GetWindowRect", a.window, ptr(&r))
	w, h := min(int32(a.px(860)), int32(room.w())), min(int32(a.px(620)), int32(room.h()))
	x, y := max(min(r.left, room.right-w), room.left), max(min(r.top, room.bottom-h), room.top)
	const keepOrder, quietly = 0x4, 0x10
	user("SetWindowPos", a.window, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(h), keepOrder|quietly)
}

func (a *app) speak() {
	l, err := speak.Choose(a.settings.Language)
	if err != nil {
		l, _ = speak.Choose("")
	}
	a.text = view.Text{Language: l}
}

func (a *app) tr(english string) string { return a.text.Words(english) }

func (a *app) readNotes() {
	found, err := notes.Since(time.Now().Add(-90 * 24 * time.Hour))
	a.mu.Lock()
	a.notes, a.notesRead, a.notesFailed, a.news.notes = found, time.Now(), err != nil, true
	a.mu.Unlock()
	a.tell()
}

func (a *app) startCheck() {
	if a.checking {
		return
	}
	a.checking, a.selection = true, nil
	if focus := user("GetFocus"); focus == a.check || focus == a.back {
		user("SetFocus", a.list) // the first one is disabled, and the other one disappears
	}
	user("EnableWindow", a.check, 0)
	a.fill()
	a.layout()
	go func() {
		verdicts, seen, err := look.Now(a.folder, 3)
		var last sample.Snapshot
		if err == nil {
			last = seen[len(seen)-1]
		}
		a.mu.Lock()
		if err == nil {
			a.news.verdicts, a.news.last = verdicts, last
		}
		a.news.failed = err
		a.mu.Unlock()
		a.tell()
	}()
}

// tell wakes the thread of the window. PostMessage is safe from every thread.
var post = user32.NewProc("PostMessageW")

func (a *app) tell() { post.Call(a.window, msgNews, 0, 0) }

// arrived shows what is new.
func (a *app) arrived() {
	a.mu.Lock()
	n := a.news
	a.news = news{}
	a.mu.Unlock()
	if n.verdicts != nil || n.failed != nil {
		a.checking = false
		user("EnableWindow", a.check, 1)
		a.failed = n.failed
		if n.verdicts != nil {
			a.current, a.checked = n.verdicts, time.Now()
			a.watcher.See(func(s *watch.State) { s.Last = n.last })
		}
		a.layout()
	}
	if a.spanIndex() != a.shownSpan { // it has chosen a longer one by itself
		a.name()
	}
	switch {
	case a.page == pageEpisodes && n.history, a.page == pageValues && (n.history || n.verdicts != nil), a.page == pageEvents && n.notes:
		a.fill()
	}
	a.statusLine()
	a.repaint()
	if n.history {
		a.warn()
	}
}

func (a *app) choose(e *diagnose.Episode) {
	if e == nil && a.selection == nil {
		return
	}
	if e == nil && user("GetFocus") == a.back {
		user("SetFocus", a.list) // the button disappears
	}
	a.selection = e
	a.layout()
	switch a.page {
	case pageValues:
		a.fill()
	case pageEpisodes:
		a.filling = true
		a.mark()
		a.filling = false
	}
}

func (a *app) key(k uintptr) bool {
	const f5, letterC, control, escape, droppedDown = 0x74, 0x43, 0x11, 0x1B, 0x157
	switch {
	case k == escape && user("SendMessageW", a.span, droppedDown, 0, 0) != 0:
		return false // it closes the list first
	case k == escape:
		a.choose(nil)
	case k == f5:
		a.startCheck()
	case k == letterC && user("GetKeyState", control)&0x8000 != 0:
		a.copy()
	default:
		return false
	}
	return true
}

func (a *app) command(id int) {
	switch id {
	case cmdCheck:
		a.startCheck()
	case cmdCopy:
		a.copy()
	case cmdForget:
		a.forget()
	case cmdExit:
		user("DestroyWindow", a.window)
	case cmdTray:
		a.change(func(s *settings.Settings) { s.TaskbarOnly = !a.settings.TaskbarOnly })
	case cmdNotify:
		a.change(func(s *settings.Settings) { s.Quiet = !a.settings.Quiet })
	case cmdLogin:
		a.explainLogin()
	case cmdSystemLanguage:
		a.setLanguage("")
	case cmdAbout:
		a.say(fmt.Sprintf(a.tr("lagbox %s\n\nExplains why a computer is slow, also after the fact.\n\nIt does not use the network, changes nothing on the computer and needs no administrator rights. The record holds program names and numbers only.\n\nLicence: MIT\ngithub.com/alzmqp00/lagbox"), a.version), 0x40)
	case cmdOpen:
		a.show()
	case cmdBack:
		a.choose(nil)
	case cmdLookSystem, cmdLookLight, cmdLookDark:
		a.change(func(s *settings.Settings) { s.Look = map[int]string{cmdLookLight: "light", cmdLookDark: "dark"}[id] })
		a.recolour()
	default:
		if i := id - cmdSpan; i >= 0 && i < len(view.Spans) {
			a.setSpan(i)
		}
		if i, all := id-cmdLanguage, speak.Languages(); i >= 0 && i < len(all) {
			a.setLanguage(all[i].Tag)
		}
	}
}

func (a *app) setSpan(i int) {
	a.change(func(s *settings.Settings) { s.Minutes = view.Spans[i] })
	a.repaint()
}

func (a *app) setLanguage(tag string) {
	a.change(func(s *settings.Settings) { s.Language = tag })
}

// change makes one choice, and shows the ones that were made elsewhere meanwhile as well.
func (a *app) change(choice func(s *settings.Settings)) {
	before := a.settings
	var err error
	if a.settings, err = settings.Change(a.folder, a.settings, choice); a.settings.Language != before.Language {
		a.speak()
		defer a.layout()
	}
	a.name()
	if err != nil {
		a.say(err.Error(), 0x30)
	}
}

func (a *app) say(s string, kind uintptr) uintptr {
	return user("MessageBoxW", a.window, ptr(wide(s)), ptr(wide("lagbox")), kind)
}

func (a *app) copy() {
	v := diagnose.Verdict{}
	switch {
	case a.selection != nil:
		v = a.selection.Verdict
	case len(a.current) > 0:
		v = a.current[0]
	}
	var s string
	a.watcher.See(func(now *watch.State) {
		last := now.Last
		if a.selection != nil {
			last = sample.Snapshot{}
		}
		s = a.text.Report(v, a.shown().When, last, now.History.Episodes, a.version)
	})
	u, err := syscall.UTF16FromString(s)
	if err != nil || user("OpenClipboard", a.window) == 0 {
		return
	}
	defer user("CloseClipboard")
	user("EmptyClipboard")
	size := uintptr(2 * len(u))
	memory := call(kernel32, "GlobalAlloc", 2, size)
	to := call(kernel32, "GlobalLock", memory)
	if to == 0 {
		return
	}
	copy(unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&to))), len(u)), u)
	call(kernel32, "GlobalUnlock", memory)
	user("SetClipboardData", 13, memory)
	a.setStatus(0, a.tr("The report has been copied."))
}

// forget deletes the record after a question.
func (a *app) forget() {
	const question, yes = 0x4 | 0x20 | 0x100, 6
	if a.say(a.tr("Delete everything that has been recorded so far? This cannot be undone."), question) != yes {
		return
	}
	if err := a.watcher.Clear(); err != nil {
		a.say(a.tr("The record is in use by another lagbox. Close that one first."), 0x30)
		return
	}
	a.selection = nil
	a.fill()
	a.layout()
}

// pointed returns the episode below a place in the graph.
func (a *app) pointed(x int32) *diagnose.Episode {
	to := time.Now()
	span := time.Duration(view.Spans[a.spanIndex()]) * time.Minute
	at := to.Add(-span + time.Duration(float64(span)*float64(x-a.graph.left)/float64(max(a.graph.w(), 1))))
	near := span / time.Duration(max(a.graph.w(), 1)) * time.Duration(a.px(4))
	var found *diagnose.Episode
	a.watcher.See(func(s *watch.State) {
		for _, e := range s.History.Episodes {
			if at.Before(e.From.Add(-near)) || at.After(e.To.Add(near)) {
				continue
			}
			if found == nil || e.Verdict.Weight > found.Verdict.Weight { // several can overlap
				found = &e
			}
		}
	})
	return found
}

func inside(r rect, x, y int32) bool {
	return x >= r.left && x < r.right && y >= r.top && y < r.bottom
}

func procedure(window uintptr, number uint32, w, l uintptr) uintptr {
	a := the
	other := func() uintptr { return user("DefWindowProcW", window, uintptr(number), w, l) }
	if a.window == 0 || a.list == 0 {
		return other()
	}
	if number == taskbarIsNew && number != 0 { // it has forgotten all icons
		a.tray(true)
		return 0
	}
	x, y := int32(int16(l)), int32(int16(l>>16))
	switch number {
	case msgPaint:
		a.paint()
	case msgPrintClient: // somebody wants a picture of the window
		a.paintOn(w)
	case msgErase:
		return 1
	case msgSize:
		if w != 1 { // not when it is minimised
			a.layout()
		}
	case msgTimer:
		if w == trayTimer && a.tray(true) {
			user("KillTimer", window, trayTimer)
		}
	case msgActivate:
		if focus := user("GetFocus"); w&0xFFFF == 0 && user("IsChild", window, focus) != 0 {
			a.focus = focus // for the time when somebody comes back
		}
		return other()
	case msgFocus: // nobody can type anything into the window itself
		if a.focus == 0 || user("IsWindowVisible", a.focus) == 0 {
			a.focus = a.list
		}
		user("SetFocus", a.focus)
	case msgMinMax:
		sizes := (*[5]position)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		room := a.room()
		sizes[3] = position{min(int32(a.px(640)), int32(room.w())), min(int32(a.px(520)), int32(room.h()))}
	case msgNewDPI:
		a.dpi = int(w & 0xFFFF)
		r := *(*rect)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		a.dress()
		user("SetWindowPos", window, 0, uintptr(r.left), uintptr(r.top), uintptr(r.w()), uintptr(r.h()), 0x4|0x10)
		a.columns()
		a.fill()
		a.layout()
	case msgColours, msgSettings: // somebody has chosen other colours in Windows
		if a.dark != a.wantsDark() || number == msgColours {
			a.recolour()
		}
		return other()
	case msgColourEdit, msgColourList, msgColourButton, msgColourText:
		return a.colourOf(w, l)
	case msgMenuBar, msgMenuItem:
		if !a.dark {
			return other()
		}
		a.paintMenu(number, l)
	case msgFrame, msgFrameActive:
		result := other()
		if a.dark {
			a.hideMenuLine()
		}
		return result
	case msgCommand:
		id, code := int(w&0xFFFF), int(w>>16&0xFFFF)
		if id == idRange {
			if code == 1 {
				a.setSpan(int(user("SendMessageW", a.span, 0x147, 0, 0)))
			}
			return 0
		}
		a.command(id)
	case msgSysCommand:
		const minimise = 0xF020
		if w&0xFFF0 == minimise && !a.settings.TaskbarOnly {
			a.hidden = true
			user("ShowWindow", window, 0)
			a.tellAboutTray()
			return 0
		}
		return other()
	case msgNotify:
		h := (*header)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		const tabChanged, itemChanged, emptyText = -551, -101, -187
		switch {
		case h.from == a.list && h.code == emptyText && a.page != pageValues:
			e := (*emptyList)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
			s := a.tr("No slowdown has been recorded. Minimise the window to keep recording, and return after the next slowdown.")
			if a.page == pageEvents {
				a.mu.Lock()
				s = a.tr(view.NoNotes(!a.notesRead.IsZero(), a.notesFailed))
				a.mu.Unlock()
			}
			u, _ := syscall.UTF16FromString(s)
			copy(e.markup[:len(e.markup)-1], u)
			e.flags = 1 // in the middle
			return 1
		case h.from == a.tabs && h.code == tabChanged:
			a.page = int(user("SendMessageW", a.tabs, 0x130B, 0, 0))
			if a.page == pageEvents {
				a.mu.Lock()
				old := !a.notesRead.IsZero() && time.Since(a.notesRead) > time.Minute
				a.mu.Unlock()
				if old { // something may have been added since
					go a.readNotes()
				}
			}
			a.filling = true
			user("SendMessageW", a.list, 0x1009, 0, 0)
			a.columns()
			a.fill()
		case h.from == a.list && h.code == itemChanged && a.page == pageEpisodes && !a.filling:
			c := (*listChange)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
			const selected = 2
			if c.newState&selected != 0 && c.oldState&selected == 0 && c.item >= 0 && int(c.item) < len(a.rows) {
				e := a.rows[c.item]
				a.choose(&e)
			}
		}
		return other()
	case msgMouseMove:
		hover := -1
		if inside(a.graph, x, y) {
			hover = int(x - a.graph.left)
			track := struct {
				size, flags uint32
				window      uintptr
				time        uint32
			}{size: 24, flags: 2, window: window}
			user("TrackMouseEvent", ptr(&track))
		}
		if hover != a.hover {
			a.hover = hover
			a.repaint()
		}
	case msgLeave:
		a.hover = -1
		a.repaint()
	case msgLeftDown:
		if !inside(a.graph, x, y) {
			return other()
		}
		if e := a.pointed(x); e != nil {
			a.choose(e)
		}
	case msgNews:
		a.arrived()
	case msgTray:
		switch l & 0xFFFF {
		case msgLeftDown:
			a.show()
		case 0x0205: // right button
			a.trayMenu()
		case balloonClicked:
			a.answerBalloon()
		}
	case msgShow:
		a.show()
	case msgClose:
		user("DestroyWindow", window)
	case msgDestroy:
		clear(before)
		n := notifyIcon{window: window, id: 1}
		n.size = uint32(unsafe.Sizeof(n))
		call(shell32, "Shell_NotifyIconW", 2, ptr(&n))
		user("PostQuitMessage", 0)
	default:
		return other()
	}
	return 0
}
