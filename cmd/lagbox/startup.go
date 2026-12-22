package main

import (
	"encoding/xml"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// startup explains how to start the recorder at every login. lagbox does not do
// it itself: it promises to change nothing, and a program that adds itself to
// the startup folder looks like malware, because that is what malware does.
//
// What we print is going to be run, so a path must not be able to add anything to it.
func startup(system, path string) (string, error) {
	if strings.ContainsFunc(path, unicode.IsControl) {
		return "", errors.New("the name of my folder contains a line break or something like it; move me to another one first")
	}
	var do, undo string
	switch system {
	case "Windows":
		link := `"$([Environment]::GetFolderPath('Startup'))\lagbox.lnk"`
		do = fmt.Sprintf(`$s = (New-Object -ComObject WScript.Shell).CreateShortcut(%s)
$s.TargetPath = '%s'
$s.Arguments = 'record'
$s.WindowStyle = 7
$s.Save()`, link, inPowerShellQuotes.Replace(path))
		undo = "Remove-Item " + link
	case "Linux":
		if strings.ContainsAny(path, "\"'\\") {
			return "", errors.New("systemd does not start programs from a folder with a quote or a backslash in its name; move me to another one first")
		}
		quoted := strings.ReplaceAll(path, "%", "%%") // a dollar sign means nothing in the name of the program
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
	where := language.Words("a terminal")
	if system == "Windows" {
		where = " PowerShell"
		if language.Is("") {
			where = "PowerShell"
		}
	}
	return fmt.Sprintf(language.Words("\n  lagbox changes nothing on your computer, so this step is yours.\n  Paste this into %s, and the recorder starts whenever you log in:\n\n%s\n\n  To undo it:\n\n%s\n\n  Do not move the program afterwards. It is here now:\n  %s\n\n"),
		where, indent(do), indent(undo), path), nil
}

// PowerShell ends a quoted text at a curly quote as well as at a straight one.
var inPowerShellQuotes = strings.NewReplacer("'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019", "\u201a", "\u201a\u201a", "\u201b", "\u201b\u201b")

// indent moves commands to the right, except for a file that is written word for
// word: there the end mark has to stay at the beginning of its line.
func indent(commands string) string {
	if strings.Contains(commands, "<<'END'") {
		return commands
	}
	return "    " + strings.ReplaceAll(commands, "\n", "\n    ")
}
