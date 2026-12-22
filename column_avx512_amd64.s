#include "textflag.h"

// These functions need AVX-512, which only useAVX512 promises.

// ENDS makes DI, SI and DX point behind the CX rows. CX counts from -rows to 0.
#define ENDS \
	LEAQ (DI)(CX*8), DI; \
	LEAQ (SI)(CX*8), SI; \
	LEAQ (DX)(CX*8), DX; \
	NEGQ CX

// TURNS runs ONE for single vectors until a multiple of 4 vectors is left, and FOUR for those.
#define TURNS(ONE, FOUR) \
	TESTQ $24, CX; \
	JEQ four; \
one: \
	ONE; \
	ADDQ $8, CX; \
	TESTQ $24, CX; \
	JNE one; \
	TESTQ CX, CX; \
	JEQ done; \
	PCALIGN $64; \
four: \
	FOUR; \
	ADDQ $32, CX; \
	JNE four; \
done:

// STORE4 writes 4 vectors after all of them are read. For rows that cross cache lines, this is faster than a store
// after each addition.
#define STORE4 \
	VMOVDQU64 Z4, (DI)(CX*8); \
	VMOVDQU64 Z5, 64(DI)(CX*8); \
	VMOVDQU64 Z6, 128(DI)(CX*8); \
	VMOVDQU64 Z7, 192(DI)(CX*8)

// SUM finds overflow in the sign bits. It replaces Y by the truth table of (X ^ R) & (Y ^ R) for a sum R, or of
// (X ^ Y) & (X ^ R) for a difference, with Y, X and R as index bits 2, 1 and 0.
#define SUM(op, overflow, i, R, X, Y) \
	VMOVDQU64 i(SI)(CX*8), X; \
	VMOVDQU64 i(DX)(CX*8), Y; \
	op Y, X, R; \
	VPTERNLOGQ $overflow, R, X, Y

#define SUM1(op, overflow) \
	SUM(op, overflow, 0, Z4, Z0, Z8); \
	VPORQ Z8, Z31, Z31; \
	VMOVDQU64 Z4, (DI)(CX*8)
#define SUM4(op, overflow) \
	SUM(op, overflow, 0, Z4, Z0, Z8); \
	SUM(op, overflow, 64, Z5, Z1, Z9); \
	SUM(op, overflow, 128, Z6, Z2, Z10); \
	SUM(op, overflow, 192, Z7, Z3, Z11); \
	VPTERNLOGQ $0xfe, Z8, Z9, Z10; \ // or
	VPTERNLOGQ $0xfe, Z10, Z11, Z31; \
	STORE4

#define ROWS512(name, op, overflow) \
TEXT name(SB),NOSPLIT|NOFRAME,$0-33; \
	ENDS; \
	VPXORQ Z31, Z31, Z31; \
	TURNS(SUM1(op, overflow), SUM4(op, overflow)) \
	VPMOVQ2M Z31, K1; \
	KORTESTB K1, K1; \
	SETEQ ret+32(FP); \
	VZEROUPPER; \
	RET

ROWS512(·add512, VPADDQ, 0x42)
ROWS512(·sub512, VPSUBQ, 0x24)

// PRODUCT and SCALED compute R modulo 2^64, and D in floating point. R is right if |D| < 2^63 - 2^14.
//
// PRODUCT: D is X*Y after three roundings, so the product is below |D|*(1 + 2^-51), and that is below 2^63.
//
// SCALED: D is X*a - R, where R is X*a + Y or X*a - Y. The exact difference is a multiple of 2^64 plus -Y or Y. D is
// off by less than 2^14 if |X*a| < 2^65, and above the limit if not. So the difference is below 2^63, |Y| is at most
// 2^63, and the multiple is 0.
#define PRODUCT(op, i, R, D, T) \
	VMOVDQU64 i(SI)(CX*8), D; \
	VMOVDQU64 i(DX)(CX*8), T; \
	op T, D, R; \
	VCVTQQ2PD D, D; \
	VCVTQQ2PD T, T; \
	VMULPD T, D, D

