//go:build linux || darwin

package sample

// flush throws n lines of memory out of the caches of the processor, so that they
// have to come from the memory itself. A line may be 64 or 128 bytes, but the places
// are far enough apart that each one needs its own instruction.
//
// The instruction, DC CIVAC, is one that the system has to allow to programs, or it
// ends them. Linux does (SCTLR_EL1.UCI in arch/arm64/include/asm/sysreg.h), and so
// does macOS (SCTLR_UCI_ENABLED in SCTLR_EL1_REQUIRED, osfmk/arm64/proc_reg.h of
// xnu). Nobody has looked at Windows, so there it is not used. A cache that belongs
// to the memory rather than to the processor, as some chips have, is not emptied,
// and then this is the way to that cache.
//
//go:noescape
func flush(first *uint32, apart, n int)
