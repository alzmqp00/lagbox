package sample

import (
	"strings"
	"unicode"
)

// friendly maps the name of a program file to the name a person knows it by.
var friendly = map[string]string{
	"chrome": "Chrome", "msedge": "Edge", "msedgewebview2": "Edge WebView", "firefox": "Firefox", "brave": "Brave", "opera": "Opera",
	"code": "VS Code", "cursor": "Cursor", "devenv": "Visual Studio", "idea64": "IntelliJ IDEA", "pycharm64": "PyCharm", "java": "Java", "javaw": "Java",
	"compile": "Go compiler", "rustc": "Rust compiler", "cc1": "C compiler", "cc1plus": "C++ compiler", "cl": "Microsoft C++ compiler", "msbuild": "MSBuild", "ffmpeg": "FFmpeg", "llama-server": "llama-server",
	"node": "Node.js", "python": "Python", "pythonw": "Python", "python3": "Python",
	"claude": "Claude", "powershell": "PowerShell", "pwsh": "PowerShell", "discord": "Discord", "slack": "Slack", "ms-teams": "Teams", "teams": "Teams", "zoom": "Zoom", "spotify": "Spotify", "steam": "Steam", "obs64": "OBS",
	"winword": "Word", "excel": "Excel", "powerpnt": "PowerPoint", "outlook": "Outlook", "onedrive": "OneDrive", "dropbox": "Dropbox",
	"vmmem": "WSL", "vmmemwsl": "WSL", "vmwp": "Virtual machine", "com.docker.backend": "Docker",
	"msmpeng": "Windows antivirus", "searchindexer": "Windows Search", "searchhost": "Windows Search", "tiworker": "Windows Update", "trustedinstaller": "Windows Update",
	"dwm": "Windows desktop", "explorer": "File Explorer", "svchost": "Windows services", "system": "Windows itself", "registry": "Windows itself",
	"isolated web co": "Firefox", "web content": "Firefox", "webextensions": "Firefox", "privileged cont": "Firefox", "firefox-bin": "Firefox",
	"xorg": "Linux desktop", "xwayland": "Linux desktop", "gnome-shell": "Linux desktop", "kwin_wayland": "Linux desktop", "plasmashell": "Linux desktop",
	"systemd": "Linux services", "systemd-journal": "Linux services", "dbus-daemon": "Linux services", "pipewire": "Linux services",
	"memory compression": "Windows itself", "secure system": "Windows itself", "compattelrunner": "Windows telemetry", "wmiprvse": "Windows services",
}

// display turns "chrome.exe" into "Chrome". Unknown programs keep their name.
func display(file string) string {
	name := strings.TrimSuffix(strings.TrimSuffix(Printable(file), ".exe"), ".EXE")
	if known, ok := friendly[strings.ToLower(name)]; ok {
		return known
	}
	return name
}

// PartOfSystem reports whether a program belongs to the operating system, so
// that telling somebody to close it would be bad advice.
func PartOfSystem(name string) bool {
	return strings.HasPrefix(name, "Windows ") || strings.HasPrefix(name, "Linux ") || strings.HasPrefix(name, "macOS ") || name == "File Explorer"
}

// Printable removes what a program could use to take over the terminal: any
// program may choose its own name.
func Printable(name string) string {
	return strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name)
}
