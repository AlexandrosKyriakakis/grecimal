#include "textflag.h"

// These functions need AVX2 and FMA, which only useAVX2 promises.

// COLUMNS points DI, SI and DX behind the CX rows, and CX counts from -rows up to 0. If a loop stops early, a second
// COLUMNS points them at the rows that are left.
#define COLUMNS \
	LEAQ (DI)(CX*8), DI; \
	LEAQ (SI)(CX*8), SI; \
	LEAQ (DX)(CX*8), DX; \
	NEGQ CX

#define SPLAT(value, X, Y) MOVQ $value, AX; VMOVQ AX, X; VPBROADCASTQ X, Y

// LANES256 adds the lanes of A and those of B into the two lanes of X0.
#define LANES256(A, B) \
	VPUNPCKLQDQ B, A, Y2; \
	VPUNPCKHQDQ B, A, Y3; \
	VPADDQ Y3, Y2, Y2; \
	VEXTRACTI128 $1, Y2, X3; \
	VPADDQ X3, X2, X0

// ROWS256 finds overflow in the sign bits: unless they overflow, x + y < x and x - y > x exactly if y < 0.
#define ROWS256(name, op, less, more) \
TEXT name(SB),NOSPLIT|NOFRAME,$0-33; \
	COLUMNS; \
	VPXOR Y3, Y3, Y3; \
	PCALIGN $64; \
loop: \
	VMOVDQU (SI)(CX*8), Y0; \
	VMOVDQU (DX)(CX*8), Y1; \
	op Y1, Y0, Y2; \
	VMOVDQU Y2, (DI)(CX*8); \
	VPCMPGTQ less, more, Y0; \
	VPXOR Y1, Y0, Y0; \
	VPOR Y0, Y3, Y3; \
	ADDQ $4, CX; \
	JNE loop; \
	VMOVMSKPD Y3, AX; \
	TESTL AX, AX; \
	SETEQ ret+32(FP); \
	VZEROUPPER; \
	RET

ROWS256(·add256, VPADDQ, Y2, Y0)
ROWS256(·sub256, VPSUBQ, Y0, Y2)

// NARROW and WIDE set Y2 + Y3 to x*m, x in Y0. NARROW is for m < 2^32: Y8 is m and Y9 is m<<32, so that VPMULLD leaves
// the product of m and the upper half of x in the upper half. WIDE is for |x| < 2^31 and m = 2^31*Y9 + Y8.
#define NARROW_M VPSLLQ $32, Y8, Y9
#define NARROW VPMULUDQ Y8, Y0, Y2; VPMULLD Y9, Y0, Y3
#define WIDE_M VPSRLQ $31, Y8, Y9; VPSLLQ $33, Y8, Y8; VPSRLQ $33, Y8, Y8
#define WIDE VPMULDQ Y8, Y0, Y2; VPMULDQ Y9, Y0, Y3; VPSLLQ $31, Y3, Y3

// MIX256 is a loop of MIXES. x is within +-lim, so that p = x*m fits, exactly if x + low <= high as signed numbers.
// The result r = a op b needs the test of ROWS256. The exit stands first to keep the jumps short and off the 32-byte
// boundaries (JCC erratum of Skylake).
#define MIX256(loop, done, product, op, a, b, less, more, sign) \
	PCALIGN $64; \
done: \
	VZEROUPPER; \
	TESTQ CX, CX; \
	JNE left; \
	MOVB $1, ret+40(FP); \
	RET; \
loop: \
	VMOVDQU (SI)(CX*8), Y0; \
	VMOVDQU (DX)(CX*8), Y1; \
	product; \
	VPADDQ Y3, Y2, Y2; \
	op b, a, Y3; \
	VPCMPGTQ less, more, Y4; \
	VPXOR sign, Y4, Y4; \
	VPADDQ Y10, Y0, Y0; \
	VPCMPGTQ Y11, Y0, Y0; \
	VPOR Y0, Y4, Y4; \
	VMOVMSKPD Y4, AX; \
	TESTL AX, AX; \
	JNE done; \
	VMOVDQU Y3, (DI)(CX*8); \
	ADDQ $4, CX; \
	JNE loop; \
	JMP done

// MIXES takes m in R9 and op in R10. Y10 is lim - 2^63 and Y11 is 2*lim - 2^63 for lim = (2^63 - 2^12) / m.
#define MIXES(name, factors, product) \
TEXT name(SB),NOSPLIT|NOFRAME,$0-41; \
	COLUMNS; \
	VMOVQ R9, X8; \
	VPBROADCASTQ X8, Y8; \
	factors; \
	MOVQ $0x43dffffffffffffc, AX; \ // 2^63 - 2^12
	VMOVQ AX, X1; \
	VCVTSI2SDQ R9, X1, X2; \
	VDIVSD X2, X1, X1; \
	SPLAT(0x8000000000000000, X0, Y0); \
	VCVTTSD2SIQ X1, AX; \
	VMOVQ AX, X11; \
	VPBROADCASTQ X11, Y11; \
	VPADDQ Y11, Y0, Y10; \
	VPADDQ Y11, Y10, Y11; \
	CMPL R10, $1; \
	JCS plus; \
	JEQ minus; \
	JMP from; \
	MIX256(plus, done0, product, VPADDQ, Y2, Y1, Y3, Y2, Y1); \
	MIX256(minus, done1, product, VPSUBQ, Y2, Y1, Y2, Y3, Y1); \
	MIX256(from, done2, product, VPSUBQ, Y1, Y2, Y1, Y3, Y2) \
