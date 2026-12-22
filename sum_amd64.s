#include "textflag.h"

// key sets DX:AX to the coefficient at p times 10^(19-scale). Negative values and R9 = -1 each invert all bits, which
// turns the order around. X1 collects the coefficients.
#define key(p) \
	MOVBLZX 16(p), R12 \
	MOVLQSX 16(p), BX \
	SARQ $63, BX \
	XORQ R9, BX \
	NEGQ R12 \
	MOVQ (p), AX \
	MOVOU (p), X0 \
	POR X0, X1 \
	MULQ (R10)(R12*8) \
	XORQ BX, AX \
	XORQ BX, DX

// func leastKey(best *Decimal, x []Decimal, sign int) bool
//
// A coefficient below 2^63 gives a key below 2^127, so a signed comparison of two keys is exact. It takes one
// multiplication per value and no branch that depends on the data.
TEXT ·leastKey(SB),NOSPLIT,$0-41
	MOVQ best+0(FP), DI
	MOVQ x_base+8(FP), SI
	MOVQ x_len+16(FP), CX
	MOVQ sign+32(FP), R9
	SARQ $63, R9
	LEAQ ·divisors+152(SB), R10 // 10^19
	PXOR X1, X1
	key(DI)
	MOVQ AX, R8
	MOVQ DX, R11
	PCALIGN $32
loop:
	key(SI)
	CMPQ AX, R8
	MOVQ DX, R13
	SBBQ R11, R13
	CMOVQLT AX, R8
	CMOVQLT DX, R11
	CMOVQLT SI, DI
	ADDQ $24, SI
	DECQ CX
	JNE loop
	MOVQ X1, AX
	SHRQ $63, AX
	MOVHLPS X1, X1
	MOVQ X1, DX
	ORQ DX, AX
	JNE wide
	MOVQ best+0(FP), SI
	MOVQ (DI), AX // the high words are zero
	MOVL 16(DI), BX
	MOVQ AX, (SI)
	MOVL BX, 16(SI)
	MOVB $1, ret+40(FP)
	RET
wide:
	MOVB $0, ret+40(FP)
	RET

// 10^0 to 10^7
DATA tens<>+0(SB)/8, $0x0000000a00000001
DATA tens<>+8(SB)/8, $0x000003e800000064
DATA tens<>+16(SB)/8, $0x000186a000002710
DATA tens<>+24(SB)/8, $0x00989680000f4240
GLOBL tens<>(SB), RODATA|NOPTR, $32

// Ones, then zeros: the window that starts 3*n bytes before the end of the ones selects the words of n values.
DATA window<>+0(SB)/8, $-1
DATA window<>+8(SB)/8, $0xff
DATA window<>+16(SB)/8, $0
GLOBL window<>(SB), RODATA|NOPTR, $24

// fold adds the upper half of an accumulator to the lower one.
#define fold(op, z, y) \
	VEXTRACTI64X4 $1, z, Y0 \
	op Y0, y, y

// start begins a block of up to 832 values at SI: DX is its end, and the totals are zero.
#define start \
	LEAQ (832*24)(SI), DX \
	CMPQ DX, DI \
	CMOVQHI DI, DX \
	VPXOR X6, X6, X6 \
	VPXOR X10, X10, X10 \
	VPXOR X11, X11, X11 \
	VPXOR X12, X12, X12

// func sumMixed(first Decimal, x []Decimal, wide bool) (d Decimal, ok bool)
//
// A coefficient below 2^60 is two halves of 30 bits. Each goes through one signed multiplication by 10^((15-scale)&7)
// into a 64-bit total, Y10 for the low halves and Y11 for the high ones. Values of up to 7 decimals also go into a
// second pair, Y12 and Y6, which counts 10^8-1 times. 839 products below 2^30 * 10^7 stay below 2^63.
TEXT ·sumMixed(SB),NOSPLIT,$0-81
	MOVQ x_base+24(FP), SI
	MOVQ x_len+32(FP), CX
	LEAQ (CX)(CX*2), DI
	LEAQ (SI)(DI*8), DI
	MOVL $0x4000000f, AX // minus the flags: the sign in bit 31, and 15-scale
	VMOVQ AX, X14
	MOVL $0x3fffffff, AX
	VMOVQ AX, X13
	VPXOR X7, X7, X7 // or of the high words
	VPXOR X8, X8, X8 // or of the low words

	// R10:R9:R8 is the total at 15 decimals, X9 the greatest scale.
	MOVL first_flags+16(FP), R11
	MOVBLZX R11, AX
	VMOVQ AX, X9
	XORL $15, AX // 15-scale up to 15, and above that an index that exists
	LEAQ ·divisors(SB), BX
	MOVQ (BX)(AX*8), BX
	MOVQ first_hi+8(FP), AX
	MULQ BX
	MOVQ AX, R9
	MOVQ DX, R10
	MOVQ first_lo+0(FP), AX
	MULQ BX
	MOVQ AX, R8
	ADDQ DX, R9
	ADCQ $0, R10
	MOVLQSX R11, R11
	SARQ $63, R11
	XORQ R11, R8
	XORQ R11, R9
	XORQ R11, R10
	SUBQ R11, R8
	SBBQ R11, R9
	SBBQ R11, R10

	CMPB wide+48(FP), $0
	JNE zmm
	VMOVDQU tens<>(SB), Y15
	VPBROADCASTQ X14, Y14
	VPBROADCASTQ X13, Y13
	ANDQ $3, CX
	JEQ block4
	LEAQ (CX)(CX*2), CX
	LEAQ window<>+9(SB), AX
	SUBQ CX, AX
	VPMOVSXBQ (AX), Y0
	VPMOVSXBQ 4(AX), Y1
	VPMOVSXBQ 8(AX), Y2
	VPMASKMOVQ (SI), Y0, Y0
	VPMASKMOVQ 32(SI), Y1, Y1
	VPMASKMOVQ 64(SI), Y2, Y2
	LEAQ (SI)(CX*8), SI
	start
	JMP add4
