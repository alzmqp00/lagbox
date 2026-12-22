package window

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/example"
	"github.com/alzmqp00/lagbox/internal/settings"
	"github.com/alzmqp00/lagbox/internal/speak"
	"github.com/alzmqp00/lagbox/internal/watch"
)

// ask is like call, but for the thread of the test.
func ask(dll, name string, args ...any) uintptr {
	return invoke(syscall.NewLazyDLL(dll).NewProc(name), args...)
}

func send(window uintptr, number uint32, w, l any) uintptr {
	return ask("user32.dll", "SendMessageW", window, number, w, l)
}

// The window goes through everything that a person can do with it. Usually it stays
// hidden. To look at it, and to make the pictures of the README:
//
//	LAGBOX_PICTURES=<folder> go test -count 1 -run TestTheWindow$ ./internal/window
func TestTheWindow(t *testing.T) {
	pictures := os.Getenv("LAGBOX_PICTURES")
	folder := t.TempDir()
	className = "lagbox-test"
	if err := example.WriteDay(folder); err != nil {
		t.Fatal(err)
	}
	settings.Save(folder, settings.Settings{Language: "zh-TW"})
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		dressLikeTheProgram(t)
		done <- Run(folder, "0.1.0", pictures == "")
	}()
	deadline := time.Now().Add(20 * time.Second)
	ready := func() bool {
		if the == nil || the.window == 0 {
			return false
		}
		found := false
		if w := the.watcher; w != nil {
			w.See(func(s *watch.State) { found = len(s.History.Episodes) > 0 })
		}
		return found
	}
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("the window has not opened")
		}
		time.Sleep(50 * time.Millisecond)
	}
	a := the
	checked := func() { answered(a) }
	checked()
	if program, err := filepath.Abs("../../dist/lagbox.exe"); err == nil && pictures != "" { // a test program has no icon
		send(a.window, 0x80, 0, ask("shell32.dll", "ExtractIconW", 0, ptr(wide(program)), 0))
	}
	do := func(number uint32, w, l any) uintptr { return send(a.window, number, w, l) }
	language := func(tag string) {
		for i, l := range speak.Languages() {
			if l.Tag == tag {
				do(msgCommand, cmdLanguage+i, 0)
			}
		}
	}
	reads := func(control uintptr) string { // what a screen reader gets
		var text [500]uint16
		send(control, 0xD, len(text), ptr(&text[0]))
		return syscall.UTF16ToString(text[:])
	}
	look := func(name string) {
		if pictures == "" {
			return
		}
		// As if somebody had just clicked: an active title, and no signs for the keyboard.
		const activate, changeSigns, hide = 0x86, 0x127, 1 | (1|2)<<16
		do(activate, 1, 0)
		do(changeSigns, hide, 0)
		time.Sleep(300 * time.Millisecond)
		if err := picture(a.window, filepath.Join(pictures, name+".png")); err != nil {
			t.Error(err)
		}
	}
	page := func(n int) {
		send(a.tabs, 0x130C, n, 0)
		h := header{from: a.tabs, id: idTabs, code: -551}
		do(msgNotify, idTabs, ptr(&h))
	}
	at := func(ago time.Duration) uintptr {
		x := a.graph.right - int32(float64(a.graph.w())*float64(ago)/float64(time.Hour))
		return uintptr(uint32(a.graph.top+5)<<16 | uint32(x))
	}
	look("now-zh")
	// Somebody without a mouse goes from the button to the period, the list and the tabs, and
	// a screen reader calls the list by the text in front of it.
	next := func(c uintptr) uintptr { return ask("user32.dll", "GetNextDlgTabItem", a.window, c, 0) }
	if pictures != "" { // only what can be seen has a turn
		for _, step := range [][2]uintptr{{a.check, a.span}, {a.span, a.list}, {a.list, a.tabs}, {a.tabs, a.check}} {
			if got := next(step[0]); got != step[1] {
				t.Errorf("the Tab key goes from %x to %x, not to %x", step[0], got, step[1])
			}
		}
	}
	if before := ask("user32.dll", "GetWindow", a.list, 3); before != a.labels[1] || reads(before) != "狀況紀錄" {
		t.Errorf("the name of the list is %q", reads(before))
	}
	do(msgLeftDown, 0, at(52*time.Minute))
	if a.selection == nil || a.selection.Verdict.Culprit != "Node.js" {
		t.Errorf("a click on the lag chose %+v", a.selection)
	}
	do(msgMouseMove, 0, at(52*time.Minute))
	look("past-zh")
	for part, want := range map[int]string{partWhen: "55 秒", partHeadline: "記憶體不足", partBecause: "Node.js 需要 14 GB", partAdvice: "關閉 Node.js"} {
		if got := reads(a.words[part]); !strings.Contains(got, want) {
			t.Errorf("a screen reader reads %q", got)
		}
	}
	do(msgLeave, 0, 0)
	page(pageValues)
	look("facts-zh")
	do(msgCommand, cmdCheck, 0)
	checked()
	look("values-zh")
	page(pageEvents)
	look("events-zh")
	page(pageEpisodes)

	var said []string
	real := notify
	notify = func(n *notifyIcon) {
		said = append(said, syscall.UTF16ToString(n.infoTitle[:])+" "+syscall.UTF16ToString(n.info[:]))
	}
	news := func() {
		a.mu.Lock()
		a.news.history = true
		a.mu.Unlock()
		do(msgNews, 0, 0)
	}
	before := a.hidden
	a.hidden = true
	if news(); len(said) > 0 {
		t.Errorf("a message about something from before the window was opened: %q", said)
	}
	a.warned = time.Now().Add(-2 * time.Hour)
	news()
	news()
	if len(said) != 1 || !strings.Contains(said[0], "記憶體不足") || !strings.Contains(said[0], "Node.js") || a.told == nil {
		t.Errorf("one message about the severe slowdown was due, not %q", said)
	}
	a.warned, a.settings.Quiet = time.Now().Add(-2*time.Hour), true
	if news(); len(said) != 1 {
		t.Errorf("a message that nobody wants: %q", said)
	}
	a.hidden, a.settings.Quiet, notify = before, false, real

	do(msgLeftDown, 0, at(52*time.Minute))
	language("en")
	if got := settings.Load(folder); got.Language != "en" {
		t.Errorf("does not remember the language: %+v", got)
	}
	look("past-en")
	usual := a.colours // patterns instead of colours, for people who need a high contrast
	a.colours = contrast()
	look("contrast-en")
	a.colours = usual
	for _, l := range speak.Languages()[2:] { // the first two have their own pictures
		language(l.Tag)
		look("past-" + l.Tag)
	}
	language("de") // it has the longest name of a line
	screen := ask("user32.dll", "GetDC", a.window)
	if room, name := int(a.graph.left)-a.px(16), a.wide(screen, a.fontBody, a.tr("Memory")); room < name {
		t.Errorf("%q needs %d and has %d", a.tr("Memory"), name, room)
	}
	ask("user32.dll", "ReleaseDC", a.window, screen)
	language("en")
	do(msgCommand, cmdLookDark, 0)
	if !a.dark && windowsBuild() >= darkSince {
		t.Error("it does not get dark")
	}
	look("dark-past-en")
	language("zh-TW")
	look("dark-past-zh")
	language("en")
	page(pageValues)
	look("dark-values-en")
	page(pageEpisodes)
	do(msgCommand, cmdLookLight, 0)
	if a.dark {
		t.Error("it stays dark")
	}
	do(msgCommand, cmdSpan+2, 0)
	do(msgCommand, cmdCheck, 0)
	look("day-en")
	checked()
	look("day-now-en")
	language("zh-TW")
	do(msgCommand, cmdSpan+1, 0)
	r := rect{40, 40, 40 + 1290, 40 + 930}
	do(msgNewDPI, 144<<16|144, ptr(&r)) // as if somebody moved it to a sharper screen
	look("sharp-zh")
	do(msgLeftDown, 0, at(52*time.Minute))
	do(msgCommand, cmdBack, 0)
	if a.selection != nil {
		t.Error("does not go back to the current state")
	}
	do(msgClose, 0, 0)
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the window does not close")
	}
	firstStart(t, pictures)
	if ask("kernel32.dll", "GetModuleHandleW", ptr(wide("ws2_32.dll"))) != 0 {
		t.Error("the window has loaded the network library")
	}
}

