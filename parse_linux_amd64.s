#include "textflag.h"

#define ROW(at, a, b) DATA order<>+(at)(SB)/8, $a; DATA order<>+(at+8)(SB)/8, $b

ROW(0, -1, -1)
ROW(16, 0x0706050403020100, 0x0f0e0d0c0b0a0908)
ROW(32, 0, 0x0706050403020100)
ROW(48, 8, 0)
ROW(64, 0x2e2e2e2e2e2e2e2e, 0x2e2e2e2e2e2e2e2e)
ROW(80, 0x3030303030303030, 0x3030303030303030)
ROW(96, 0x4646464646464646, 0x4646464646464646)
ROW(112, 0x7575757575757575, 0x7575757575757575)
ROW(128, 0x010a010a010a010a, 0x010a010a010a010a)
ROW(144, 0x0001006400010064, 0x0001006400010064)
ROW(160, 0x0001271000012710, 0x0001271000012710)
ROW(176, 100000000, 100000000)
// How the four words loaded from a text of 1 to 16 characters become that text, at the end of a register.
ROW(192, 0x8080808080808080, 0x0080808080808080)
ROW(208, 0x8080808080808080, 0x0c00808080808080)
ROW(224, 0x8080808080808080, 0x0c04008080808080)
ROW(240, 0x8080808080808080, 0x0f0e0d0c80808080)
ROW(256, 0x8080808080808080, 0x0f0e0d0c08808080)
ROW(272, 0x8080808080808080, 0x0f0e0d0c09088080)
ROW(288, 0x8080808080808080, 0x0f0e0d0c0a090880)
ROW(304, 0x8080808080808080, 0x0f0e0d0c0b0a0908)
ROW(320, 0x0480808080808080, 0x0f0e0d0c0b0a0908)
ROW(336, 0x0504808080808080, 0x0f0e0d0c0b0a0908)
ROW(352, 0x0605048080808080, 0x0f0e0d0c0b0a0908)
ROW(368, 0x0706050480808080, 0x0f0e0d0c0b0a0908)
ROW(384, 0x0706050400808080, 0x0f0e0d0c0b0a0908)
ROW(400, 0x0706050401008080, 0x0f0e0d0c0b0a0908)
ROW(416, 0x0706050402010080, 0x0f0e0d0c0b0a0908)
ROW(432, 0x0706050403020100, 0x0f0e0d0c0b0a0908)
GLOBL order<>(SB), RODATA|NOPTR, $448

// DIGITS reads up to 16 characters at the end of T, with zeros before them. V is their number without the point,
// times 10 if there is one: the digits behind it move down by one. Bit 15 of the masks stands for the last
// character: D for digits, P for points, Z for '1' to '9'.
#define DIGITS(T, V, D, P, Z) \
	VPXOR X5, X5, X5; \
	VPCMPEQB 64(DI), T, X1; \
	VPCMPGTB 80(DI), T, X2; \
	VPADDB 96(DI), T, X3; \ // '0' to '9' become 0x76 to 0x7f
	VPSUBUSB 80(DI), T, T; \ // the digits, 0 for the rest
	VPCMPGTB 112(DI), X3, X3; \
	VPMOVMSKB X3, D; \
	VPMOVMSKB X1, P; \
	VPMOVMSKB X2, Z; \
	VPCMPEQQ X5, X1, X2; \
	VPALIGNR $8, (DI), X2, X2; \
	VPADDQ X1, X2, X2; \ // the point minus 1, as a number of 128 bits
	VPANDN X2, X1, X2; \ // all bytes before the point, or all without a point
	VPSRLDQ $1, T, X3; \
	VPBLENDVB X2, T, X3, T; \
	VPMADDUBSW 128(DI), T, T; \
	VPMADDWD 144(DI), T, T; \
	VPACKUSDW T, T, T; \
	VPMADDWD 160(DI), T, T; \
	VPMULUDQ 176(DI), T, X1; \
	VPSRLQ $32, T, T; \
	VPADDQ X1, T, T; \
	VMOVQ T, V

// func parseText(s string, trunc bool) (Decimal, error)
//
// It reads [-]digits[.digits] of 1 to 32 characters. For everything else it is parseDecimal.
// No load is larger than a store of a copy that has just written the text, so most of them need not wait for it.
TEXT ·parseText(SB),NOSPLIT|NOFRAME,$0-64
#ifndef GOAMD64_v4
	CMPB ·useAVX2(SB), $0
	JEQ slow