#define SCALED(op, i, R, D, T) \
	VMOVDQU64 i(SI)(CX*8), D; \
	VPMULLQ Z30, D, R; \
	op i(DX)(CX*8), R, R; \
	VCVTQQ2PD D, D; \
	VCVTQQ2PD R, T; \
	VFMSUB213PD T, Z29, D

// PROVE goes to label if the greatest |D|, in Z0, is not below the limit.
#define PROVE(label) \
	VPCMPUQ $5, Z31, Z0, K1; \
	KORTESTB K1, K1; \
	JNE label
#define PROVED1(ROW, op, FIX, label) \
	ROW(op, 0, Z4, Z0, Z8); \
	FIX; \
	VRANGEPD $11, Z0, Z0, Z0; \ // the greater magnitude
	PROVE(label); \
	VMOVDQU64 Z4, (DI)(CX*8)
#define PROVED4(ROW, op) \
	ROW(op, 0, Z4, Z0, Z8); \
	ROW(op, 64, Z5, Z1, Z9); \
	ROW(op, 128, Z6, Z2, Z10); \
	ROW(op, 192, Z7, Z3, Z11); \
	VRANGEPD $11, Z1, Z0, Z0; \
	VRANGEPD $11, Z3, Z2, Z2; \
	VRANGEPD $11, Z2, Z0, Z0; \
	PROVE(done); \
	STORE4

// WRAPS turns D into the multiple of 2^64 that R is off by: X*Y - R, X*a + Y - R or X*a - Y - R. Rounding turns 0 into
// less than 2^15 and leaves the others above 2^63.
#define WRAPS(V, fop) VCVTQQ2PD V, Z8; fop Z8, Z0, Z0

// PROVED512 leaves CX = 0 if every result fits. A group that D does not prove has an overflow, or a Y or a product
// close to 2^63. WRAPS then decides about its first vector.
#define PROVED512(ROW, op, V, fop) \
	ENDS; \
	MOVQ $0x43dffffffffffff0, AX; \ // 2^63 - 2^14
	VPBROADCASTQ AX, Z31; \
again: \
	TURNS(PROVED1(ROW, op, NOP, done), PROVED4(ROW, op)) \
	TESTQ CX, CX; \
	JEQ end; \
	PROVED1(ROW, op, WRAPS(V, fop), end); \
	ADDQ $8, CX; \
	JNE again; \
end: \
	VZEROUPPER; \
	TESTQ CX, CX

TEXT ·mul512(SB),NOSPLIT|NOFRAME,$0-33
	PROVED512(PRODUCT, VPMULLQ, Z4, VSUBPD)
	SETEQ ret+32(FP)
	RET

// SCALED512 takes a in Z30 and in floating point in Z29.
#define SCALED512(name, op, fop) \
TEXT name(SB),NOSPLIT|NOFRAME,$0-41; \
	PROVED512(SCALED, op, (DX)(CX*8), fop); \
	SETEQ ret+40(FP); \
	RET

SCALED512(·muladd512, VPADDQ, VADDPD)
SCALED512(·mulsub512, VPSUBQ, VSUBPD)

// dot512 adds blocks of up to 512 rows. NARROW and WIDE add the products X*Y to two totals: in integers modulo
// 2^52 or 2^104, and rounded in F. The exact total is the first plus the multiple of the modulus that brings it
// closest to F, because F is off by less than half the modulus.
//
// NARROW adds modulo 2^52 to A. F starts at CENTER = 1.5*2^92 and must stay between 0 and 2^93, where its unit is
// 2^40 or less. A product is below 2^93 then, so rounding X and Y changes it by 2 units at most and adding it to F by
// half a unit. The 512 products of a block make 1280 units, and 2^51 is 2048.
#define CENTER 0x45b8000000000000