// answered waits until the window knows how the computer is.
func answered(a *app) {
	for end := time.Now().Add(30 * time.Second); (a.checking || a.current == nil) && time.Now().Before(end); {
		time.Sleep(50 * time.Millisecond)
	}
}

// dressLikeTheProgram gives this thread the manifest of lagbox, which a test program
// does not have. Without it Windows draws its controls as it did twenty years ago.
func dressLikeTheProgram(t *testing.T) {
	path, err := filepath.Abs("../../cmd/resource/lagbox.manifest")
	if err != nil {
		t.Error(err)
	}
	c := struct {
		size, flags               uint32
		source                    *uint16
		processor, language       uint16
		folder, resource, program uintptr
		module                    uintptr
	}{source: wide(path)}
	c.size = uint32(unsafe.Sizeof(c))
	context := ask("kernel32.dll", "CreateActCtxW", ptr(&c))
	var cookie uintptr
	if context == ^uintptr(0) || ask("kernel32.dll", "ActivateActCtx", context, ptr(&cookie)) == 0 {
		t.Error("Windows does not accept the manifest")
	}
}

// picture lets the window of lagbox paint itself into memory, so nothing else on the
// screen gets into the file.
func picture(window uintptr, file string) error {
	var r, visible rect
	ask("user32.dll", "GetWindowRect", window, ptr(&r))
	const frame = 9 // without the invisible border for the mouse
	ask("dwmapi.dll", "DwmGetWindowAttribute", window, frame, ptr(&visible), unsafe.Sizeof(visible))
	w, h := r.w(), r.h()
	screen := ask("user32.dll", "GetDC", 0)
	dc := ask("gdi32.dll", "CreateCompatibleDC", screen)
	bitmap := ask("gdi32.dll", "CreateCompatibleBitmap", screen, w, h)
	ask("gdi32.dll", "SelectObject", dc, bitmap)
	// The first way gives what is on the screen, with everything that Windows adds. While
	// nobody looks at a remote computer it paints nothing, and that stays black. Then the
	// second way at least shows what lagbox itself paints, in a plain frame.
	if ask("user32.dll", "PrintWindow", window, dc, 2) == 0 {
		return errors.New("the window did not paint itself")
	}
	if ask("gdi32.dll", "GetPixel", dc, w/2, h/2) == 0 && ask("gdi32.dll", "GetPixel", dc, w/3, h/3) == 0 {
		const everything = 0x2 | 0x4 | 0x8 | 0x10 | 0x20
		send(window, 0x317, dc, everything)
		file = strings.TrimSuffix(file, ".png") + "-plain.png"
	}
	info := struct {
		size          uint32
		width, height int32
		planes, bits  uint16
		rest          [6]uint32
	}{size: 40, width: int32(w), height: -int32(h), planes: 1, bits: 32}
	pixels := make([]byte, 4*w*h)
	ask("gdi32.dll", "GetDIBits", dc, bitmap, 0, h, ptr(&pixels[0]), ptr(&info), 0)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(pixels); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = pixels[i+2], pixels[i+1], pixels[i], 255
	}
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, out.SubImage(image.Rect(int(visible.left-r.left), int(visible.top-r.top), int(visible.right-r.left), int(visible.bottom-r.top))))
}

// firstStart opens the window without a record, as everybody sees it the first time.
func firstStart(t *testing.T, pictures string) {
	the = nil
	folder := filepath.Join(t.TempDir(), "new")
	os.MkdirAll(folder, 0o700)
	settings.Save(folder, settings.Settings{Language: "zh-TW"})
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		dressLikeTheProgram(t)
		done <- Run(folder, "0.1.0", pictures == "")
	}()
	take := func(name string) {
		if pictures == "" {
			return
		}
		if err := picture(the.window, filepath.Join(pictures, name+".png")); err != nil {
			t.Error(err)
		}
	}
	time.Sleep(700 * time.Millisecond)
	take("first-1-zh")
	answered(the)
	take("first-2-zh")
	if the.selection != nil || len(the.current) == 0 {
		t.Errorf("no answer: %+v", the.current)
	}
	send(the.window, msgClose, 0, 0)
	if err := <-done; err != nil {
		t.Error(err)
	}
}