left: \
	COLUMNS; \
	MOVQ DI, dst+0(FP); \
	MOVQ SI, x+8(FP); \
	MOVQ DX, y+16(FP); \
	MOVQ CX, n+24(FP); \
	JMP ·mixExact(SB)

MIXES(·mix256, NARROW_M, NARROW)
MIXES(·wide256, WIDE_M, WIDE)

#define ROW256(i) MOVQ i(SI)(CX*8), AX; IMULQ i(DX)(CX*8), AX; JOS overflow; MOVQ AX, i(DI)(CX*8)

// mul256 tests 4 rows at a time and has three loops. small needs x and y in [-2^30, 2^30). large takes x as 2^32*h + l,
// with l in [-2^31, 2^31), and needs y and h*y in [-2^30, 2^30), so that 2^32*h*y + l*y is below 2^63. From 2^63 - 2^31
// on, h wraps to -2^31 and passes with y = 0 alone. If a test fails, x and y change places. If these rows fail again,
// exact takes 32 rows, and 32 more if the rows after them fail. R8 is the row of the last failure or the end of exact.
TEXT ·mul256(SB),NOSPLIT|NOFRAME,$0-33
	COLUMNS
	XORL R8, R8
	SPLAT(0x40000000, X8, Y8)
	SPLAT(0xffffffff80000000, X9, Y9)
	SPLAT(0x80000000, X10, Y10)
	PCALIGN $64
small:
	VMOVDQU (SI)(CX*8), Y0
	VMOVDQU (DX)(CX*8), Y1
	VPADDQ Y0, Y8, Y2
	VPADDQ Y1, Y8, Y3
	VPOR Y2, Y3, Y3
	VPTEST Y9, Y3
	JNE large
	VPMULDQ Y0, Y1, Y0
	VMOVDQU Y0, (DI)(CX*8)
	ADDQ $4, CX
	JNE small
done:
	MOVB $1, ret+32(FP)
	VZEROUPPER
	RET
	PCALIGN $64 // large starts 11 bytes later: its jumps are off the 32-byte boundaries, too
swap:
	XCHGQ SI, DX
	CMPQ CX, R8
	MOVQ CX, R8
	JEQ exact
large:
	VMOVDQU (DX)(CX*8), Y1
	VPADDQ (SI)(CX*8), Y10, Y2
	VPSHUFD $0xf5, Y2, Y2 // h
	VPMULDQ (SI)(CX*8), Y1, Y0
	VPMULDQ Y2, Y1, Y2
	VPADDQ Y1, Y8, Y1
	VPADDQ Y2, Y8, Y3
	VPOR Y1, Y3, Y3
	VPTEST Y9, Y3
	JNE swap
	VPSLLQ $32, Y2, Y2
	VPADDQ Y2, Y0, Y0
	VMOVDQU Y0, (DI)(CX*8)
	ADDQ $4, CX
	JNE large
	JMP done
exact:
	ADDQ $32, R8
rows:
	ROW256(0)
	ROW256(8)
	ROW256(16)
	ROW256(24)
	ADDQ $4, CX
	JEQ done
	CMPQ CX, R8
	JNE rows
	JMP large
overflow:
	MOVB $0, ret+32(FP)
	VZEROUPPER
	RET

#define PRODUCT(i) MOVQ i(SI), AX; IMULQ i(DI); ADDQ AX, R8; ADCQ DX, R9; JOS overflow

// UNIT turns the integers a and b into the doubles X = a/2^50 and Y = b/2^50. Bit 62 of X stays clear exactly if
// |a| < 2^51: then a added to the bits of 6.0 gives 6 + a/2^50, and else a number outside (4, 8) or no number at all.
#define UNIT(i, X, Y) \
	VPADDQ i(SI), Y8, X; \
	VPADDQ i(DI), Y8, Y; \
	VSUBPD Y8, X, X; \
	VSUBPD Y8, Y, Y

// SPLIT adds h = round(a*b / 2^51) to the lanes of Y14 and a*b - 2^51*h to those of Y15, both as distances in the
// last place: h from 12.0 and the rest, which is exact, from 3/2^49.
#define SPLIT(X, Y, T) \
	VMOVAPD Y9, T; \
	VFMADD231PD Y, X, T; \
	VPADDQ T, Y14, Y14; \
	VSUBPD T, Y10, T; \
	VFMADD231PD Y, X, T; \
	VPADDQ T, Y15, Y15

