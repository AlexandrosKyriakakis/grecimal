#include "go_asm.h"
#include "textflag.h"

// LOAD reads 8 rows of x to V0-V3 and of y to V4-V7, SAVE writes V0-V3.
#define LOAD \
	FLDPQ 32(R1), (F2, F3); \
	FLDPQ.P 64(R1), (F0, F1); \
	FLDPQ 32(R2), (F6, F7); \
	FLDPQ.P 64(R2), (F4, F5)

#define SAVE \
	FSTPQ (F2, F3), 32(R0); \
	FSTPQ.P (F0, F1), 64(R0)

#define EACH(op) \
	op V4.D2, V0.D2, V0.D2; \
	op V5.D2, V1.D2, V1.D2; \
	op V6.D2, V2.D2, V2.D2; \
	op V7.D2, V3.D2, V3.D2

// VSQADD, VSQSUB and VSQXTN set FPSR.QC, bit 27, when a value does not fit, until it is cleared. Reading or
// writing FPSR waits for the vector instructions before, so short columns use SIGN.

// SIGN sets r to x op y and the top bits of x if that does not fit: x + y = r overflows if and only if x > r
// differs from y < 0. So does r + y = x, which is x - y = r.
#define SIGN(op, OVER, x, y, r) \
	op y.D2, x.D2, r.D2; \
	OVER(x, r); \
	VEOR y.B16, x.B16, x.B16
#define ABOVE(x, r) VCMGT r.D2, x.D2, x.D2
#define BELOW(x, r) VCMGT x.D2, r.D2, x.D2

#define SUMS(name, sat, op, OVER) \
TEXT name(SB),NOSPLIT,$0-73; \
	MOVD dst_base+0(FP), R0; \
	MOVD x_base+24(FP), R1; \
	MOVD x_len+32(FP), R3; \
	MOVD y_base+48(FP), R2; \
	CMP $48, R3; \
	BHI long; \
	VEOR V16.B16, V16.B16, V16.B16; \
short: \
	LOAD; \
	SIGN(op, OVER, V0, V4, V20); \
	SIGN(op, OVER, V1, V5, V21); \
	SIGN(op, OVER, V2, V6, V22); \
	SIGN(op, OVER, V3, V7, V23); \
	VORR V1.B16, V0.B16, V0.B16; \
	VORR V3.B16, V2.B16, V2.B16; \
	VORR V2.B16, V0.B16, V0.B16; \
	VORR V0.B16, V16.B16, V16.B16; \
	FSTPQ (F22, F23), 32(R0); \
	FSTPQ.P (F20, F21), 64(R0); \
	SUBS $8, R3, R3; \
	BNE short; \
	VSHRN $32, V16.D2, V16.S2; \
	VMOV V16.D[0], R3; \
	TST $0x8000000080000000, R3; \
	CSET EQ, R3; \
	MOVB R3, ret+72(FP); \
	RET; \
long: \
	MSR ZR, FPSR; \
	PCALIGN $64; \
loop: \
	LOAD; \
	EACH(sat); \
	SAVE; \
	SUBS $8, R3, R3; \
	BNE loop; \
	MRS FPSR, R3; \
	UBFX $27, R3, $1, R3; \
	EOR $1, R3, R3; \
	MOVB R3, ret+72(FP); \
	RET

SUMS(·add64, VSQADD, VADD, ABOVE)
SUMS(·sub64, VSQSUB, VSUB, BELOW)

// ROWS reads the four rows at offsets a and b. LOWER sets R15, R16, R17 and R19 to the lower words of their
// products, UPPER sets R7, R8, R11 and R12 to the upper words.
#define ROWS(a, b) \
	LDP a(R1), (R7, R8); \
	LDP a(R2), (R9, R10); \
	LDP b(R1), (R11, R12); \
	LDP b(R2), (R13, R14)
#define LOWER \
	MUL R7, R9, R15; \
	MUL R8, R10, R16; \
	MUL R11, R13, R17; \
	MUL R12, R14, R19
#define UPPER \
	SMULH R7, R9, R7; \
	SMULH R8, R10, R8; \
	SMULH R11, R13, R11; \
	SMULH R12, R14, R12
#define PRODUCTS(a, b) ROWS(a, b); LOWER; UPPER

