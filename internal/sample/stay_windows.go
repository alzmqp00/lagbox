package sample

const reserved = 48 << 20 // bytes; the recorder uses about 28 MB, the window 44

// StayInMemory asks Windows not to move this program to the disk when memory runs out.
// That is the very moment that has to be recorded, and without this the recorder stood
// still like everybody else: there was a hole in the record where the answer should be.
// It is only for programs that keep running.
func StayInMemory() bool {
	const keepAtLeast, noUpperLimit = 0x1, 0x8
	set := kernel32.NewProc("SetProcessWorkingSetSizeEx")
	if set.Find() != nil {
		return false
	}
	self, _, _ := kernel32.NewProc("GetCurrentProcess").Call()
	ok, _, _ := set.Call(self, reserved, 8*reserved, keepAtLeast|noUpperLimit)
	return ok != 0
}
