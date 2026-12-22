#include "textflag.h"

#define PAIR(at, v) DATA shape<>+(at)(SB)/8, $v; DATA shape<>+(at+8)(SB)/8, $v

PAIR(0, 0xd1b71759) // 2^45/10^4
PAIR(16, 0xffffd8f0) // 2^32 - 10^4
PAIR(32, 0x147b147b147b147b) // 2^19/100
PAIR(48, 0x0000ff9c0000ff9c) // 2^16 - 100
PAIR(64, 0x199a199a199a199a) // 2^16/10
PAIR(80, 0x00f600f600f600f6) // 2^8 - 10
DATA shape<>+96(SB)/8, $0x0706050403020100
DATA shape<>+104(SB)/8, $0x0f0e0d0c0b0a0908
DATA shape<>+112(SB)/8, $0x08090a0b0c0d0e0f
DATA shape<>+120(SB)/8, $0x0001020304050607
PAIR(128, -1)
PAIR(144, 0)
DATA shape<>+160(SB)/8, $0x0101010101010180
DATA shape<>+168(SB)/8, $0x0101010101010101
PAIR(176, 0x3030303030303030)
DATA shape<>+192(SB)/8, $0x303030303030302e
DATA shape<>+200(SB)/8, $0x3030303030303030
GLOBL shape<>(SB), RODATA|NOPTR, $208

// func writeText(dst *byte, lo uint64, flags uint32, last uint64) int
//
// If last is 0 it writes 16 bytes, otherwise the characters of the text and nothing else.
TEXT ·writeText(SB),NOSPLIT|NOFRAME,$0-40
#ifndef GOAMD64_v4
	CMPB ·useAVX2(SB), $0
	JEQ slow
#endif
	MOVQ lo+8(FP), SI
	MOVL flags+16(FP), R8
	LEAQ shape<>(SB), R9
	MOVBLZX R8B, CX // CX: places
	CMPQ last+24(FP), $0
	JLE keep
trim:
	MOVQ $0xcccccccccccccccd, AX // 1/5 modulo 2^64
	IMULQ SI, AX
	RORQ $1, AX // a tenth of SI, or more than 2^60 if 10 does not divide it
	RORXQ $12, CX, DX
	CMPQ AX, DX
	JCS zero // the fraction ends in 0
keep:
	LZCNTQ SI, BX
	IMUL3L $-1233, BX, BX
	ADDL $78912, BX
	SHRL $12, BX // log10(2) times the number of bits
	LEAQ ·divisors(SB), DX
	CMPQ SI, (DX)(BX*8)
	SBBL $-1, BX // the number of digits
	LEAL 1(CX), AX
	CMPL BX, AX
	CMOVLLT AX, BX // at least one before the point
	SARL $31, R8
	SUBL R8, BX // BX: digits and the minus
	ANDL $3, R8 // '0' - '-'
	VMOVD R8, X3
	CMPL CX, $1
	MOVL BX, AX
	SBBL $-1, AX // AX: length of the text
	NEGQ BX
	ADDQ BX, CX // -CX: position of the point
	MOVQ SI, DX
	SHRQ $8, DX
	MOVQ $47223664828697, R12 // 2^64/(10^8>>8) + 1
	MULXQ R12, R12, DX
	MOVQ $4194967296, R12 // 2^32 - 10^8
	IMULQ R12, DX
	ADDQ DX, SI // the last 8 digits and, above, the first
	VMOVQ SI, X0
	VPMOVZXDQ X0, X0
	VPMULUDQ (R9), X0, X1
	VPSRLQ $45, X1, X1
	VPMULUDQ 16(R9), X1, X1
	VPADDQ X1, X0, X0 // four digits each
	VPMULHUW 32(R9), X0, X1
	VPSRLW $3, X1, X1
	VPMULLD 48(R9), X1, X1
	VPADDD X1, X0, X0 // two digits each
	VPMULHUW 64(R9), X0, X1
	VPMULLW 80(R9), X1, X1
	VPADDW X1, X0, X0 // byte i: the digit of 10^i
	VMOVDQU 128(R9)(BX*1), X1
	VPADDB 160(R9)(CX*1), X1, X1
	VPSHUFB X1, X0, X1 // from the first digit on, with 0 for the point
	VPADDB 192(R9)(CX*1), X1, X1
	VPSUBB X3, X1, X1 // X1: the text
	MOVQ dst+0(FP), DI
	CMPQ last+24(FP), $0
	JEQ whole
	MOVQ AX, ret+32(FP)
	SUBL $4, AX
	JLT tiny
	VPSHUFB 92(R9)(AX*1), X1, X2 // the last 8 characters
	MOVL $4, CX
	CMPL AX, CX
	CMOVLLT AX, CX
	MOVL AX, DX
	SUBL CX, DX
	VPEXTRD $1, X1, (DI)(CX*1) // for less than 8 characters, the next two stores correct this one
	VMOVD X2, (DI)(DX*1)
	VMOVD X1, (DI)
	VPEXTRD $1, X2, (DI)(AX*1)
	RET
tiny:
	VMOVD X1, CX
	MOVB CX, (DI)
	SHRL $8, CX
	CMPL AX, $-2
	JLT done
	MOVB CX, 1(DI)
	JEQ done
	SHRL $8, CX
	MOVB CX, 2(DI)
done:
	RET
whole:
	VMOVDQU X1, (DI)
	VPXOR X2, X2, X2
	VPCMPGTB X2, X0, X0
	VPMOVMSKB X0, DX // bit i: the digit of 10^i is not 0
	SUBL BX, CX // CX: places
	BTSL CX, DX
	TZCNTL DX, DX // DX: zeros at the end of the fraction
	CMPL DX, CX
	SBBL $0, BX // the point stays if some of the fraction does
	ADDL DX, BX
	NEGL BX
	MOVQ BX, ret+32(FP)
	RET
zero:
	MOVQ AX, SI
	DECL CX
	JMP trim
slow:
	JMP ·writeNarrow(SB)