// SHORT does without the upper words, which take 4 of the 7 cycles per row on Neoverse N1. It reads four rows and jumps
// to wide if a product may not fit int64. CLS(x) counts the bits below the sign that equal it, so |x| <= 2^(63-CLS(x)).
// If CLS(x) + CLS(y), at most 126, has bit 6 set, |x*y| <= 2^62.
#define SIGNS(x, y, sum) CLS x, R15; CLS y, R16; ADD R15, R16, sum
#define SHORT(wide) \
	ROWS(0, 16); \
	SIGNS(R7, R9, R20); \
	SIGNS(R8, R10, R21); \
	SIGNS(R11, R13, R22); \
	SIGNS(R12, R14, R23); \
	AND R20, R21, R20; \
	AND R22, R23, R22; \
	AND R20, R22, R20; \
	TBZ $6, R20, wide; \
	LOWER

// STORE writes the lower words and collects in R4 where an upper word is not the sign of its lower word.
#define STORE(a, b) \
	STP (R15, R16), a(R0); \
	STP (R17, R19), b(R0); \
	EOR R15->63, R7, R7; \
	EOR R16->63, R8, R8; \
	EOR R17->63, R11, R11; \
	EOR R19->63, R12, R12; \
	ORR R7, R8, R7; \
	ORR R11, R12, R11; \
	ORR R7, R4, R4; \
	ORR R11, R4, R4

TEXT ·mul64(SB),NOSPLIT,$0-73
	MOVD dst_base+0(FP), R0
	MOVD x_base+24(FP), R1
	MOVD x_len+32(FP), R3
	MOVD y_base+48(FP), R2
	MOVD ZR, R4
	MOVBU ·slowMul(SB), R5
	CBNZ R5, slow
	PCALIGN $64
loop:
	PRODUCTS(0, 16)
	STORE(0, 16)
	PRODUCTS(32, 48)
	STORE(32, 48)
	ADD $64, R0, R0
	ADD $64, R1, R1
	ADD $64, R2, R2
	SUBS $8, R3, R3
	BNE loop
done:
	CMP $0, R4
	CSET EQ, R4
	MOVB R4, ret+72(FP)
	RET
wide:
	PRODUCTS(0, 16)
	STORE(0, 16)
	B next
slow:
	SHORT(wide)
	STP (R15, R16), (R0)
	STP (R17, R19), 16(R0)
next:
	ADD $32, R0, R0
	ADD $32, R1, R1
	ADD $32, R2, R2
	SUBS $4, R3, R3
	BNE slow
	B done

// TOTAL adds the products to R4:R3 and R6:R5.
#define TOTAL \
	ADDS R15, R3, R3; \
	ADCS R7, R4, R4; \
	BVS overflow; \
	ADDS R16, R5, R5; \
	ADCS R8, R6, R6; \
	BVS overflow; \
	ADDS R17, R3, R3; \
	ADCS R11, R4, R4; \
	BVS overflow; \
	ADDS R19, R5, R5; \
	ADCS R12, R6, R6; \
	BVS overflow

TEXT ·dot128(SB),NOSPLIT,$0-73
	MOVD x_base+0(FP), R1
	MOVD x_len+8(FP), R0
	MOVD y_base+24(FP), R2
	MOVD ZR, R3
	MOVD ZR, R4
	MOVD ZR, R5
	MOVD ZR, R6
	MOVBU ·slowMul(SB), R7
	CBNZ R7, slow
	PCALIGN $64
loop:
	PRODUCTS(0, 16)
	TOTAL
	PRODUCTS(32, 48)
	TOTAL
	ADD $64, R1, R1
	ADD $64, R2, R2
	SUBS $8, R0, R0
	BNE loop
done:
	ADDS R5, R3, R3
	ADCS R6, R4, R4
	BVS overflow
	ASR $63, R4, R5
	MOVD R3, t_lo+48(FP)
	MOVD R4, t_hi+56(FP)
	MOVD R5, t_top+64(FP)
	MOVD $1, R3
	MOVB R3, ok+72(FP)
	RET
overflow:
	MOVB ZR, ok+72(FP)
	RET
wide:
	PRODUCTS(0, 16)
	B next
slow:
	SHORT(wide)
	ASR $63, R15, R7
	ASR $63, R16, R8
	ASR $63, R17, R11
	ASR $63, R19, R12
next:
	TOTAL
	ADD $32, R1, R1
	ADD $32, R2, R2
	SUBS $4, R0, R0
	BNE slow
	B done

