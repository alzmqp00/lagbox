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
	"github.com/alzmqp00/lagbox/internal/recorder"
	"github.com/alzmqp00/lagbox/internal/sample"
	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/view"
)

var className = "lagbox" // the tests use another one, because lagbox may be running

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
	selection *diagnose.Episode // an episode of the past instead of the current state

	mu       sync.Mutex // guards what follows; it comes from other goroutines
	history  view.History
	last     sample.Snapshot
	notes    []notes.Note
	news     news
	recorded string // who records: "", "here" or "elsewhere"

	clear chan chan error // asks the one who records to delete everything
}

// news is what has arrived since the window was painted.
type news struct {
	history, notes bool
	verdicts       []diagnose.Verdict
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
		user("PostMessageW", other, msgShow, 0, 0)
		return nil
	}

	a := &app{folder: folder, version: version, settings: settings.Load(folder), hover: -1, clear: make(chan chan error)}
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
	user("SetWindowPos", a.window, 0, 0, 0, a.px(860), a.px(620), 0x2|0x4|0x10)
	a.dress()
	a.colour()
	a.build()
	a.tray(true)
	a.hidden = hidden && !a.settings.TaskbarOnly
	if !a.hidden {
		show := uintptr(1)
		if hidden {
			show = 7 // minimised, without taking the keyboard away from anybody
		}
		user("ShowWindow", a.window, show)
	}

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { a.watch(stop); close(done) }()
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
	close(stop)
	<-done // the record has to be closed properly
	return nil
}

func (a *app) px(n int) int { return n * a.dpi / 96 }

func (a *app) speak() {
	l, err := speak.Choose(a.settings.Language)
	if err != nil {
		l, _ = speak.Choose("")
	}
	a.text = view.Text{Language: l}
}

func (a *app) tr(english string) string { return a.text.Words(english) }

const every = 5 * time.Second

// watch measures all the time, and writes the record unless another lagbox does.
func (a *app) watch(stop <-chan struct{}) {
	var box *recorder.Writer
	who := "elsewhere"
	open := func() {
		if b, err := recorder.Open(a.folder); err == nil {
			// A full disk must not end the recording, it is a moment to remember.
			box, who = b.InBackground(func(error) {}), "here"
		} else if !errors.Is(err, recorder.ErrRecording) {
			who = ""
		}
	}
	open()
	defer func() {
		if box != nil {
			box.Close()
		}
	}()
	record, _ := recorder.Between(a.folder, time.Now().Add(-view.Kept), time.Now())
	a.mu.Lock()
	a.history.Load(record)
	a.recorded, a.news.history = who, true
	a.mu.Unlock()
	record = nil
	a.tell()

	sample.StayInMemory()
	r, err := sample.Open()
	if err != nil {
		a.mu.Lock()
		a.news.failed = err
		a.mu.Unlock()
		a.tell()
		return
	}
	defer r.Close()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for i := 1; ; i++ {
		select {
		case <-stop:
			return
		case answer := <-a.clear:
			err := recorder.ErrRecording // by another one, which would go on writing
			if box != nil {
				err = box.Clear()
			}
			if err == nil {
				a.mu.Lock()
				a.history = view.History{}
				a.mu.Unlock()
			}
			answer <- err
			continue
		case <-tick.C:
		}
		s, err := r.Read()
		if err != nil {
			continue
		}
		if box != nil {
			box.Add(s)
		} else if i%12 == 0 {
			open()
		}
		a.mu.Lock()
		a.history.Add(s)
		if i%4 == 0 {
			a.history.Examine()
		}
		a.last, a.recorded, a.news.history = s, who, true
		a.mu.Unlock()
		a.tell()
	}
}

func (a *app) readNotes() {
	found, _ := notes.Since(time.Now().Add(-90 * 24 * time.Hour))
	a.mu.Lock()
	a.notes, a.news.notes = found, true
	a.mu.Unlock()
	a.tell()
}

