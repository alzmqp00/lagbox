package main

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// startup explains how to start the recorder at every login. lagbox does not do
// it itself: it promises to change nothing, and a program that adds itself to
// the startup folder looks like malware, because that is what malware does.
func startup(system, path string) string {
	var do, undo string
	switch system {
	case "Windows":
		link := `"$([Environment]::GetFolderPath('Startup'))\lagbox.lnk"`
		do = fmt.Sprintf(`$s = (New-Object -ComObject WScript.Shell).CreateShortcut(%s)
$s.TargetPath = '%s'
$s.Arguments = 'record'
$s.WindowStyle = 7
$s.Save()`, link, strings.ReplaceAll(path, "'", "''"))
		undo = "Remove-Item " + link
	case "Linux":
		quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "$", "$$").Replace(path)
		do = fmt.Sprintf(`mkdir -p ~/.config/systemd/user
cat > ~/.config/systemd/user/lagbox.service <<'END'
[Service]
ExecStart="%s" record
[Install]
WantedBy=default.target
END
systemctl --user enable --now lagbox`, quoted)
		undo = `systemctl --user disable --now lagbox
rm ~/.config/systemd/user/lagbox.service`
	default:
		var escaped strings.Builder
		xml.EscapeText(&escaped, []byte(path))
		do = fmt.Sprintf(`mkdir -p ~/Library/LaunchAgents
cat > ~/Library/LaunchAgents/lagbox.plist <<'END'
<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>lagbox</string>
<key>ProgramArguments</key><array><string>%s</string><string>record</string></array>
<key>RunAtLoad</key><true/>
</dict></plist>
END
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/lagbox.plist`, escaped.String())
		undo = `launchctl bootout gui/$(id -u)/lagbox
rm ~/Library/LaunchAgents/lagbox.plist`
	}
	where := "a terminal"
	if system == "Windows" {
		where = "PowerShell"
	}
	return fmt.Sprintf(`
  lagbox changes nothing on your computer, so this step is yours.
  Paste this into %s, and the recorder starts whenever you log in:

%s

  To undo it:

%s

  Do not move the program afterwards. It is here now:
  %s

`, where, indent(do), indent(undo), path)
}

// indent moves commands to the right, except for a file that is written word for
// word: there the end mark has to stay at the beginning of its line.
func indent(commands string) string {
	if strings.Contains(commands, "<<'END'") {
		return commands
	}
	return "    " + strings.ReplaceAll(commands, "\n", "\n    ")
}