block4:
	start
	PCALIGN $64
loop4:
	VMOVDQU (SI), Y0
	VMOVDQU 32(SI), Y1
	VMOVDQU 64(SI), Y2
	ADDQ $96, SI
add4:
	VPBLENDD $0x0c, Y2, Y0, Y3
	VPBLENDD $0x30, Y1, Y3, Y3 // low words 0 3 2 1
	VPBLENDD $0x0c, Y0, Y1, Y4
	VPBLENDD $0x30, Y2, Y4, Y4 // high words 1 0 3 2
	VPBLENDD $0x0c, Y1, Y2, Y5
	VPBLENDD $0x30, Y0, Y5, Y5 // flags 2 1 0 3
	VPOR Y4, Y7, Y7
	VPOR Y3, Y8, Y8
	VPERM2I128 $1, Y5, Y5, Y5 // flags 0 3 2 1
	VPMAXUB Y5, Y9, Y9
	VPSUBD Y5, Y14, Y5
	VPERMD Y15, Y5, Y0
	VPSIGND Y5, Y0, Y0
	VPAND Y13, Y3, Y1
	VPSRLQ $30, Y3, Y2
	VPMULDQ Y0, Y1, Y1
	VPMULDQ Y0, Y2, Y2
	VPADDQ Y1, Y10, Y10
	VPADDQ Y2, Y11, Y11
	VPSLLQ $60, Y5, Y5 // bit 3 of 15-scale
	VPXOR X4, X4, X4
	VBLENDVPD Y5, Y1, Y4, Y1
	VBLENDVPD Y5, Y2, Y4, Y2
	VPADDQ Y1, Y12, Y12
	VPADDQ Y2, Y6, Y6
	CMPQ SI, DX
	JNE loop4
	JMP reduce

zmm:
	VBROADCASTI64X4 tens<>(SB), Z15
	VPBROADCASTQ X14, Z14
	VPBROADCASTQ X13, Z13
	VPXORQ X16, X16, X16
	MOVL $0x92, AX
	KMOVB AX, K1 // words 1, 4 and 7
	MOVL $0x24, AX
	KMOVB AX, K2 // words 2 and 5
	ANDQ $7, CX
	JEQ block8
	LEAQ (CX)(CX*2), CX
	MOVQ $-1, AX
	SHLQ CX, AX
	NOTQ AX
	KMOVB AX, K3
	SHRQ $8, AX
	KMOVB AX, K4
	SHRQ $8, AX
	KMOVB AX, K5
	VMOVDQU64.Z (SI), K3, Z0
	VMOVDQU64.Z 64(SI), K4, Z1
	VMOVDQU64.Z 128(SI), K5, Z2
	LEAQ (SI)(CX*8), SI
	start
	JMP add8
block8:
	start
	PCALIGN $64
loop8:
	VMOVDQU64 (SI), Z0
	VMOVDQU64 64(SI), Z1
	VMOVDQU64 128(SI), Z2
	ADDQ $192, SI