func (a *app) startCheck() {
	if a.checking {
		return
	}
	a.checking, a.selection = true, nil
	user("EnableWindow", a.check, 0)
	a.fill()
	a.layout()
	go func() {
		verdicts, last, err := look.Now(a.folder, 3)
		a.mu.Lock()
		if err == nil {
			a.news.verdicts, a.last = verdicts, last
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
		if n.verdicts != nil {
			a.current, a.checked = n.verdicts, time.Now()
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
}

func (a *app) choose(e *diagnose.Episode) {
	if e == nil && a.selection == nil {
		return
	}
	if e == nil && user("GetFocus") == a.back {
		user("SetFocus", a.check) // the other button disappears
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
	const f5, letterC, control, escape = 0x74, 0x43, 0x11, 0x1B
	switch {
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
		a.settings.TaskbarOnly = !a.settings.TaskbarOnly
		a.save()
		a.name()
	case cmdSystemLanguage:
		a.setLanguage("")
	case cmdAbout:
		a.say(fmt.Sprintf(a.tr("lagbox %s\n\nExplains why a computer is slow, also after the fact.\n\nIt does not use the network, changes nothing on the computer and needs no administrator rights. The record holds program names and numbers only.\n\nLicence: MIT\ngithub.com/alzmqp00/lagbox"), a.version), 0x40)
	case cmdOpen:
		a.show()
	case cmdBack:
		a.choose(nil)
	case cmdLookSystem, cmdLookLight, cmdLookDark:
		a.settings.Look = map[int]string{cmdLookLight: "light", cmdLookDark: "dark"}[id]
		a.save()
		a.recolour()
		a.name()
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
	a.settings.Minutes = view.Spans[i]
	a.save()
	a.name()
	a.repaint()
}

func (a *app) setLanguage(tag string) {
	a.settings.Language = tag
	a.save()
	a.speak()
	a.name()
	a.layout()
}

func (a *app) save() {
	if err := settings.Save(a.folder, a.settings); err != nil {
		a.say(err.Error(), 0x30)
	}
}

func (a *app) say(s string, kind uintptr) uintptr {
	return user("MessageBoxW", a.window, ptr(wide(s)), ptr(wide("lagbox")), kind)
}

func (a *app) copy() {
	when, v, _ := a.shown()
	a.mu.Lock()
	last := a.last
	if a.selection != nil {
		last = sample.Snapshot{}
	}
	s := a.text.Report(v, when, last, a.history.Episodes, a.version)
	a.mu.Unlock()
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
	answer := make(chan error, 1)
	select {
	case a.clear <- answer:
	case <-time.After(3 * time.Second): // it has not started yet, or could not
		return
	}
	if err := <-answer; err != nil {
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
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.history.Episodes {
		if e := a.history.Episodes[i]; !at.Before(e.From.Add(-near)) && !at.After(e.To.Add(near)) {
			return &e
		}
	}
	return nil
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
	x, y := int32(int16(l)), int32(int16(l>>16))
	switch number {
	case msgPaint:
		a.paint()
	case msgErase:
		return 1
	case msgSize:
		if w != 1 { // not when it is minimised
			a.layout()
		}
	case msgMinMax:
		sizes := (*[5]position)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
		sizes[3] = position{int32(a.px(640)), int32(a.px(520))}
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
				s = a.tr("Windows has recorded no overheating, crashes or disk errors in the last three months.")
			}
			u, _ := syscall.UTF16FromString(s)
			copy(e.markup[:len(e.markup)-1], u)
			e.flags = 1 // in the middle
			return 1
		case h.from == a.tabs && h.code == tabChanged:
			a.page = int(user("SendMessageW", a.tabs, 0x130B, 0, 0))
			a.filling = true
			user("SendMessageW", a.list, 0x1009, 0, 0)
			a.columns()
			a.fill()
		case h.from == a.list && h.code == itemChanged && a.page == pageEpisodes && !a.filling:
			c := (*listChange)(*(*unsafe.Pointer)(unsafe.Pointer(&l)))
			const selected = 2
			if c.newState&selected != 0 && c.oldState&selected == 0 && int(c.item) < len(a.rows) {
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
