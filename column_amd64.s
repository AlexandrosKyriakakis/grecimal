#include "textflag.h"

// ADDQ, SUBQ and IMULQ set the overflow flag when the result does not fit int64.
#define ROW(op, i) MOVQ i(SI), AX; op i(DX), AX; JOS overflow; MOVQ AX, i(DI)

#define ROWS(name, op) \
TEXT name(SB),NOSPLIT,$0-73; \
	MOVQ dst_base+0(FP), DI; \
	MOVQ x_base+24(FP), SI; \
	MOVQ x_len+32(FP), CX; \
	MOVQ y_base+48(FP), DX; \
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
	MOVB $1, ret+72(FP); \
	RET; \
overflow: \
	MOVB $0, ret+72(FP); \
	RET

ROWS(·add64, ADDQ)
ROWS(·sub64, SUBQ)
ROWS(·mul64, IMULQ)

#define MIX(i, R) MOVQ i(SI), R; IMULQ R8, R; JOS done; MOVQ i(DX), BX; IMULQ R9, BX; JOS done; ADDQ BX, R; JOS done

TEXT ·mix64(SB),NOSPLIT,$0-96
	MOVQ dst_base+0(FP), DI
	MOVQ x_base+24(FP), SI
	MOVQ x_len+32(FP), CX
	MOVQ y_base+48(FP), DX
	MOVQ a+72(FP), R8
	MOVQ b+80(FP), R9
	XORL AX, AX
	PCALIGN $64
loop:
	MIX(0, R10)
	MIX(8, R11)
	MIX(16, R12)
	MIX(24, R13)
	MOVQ R10, (DI)
	MOVQ R11, 8(DI)
	MOVQ R12, 16(DI)
	MOVQ R13, 24(DI)
	ADDQ $32, DI
	ADDQ $32, SI
	ADDQ $32, DX
	ADDQ $4, AX
	CMPQ AX, CX
	JNE loop
done:
	MOVQ AX, ret+88(FP)
	RET

#define PRODUCT(i) MOVQ i(SI), AX; IMULQ i(DI); ADDQ AX, R8; ADCQ DX, R9; JOS overflow

TEXT ·dot128(SB),NOSPLIT,$0-65
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), CX
	MOVQ y_base+24(FP), DI
	XORL R8, R8
	XORL R9, R9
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
	JNE loop
	MOVQ R8, lo+48(FP)
	MOVQ R9, hi+56(FP)
	MOVB $1, ok+64(FP)
	RET
overflow:
	MOVB $0, ok+64(FP)
	RET

// The functions below need AVX-512, which only useAVX512 promises.

// ROWS512 finds overflow in the sign bits: overflow is the truth table of (x ^ r) & (y ^ r) for a sum r, or
// of (x ^ y) & (x ^ r) for a difference, with y, x and r as index bits 2, 1 and 0.
#define ROWS512(name, op, overflow) \
TEXT name(SB),NOSPLIT,$0-73; \
	MOVQ dst_base+0(FP), DI; \
	MOVQ x_base+24(FP), SI; \
	MOVQ x_len+32(FP), CX; \
	MOVQ y_base+48(FP), DX; \
	VPXORQ Z3, Z3, Z3; \
	PCALIGN $64; \
loop: \
	VMOVDQU64 (SI), Z0; \
	VMOVDQU64 (DX), Z1; \
	op Z1, Z0, Z2; \
	VMOVDQU64 Z2, (DI); \
	VPTERNLOGQ $overflow, Z2, Z0, Z1; \
	VPORQ Z1, Z3, Z3; \
	ADDQ $64, DI; \
	ADDQ $64, SI; \
	ADDQ $64, DX; \
	SUBQ $8, CX; \
	JNE loop; \
	VPMOVQ2M Z3, K1; \
	KORTESTB K1, K1; \
	SETEQ ret+72(FP); \
	VZEROUPPER; \
	RET

ROWS512(·add512, VPADDQ, 0x42)
ROWS512(·sub512, VPSUBQ, 0x24)

// BELOW compares the lanes of max, none of them negative, with a floating-point limit. EQ means that all are
// below it.
#define BELOW(limit, max) \
	MOVQ $limit, AX; \
	VPBROADCASTQ AX, Z0; \
	VPCMPUQ $5, Z0, max, K1; \
	KORTESTB K1, K1

// mul512 subtracts x*y in floating point from the lower word r of each product. The difference is below 2^12
// if the product fits int64. Otherwise r is off by a multiple of 2^64, and the difference is above 2^63.
TEXT ·mul512(SB),NOSPLIT,$0-73
	MOVQ dst_base+0(FP), DI
	MOVQ x_base+24(FP), SI
	MOVQ x_len+32(FP), CX
	MOVQ y_base+48(FP), DX
	VPXORQ Z3, Z3, Z3
	PCALIGN $64
loop:
	VMOVDQU64 (SI), Z0
	VMOVDQU64 (DX), Z1
	VPMULLQ Z1, Z0, Z2
	VMOVDQU64 Z2, (DI)
	VCVTQQ2PD Z0, Z0
	VCVTQQ2PD Z1, Z1
	VCVTQQ2PD Z2, Z2
	VFNMADD231PD Z1, Z0, Z2
	VRANGEPD $11, Z2, Z3, Z3 // the greater magnitude
	ADDQ $64, DI
	ADDQ $64, SI
	ADDQ $64, DX
	SUBQ $8, CX
	JNE loop
	BELOW(0x43e0000000000000, Z3) // 2^63
	SETEQ ret+72(FP)
	VZEROUPPER
	RET

