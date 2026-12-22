#include "go_asm.h"
#include "textflag.h"

// add, sub, mul and mix take 1 to chunk rows. They do the last 0 to 7 rows first, so that a multiple of 8 rows is left
// for a loop: with AVX-512 at once under a mask, otherwise one by one. mix256 takes a multiple of 4. Up to 4 rows go one
// by one on every CPU, because the next operation would have to wait for the masked store. The loops take the first
// rows of dst, x and y in DI, SI and DX and their number in CX, and return for these functions.
#define ARGS \
	MOVQ dst+0(FP), DI; \
	MOVQ x+8(FP), SI; \
	MOVQ y+16(FP), DX; \
	MOVQ n+24(FP), CX

// NARROW jumps to scalar if the CPU has no AVX-512, and NOAVX2 to label if it has no AVX2, either.
#ifndef GOOS_linux
#define NARROW JMP scalar
#define NOAVX2(label) JMP label
#else
#ifdef GOAMD64_v4
#define NARROW
#define NOAVX2(label)
#else
#define NARROW CMPB ·useAVX512(SB), $0; JEQ scalar
#define NOAVX2(label) CMPB ·useAVX2(SB), $0; JEQ label
#endif
#endif

// LAST loads the last 1 to 8 rows, CX of them, to Z0 and Z1. R8 is the number of rows before them.
#define LAST \
	LEAQ -1(CX), R8; \
	ANDQ $-8, R8; \
	SUBQ R8, CX; \
	MOVL $-1, AX; \
	BZHIL CX, AX, AX; \
	KMOVB AX, K1; \
	VMOVDQU64.Z (SI)(R8*8), K1, Z0; \
	VMOVDQU64.Z (DX)(R8*8), K1, Z1

// STORE stores the rows in Z2 unless K2 has doubts, and goes on with the rows before them.
#define STORE(ret) \
	KORTESTB K2, K2; \
	JNE doubt; \
	VMOVDQU64 Z2, K1, (DI)(R8*8); \
	TESTQ R8, R8; \
	JNE more; \
	MOVB $1, ret; \
	VZEROUPPER; \
	RET

// ADDQ, SUBQ and IMULQ set the overflow flag when the result does not fit int64.
#define FEW(name, WIDE, loop512, op, loop256, loop64) \
TEXT name(SB),NOSPLIT,$0-33; \
	ARGS; \
	CMPQ CX, $4; \
	JLE scalar; \
	NARROW; \
	TESTQ $7, CX; \
	JEQ whole; \
	LAST; \
	WIDE; \
	STORE(ret+32(FP)); \
more: \
	MOVQ R8, CX; \
whole: \
	JMP loop512(SB); \
doubt: \
	VZEROUPPER; \
	ADDQ R8, CX; \
scalar: \
	TESTQ $7, CX; \
	JEQ full; \
row: \
	MOVQ -8(SI)(CX*8), AX; \
	op -8(DX)(CX*8), AX; \
	JOS overflow; \
	MOVQ AX, -8(DI)(CX*8); \
	DECQ CX; \
	TESTQ $7, CX; \
	JNE row; \
	TESTQ CX, CX; \
	JNE full; \
	MOVB $1, ret+32(FP); \
	RET; \
full: \
	NOAVX2(plain); \
	JMP loop256(SB); \
plain: \
	JMP loop64(SB); \
overflow: \
	MOVB $0, ret+32(FP); \
	RET

// SUM finds overflow in the sign bits: truth is the table of (x ^ r) & (y ^ r) for a sum r, or of (x ^ y) & (x ^ r)
// for a difference, with y, x and r as index bits 2, 1 and 0.
#define SUM(op, truth) \
	op Z1, Z0, Z2; \
	VPTERNLOGQ $truth, Z2, Z0, Z1; \
	VPMOVQ2M Z1, K2

// DOUBT sets K2 where the floating-point numbers in Z0 reach 2^63 - 2^14 in magnitude.
#define DOUBT \
	VPADDQ Z0, Z0, Z0; \ // without the sign
	MOVQ $0x87bfffffffffffe0, AX; \
	VPBROADCASTQ AX, Z3; \
	VPCMPUQ $5, Z3, Z0, K2

// PRODUCT rounds x*y to floating point, which moves it by less than 2^14 if it is below 2^64.
#define PRODUCT \
	VPMULLQ Z1, Z0, Z2; \
	VCVTQQ2PD Z0, Z0; \
	VCVTQQ2PD Z1, Z1; \
	VMULPD Z1, Z0, Z0; \
	DOUBT

