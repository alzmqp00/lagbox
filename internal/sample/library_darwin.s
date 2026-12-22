#include "textflag.h"

// The addresses of the two functions of macOS through which all others are found.

TEXT dlopen_jump<>(SB), NOSPLIT, $0-0
	JMP	libc_dlopen(SB)

GLOBL	·dlopenAddress(SB), RODATA, $8
DATA	·dlopenAddress(SB)/8, $dlopen_jump<>(SB)

TEXT dlsym_jump<>(SB), NOSPLIT, $0-0
	JMP	libc_dlsym(SB)

GLOBL	·dlsymAddress(SB), RODATA, $8
DATA	·dlsymAddress(SB)/8, $dlsym_jump<>(SB)
