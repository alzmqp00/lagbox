package sample

import (
	"strings"
	"unicode"
)

// friendly maps the name of a program file to the name a person knows it by.
var friendly = map[string]string{
	"chrome": "Chrome", "msedge": "Edge", "msedgewebview2": "Edge WebView", "firefox": "Firefox", "brave": "Brave", "opera": "Opera", "vivaldi": "Vivaldi", "chromium": "Chromium", "chromium-browse": "Chromium",
	"code": "VS Code", "cursor": "Cursor", "devenv": "Visual Studio", "idea64": "IntelliJ IDEA", "pycharm64": "PyCharm", "java": "Java", "javaw": "Java",
	"compile": "Go", "cc1": "GCC", "cc1plus": "GCC", "cl": "MSVC", "msbuild": "MSBuild", "ffmpeg": "FFmpeg", "llama-server": "llama-server",
	"go": "Go", "git": "Git", "cargo": "Cargo", "ninja": "Ninja", "rg": "ripgrep", "dotnet": ".NET", "7z": "7-Zip", "7zg": "7-Zip", "7zfm": "7-Zip", "winrar": "WinRAR",
	"node": "Node.js", "python": "Python", "pythonw": "Python", "python3": "Python",
	"claude": "Claude", "powershell": "PowerShell", "pwsh": "PowerShell", "discord": "Discord", "slack": "Slack", "ms-teams": "Teams", "teams": "Teams", "zoom": "Zoom", "spotify": "Spotify", "steam": "Steam", "obs64": "OBS",
	"winword": "Word", "excel": "Excel", "powerpnt": "PowerPoint", "outlook": "Outlook", "onedrive": "OneDrive", "dropbox": "Dropbox",
	"vmmem": "WSL", "vmmemwsl": "WSL", "vmwp": "Virtual machine", "com.docker.backend": "Docker",
	"msmpeng": "Windows antivirus", "nissrv": "Windows antivirus", "mpdefendercoreservice": "Windows antivirus", "mpcmdrun": "Windows antivirus", "mssense": "Windows antivirus",
	"searchindexer": "Windows Search", "searchhost": "Windows Search", "searchapp": "Windows Search", "searchprotocolhost": "Windows Search", "searchfilterhost": "Windows Search",
	"tiworker": "Windows Update", "trustedinstaller": "Windows Update", "mousocoreworker": "Windows Update", "usoclient": "Windows Update", "wuauclt": "Windows Update",
	"dwm": "Windows desktop", "startmenuexperiencehost": "Windows desktop", "shellexperiencehost": "Windows desktop", "shellhost": "Windows desktop", "textinputhost": "Windows desktop", "applicationframehost": "Windows desktop", "lockapp": "Windows desktop",
	"explorer": "File Explorer", "system": "Windows itself", "registry": "Windows itself", "taskmgr": "Task Manager",
	"svchost": "Windows services", "services": "Windows services", "wininit": "Windows services", "winlogon": "Windows services", "csrss": "Windows services", "smss": "Windows services", "lsass": "Windows services", "lsaiso": "Windows services",
	"fontdrvhost": "Windows services", "sihost": "Windows services", "taskhostw": "Windows services", "dllhost": "Windows services", "spoolsv": "Windows services", "audiodg": "Windows services", "wudfhost": "Windows services", "ctfmon": "Windows services",
	"runtimebroker": "Windows services", "backgroundtaskhost": "Windows services", "dashost": "Windows services", "werfault": "Windows services", "mscorsvw": "Windows services", "ngentask": "Windows services",
	"avp": "Kaspersky", "avastsvc": "Avast", "avgsvc": "AVG", "vsserv": "Bitdefender", "bdservicehost": "Bitdefender", "mcshield": "McAfee", "ekrn": "ESET", "mbamservice": "Malwarebytes", "coreserviceshell": "Trend Micro", "ntrtscan": "Trend Micro",
	"malwarebytes": "Malwarebytes", "avgui": "AVG", "avastui": "Avast", "avpui": "Kaspersky", "egui": "ESET", "nortonsecurity": "Norton", "nortonsvc": "Norton", "ccsvchst": "Symantec", "csfalconservice": "CrowdStrike", "falcon-sensor": "CrowdStrike", "sentinelagent": "SentinelOne", "sophosfilescanner": "Sophos", "savservice": "Sophos", "avguard": "Avira",
	"hipsdaemon": "Huorong", "zhudongfangyu": "360 Total Security", "360tray": "360 Total Security", "qqpcrtp": "Tencent PC Manager", "v3svc": "AhnLab V3", "asdsvc": "AhnLab V3", "ayagent": "ALYac", "clamd": "ClamAV", "clamonacc": "ClamAV", "wdavdaemon": "Microsoft Defender",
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
	if PartOfSystem(name) || name == "Windows antivirus" { // it only calls itself like that
		return `"` + name + `"`
	}
	if letters := []rune(name); len(letters) > longest {
		return string(letters[:longest-1]) + "…"
	}
	return name
}

const longest = 60 // letters. Windows allows names of 255, which no sentence can hold

// Antivirus reports whether a program protects the computer by looking at files. Only
// the one of Windows has been measured. The others are known by the names of their files.
func Antivirus(name string) bool {
	switch name {
	case "Windows antivirus", "Microsoft Defender", "Kaspersky", "Avast", "AVG", "Bitdefender", "McAfee", "ESET", "Malwarebytes", "Trend Micro", "Norton", "Symantec",
		"CrowdStrike", "SentinelOne", "Sophos", "Avira", "Huorong", "360 Total Security", "Tencent PC Manager", "AhnLab V3", "ALYac", "ClamAV":
		return true
	}
	return false
}

// Browser reports whether a program shows web pages, each in a tab.
func Browser(name string) bool {
	switch name {
	case "Chrome", "Google Chrome", "Chromium", "Edge", "Microsoft Edge", "Firefox", "Brave", "Brave Browser", "Safari", "Opera", "Vivaldi", "Arc":
		return true
	}
	return false
}

// MacOwn stands for the programs of macOS and of other users together. The system does not
// tell others what those do, only how much time is missing.
const MacOwn = "macOS itself"

// PartOfSystem reports whether a program belongs to the operating system, so
// that telling somebody to close it would be bad advice.
func PartOfSystem(name string) bool {
	return systemNames[name]
}

var systemNames = func() map[string]bool {
	names := map[string]bool{MacOwn: true}
	for _, table := range []map[string]string{friendly, macNames} {
		for _, name := range table {
			if strings.HasPrefix(name, "Windows ") || strings.HasPrefix(name, "Linux ") || strings.HasPrefix(name, "macOS ") || name == "File Explorer" {
				names[name] = true
			}
		}
	}
	return names
}()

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