add8:
	VPBLENDMQ Z1, Z0, K1, Z3
	VPBLENDMQ Z2, Z3, K2, Z3
	VPBLENDMQ Z0, Z2, K1, Z4
	VPBLENDMQ Z1, Z4, K2, Z4
	VPBLENDMQ Z2, Z1, K1, Z5
	VPBLENDMQ Z0, Z5, K2, Z5
	VPORQ Z4, Z7, Z7
	VPORQ Z3, Z8, Z8
	VALIGNQ $2, Z5, Z5, Z5
	VPMAXUB Z5, Z9, Z9
	VPSUBD Z5, Z14, Z5
	VPERMD Z15, Z5, Z0
	VPMOVD2M Z5, K3
	VPSUBD Z0, Z16, K3, Z0
	VPANDQ Z13, Z3, Z1
	VPSRLQ $30, Z3, Z2
	VPMULDQ Z0, Z1, Z1
	VPMULDQ Z0, Z2, Z2
	VPADDQ Z1, Z10, Z10
	VPADDQ Z2, Z11, Z11
	VPSLLQ $60, Z5, Z5
	VPMOVQ2M Z5, K4
	VPADDQ Z1, Z12, K4, Z12
	VPADDQ Z2, Z6, K4, Z6
	CMPQ SI, DX
	JNE loop8
	fold(VPADDQ, Z6, Y6)
	fold(VPOR, Z7, Y7)
	fold(VPOR, Z8, Y8)
	fold(VPMAXUB, Z9, Y9)
	fold(VPADDQ, Z10, Y10)
	fold(VPADDQ, Z11, Y11)
	fold(VPADDQ, Z12, Y12)

reduce:
	VPSRLQ $60, Y8, Y0
	VPOR Y0, Y7, Y0
	VPTEST Y0, Y0
	JNE fail
	VPUNPCKLQDQ Y11, Y10, Y0
	VPUNPCKHQDQ Y11, Y10, Y1
	VPADDQ Y1, Y0, Y0
	VEXTRACTI128 $1, Y0, X1
	VPADDQ X1, X0, X0 // low and high halves
	VPUNPCKLQDQ Y6, Y12, Y1
	VPUNPCKHQDQ Y6, Y12, Y2
	VPADDQ Y2, Y1, Y1
	VEXTRACTI128 $1, Y1, X2
	VPADDQ X2, X1, X1 // the same for the second pair
	MOVL $99999999, BX
	VMOVQ X1, AX
	IMULQ BX
	MOVQ AX, R11
	MOVQ DX, R12
	VMOVQ X0, AX
	CQO
	ADDQ AX, R11
	ADCQ DX, R12
	SHLQ $30, BX
	VPEXTRQ $1, X1, AX
	IMULQ BX
	ADDQ AX, R11
	ADCQ DX, R12
	MOVL $1<<30, BX
	VPEXTRQ $1, X0, AX
	IMULQ BX
	ADDQ AX, R11
	ADCQ DX, R12
	MOVQ R12, AX
	SARQ $63, AX
	ADDQ R11, R8
	ADCQ R12, R9
	ADCQ AX, R10
	CMPQ SI, DI
	JEQ finish
	CMPB wide+48(FP), $0
	JEQ block4
	JMP block8

finish:
	VEXTRACTI128 $1, Y9, X0
	VPMAXUB X0, X9, X9
	VPSRLDQ $8, X9, X0
	VPMAXUB X0, X9, X9
	VPEXTRB $0, X9, BX
	MOVL $15, CX
	SUBL BX, CX
	JCS fail
	MOVQ R10, R11
	SARQ $63, R11
	XORQ R11, R8
	XORQ R11, R9
	XORQ R11, R10
	SUBQ R11, R8
	SBBQ R11, R9
	SBBQ R11, R10
	JNE fail // 2^128 or more

	// The magnitude R9:R8 is a multiple of 10^CX: after a shift, the low half of a product with 5^-CX is the quotient.
	MOVQ CX, R12
	SHLQ $4, R12
	LEAQ ·inverses(SB), R13
	ADDQ R13, R12
	MOVQ R9, R10
	SHRQ CX, R8
	SHRQ CX, R9
	XORL $63, CX
	ADDQ R10, R10
	SHLQ CX, R10
	ORQ R10, R8
	MOVQ (R12), AX
	IMULQ AX, R9
	MOVQ 8(R12), R12
	IMULQ R8, R12
	MULQ R8
	ADDQ R9, DX
	ADDQ R12, DX
	ANDL $0x80000000, R11
	ORL BX, R11
	XORL CX, CX
	MOVQ AX, BX
	ORQ DX, BX
	CMOVLEQ CX, R11 // zero has no sign and no scale
	MOVQ AX, d_lo+56(FP)
	MOVQ DX, d_hi+64(FP)
	MOVL R11, d_flags+72(FP)
	MOVB $1, ok+80(FP)
	VZEROUPPER
	RET
fail:
	MOVB $0, ok+80(FP)
	VZEROUPPER
	RET

// func detectFastDiv() bool
TEXT ·detectFastDiv(SB),NOSPLIT,$0-1
	MOVL $7, AX
	XORL CX, CX
	CPUID
	SHRL $9, CX // VAES
	ANDL $1, CX
	MOVB CX, ret+0(FP)
	RET
