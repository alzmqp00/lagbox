package speak

import "syscall"

// system is the language of the menus of Windows.
func system() string {
	id, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	switch id {
	case 0x0404, 0x0c04, 0x1404: // Taiwan, Hong Kong, Macao
		return "zh-TW"
	}
	return "en"
}
