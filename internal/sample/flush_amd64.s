#include "textflag.h"

// func flush(first *uint32, apart, n int)
TEXT ·flush(SB), NOSPLIT, $0-24
	MOVQ first+0(FP), AX
	MOVQ apart+8(FP), BX
	MOVQ n+16(FP), CX
next:
	CLFLUSH (AX)
	ADDQ BX, AX
	DECQ CX
	JNZ  next
	MFENCE
	RET
