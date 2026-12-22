//go:build linux || darwin

#include "textflag.h"

// func flush(first *uint32, apart, n int)
TEXT ·flush(SB), NOSPLIT, $0-24
	MOVD first+0(FP), R0
	MOVD apart+8(FP), R1
	MOVD n+16(FP), R2
next:
	DC   CIVAC, R0
	ADD  R1, R0
	SUBS $1, R2
	BNE  next
	DSB  $11 // ISH: wait until the lines are gone for every core
	ISB  $15
	RET
