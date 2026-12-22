//go:build !amd64.v4

#include "textflag.h"

// func xgetbv() uint32
TEXT ·xgetbv(SB),NOSPLIT,$0-4
	XORL CX, CX
	XGETBV
	MOVL AX, ret+0(FP)
	RET
