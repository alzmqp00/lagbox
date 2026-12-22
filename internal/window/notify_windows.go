package window

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/alzmqp00/lagbox/internal/diagnose"
	"github.com/alzmqp00/lagbox/internal/view"
	"github.com/alzmqp00/lagbox/internal/watch"
)

const (
	balloonInfo    = 1
	balloonWarning = 2
	balloonClicked = 0x0405
)

// balloon shows a message that belongs to the icon next to the clock.
func (a *app) balloon(title, text string, kind uint32) {
	const hasMessage, whenConvenient = 0x10, 0x80
	n := notifyIcon{window: a.window, id: 1, flags: hasMessage, infoFlags: kind | whenConvenient}
	n.size = uint32(unsafe.Sizeof(n))
	put := func(to []uint16, s string) {
		u, _ := syscall.UTF16FromString(s)
		if len(u) > len(to) {
			u = append(u[:len(to)-2:len(to)-2], '…')
		}
		copy(to[:len(to)-1], u)
	}
	put(n.infoTitle[:], title)
	put(n.info[:], text)
	notify(&n)
}

// notify is replaced in tests: nobody wants a message about a slowdown that never was.
var notify = func(n *notifyIcon) { call(shell32, "Shell_NotifyIconW", 1, ptr(n)) }

// over is how long ago a slowdown must have ended before it is worth a message. Before
// that it may go on, and the computer has better things to do.
const over = 20 * time.Second

// warn tells about a severe slowdown, once, when it is over and nobody is looking at the
// window. What was recorded before the window was opened is old news.
func (a *app) warn() {
	if a.settings.Quiet || !a.hidden && user("IsIconic", a.window) == 0 {
		return
	}
	var found *diagnose.Episode
	a.watcher.See(func(s *watch.State) {
		for _, e := range s.History.Episodes {
			if e.From.After(a.warned) && time.Since(e.To) > over && view.DegreeOf(e.Verdict) == view.Severe && (found == nil || e.From.After(found.From)) {
				found = &e
			}
		}
	})
	if found == nil {
		return
	}
	a.warned, a.told = found.To, found
	about := a.text.About(*found)
	a.balloon(about.Headline, about.Because, balloonWarning)
}

// answerBalloon opens the window with what the message was about.
func (a *app) answerBalloon() {
	a.show()
	if a.told != nil {
		a.choose(a.told)
		a.told = nil
	}
}

// explainLogin says how to start lagbox at every login. It does not do that itself: it
// promises to change nothing, and a program that adds itself to the startup folder looks
// like malware, because that is what malware does.
func (a *app) explainLogin() {
	path, err := os.Executable()
	if err != nil {
		path = "lagbox.exe"
	}
	a.say(fmt.Sprintf(a.tr("lagbox does not change your computer by itself. To let Windows start it when you log in:\n\n1. Press Windows+R, type shell:startup and press Enter. A folder opens.\n2. Hold the Alt key and drag %[1]s into that folder. This creates a shortcut.\n\nFrom the next login on, lagbox records next to the clock. To undo it, delete the shortcut.\n\n%[1]s is here and should stay here:\n%[2]s"), filepath.Base(path), path), 0x40)
}
