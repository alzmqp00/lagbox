package notes

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	wevtapi   = syscall.NewLazyDLL(systemFile("wevtapi.dll"))
	evtQuery  = wevtapi.NewProc("EvtQuery")
	evtNext   = wevtapi.NewProc("EvtNext")
	evtRender = wevtapi.NewProc("EvtRender")
	evtClose  = wevtapi.NewProc("EvtClose")
)

// systemFile gives the full path of a system library, so that a file with the
// same name next to the program cannot take its place.
func systemFile(name string) string {
	buffer := make([]uint16, 260)
	get := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW")
	n, _, _ := get.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 || int(n) >= len(buffer) {
		return `C:\Windows\System32\` + name
	}
	return syscall.UTF16ToString(buffer[:n]) + `\` + name
}

// queries are kept apart for two reasons. Windows refuses a query with more than
// about twenty conditions. And a record that repeats thousands of times must not
// use up the limit of the rare, important ones. All logs are open to every user.
var queries = []struct{ log, which string }{
	{"System", of(kernelPower, 41, 86, 88) + " or " + of(wer, 1001) + " or " + of("EventLog", 6008)},
	{"System", of(whea, 1, 18, 19, 20, 46, 47)},
	{"System", of(whea, 17)},
	{"System", of(processor, 37)},
	{"System", of("disk", 7, 11, 51, 153, 154)},
	{"System", "Provider[@Name='storahci' or @Name='stornvme' or @Name='iaStorA' or @Name='iaStorAC' or @Name='iaStorAVC' or @Name='iaStorVD'] and EventID=129"},
	{"System", "Provider[@Name='Ntfs' or @Name='Microsoft-Windows-Ntfs'] and EventID=55"},
	{"System", of(exhaustion, 2004) + " or " + of("Display", 4101) + " or " + of("Tcpip", 4227, 4231, 4266)},
	{"Application", of("Application Hang", 1002) + " or " + of("Application Error", 1000)},
}

func of(provider string, ids ...int) string {
	var any []string
	for _, id := range ids {
		any = append(any, fmt.Sprintf("EventID=%d", id))
	}
	return fmt.Sprintf("(Provider[@Name='%s'] and (%s))", provider, strings.Join(any, " or "))
}

const (
	most     = 2000 // records of one query, the newest
	patience = 5 * time.Second
)

// Since gives what happened after a time, newest first.
func Since(from time.Time) ([]Note, error) {
	if evtQuery.Find() != nil {
		return nil, ErrNotHere
	}
	age := time.Since(from).Milliseconds()
	if age <= 0 {
		return nil, nil
	}
	end := time.Now().Add(patience)
	var events []event
	var failed error
	for _, q := range queries {
		xpath := fmt.Sprintf("*[System[(%s) and TimeCreated[timediff(@SystemTime) <= %d]]]", q.which, age)
		found, err := query(q.log, xpath, end)
		if err != nil {
			failed = err
		}
		events = append(events, found...)
	}
	// One log that cannot be read should not hide what the others say, but it has to be told.
	if failed != nil {
		failed = fmt.Errorf("reading the event log: %w", failed)
	}
	return summarize(events), failed
}

// query reads the records that match, newest first. It only reads.
func query(log, xpath string, end time.Time) ([]event, error) {
	path, err := syscall.UTF16PtrFromString(log)
	if err != nil {
		return nil, err
	}
	what, err := syscall.UTF16PtrFromString(xpath)
	if err != nil {
		return nil, err
	}
	const channelPath, newestFirst = 0x1, 0x200
	results, _, err := evtQuery.Call(0, uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(what)), channelPath|newestFirst)
	if results == 0 {
		return nil, err
	}
	defer evtClose.Call(results)

	var events []event
	var handles [64]uintptr
	buffer := make([]uint16, 8192)
	for seen := 0; seen < most; {
		if !time.Now().Before(end) {
			return events, errors.New("it takes too long")
		}
		var n uint32
		ok, _, err := evtNext.Call(results, uintptr(len(handles)), uintptr(unsafe.Pointer(&handles[0])), 1000, 0, uintptr(unsafe.Pointer(&n)))
		if ok == 0 {
			const noMoreItems = syscall.Errno(259)
			if errors.Is(err, noMoreItems) {
				break
			}
			return events, err
		}
		for _, h := range handles[:n] {
			var text string
			text, buffer = render(h, buffer)
			evtClose.Call(h)
			if e, ok := parse(text); ok {
				events = append(events, e)
			}
		}
		seen += int(n)
	}
	return events, nil
}

// render gives a record as XML, and the buffer, which it may have enlarged.
func render(record uintptr, buffer []uint16) (string, []uint16) {
	const asXML = 1
	for {
		var used, count uint32
		ok, _, err := evtRender.Call(0, record, asXML, uintptr(len(buffer)*2), uintptr(unsafe.Pointer(&buffer[0])),
			uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&count)))
		if ok != 0 {
			return syscall.UTF16ToString(buffer[:used/2]), buffer
		}
		if !errors.Is(err, syscall.ERROR_INSUFFICIENT_BUFFER) || int(used) <= len(buffer)*2 {
			return "", buffer
		}
		buffer = make([]uint16, used/2+1)
	}
}