#define NARROW(i, A, F) \
	VMOVDQU64 i(SI)(CX*8), Z0; \
	VMOVDQU64 i(DX)(CX*8), Z1; \
	VPMADD52LUQ Z1, Z0, A; \
	VCVTQQ2PD Z0, Z0; \
	VCVTQQ2PD Z1, Z1; \
	VFMADD231PD Z1, Z0, F

// Z31 collects the bits of every F. A sum of 2^93 or more has a greater exponent than CENTER, so it sets a bit that
// CENTER does not have, and so does a negative one.
#define NARROW1 \
	NARROW(0, Z16, Z20); \
	VPORQ Z20, Z31, Z31
#define NARROW4 \
	NARROW(0, Z16, Z20); \
	NARROW(64, Z17, Z21); \
	NARROW(128, Z18, Z22); \
	NARROW(192, Z19, Z23); \
	VPTERNLOGQ $0xfe, Z20, Z21, Z31; \ // or
	VPTERNLOGQ $0xfe, Z22, Z23, Z31

// WIDE takes any values. With x = x1*2^52 + x0, X*Y is x0*y0 + (x1*y0 + x0*y1)*2^52 modulo 2^104. A gets the lower 52
// bits of x0*y0, and B, C and D get the multiples of 2^52. A lane of F stays below 2^132, and its error below 2^86.
#define WIDE(i, A, B, C, D, F) \
	VMOVDQU64 i(SI)(CX*8), Z0; \
	VMOVDQU64 i(DX)(CX*8), Z1; \
	VPSRAQ $52, Z0, Z2; \
	VPSRAQ $52, Z1, Z3; \
	VPMADD52LUQ Z1, Z0, A; \
	VPMADD52HUQ Z1, Z0, B; \
	VPMADD52LUQ Z1, Z2, C; \
	VPMADD52LUQ Z0, Z3, D; \
	VCVTQQ2PD Z0, Z0; \
	VCVTQQ2PD Z1, Z1; \
	VFMADD231PD Z1, Z0, F

// BLOCK makes SI and DX point behind the next block. CX counts from -rows to 0, and R12 rows are left.
#define BLOCK \
	MOVQ $512, CX; \
	CMPQ R12, CX; \
	CMOVQLT R12, CX; \
	LEAQ (SI)(CX*8), SI; \
	LEAQ (DX)(CX*8), DX; \
	SUBQ CX, R12; \
	NEGQ CX

// LANES adds the lanes of P in AX and those of Q in BX.
#define LANES(P, Q) \
	VPUNPCKLQDQ Q, P, Z0; \
	VPUNPCKHQDQ Q, P, Z1; \
	VPADDQ Z1, Z0, Z0; \
	VEXTRACTI64X4 $1, Z0, Y1; \
	VPADDQ Y1, Y0, Y0; \
	VEXTRACTI128 $1, Y0, X1; \
	VPADDQ X1, X0, X0; \
	VMOVQ X0, AX; \
	VPEXTRQ $1, X0, BX

// TOTAL adds AX + BX*2^52, where BX is signed, to R10:R9:R8.
#define TOTAL \
	MOVQ BX, R13; \
	SHLQ $52, BX; \
	SARQ $12, R13; \
	MOVQ R13, DI; \
	SARQ $63, DI; \
	ADDQ AX, R8; \
	ADCQ R13, R9; \
	ADCQ DI, R10; \
	ADDQ BX, R8; \
	ADCQ $0, R9; \
	ADCQ $0, R10

#define CLEAR(A, B, C, D) \
	VPXORQ A, A, A; \
	VPXORQ B, B, B; \
	VPXORQ C, C, C; \
	VPXORQ D, D, D

