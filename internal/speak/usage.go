package speak

// usage is the help in English, for lagbox help.
const usage = `lagbox explains why a computer is slow.

  lagbox              check the computer now (takes four seconds)
  lagbox record       record until Ctrl+C is pressed; the last 24 hours are kept
  lagbox back 10m     show what happened in the last ten minutes
  lagbox at 14:32     show what happened around that time
  lagbox events       overheating, crashes and disk errors recorded by Windows
  lagbox live         watch the computer in the terminal, with graphs and events
  lagbox forget       delete the record
  lagbox window       open the window (Windows; the same as a double click)
  lagbox language     list the languages; "lagbox language de" chooses one
  lagbox startup      show how to start recording at login

  -json               machine-readable output, always in English
  -lang de            use another language this time only
  -version            print the version

The record contains only program names and numbers. It stays on this computer, takes
at most 20 MB, and is stored in:
  %s
`
