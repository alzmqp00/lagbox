package window

import (
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/settings"
)

var send = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageW")

// The window goes through everything that a person can do with it. Usually it stays
// hidden. To look at it, and to make the pictures of the README:
//
//	LAGBOX_PICTURES=<folder> go test -count 1 -run TestTheWindow$ ./internal/window
func TestTheWindow(t *testing.T) {
	pictures := os.Getenv("LAGBOX_PICTURES")
	folder := t.TempDir()
	className = "lagbox-test"
	if err := writeDay(folder); err != nil {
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
		the.mu.Lock()
		defer the.mu.Unlock()
		return len(the.history.episodes) > 0
	}
	for !ready() {
		if time.Now().After(deadline) {
			t.Fatal("the window has not opened")
		}
		time.Sleep(50 * time.Millisecond)
	}
	a := the
	checked := func() { // waits until the answer is there
		for end := time.Now().Add(30 * time.Second); a.checking && time.Now().Before(end); {
			time.Sleep(50 * time.Millisecond)
		}
	}
	checked()
	time.Sleep(5 * time.Second)                                                              // the first check
	if program, err := filepath.Abs("../../dist/lagbox.exe"); err == nil && pictures != "" { // a test program has no icon
		icon, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ExtractIconW").Call(0, ptr(wide(program)), 0)
		send.Call(a.window, 0x80, 0, icon)
	}
	do := func(number uint32, w, l uintptr) uintptr {
		r, _, _ := send.Call(a.window, uintptr(number), w, l)
		return r
	}
	look := func(name string) {
		if pictures == "" {
			return
		}
		time.Sleep(300 * time.Millisecond)
		if err := picture(a.window, filepath.Join(pictures, name+".png")); err != nil {
			t.Error(err)
		}
	}
	page := func(n int) {
		send.Call(a.tabs, 0x130C, uintptr(n), 0)
		h := header{from: a.tabs, id: idTabs, code: -551}
		do(msgNotify, idTabs, ptr(&h))
	}
	at := func(ago time.Duration) uintptr {
		x := a.graph.right - int32(float64(a.graph.w())*float64(ago)/float64(time.Hour))
		return uintptr(uint32(a.graph.top+5)<<16 | uint32(x))
	}
	look("now-zh")
	do(msgLeftDown, 0, at(52*time.Minute))
	if a.selection == nil || a.selection.Verdict.Culprit != "Node.js" {
		t.Errorf("a click on the lag chose %+v", a.selection)
	}
	do(msgMouseMove, 0, at(52*time.Minute))
	look("past-zh")
	do(msgLeave, 0, 0)
	page(pageValues)
	look("facts-zh")
	do(msgCommand, cmdCheck, 0)
	checked()
	look("values-zh")
	page(pageEvents)
	look("events-zh")
	page(pageEpisodes)
	do(msgLeftDown, 0, at(52*time.Minute))
	do(msgCommand, cmdEnglish, 0)
	if got := settings.Load(folder); got.Language != "en" {
		t.Errorf("does not remember the language: %+v", got)
	}
	look("past-en")
	do(msgCommand, cmdSpan+2, 0)
	do(msgCommand, cmdCheck, 0)
	look("day-en")
	checked()
	look("day-now-en")
	do(msgCommand, cmdChinese, 0)
	do(msgCommand, cmdSpan+1, 0)
	r := rect{40, 40, 40 + 1290, 40 + 930}
	do(msgNewDPI, 144<<16|144, ptr(&r)) // as if somebody moved it to a sharper screen
	look("sharp-zh")
	do(msgClose, 0, 0)
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the window does not close")
	}
	if ws, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(ptr(wide("ws2_32.dll"))); ws != 0 {
		t.Error("the window has loaded the network library")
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
	context := call(kernel32, "CreateActCtxW", ptr(&c))
	var cookie uintptr
	if context == ^uintptr(0) || call(kernel32, "ActivateActCtx", context, ptr(&cookie)) == 0 {
		t.Error("Windows does not accept the manifest")
	}
}

// picture lets the window of lagbox paint itself into memory, so nothing else on the
// screen gets into the file.
func picture(window uintptr, file string) error {
	user, gdi := syscall.NewLazyDLL("user32.dll"), syscall.NewLazyDLL("gdi32.dll")
	call := func(dll *syscall.LazyDLL, name string, args ...uintptr) uintptr {
		r, _, _ := dll.NewProc(name).Call(args...)
		return r
	}
	var r, visible rect
	call(user, "GetWindowRect", window, ptr(&r))
	const frame = 9 // without the invisible border for the mouse
	call(syscall.NewLazyDLL("dwmapi.dll"), "DwmGetWindowAttribute", window, frame, ptr(&visible), unsafe.Sizeof(visible))
	w, h := r.w(), r.h()
	screen := call(user, "GetDC", 0)
	dc := call(gdi, "CreateCompatibleDC", screen)
	bitmap := call(gdi, "CreateCompatibleBitmap", screen, uintptr(w), uintptr(h))
	call(gdi, "SelectObject", dc, bitmap)
	const everything = 2
	if call(user, "PrintWindow", window, dc, everything) == 0 {
		return errors.New("the window did not paint itself")
	}
	info := struct {
		size          uint32
		width, height int32
		planes, bits  uint16
		rest          [6]uint32
	}{size: 40, width: int32(w), height: -int32(h), planes: 1, bits: 32}
	pixels := make([]byte, 4*w*h)
	call(gdi, "GetDIBits", dc, bitmap, 0, uintptr(h), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), 0)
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