// mix512 finds overflow like mul512: a or b is 1 or -1, so x*a is below 2^65 if the sum fits int64.
TEXT ·mix512(SB),NOSPLIT,$0-105
	MOVQ dst_base+0(FP), DI
	MOVQ x_base+24(FP), SI
	MOVQ x_len+32(FP), CX
	MOVQ y_base+48(FP), DX
	VPBROADCASTQ a+72(FP), Z4
	VPBROADCASTQ b+80(FP), Z5
	VBROADCASTSD fa+88(FP), Z6
	VBROADCASTSD fb+96(FP), Z7
	VPXORQ Z3, Z3, Z3
	PCALIGN $64
loop:
	VMOVDQU64 (SI), Z0
	VMOVDQU64 (DX), Z1
	VPMULLQ Z4, Z0, Z2
	VPMULLQ Z5, Z1, Z8
	VPADDQ Z8, Z2, Z2
	VMOVDQU64 Z2, (DI)
	VCVTQQ2PD Z0, Z0
	VCVTQQ2PD Z1, Z1
	VCVTQQ2PD Z2, Z2
	VFMSUB231PD Z6, Z0, Z2
	VFMADD231PD Z7, Z1, Z2
	VRANGEPD $11, Z2, Z3, Z3
	ADDQ $64, DI
	ADDQ $64, SI
	ADDQ $64, DX
	SUBQ $8, CX
	JNE loop
	BELOW(0x43e0000000000000, Z3) // 2^63
	SETEQ ret+104(FP)
	VZEROUPPER
	RET

// LANES adds the lanes of Z to R.
#define LANES(Z, Y, X, R) \
	VEXTRACTI64X4 $1, Z, Y0; \
	VPADDQ Y0, Y, Y; \
	VEXTRACTI128 $1, Y, X0; \
	VPADDQ X0, X, X; \
	VPSRLDQ $8, X, X0; \
	VPADDQ X0, X, X; \
	VMOVQ X, R

// dot512 splits each product into its lower word r, as a signed number, and a multiple of 2^64. It adds r
// modulo 2^64 in Z4, r >> 32 in Z5 and the multiples in Z6. If the first rows fit int32, it tries a loop for
// such rows, where r is the product.
TEXT ·dot512(SB),NOSPLIT,$0-65
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), CX
	MOVQ y_base+24(FP), DX
	VPXORQ Z4, Z4, Z4
	VPXORQ Z5, Z5, Z5
	VPXORQ Z6, Z6, Z6
	VPXORQ Z7, Z7, Z7
	MOVQ $1<<31, AX
	VPBROADCASTQ AX, Z8
	MOVQ $0xffffffff00000000, AX
	VPBROADCASTQ AX, Z9
	VPADDQ (SI), Z8, Z2
	VPADDQ (DX), Z8, Z3
	VPORQ Z3, Z2, Z2
	VPTESTMQ Z9, Z2, K1
	KORTESTB K1, K1
	JNE wide
	PCALIGN $64
narrow:
	VMOVDQU64 (SI), Z0
	VMOVDQU64 (DX), Z1
	VPADDQ Z8, Z0, Z2
	VPADDQ Z8, Z1, Z3
	VPTERNLOGQ $0xfe, Z3, Z2, Z6 // or
	VPMULDQ Z1, Z0, Z2
	VPSRAQ $32, Z2, Z3
	VPADDQ Z2, Z4, Z4
	VPADDQ Z3, Z5, Z5
	ADDQ $64, SI
	ADDQ $64, DX
	SUBQ $8, CX
	JNE narrow
	VPTESTMQ Z9, Z6, K1
	VPXORQ Z6, Z6, Z6
	KORTESTB K1, K1
	JEQ done
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), CX
	MOVQ y_base+24(FP), DX
	VPXORQ Z4, Z4, Z4
	VPXORQ Z5, Z5, Z5
wide:
	MOVQ $0x3bf0000000000000, AX // 2^-64
	VPBROADCASTQ AX, Z8
	PCALIGN $64
loop: // x*y - r is exact to 2^61 in floating point if the product is below 2^112
	VMOVDQU64 (SI), Z0
	VMOVDQU64 (DX), Z1
	VPMULLQ Z1, Z0, Z2
	VPSRAQ $32, Z2, Z3
	VPADDQ Z2, Z4, Z4
	VPADDQ Z3, Z5, Z5
	VCVTQQ2PD Z0, Z0
	VCVTQQ2PD Z1, Z1
	VCVTQQ2PD Z2, Z2
	VFMSUB231PD Z1, Z0, Z2
	VRANGEPD $11, Z2, Z7, Z7
	VMULPD Z8, Z2, Z2
	VCVTPD2QQ Z2, Z2 // to nearest
	VPADDQ Z2, Z6, Z6
	ADDQ $64, SI
	ADDQ $64, DX
	SUBQ $8, CX
	JNE loop
done:
	VPSLLQ $32, Z5, Z0
	VPSUBQ Z0, Z4, Z4 // the lower halves of r, below 2^44 in each lane
	LANES(Z4, Y4, X4, R8)
	LANES(Z5, Y5, X5, R9)
	LANES(Z6, Y6, X6, R10)
	MOVQ R9, R11
	SHLQ $32, R9
	SARQ $32, R11
	ADDQ R9, R8
	ADCQ R11, R10
	MOVQ R8, lo+48(FP)
	MOVQ R10, hi+56(FP)
	BELOW(0x46e0000000000000, Z7) // 2^111
	SETEQ ok+64(FP)
	VZEROUPPER
	RET