// MIX computes 4 rows of x*R4 op y. A product fits if x + R5 is at most R6, unsigned.
#define MIX(loop, op) \
loop: \
	LDP (R1), (R7, R8); \
	LDP 16(R1), (R9, R10); \
	LDP (R2), (R11, R12); \
	LDP 16(R2), (R13, R14); \
	ADD R5, R7, R15; \
	ADD R5, R8, R16; \
	ADD R5, R9, R17; \
	ADD R5, R10, R19; \
	MUL R4, R7, R7; \
	MUL R4, R8, R8; \
	MUL R4, R9, R9; \
	MUL R4, R10, R10; \
	CMP R6, R15; \
	CCMP LS, R16, R6, $2; \
	CCMP LS, R17, R6, $2; \
	CCMP LS, R19, R6, $2; \
	BHI done; \
	op R11, R7, R7; \
	BVS done; \
	op R12, R8, R8; \
	BVS done; \
	op R13, R9, R9; \
	BVS done; \
	op R14, R10, R10; \
	BVS done; \
	STP (R7, R8), (R0); \
	STP (R9, R10), 16(R0); \
	ADD $32, R0, R0; \
	ADD $32, R1, R1; \
	ADD $32, R2, R2; \
	SUBS $4, R3, R3; \
	BNE loop

TEXT ·mix64(SB),NOSPLIT,$0-104
	MOVD dst_base+0(FP), R0
	MOVD x_base+24(FP), R1
	MOVD x_len+32(FP), R3
	MOVD y_base+48(FP), R2
	MOVD m+72(FP), R4
	MOVD limit+80(FP), R5
	MOVBU op+88(FP), R7
	MOVD R3, R20
	LSL $1, R5, R6
	CBNZ R7, minus
	PCALIGN $64
	MIX(plus, ADDS)
	B done
	PCALIGN $64
	MIX(minus, SUBS)
done:
	SUB R3, R20, R3
	MOVD R3, rows+96(FP)
	RET

// INT32 narrows the 8 values in a, b, c and d to lo and hi.
#define INT32(a, b, c, d, lo, hi) \
	VSQXTN a.D2, lo.S2; \
	VSQXTN2 b.D2, lo.S4; \
	VSQXTN c.D2, hi.S2; \
	VSQXTN2 d.D2, hi.S4

// TIMES sets V0-V3 to the products of V16 and V17 with lo and hi.
#define TIMES(lo, hi) \
	VSMULL lo.S2, V16.S2, V0.D2; \
	VSMULL2 lo.S4, V16.S4, V1.D2; \
	VSMULL hi.S2, V17.S2, V2.D2; \
	VSMULL2 hi.S4, V17.S4, V3.D2

// The int32 kernels check FPSR.QC after each block of R6 rows. R3 is the number of rows left. Blocks grow from 64
// to 256 rows, because columns with many large values fail in the first one.
#define START MSR ZR, FPSR; MOVD R3, R8; MOVD $64, R9
#define BLOCK CMP R9, R3; CSEL LO, R3, R9, R6; MOVD R6, R7
#define CHECK(next, miss, done) \
	MRS FPSR, R7; \
	TBNZ $27, R7, miss; \
	SUBS R6, R3, R3; \
	BEQ done; \
	TBNZ $8, R9, next; \
	LSL $1, R9, R9; \
	B next

#define MIX32(loop, op) \
loop: \
	LOAD; \
	INT32(V0, V1, V2, V3, V16, V17); \
	TIMES(V30, V30); \
	EACH(op); \
	SAVE; \
	SUBS $8, R7, R7; \
	BNE loop

TEXT ·mix32(SB),NOSPLIT,$0-96
	MOVD dst_base+0(FP), R0
	MOVD x_base+24(FP), R1
	MOVD x_len+32(FP), R3
	MOVD y_base+48(FP), R2
	MOVD m+72(FP), R4
	MOVBU op+80(FP), R5
	VDUP R4, V30.S4
	START
next:
	BLOCK
	CMP $1, R5
	BEQ minus
	BHI times
	PCALIGN $32
	MIX32(plus, VSQADD)
	B check
	PCALIGN $32
	MIX32(minus, VSQSUB)
	B check
	PCALIGN $32
times:
	LOAD
	INT32(V0, V1, V2, V3, V16, V17)
	INT32(V4, V5, V6, V7, V18, V19)
	TIMES(V18, V19)
	SAVE
	SUBS $8, R7, R7
	BNE times
check:
	CHECK(next, done, done)
done:
	SUB R3, R8, R3
	MOVD R3, rows+88(FP)
	RET

// dot32 adds 4 products to one lane. V24 is their sum modulo 2^64 and V25 the sum of the upper halves, V26 and V27
// are both before the block. The lower halves add less than 2^64, so the carry into bit 64 is 1 if and only if the
// sum is below V25 << 32.
TEXT ·dot32(SB),NOSPLIT,$0-80
	MOVD x_base+0(FP), R1
	MOVD x_len+8(FP), R3
	MOVD y_base+24(FP), R2
	VEOR V24.B16, V24.B16, V24.B16
	VEOR V25.B16, V25.B16, V25.B16
	START