#endif
	MOVQ s_base+0(FP), SI
	MOVQ s_len+8(FP), CX
	LEAQ order<>(SB), DI
	LEAQ -4(CX), AX
	CMPQ AX, $12
	JHI other
	MOVBLZX 32(DI)(AX*1), DX // CX-12 or 0
	MOVBLZX 32(DI)(CX*1), AX // CX-8 or 0
	VMOVD (SI), X0
	VPBROADCASTD (SI)(DX*1), X1
	VPBROADCASTD (SI)(AX*1), X2
	VPBROADCASTD -4(SI)(CX*1), X3
join:
	VPBLENDD $2, X1, X0, X0
	VPBLENDD $8, X3, X2, X2
	VPBLENDD $12, X2, X0, X0
	MOVL CX, DX
	SHLL $4, DX
	VPSHUFB 176(DI)(DX*1), X0, X0 // X0: zeros and the text
	DIGITS(X0, AX, R10, R11, R12)
	SHLL $16, R10
	SHLL $16, R11
	SHLL $16, R12
	XORL R9, R9
check: // from here on, bit 31 of the masks stands for the last character
	XORL R8, R8
	CMPB (SI), $'-'
	SETEQ R8
	MOVL R8, DX
	SUBL CX, DX
	MOVL $-1, BX
	SHLXL DX, BX, DX // DX: the first digit and all after it
	LEAL (DX)(DX*1), BX
	ANDL $0x7fffffff, BX
	ANDL BX, R11 // neither the first nor the last of them is a point
	BLSIL R11, BX
	ADDL BX, R10
	CMPL R10, DX
	JNE slow // more than digits and one point
	LZCNTL R11, BX // BX: places, or 32 without a point
	LEAL -1(R11)(R11*1), CX // the point and all before it, or everything
	ORL R12, CX
	LZCNTL CX, CX // CX: zeros at the end of the fraction
	ANDL $31, BX
	SUBL CX, BX
	CMPL BX, $19
	JGT slow // more places than a Decimal holds
	SHLL $31, R8
	ORL BX, R8
	TESTL R12, R12
	CMOVLEQ R12, R8 // R8: the flags, 0 for 0
	CMPL R11, $1
	SBBL $-1, CX // and one zero for the point
	CMPL CX, $16
	JGT slow
	LEAQ ·unscale(SB), R10
	SHRXQ CX, AX, AX
	IMULQ (R10)(CX*8), AX
	XORL DX, DX
	TESTQ R9, R9
	JNE high
done:
	MOVQ AX, ret_lo+24(FP)
	MOVQ DX, ret_hi+32(FP)
	MOVL R8, ret_flags+40(FP)
	MOVQ $0, ret1_itable+48(FP)
	MOVQ $0, ret1_data+56(FP)
	RET
high:
	MOVQ AX, SI
	MOVQ R9, AX
	MULQ 136(R10)(CX*8)
	ADDQ SI, AX
	ADCQ $0, DX
	JMP done
other:
	JGT long
	TESTQ CX, CX
	JEQ slow
	MOVL CX, AX
	SHRL $1, AX
	VPBROADCASTB (SI), X0
	VPBROADCASTB (SI)(AX*1), X1
	VPBROADCASTB -1(SI)(CX*1), X3
	VMOVDQA X3, X2
	JMP join
long:
	CMPQ CX, $32
	JHI slow
	VMOVDQU (SI), X6
	VPSHUFB -16(DI)(CX*1), X6, X6 // the first CX-16 characters
	VMOVDQU -16(SI)(CX*1), X0
	DIGITS(X6, R9, R10, R11, R12)
	DIGITS(X0, AX, BX, DX, R13)
	SHLL $16, BX
	ORL BX, R10
	LEAQ (AX)(AX*4), BX
	ADDQ BX, BX
	TESTL R11, R11
	CMOVQNE BX, AX // behind the point, all digits move
	SHLL $16, DX
	ORL DX, R11
	SHLL $16, R13
	ORL R13, R12
	JMP check
slow:
	JMP ·parseDecimal(SB)