TEXT ·dot512(SB),NOSPLIT,$0-72
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), R12
	MOVQ y_base+24(FP), DX
	XORL R8, R8
	XORL R9, R9
	XORL R10, R10
	VCVTQQ2PD (SI), Z0 // if a first product reaches 2^87, NARROW would probably fail
	VCVTQQ2PD (DX), Z1
	VMULPD Z1, Z0, Z0
	VPADDQ Z0, Z0, Z0 // drops the sign
	MOVQ $0x8ac0000000000000, AX
	VPBROADCASTQ AX, Z1
	VPCMPUQ $5, Z1, Z0, K1
	KORTESTB K1, K1
	JNE wideblock
	MOVQ $CENTER, AX
	VPBROADCASTQ AX, Z30
narrowblock:
	BLOCK
	MOVQ CX, R11
	CLEAR(Z16, Z17, Z18, Z19)
	VMOVDQA64 Z30, Z20
	VMOVDQA64 Z30, Z21
	VMOVDQA64 Z30, Z22
	VMOVDQA64 Z30, Z23
	VMOVDQA64 Z30, Z31
	TURNS(NARROW1, NARROW4)
	VPANDQ Z20, Z21, Z0
	VPTERNLOGQ $0x80, Z22, Z23, Z0 // and
	VPTERNLOGQ $0x7e, Z30, Z0, Z31 // the bits that are not equal in all three
	VPSRLQ $52, Z31, Z31 // the sign and the exponent, equal for all F at the end, too
	VPTESTMQ Z31, Z31, K1
	KORTESTB K1, K1
	JNE retry
	VPADDQ Z17, Z16, Z16
	VPADDQ Z19, Z18, Z18
	VPADDQ Z18, Z16, Z16
	VPADDQ Z21, Z20, Z20 // F is CENTER plus an integer in units of 2^40
	VPADDQ Z23, Z22, Z22
	VPADDQ Z22, Z20, Z20
	LANES(Z16, Z20)
	MOVQ $0x4900000000000800, R13 // 2^11 - 32*CENTER
	ADDQ R13, BX
	MOVQ AX, R13
	SHRQ $40, R13
	SUBQ R13, BX
	SARQ $12, BX // (F - A) / 2^52, to nearest
	TOTAL
	TESTQ R12, R12
	JNE narrowblock
	JMP end
retry:
	MOVQ R11, CX
	JMP wide
wideblock:
	BLOCK
wide:
	CLEAR(Z16, Z17, Z18, Z19)
	CLEAR(Z20, Z21, Z22, Z23)
	CLEAR(Z24, Z25, Z24, Z25)
	TESTQ $8, CX
	JEQ two
	WIDE(0, Z16, Z17, Z18, Z19, Z20)
	ADDQ $8, CX
	JEQ sum
	PCALIGN $64
two:
	WIDE(0, Z16, Z17, Z18, Z19, Z20)
	WIDE(64, Z21, Z22, Z23, Z24, Z25)
	ADDQ $16, CX
	JNE two
sum:
	VPADDQ Z21, Z16, Z16 // A
	VPADDQ Z18, Z17, Z17 // B
	VPADDQ Z22, Z19, Z19
	VPADDQ Z24, Z23, Z23
	VPADDQ Z19, Z17, Z17
	VPADDQ Z23, Z17, Z17
	VADDPD Z25, Z20, Z20
	MOVQ $0x3cb0000000000000, AX // 2^-52
	VPBROADCASTQ AX, Z1
	VCVTQQ2PD Z17, Z0
	VFMSUB213PD Z0, Z1, Z20
	VMULPD Z1, Z20, Z20
	VCVTPD2QQ Z20, Z20 // (F - B*2^52) / 2^104, to nearest
	LANES(Z20, Z20)
	MOVQ AX, BX
	SHLQ $40, AX
	SARQ $24, BX
	ADDQ AX, R9
	ADCQ BX, R10
	LANES(Z16, Z17)
	TOTAL
	TESTQ R12, R12
	JNE wideblock
end:
	MOVQ R8, lo+48(FP)
	MOVQ R9, hi+56(FP)
	MOVQ R10, top+64(FP)
	VZEROUPPER
	RET