next:
	BLOCK
	VMOV V24.B16, V26.B16
	VMOV V25.B16, V27.B16
	PCALIGN $32
loop:
	LOAD
	INT32(V0, V1, V2, V3, V16, V17)
	INT32(V4, V5, V6, V7, V18, V19)
	TIMES(V18, V19)
	VSQADD V1.D2, V0.D2, V0.D2
	VSQADD V3.D2, V2.D2, V2.D2
	VSQADD V2.D2, V0.D2, V0.D2
	VADD V0.D2, V24.D2, V24.D2
	VSSHR $32, V0.D2, V0.D2
	VADD V0.D2, V25.D2, V25.D2
	SUBS $8, R7, R7
	BNE loop
	CHECK(next, miss, done)
miss:
	VMOV V26.B16, V24.B16
	VMOV V27.B16, V25.B16
done:
	SUB R3, R8, R3
	MOVD R3, rows+72(FP)
	VADDP V25.D2, V24.D2, V24.D2
	VMOV V24.D[0], R3
	VMOV V24.D[1], R4
	CMP R4<<32, R3
	ASR $32, R4, R4
	CINC LO, R4, R4
	ASR $63, R4, R5
	MOVD R3, t_lo+48(FP)
	MOVD R4, t_hi+56(FP)
	MOVD R5, t_top+64(FP)
	RET

// EIGHT adds 8 values to V0 modulo 2^64 and their upper halves to hi1 and hi2. The Go assembler does not know the two
// instructions SADALP V20.S4, Vhi1.D2 and SADALP V21.S4, Vhi2.D2.
#define EIGHT(at, hi1, hi2) \
	FLDPQ at(R0), (F16, F17); \
	FLDPQ (at+32)(R0), (F18, F19); \
	VUZP2 V17.S4, V16.S4, V20.S4; \
	VUZP2 V19.S4, V18.S4, V21.S4; \
	WORD $(0x4ea06800 | 20<<5 | hi1); \
	WORD $(0x4ea06800 | 21<<5 | hi2); \
	VADD V17.D2, V16.D2, V16.D2; \
	VADD V19.D2, V18.D2, V18.D2; \
	VADD V18.D2, V16.D2, V16.D2; \
	VADD V16.D2, V0.D2, V0.D2

// sum64 leaves more than chunk values to sumLong. The lower halves make less than 2^64, so it finds the carry into
// bit 64 as dot32 does.
TEXT ·sum64(SB),NOSPLIT,$0-56
	MOVD x_base+0(FP), R0
	MOVD x_len+8(FP), R1
	MOVBU p+24(FP), R2
	MOVD ZR, R3
	MOVD ZR, R4
	CMP $const_chunk, R1
	BGT long
	CMP $8, R1
	BLO rest
	VEOR V0.B16, V0.B16, V0.B16
	VEOR V4.B16, V4.B16, V4.B16
	VEOR V5.B16, V5.B16, V5.B16
	VEOR V6.B16, V6.B16, V6.B16
	VEOR V7.B16, V7.B16, V7.B16
	TBZ $3, R1, even
	EIGHT(0, 4, 5)
	ADD $64, R0, R0
even:
	ANDS $~15, R1, R5
	BEQ end
	PCALIGN $32
loop:
	EIGHT(0, 4, 5)
	EIGHT(64, 6, 7)
	ADD $128, R0, R0
	SUBS $16, R5, R5
	BNE loop
end:
	VADD V5.D2, V4.D2, V4.D2
	VADD V7.D2, V6.D2, V6.D2
	VADD V6.D2, V4.D2, V4.D2
	VADDP V4.D2, V0.D2, V0.D2
	VMOV V0.D[0], R3
	VMOV V0.D[1], R4
	CMP R4<<32, R3
	ASR $32, R4, R4
	CINC LO, R4, R4
rest:
	ANDS $7, R1, R1
	BEQ total
one:
	MOVD.P 8(R0), R5
	ASR $63, R5, R6
	ADDS R5, R3, R3
	ADC R6, R4, R4
	SUBS $1, R1, R1
	BNE one
total:
	ASR $63, R4, R5
	EOR R5, R3, R3
	EOR R5, R4, R4
	SUBS R5, R3, R3
	SBC R5, R4, R4
	AND $0x80000000, R5, R5
	ORR R5, R2, R2
	ORR R3, R4, R5
	CMP $0, R5
	CSEL EQ, ZR, R2, R2
	STP (R3, R4), ret_lo+32(FP)
	MOVW R2, ret_flags+48(FP)
	RET
long:
	B ·sumLong(SB)
