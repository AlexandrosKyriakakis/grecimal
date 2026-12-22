#include "textflag.h"

// ADDQ, SUBQ and IMULQ set the overflow flag when the result does not fit int64.
#define ROW(op, i) MOVQ i(SI), AX; op i(DX), AX; JOS overflow; MOVQ AX, i(DI)

#define ROWS(name, op) \
TEXT name(SB),NOSPLIT|NOFRAME,$0-33; \
	PCALIGN $64; \
loop: \
	ROW(op, 0); \
	ROW(op, 8); \
	ROW(op, 16); \
	ROW(op, 24); \
	ROW(op, 32); \
	ROW(op, 40); \
	ROW(op, 48); \
	ROW(op, 56); \
	ADDQ $64, DI; \
	ADDQ $64, SI; \
	ADDQ $64, DX; \
	SUBQ $8, CX; \
	JNE loop; \
	MOVB $1, ret+32(FP); \
	RET; \
overflow: \
	MOVB $0, ret+32(FP); \
	RET

ROWS(·add64, ADDQ)
ROWS(·sub64, SUBQ)
ROWS(·mul64, IMULQ)

#define PRODUCT(i) MOVQ i(SI), AX; IMULQ i(DI); ADDQ AX, R8; ADCQ DX, R9; JOS overflow

TEXT ·dot128(SB),NOSPLIT,$0-48
	MOVQ x+0(FP), SI
	MOVQ y+8(FP), DI
	MOVQ n+16(FP), CX
	XORL R8, R8
	XORL R9, R9
	SUBQ $8, CX
	JLT rest
	PCALIGN $64
loop:
	PRODUCT(0)
	PRODUCT(8)
	PRODUCT(16)
	PRODUCT(24)
	PRODUCT(32)
	PRODUCT(40)
	PRODUCT(48)
	PRODUCT(56)
	ADDQ $64, SI
	ADDQ $64, DI
	SUBQ $8, CX
	JGE loop
rest:
	ADDQ $8, CX
	JEQ done
row:
	PRODUCT(0)
	ADDQ $8, SI
	ADDQ $8, DI
	DECQ CX
	JNE row
done:
	MOVQ R8, ret_lo+24(FP)
	MOVQ R9, ret_hi+32(FP)
	SARQ $63, R9
	MOVQ R9, ret_top+40(FP)
	RET
overflow:
	JMP ·dotExact(SB)