// dot256 is dot128 with doubles for groups of 8 rows whose values are all below 2^51. h and the rests are below 2^51
// too, so 2048 rows of them fit int64.
TEXT ·dot256(SB),NOSPLIT,$0-65
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), CX
	MOVQ y_base+24(FP), DI
	XORL R8, R8
	XORL R9, R9
	SPLAT(0x4018000000000000, X8, Y8)   // 6.0
	SPLAT(0x4028000000000000, X9, Y9)   // 12.0
	SPLAT(0x4028000000000003, X10, Y10) // 12.0 + 3/2^49
	SPLAT(0x4000000000000000, X11, Y11) // bit 62
block:
	MOVQ $2048, BX
	CMPQ CX, BX
	CMOVQLT CX, BX
	SUBQ BX, CX
	MOVQ BX, R10
	VPXOR Y14, Y14, Y14
	VPXOR Y15, Y15, Y15
	PCALIGN $64
loop:
	UNIT(0, Y0, Y1)
	UNIT(32, Y2, Y3)
	VPOR Y0, Y1, Y4
	VPOR Y2, Y3, Y5
	VPOR Y4, Y5, Y4
	VPTEST Y11, Y4
	JNE exact
	SPLIT(Y0, Y1, Y4)
	SPLIT(Y2, Y3, Y5)
next:
	ADDQ $64, SI
	ADDQ $64, DI
	SUBQ $8, BX
	JNE loop
	LANES256(Y14, Y15)
	VMOVQ X0, AX
	MOVQ $0x4028000000000000, DX
	IMULQ R10, DX
	SUBQ DX, AX // the sum of h
	MOVQ AX, DX
	SHLQ $51, AX
	SARQ $13, DX
	ADDQ AX, R8
	ADCQ DX, R9
	JOS overflow
	VPEXTRQ $1, X0, AX
	MOVQ $0x3cf8000000000000, DX
	IMULQ R10, DX
	SUBQ DX, AX // the sum of the rests
	CQO
	ADDQ AX, R8
	ADCQ DX, R9
	JOS overflow
	TESTQ CX, CX
	JNE block
	MOVQ R8, lo+48(FP)
	MOVQ R9, hi+56(FP)
	MOVB $1, ok+64(FP)
	VZEROUPPER
	RET
exact:
	PRODUCT(0)
	PRODUCT(8)
	PRODUCT(16)
	PRODUCT(24)
	PRODUCT(32)
	PRODUCT(40)
	PRODUCT(48)
	PRODUCT(56)
	SUBQ $8, R10
	JMP next
overflow:
	MOVB $0, ok+64(FP)
	VZEROUPPER
	RET

// sum256 adds u = x + 2^63, a number without a sign, for each row: u modulo 2^64 in Y0 and u >> 32 in Y1. Together they
// give the 128-bit sum. R9:R8 starts at -2^63 for each of these rows.
TEXT ·sum256(SB),NOSPLIT,$0-56
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), CX
	XORL R8, R8
	XORL R9, R9
	MOVQ CX, BX
	SHRQ $2, BX
	JEQ tail
	SUBQ BX, R9
	SUBQ BX, R9
	SPLAT(0x8000000000000000, X8, Y8)
	VPXOR Y0, Y0, Y0
	VPXOR Y1, Y1, Y1
	PCALIGN $64
loop:
	VPXOR (SI), Y8, Y2
	VPADDQ Y2, Y0, Y0
	VPSRLQ $32, Y2, Y2
	VPADDQ Y2, Y1, Y1
	ADDQ $32, SI
	DECQ BX
	JNE loop
	LANES256(Y0, Y1)
	VZEROUPPER
	VMOVQ X0, R8
	VPEXTRQ $1, X0, DX
	MOVQ DX, AX
	SHLQ $32, AX
	SHRQ $32, DX
	CMPQ R8, AX // below it if the sum of the lower halves carries
	ADCQ DX, R9
tail:
	ANDL $3, CX
	JEQ done
row:
	MOVQ (SI), AX
	CQO
	ADDQ AX, R8
	ADCQ DX, R9
	ADDQ $8, SI
	DECL CX
	JNE row
done:
	MOVQ R9, DX
	SARQ $63, DX
	XORQ DX, R8
	XORQ DX, R9
	SUBQ DX, R8
	SBBQ DX, R9
	MOVBLZX p+24(FP), AX
	ANDL $0x80000000, DX
	ORL DX, AX
	MOVQ R8, DX
	ORQ R9, DX
	CMOVLEQ DX, AX // no sign and scale for zero
	MOVQ R8, ret_lo+32(FP)
	MOVQ R9, ret_hi+40(FP)
	MOVL AX, ret_flags+48(FP)
	RET
