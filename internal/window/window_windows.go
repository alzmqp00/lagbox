package window

import (
	"errors"
	"fmt"
	"math"
	"runtime"
	"slices"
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
	cmdEnglish
	cmdChinese
	cmdAbout
	cmdOpen
	cmdBack
	cmdSpan // followed by one for each span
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
	text            text

	window, check, back, span, tabs, list, status uintptr
	fontBody, fontHead, fontSmall                 uintptr
	icons, smallIcons                             [4]uintptr // by degree
	images                                        uintptr
	dpi                                           int
	graph                                         rect // where the lines are, in pixels
	hover                                         int  // the pixel below the mouse, or -1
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
	history  history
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
		cursor: user("LoadCursorW", 0, 32512), background: 5 + 1, name: wide(className),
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
	a.build(instance)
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
	a.text = text{l}
}

func (a *app) tr(english string) string { return a.text.Words(english) }

// ------------------------------------------------------------------ measuring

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
	record, _ := recorder.Between(a.folder, time.Now().Add(-kept), time.Now())
	a.mu.Lock()
	a.history.load(record)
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
				a.history = history{}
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
		a.history.add(s)
		if i%4 == 0 {
			a.history.examine()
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

// ------------------------------------------------------------------ building

func (a *app) control(class, caption string, style, extended uintptr, id int) uintptr {
	return user("CreateWindowExW", extended, ptr(wide(class)), ptr(wide(caption)), childVisible|style, 0, 0, 10, 10, a.window, uintptr(id), 0, 0)
}

func (a *app) build(instance uintptr) {
	a.check = a.control("BUTTON", "", tabStop, 0, cmdCheck)
	a.back = a.control("BUTTON", "", tabStop, 0, cmdBack)
	a.span = a.control("COMBOBOX", "", tabStop|0x3, 0, idRange)
	a.tabs = a.control("SysTabControl32", "", tabStop|0x04000000, 0, idTabs)
	const report, oneAtATime, keepSelection, noSort = 0x1, 0x4, 0x8, 0x8000
	a.list = a.control("SysListView32", "", tabStop|report|oneAtATime|keepSelection|noSort, 0, idList)
	a.status = a.control("msctls_statusbar32", "", 0x100, 0, idStatus)
	const fullRow, tips, buffered = 0x20, 0x400, 0x10000
	user("SendMessageW", a.list, 0x1036, 0, fullRow|tips|buffered)
	call(uxtheme, "SetWindowTheme", a.list, ptr(wide("Explorer")), 0)
	a.dress()
	a.name()
	a.layout()
}

// dress makes fonts and icons for the resolution of the screen.
func (a *app) dress() {
	for _, old := range []uintptr{a.fontBody, a.fontHead, a.fontSmall} {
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
	for i, id := range []uintptr{fine: 32516, slight: 32516, noticeable: 32515, severe: 32513} { // the signs that every program shows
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

// name writes every caption in the chosen language.
func (a *app) name() {
	menu := user("CreateMenu")
	part := func(title string, items ...any) {
		sub := user("CreatePopupMenu")
		for i := 0; i < len(items); i += 3 {
			id, caption, on := items[i].(int), items[i+1].(string), items[i+2].(bool)
			flags := uintptr(0)
			if caption == "" {
				flags = 0x800
			}
			if on {
				flags |= 0x8
			}
			user("AppendMenuW", sub, flags, uintptr(id), ptr(wide(caption)))
		}
		user("AppendMenuW", menu, 0x10, sub, ptr(wide(title)))
	}
	part(a.tr("&File"),
		cmdCheck, a.tr("&Check now")+"\tF5", false,
		cmdCopy, a.tr("Copy &report")+"\tCtrl+C", false,
		0, "", false,
		cmdForget, a.tr("&Delete the record..."), false,
		0, "", false,
		cmdExit, a.tr("E&xit"), false)
	view := []any{}
	for i, minutes := range spans {
		view = append(view, cmdSpan+i, a.spanName(minutes), i == a.spanIndex())
	}
	view = append(view, 0, "", false, cmdBack, a.tr("&Back to the current state")+"\tEsc", false)
	part(a.tr("&View"), append(view, 0, "", false, cmdTray, a.tr("Minimise to the notification &area"), !a.settings.TaskbarOnly)...)
	chosen := a.settings.Language
	part(a.languageTitle(),
		cmdSystemLanguage, a.tr("&System language"), chosen == "",
		0, "", false,
		cmdEnglish, "&English", chosen == "en",
		cmdChinese, "繁體中文(&T)", chosen == "zh-TW")
	part(a.tr("&Help"), cmdAbout, a.tr("&About lagbox"), false)
	old := user("GetMenu", a.window)
	user("SetMenu", a.window, menu)
	if old != 0 {
		user("DestroyMenu", old)
	}

	user("SetWindowTextW", a.check, ptr(wide(a.tr("&Check now"))))
	user("SetWindowTextW", a.back, ptr(wide(a.tr("&Back to now"))))
	user("SendMessageW", a.span, 0x14B, 0, 0)
	for _, minutes := range spans {
		user("SendMessageW", a.span, 0x143, 0, ptr(wide(a.spanName(minutes))))
	}
	a.shownSpan = a.spanIndex()
	user("SendMessageW", a.span, 0x14E, uintptr(a.shownSpan), 0)
	user("SendMessageW", a.tabs, 0x1309, 0, 0)
	for i, caption := range []string{a.tr("Recorded events"), a.tr("Measurements"), a.tr("Windows event log")} {
		t := tabItem{mask: 1, text: wide(caption)}
		user("SendMessageW", a.tabs, 0x133E, uintptr(i), ptr(&t))
	}
	user("SendMessageW", a.tabs, 0x130C, uintptr(a.page), 0)
	a.columns()
	a.fill()
	a.statusLine()
}

// languageTitle can be read by somebody who does not know the current language.
func (a *app) languageTitle() string {
	if title := a.tr("&Language"); title != "&Language" {
		return title
	}
	return "&Language"
}

func (a *app) spanIndex() int {
	chosen := a.settings.Minutes
	if !slices.Contains(spans, chosen) {
		a.mu.Lock()
		chosen = a.history.span()
		a.mu.Unlock()
	}
	return slices.Index(spans, chosen)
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

// ------------------------------------------------------------------ the list

func (a *app) columns() {
	for user("SendMessageW", a.list, 0x101C, 0, 0) != 0 {
	}
	defer a.stretch()
	type column struct {
		name  string
		width int
		right bool
	}
	var all []column
	switch a.page {
	case pageEpisodes:
		all = []column{{"Date and time", 150, false}, {"Duration", 70, true}, {"Event", 330, false}, {"Program", 130, false}, {"Impact", 90, false}}
	case pageValues:
		all = []column{{"Item", 300, false}, {"Value", 200, false}, {"Normal range", 120, false}}
	case pageEvents:
		all = []column{{"Last occurred", 140, false}, {"Count", 60, true}, {"Description", 560, false}}
	}
	for i, c := range all {
		l := listColumn{mask: 1 | 2 | 4, width: int32(a.px(c.width)), text: wide(a.tr(c.name))}
		if c.right {
			l.format = 1
		}
		user("SendMessageW", a.list, 0x1061, uintptr(i), ptr(&l))
	}
}

// stretch gives the column with the sentences all the room that the others leave.
func (a *app) stretch() {
	var all rect
	user("GetClientRect", a.list, ptr(&all))
	others, wide := 0, [3]int{pageEpisodes: 2, pageValues: 1, pageEvents: 2}[a.page]
	for i := range [3]int{pageEpisodes: 5, pageValues: 3, pageEvents: 3}[a.page] {
		if i != wide {
			others += int(user("SendMessageW", a.list, 0x101D, uintptr(i), 0))
		}
	}
	bar := int(user("GetSystemMetrics", 2)) // room for the scroll bar, whether it is there or not
	user("SendMessageW", a.list, 0x101E, uintptr(wide), uintptr(max(all.w()-others-bar, a.px(180))))
}

// fill writes the rows. When their number has not changed only the texts are replaced,
// so that nothing flickers and nobody loses the place.
func (a *app) fill() {
	type row struct {
		cells []string
		sign  degree
		signs bool
	}
	var rows []row
	a.mu.Lock()
	switch a.page {
	case pageEpisodes:
		a.rows = append([]diagnose.Episode(nil), a.history.episodes...)
		for _, e := range a.rows {
			rows = append(rows, row{a.text.episode(e), degreeOf(e.Verdict), true})
		}
	case pageValues:
		var values [][]string
		if a.selection != nil {
			values = a.text.facts(a.selection.Verdict)
		} else if !a.last.Time.IsZero() {
			values = a.text.values(a.last)
		}
		for _, v := range values {
			rows = append(rows, row{cells: v})
		}
	case pageEvents:
		for _, n := range a.notes {
			sign := noticeable
			if n.Serious {
				sign = severe
			}
			rows = append(rows, row{a.text.note(n), sign, true})
		}
	}
	a.mu.Unlock()

	a.filling = true
	defer func() { a.filling = false }()
	count := int(user("SendMessageW", a.list, 0x1004, 0, 0))
	user("SendMessageW", a.list, 0xB, 0, 0)
	for ; count > len(rows); count-- {
		user("SendMessageW", a.list, 0x1008, uintptr(count-1), 0)
	}
	for i, r := range rows {
		image := int32(-2) // none
		if r.signs {
			image = int32(r.sign)
		}
		item := listItem{mask: 1 | 2, item: int32(i), text: wide(r.cells[0]), image: image}
		if i < count {
			user("SendMessageW", a.list, 0x104C, 0, ptr(&item))
		} else {
			user("SendMessageW", a.list, 0x104D, 0, ptr(&item))
		}
		for sub, cell := range r.cells[1:] {
			item := listItem{sub: int32(sub + 1), text: wide(cell)}
			user("SendMessageW", a.list, 0x1074, uintptr(i), ptr(&item))
		}
	}
	if a.page == pageEpisodes {
		a.mark()
	}
	user("SendMessageW", a.list, 0xB, 1, 0)
	user("InvalidateRect", a.list, 0, 0)
}

// mark selects the row of the chosen episode, which moves down when new ones arrive.
func (a *app) mark() {
	const selected = 2 | 1
	for i, e := range a.rows {
		on := uint32(0)
		if a.selection != nil && e.From.Equal(a.selection.From) {
			on = selected
		}
		item := listItem{stateMask: selected, state: on}
		user("SendMessageW", a.list, 0x102B, uintptr(i), ptr(&item))
	}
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

// ------------------------------------------------------------------ painting

// shown is the answer at the top, with a line above it that says what it is about.
func (a *app) shown() (when string, v diagnose.Verdict, sign degree) {
	if e := a.selection; e != nil {
		return fmt.Sprintf(a.tr("%s, duration %s"), e.From.Local().Format("2006-01-02 15:04:05"), a.text.lasting(e.To.Sub(e.From))), e.Verdict, degreeOf(e.Verdict)
	}
	if a.checking || len(a.current) == 0 {
		return a.tr("Current state"), diagnose.Verdict{Headline: a.tr("Checking the computer..."), Because: a.tr("This takes about four seconds.")}, fine
	}
	return fmt.Sprintf(a.tr("Current state, checked at %s"), a.checked.Format("15:04:05")), a.current[0], degreeOf(a.current[0])
}

const (
	centred   = 0x1
	toRight   = 0x2
	middle    = 0x4
	wrapped   = 0x10
	oneLine   = 0x20
	measure   = 0x400
	noPrefix  = 0x800
	withDots  = 0x8000
	greyText  = 0x6D6D6D
	headBlue  = 0x993300 // #003399, what Windows uses for the main sentence of a dialog
	lineGrey  = 0xDCDCDC
	emptyGrey = 0xF5F5F5
)

// write draws a text and returns how high it is.
func (a *app) write(dc, font uintptr, colour uintptr, s string, r rect, flags uintptr) int {
	old := gdi("SelectObject", dc, font)
	gdi("SetTextColor", dc, colour)
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0
	}
	h := int(int32(user("DrawTextW", dc, ptr(&u[0]), -1, ptr(&r), flags|noPrefix)))
	gdi("SelectObject", dc, old)
	return h
}

func fillRect(dc uintptr, r rect, colour uintptr) {
	brush := gdi("CreateSolidBrush", colour)
	user("FillRect", dc, ptr(&r), brush)
	gdi("DeleteObject", brush)
}

// head draws the answer, or only measures it when dc has to be measured.
func (a *app) head(dc uintptr, width int, draw bool) (bottom int) {
	flags := uintptr(wrapped)
	if !draw {
		flags |= measure
	}
	left, y := a.px(16), a.px(14)
	when, v, sign := a.shown()
	if draw {
		user("DrawIconEx", dc, uintptr(left), uintptr(y+a.px(2)), a.icons[sign], a.px(32), a.px(32), 0, 0, 3)
	}
	left += a.px(32 + 14)
	area := func() rect { // the buttons are to the right of it
		return rect{int32(left), int32(y), int32(width - a.px(16+buttonWidth+16)), int32(y + a.px(400))}
	}
	words := user("GetSysColor", 8)
	y += a.write(dc, a.fontSmall, greyText, when, area(), flags) + a.px(1)
	y += a.write(dc, a.fontHead, headBlue, a.text.Sentence(v.Headline), area(), flags) + a.px(7)
	for _, s := range []string{v.Because, v.Advice} {
		if s != "" {
			y += a.write(dc, a.fontBody, words, a.text.Sentence(s), area(), flags) + a.px(5)
		}
	}
	if a.selection == nil && !a.checking && len(a.current) > 1 {
		also := fmt.Sprintf(a.tr("Also: %s"), a.text.Sentence(a.current[1].Headline))
		y += a.write(dc, a.fontBody, words, also, area(), flags) + a.px(5)
	}
	// Most answers need two lines below the headline. Keeping that room for shorter ones
	// stops everything below from jumping.
	return max(y+a.px(5), a.px(118))
}

// The colours of the three lines are those of the task manager, so nobody has to learn
// them. They are written as blue, green, red.
var lanes = []struct {
	name        string
	line, below uintptr
}{
	{"Processor", 0xBB7D11, 0xF7EDE2},
	{"Memory", 0xAE128B, 0xF4E6F1},
	{"Disk", 0x0CA64D, 0xDDF2E4},
}

// bands are the colours behind the lines, from pale to clear. Blue, green, red.
var bands = [...]uintptr{slight: 0xD9F6FF, noticeable: 0x9CDDFF, severe: 0xC9C6F7}

const buttonWidth = 140

func (a *app) paintGraph(dc uintptr) {
	g := a.graph
	to := time.Now()
	from := to.Add(-time.Duration(spans[a.spanIndex()]) * time.Minute)
	a.mu.Lock()
	cols := columns(a.history.points, from, to, g.w())
	episodes := a.history.episodes
	reading := column{cpu: -1, memory: -1, disk: -1}
	switch {
	case a.hover >= 0 && a.hover < len(cols):
		reading = cols[a.hover]
	case a.selection != nil:
		reading = a.history.mean(a.selection.From, a.selection.To)
	case len(a.history.points) > 0:
		if p := a.history.points[len(a.history.points)-1]; to.Sub(p.at) <= hole {
			reading = column{p.cpu, p.memory, p.disk, true}
		}
	}
	young := len(a.history.points) < 12
	a.mu.Unlock()
	place := func(t time.Time) int32 {
		return g.left + int32(float64(g.w())*float64(t.Sub(from))/float64(to.Sub(from)))
	}

	pen := func(colour uintptr) (drop func()) {
		p := gdi("CreatePen", 0, 1, colour)
		old := gdi("SelectObject", dc, p)
		return func() { gdi("SelectObject", dc, old); gdi("DeleteObject", p) }
	}
	line := func(x1, y1, x2, y2 int32) {
		gdi("MoveToEx", dc, uintptr(x1), uintptr(y1), 0)
		gdi("LineTo", dc, uintptr(x2), uintptr(y2))
	}
	gap := int32(a.px(8))
	high := (int32(g.h()) - 2*gap) / 3
	for i, lane := range lanes {
		r := rect{g.left, g.top + int32(i)*(high+gap), g.right, g.top + int32(i)*(high+gap) + high}
		fillRect(dc, r, emptyGrey) // where nobody recorded
		value := func(c column) float32 { return []float32{c.cpu, c.memory, c.disk}[i] }
		top := func(v float32) int32 { return r.bottom - 1 - int32(math.Round(float64(v)*float64(high-2))) }
		start := -1
		for x := 0; x <= len(cols); x++ {
			known := x < len(cols) && cols[x].known
			if known && start < 0 {
				start = x
			} else if !known && start >= 0 {
				fillRect(dc, rect{g.left + int32(start), r.top, g.left + int32(x), r.bottom}, 0xFFFFFF)
				start = -1
			}
		}
		drop := pen(lane.below)
		for x, c := range cols {
			if v := value(c); c.known && v >= 0 {
				line(g.left+int32(x), top(v), g.left+int32(x), r.bottom)
			}
		}
		drop()
		for n := len(episodes) - 1; n >= 0; n-- {
			e := episodes[n]
			band := rect{max(place(e.From), g.left), r.top, max(place(e.To), place(e.From)+int32(a.px(3))), r.bottom}
			if band.right <= g.left {
				continue
			}
			fillRect(dc, band, bands[max(degreeOf(e.Verdict), slight)])
		}
		drop = pen(lineGrey)
		line(g.left, r.top+high/2, g.right, r.top+high/2)
		for _, t := range ticks(from, to) {
			line(place(t), r.top, place(t), r.bottom)
		}
		drop()
		drop = pen(lane.line)
		before := int32(-1)
		for x, c := range cols {
			v := value(c)
			if !c.known || v < 0 {
				before = -1
				continue
			}
			at, y := g.left+int32(x), top(v)
			if before < 0 {
				before = y
			}
			line(at, min(y, before), at, max(y, before)+1)
			before = y
		}
		drop()
		border := gdi("CreateSolidBrush", lane.line)
		user("FrameRect", dc, ptr(&r), border)
		gdi("DeleteObject", border)

		label := rect{int32(a.px(16)), r.top, g.left - int32(a.px(8)), r.bottom}
		words := user("GetSysColor", 8)
		half := label
		half.bottom = r.top + high/2
		a.write(dc, a.fontBody, words, a.tr(lane.name), half, oneLine|0x8)
		half.top, half.bottom = half.bottom, r.bottom
		now := "–"
		if v := value(reading); reading.known && v >= 0 {
			now = diagnose.Percent(float64(v))
		}
		a.write(dc, a.fontBody, greyText, now, half, oneLine)
	}
	if young {
		a.write(dc, a.fontBody, greyText, a.tr("The graph fills while lagbox is running."), rect{g.left, g.top + high + gap, g.right, g.top + 2*high + gap}, centred|middle|oneLine)
	}
	if a.selection != nil {
		x1, x2 := max(place(a.selection.From), g.left), max(place(a.selection.To), place(a.selection.From)+int32(a.px(3)))
		if x2 > g.left {
			r := rect{x1 - 1, g.top - int32(a.px(3)), x2 + 1, g.bottom + int32(a.px(3))}
			brush := gdi("CreateSolidBrush", 0x404040)
			user("FrameRect", dc, ptr(&r), brush)
			gdi("DeleteObject", brush)
		}
	}
	if a.hover >= 0 {
		drop := pen(0x808080)
		line(g.left+int32(a.hover), g.top, g.left+int32(a.hover), g.bottom)
		drop()
	}
	below := g.bottom + int32(a.px(3))
	for _, t := range ticks(from, to) {
		x := place(t)
		half := int32(a.px(24))
		if x-half < g.left || x+half > g.right {
			continue
		}
		a.write(dc, a.fontSmall, greyText, t.Format("15:04"), rect{x - half, below, x + half, below + int32(a.px(16))}, centred|oneLine)
	}
}

// paintLegend says what the numbers on the left are about and what the colours mean.
func (a *app) paintLegend(dc uintptr) {
	g := a.graph
	row := rect{int32(a.px(16 + 150 + 14)), g.top - int32(a.px(33)), g.right, g.top - int32(a.px(33-24))}
	about := a.tr("Current values")
	switch {
	case a.hover >= 0:
		to := time.Now()
		span := time.Duration(spans[a.spanIndex()]) * time.Minute
		at := to.Add(-span + time.Duration(float64(span)*float64(a.hover)/float64(max(g.w(), 1))))
		about = fmt.Sprintf(a.tr("Values at %s"), at.Format("15:04:05"))
	case a.selection != nil:
		about = a.tr("Average during this event")
	}
	a.write(dc, a.fontBody, greyText, about, row, oneLine|middle)

	x := g.right
	box := int32(a.px(11))
	for _, d := range []degree{severe, noticeable, slight} {
		name := a.text.impact(d)
		w := int32(a.wide(dc, a.fontSmall, name))
		a.write(dc, a.fontSmall, greyText, name, rect{x - w, row.top, x, row.bottom}, oneLine|middle)
		x -= w + int32(a.px(5)) + box
		middleOf := (row.top + row.bottom - box) / 2
		square := rect{x, middleOf, x + box, middleOf + box}
		fillRect(dc, square, bands[d])
		edge := gdi("CreateSolidBrush", 0xB4B4B4)
		user("FrameRect", dc, ptr(&square), edge)
		gdi("DeleteObject", edge)
		x -= int32(a.px(14))
	}
}

// wide returns how much room a text needs.
func (a *app) wide(dc, font uintptr, s string) int {
	old := gdi("SelectObject", dc, font)
	defer gdi("SelectObject", dc, old)
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return 0
	}
	var size position
	gdi("GetTextExtentPoint32W", dc, ptr(&u[0]), uintptr(len(u)-1), ptr(&size))
	return int(size.x)
}

func (a *app) paint() {
	var p painting
	screen := user("BeginPaint", a.window, ptr(&p))
	defer user("EndPaint", a.window, ptr(&p))
	var all rect
	user("GetClientRect", a.window, ptr(&all))
	if all.w() == 0 || all.h() == 0 {
		return
	}
	// Everything is painted in memory first, so that nothing flickers.
	dc := gdi("CreateCompatibleDC", screen)
	picture := gdi("CreateCompatibleBitmap", screen, uintptr(all.w()), uintptr(all.h()))
	old := gdi("SelectObject", dc, picture)
	gdi("SetBkMode", dc, 1)
	fillRect(dc, all, user("GetSysColor", 5))
	a.head(dc, all.w(), true)
	fillRect(dc, rect{0, a.graph.top - int32(a.px(41)), all.right, a.graph.top - int32(a.px(40))}, lineGrey)
	a.paintLegend(dc)
	a.paintGraph(dc)
	gdi("BitBlt", screen, 0, 0, uintptr(all.w()), uintptr(all.h()), dc, 0, 0, 0xCC0020)
	gdi("SelectObject", dc, old)
	gdi("DeleteObject", picture)
	gdi("DeleteDC", dc)
}

func (a *app) repaint() { user("InvalidateRect", a.window, 0, 0) }

// layout puts everything in its place. The answer comes first and takes the room that
// its text needs.
func (a *app) layout() {
	var all rect
	user("GetClientRect", a.window, ptr(&all))
	if all.w() == 0 || a.list == 0 {
		return
	}
	dc := user("GetDC", a.window)
	y := a.head(dc, all.w(), false)
	user("ReleaseDC", a.window, dc)
	move := func(c uintptr, x, y, w, h int) {
		user("MoveWindow", c, uintptr(x), uintptr(y), uintptr(max(w, 0)), uintptr(max(h, 0)), 1)
	}
	edge := a.px(16)
	move(a.check, all.w()-edge-a.px(buttonWidth), a.px(14), a.px(buttonWidth), a.px(28))
	move(a.back, all.w()-edge-a.px(buttonWidth), a.px(14+28+6), a.px(buttonWidth), a.px(28))
	show := uintptr(0)
	if a.selection != nil {
		show = 5
	}
	user("ShowWindow", a.back, show)
	y += a.px(8)
	move(a.span, edge, y, a.px(150), a.px(200))
	y += a.px(33)
	a.graph = rect{int32(edge + a.px(78)), int32(y), int32(all.w() - edge), int32(y + a.px(150))}
	y += a.px(150 + 26)
	user("SendMessageW", a.status, msgSize, 0, 0)
	var bar rect
	user("GetClientRect", a.status, ptr(&bar))
	parts := [2]int32{int32(max(all.w()-a.px(250), a.px(200))), -1}
	user("SendMessageW", a.status, 0x404, 2, ptr(&parts))
	low := all.h() - bar.h() - a.px(8)
	move(a.tabs, a.px(8), y, all.w()-a.px(16), low-y)
	inner := rect{int32(a.px(8)), int32(y), int32(all.w() - a.px(8)), int32(low)}
	user("SendMessageW", a.tabs, 0x1328, 0, ptr(&inner))
	user("SetWindowPos", a.list, 0, uintptr(inner.left), uintptr(inner.top), uintptr(max(inner.w(), 0)), uintptr(max(inner.h(), 0)), 0)
	a.stretch()
	a.statusLine()
	a.repaint()
}

func (a *app) statusLine() {
	a.mu.Lock()
	who, points := a.recorded, a.history.points
	since := time.Time{}
	if len(points) > 0 {
		since = points[0].at
	}
	a.mu.Unlock()
	left := a.tr("Not recording")
	switch who {
	case "here":
		left = a.tr("Recording every 5 seconds. All data stays on this computer.")
	case "elsewhere":
		left = a.tr("Another lagbox is recording. All data stays on this computer.")
	}
	right := ""
	if !since.IsZero() {
		right = fmt.Sprintf(a.tr("Record since %s"), since.Local().Format("2006-01-02 15:04"))
	}
	user("SendMessageW", a.status, 0x40B, 0, ptr(wide(" "+left)))
	user("SendMessageW", a.status, 0x40B, 1, ptr(wide(" "+right)))
}

// ------------------------------------------------------------------ what people do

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
	case cmdSystemLanguage, cmdEnglish, cmdChinese:
		a.settings.Language = map[int]string{cmdEnglish: "en", cmdChinese: "zh-TW"}[id]
		a.save()
		a.speak()
		a.name()
		a.layout()
		a.tray(false)
	case cmdAbout:
		a.say(fmt.Sprintf(a.tr("lagbox %s\n\nExplains why a computer is slow, also after the fact.\n\nIt does not use the network, changes nothing on the computer and needs no administrator rights. The record holds program names and numbers only.\n\nLicence: MIT\ngithub.com/alzmqp00/lagbox"), a.version), 0x40)
	case cmdOpen:
		a.show()
	case cmdBack:
		a.choose(nil)
	default:
		if i := id - cmdSpan; i >= 0 && i < len(spans) {
			a.setSpan(i)
		}
	}
}

func (a *app) setSpan(i int) {
	a.settings.Minutes = spans[i]
	a.save()
	a.name()
	a.repaint()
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
	s := a.text.report(v, when, last, a.history.episodes, a.version)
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
	user("SendMessageW", a.status, 0x40B, 0, ptr(wide(" "+a.tr("The report has been copied."))))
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
		n.icon = a.smallIcons[fine]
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

// pointed returns the episode below a place in the graph.
func (a *app) pointed(x int32) *diagnose.Episode {
	to := time.Now()
	span := time.Duration(spans[a.spanIndex()]) * time.Minute
	at := to.Add(-span + time.Duration(float64(span)*float64(x-a.graph.left)/float64(max(a.graph.w(), 1))))
	near := span / time.Duration(max(a.graph.w(), 1)) * time.Duration(a.px(4))
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := range a.history.episodes {
		if e := a.history.episodes[i]; !at.Before(e.From.Add(-near)) && !at.After(e.To.Add(near)) {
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
	case msgColours:
		a.repaint()
		return other()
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
		n := notifyIcon{window: window, id: 1}
		n.size = uint32(unsafe.Sizeof(n))
		call(shell32, "Shell_NotifyIconW", 2, ptr(&n))
		user("PostQuitMessage", 0)
	default:
		return other()
	}
	return 0
}
