package sample

// Translated tells whether this is the program for Intel on a Mac with an Apple processor. It
// works there, but it cannot know which program is busy.
func Translated() bool {
	translated, ok := sysctlNumber("sysctl.proc_translated", 4)
	return ok && translated != 0
}