FEW(·add, SUM(VPADDQ, 0x42), ·add512, ADDQ, ·add256, ·add64)
FEW(·sub, SUM(VPSUBQ, 0x24), ·sub512, SUBQ, ·sub256, ·sub64)
FEW(·mul, PRODUCT, ·mul512, IMULQ, ·mul256, ·mul64)

#define SCALED(op) \
	MOVQ -8(SI)(CX*8), AX; \
	IMULQ R9, AX; \
	JOS exact; \
	op -8(DX)(CX*8), AX; \
	JOS exact; \
	MOVQ AX, -8(DI)(CX*8); \
	DECQ CX; \
	CMPQ CX, R8

TEXT ·mix(SB),NOSPLIT,$0-41
	ARGS
	MOVBLZX k+32(FP), R9
	MOVBLZX op+33(FP), R10
	CMPL R9, $19
	JEQ exact // 10^19 does not fit int64
	LEAQ ·divisors(SB), AX
	MOVQ (AX)(R9*8), R9
	XORL R8, R8
	CMPQ CX, $4
	JLE few
	NARROW
	CMPL R10, $2
	JNE 2(PC)
	NEGQ R9
	VPBROADCASTQ R9, Z30
	VCVTQQ2PD Z30, Z29
	MOVQ CX, R8
	TESTQ $7, CX
	JEQ more
	LAST
	VPMULLQ Z30, Z0, Z2
	CMPL R10, $1
	JEQ minus
	VPADDQ Z1, Z2, Z2
prove: // x*a - r is y or -y plus a multiple of 2^64, which must be 0 if the difference is below 2^63
	VCVTQQ2PD Z0, Z0
	VCVTQQ2PD Z2, Z3
	VFMSUB213PD Z3, Z29, Z0
	DOUBT
	STORE(ret+40(FP))
minus:
	VPSUBQ Z1, Z2, Z2
	JMP prove
more:
	MOVQ R8, CX
	CMPL R10, $1
	JEQ 2(PC)
	JMP ·muladd512(SB)
	JMP ·mulsub512(SB)
doubt:
	VZEROUPPER
	JMP ·mixExact(SB)
scalar: // the last 1 to 4 rows with AVX2, otherwise all
	CMPQ CX, $12
	JLT few
	NOAVX2(few)
	LEAQ -1(CX), R8
	ANDQ $-4, R8
few:
	CMPL R10, $1
	JEQ difference
	JLT sum
	NEGQ R9
sum:
	SCALED(ADDQ)
	JNE sum
	JMP rest
difference:
	SCALED(SUBQ)
	JNE difference
rest:
	TESTQ CX, CX
	JNE wide
	MOVB $1, ret+40(FP)
	RET
wide:
	CMPL R10, $2
	JNE 2(PC)
	NEGQ R9
	MOVQ R9, AX
	SHRQ $32, AX
	JNE 2(PC)
	JMP ·mix256(SB)
	JMP ·wide256(SB)
exact: // the first CX rows are left, and x*a can overflow although the sum fits
	MOVQ CX, n+24(FP)
	JMP ·mixExact(SB)

// TOTAL adds the lanes of Z2 and Z4 and sets R9:AX to the exact total T. Z2 has T modulo 2^64, that is s = T - j*2^64
// as a signed number. Z4 has T in units of 2^unit, off by less than 2^62.7, so with half of 2^64 added its multiple of
// 2^64 is j, also after subtracting s in these units. half contains what Z4 started with, negative and 8 times.
#define TOTAL(unit, half) \
	VPUNPCKLQDQ Z4, Z2, Z0; \
	VPUNPCKHQDQ Z4, Z2, Z1; \
	VPADDQ Z1, Z0, Z0; \
	VEXTRACTI64X4 $1, Z0, Y1; \
	VPADDQ Y1, Y0, Y0; \
	VEXTRACTI128 $1, Y0, X1; \
	VPADDQ X1, X0, X0; \
	VMOVQ X0, AX; \
	VPEXTRQ $1, X0, R9; \
	VZEROUPPER; \
	MOVQ $half, R10; \
	ADDQ R10, R9; \
	MOVQ AX, R10; \
	SARQ $unit, R10; \
	SUBQ R10, R9; \
	SARQ $(64-unit), R9; \
	SARQ $63, R10; \
	ADDQ R10, R9

// PRODUCTS adds x*y modulo 2^64 to Z2 and rounded to Z4, which starts as Z6 = 1.5 * 2^108. The unit of Z4 is 2^56 as
// long as its sign and exponent do not change. Z5 collects changed bits. Without a change a product is below 2^108, so
// rounding x and y moves it by 2^56 and adding it moves Z4 by 2^55 at most: 96 units for 64 rows.
#define PRODUCTS \
	VPMULLQ Z1, Z0, Z3; \
	VPADDQ Z3, Z2, Z2; \
	VCVTQQ2PD Z0, Z0; \
	VCVTQQ2PD Z1, Z1; \
	VFMADD231PD Z1, Z0, Z4; \
	VPTERNLOGQ $0xf6, Z6, Z4, Z5 // Z5 | (Z4 ^ Z6)

// dot computes up to 64 rows itself if the CPU has AVX-512.
TEXT ·dot(SB),NOSPLIT,$0-48
	MOVQ x+0(FP), SI
	MOVQ y+8(FP), DX
	MOVQ n+16(FP), CX
	NARROW
	CMPQ CX, $64
	JGT wide
	LAST
	MOVQ $0x46b8000000000000, AX
	VPBROADCASTQ AX, Z6
	VMOVDQA64 Z6, Z4
	VPXORQ Z2, Z2, Z2
	VPXORQ Z5, Z5, Z5
	PRODUCTS
	TESTQ R8, R8
	JEQ end
loop:
	VMOVDQU64 -64(SI)(R8*8), Z0
	VMOVDQU64 -64(DX)(R8*8), Z1
	PRODUCTS
	SUBQ $8, R8
	JNE loop
end:
	VPSRLQ $52, Z5, Z5
	VPTESTMQ Z5, Z5, K1
	KORTESTB K1, K1
	JNE doubt
	TOTAL(56, 0xca40000000000080) // 128 - 8*Z6
	MOVQ AX, ret_lo+24(FP)
	MOVQ R9, ret_hi+32(FP)
	SARQ $63, R9
	MOVQ R9, ret_top+40(FP)
	RET
doubt:
	VZEROUPPER
	MOVQ n+16(FP), CX
	CMPQ CX, $24
	JLT short
wide:
	JMP ·dotWide(SB)
scalar:
	CMPQ CX, $40
	JLT short
	NOAVX2(short)
	JMP ·dotWide(SB)
short:
	JMP ·dot128(SB)

// sum64 adds up to 128 rows itself, or 8 without AVX-512. With AVX-512 it adds x modulo 2^64 to Z2 and x >> 32 to Z4.
TEXT ·sum64(SB),NOSPLIT,$0-56
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), CX
	LEAQ -1(CX), DX
	NARROW
	CMPQ DX, $128
	JCC long
	MOVQ SI, DX
	LAST
	VMOVDQA64 Z0, Z2
	VPSRAQ $32, Z0, Z4
	TESTQ R8, R8
	JEQ end
loop:
	VMOVDQU64 -64(SI)(R8*8), Z0
	VPADDQ Z0, Z2, Z2
	VPSRAQ $32, Z0, Z0
	VPADDQ Z0, Z4, Z4
	SUBQ $8, R8
	JNE loop
end:
	TOTAL(32, 0x80000000)
sign:
	MOVBLZX p+24(FP), CX
	MOVQ R9, R10
	SARQ $63, R10
	XORQ R10, AX
	XORQ R10, R9
	SUBQ R10, AX
	SBBQ R10, R9
	ANDL $0x80000000, R10
	ORL R10, CX
	MOVQ AX, R8
	ORQ R9, R8
	CMOVQEQ R8, CX // zero has no scale
	MOVQ AX, ret_lo+32(FP)
	MOVQ R9, ret_hi+40(FP)
	MOVL CX, ret_flags+48(FP)
	RET
scalar:
	CMPQ DX, $8
	JCC wide
	XORL R8, R8
	XORL R9, R9
row:
	MOVQ -8(SI)(CX*8), AX
	CQO
	ADDQ AX, R8
	ADCQ DX, R9
	DECQ CX
	JNE row
	MOVQ R8, AX
	JMP sign
wide:
	CMPQ CX, $const_chunk
	JGT chunks
	NOAVX2(rust)
	JMP ·sum256(SB)
long:
	CMPQ CX, $const_chunk
	JGT chunks
rust:
	JMP ·sumRust(SB)
chunks:
	JMP ·sumLong(SB)
