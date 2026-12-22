#include "go_asm.h"
#include "textflag.h"

// These kernels divide each product P = x*y by d = 10^k and truncate. They write the quotient Q as a sum of digits
// that a float64 can hold and find each digit in floating point. The remainders are exact: the last one comes from
// the lower word of P, which is right modulo 2^64, or from a fused multiplication.
//
// Adding the magic number 1.5*2^52 to a number below 2^51 rounds it to an integer, which is then in the low bits.
// TestDrops proves the bounds of the constants.

#define MUL_ARGS \
	MOVQ dst_base+0(FP), DI; \
	MOVQ x_base+24(FP), SI; \
	MOVQ x_len+32(FP), CX; \
	MOVQ y_base+48(FP), DX; \
	MOVQ c+72(FP), AX

#define DOT_ARGS \
	MOVQ x_base+0(FP), SI; \
	MOVQ x_len+8(FP), CX; \
	MOVQ y_base+24(FP), DX; \
	MOVQ c+48(FP), AX

#define LANES256(Y, X, to) \
	VEXTRACTI128 $1, Y, X0; \
	VPADDQ X0, X, X; \
	VPSRLDQ $8, X, X0; \
	VPADDQ X0, X, X; \
	VMOVQ X, to

#define LANES512(Z, Y, X, to) \
	VEXTRACTI64X4 $1, Z, Y0; \
	VPADDQ Y0, Y, Y; \
	LANES256(Y, X, to)

#define SPLAT256(bits, X, Y) MOVQ $bits, BX; VMOVQ BX, X; VPBROADCASTQ X, Y
#define SPLAT512(bits, Z) MOVQ $bits, BX; VPBROADCASTQ BX, Z

// BLOCKS runs BODY with 8 rows of x in Z0 and of y in Z1. The last block may have less: K1 has a bit for each
// row, and the other lanes are 0.
#define BLOCKS(BODY, STORE, STORE_LAST) \
	SUBQ $8, CX; \
	JLT last; \
	PCALIGN $64; \
loop: \
	VMOVDQU64 (SI), Z0; \
	VMOVDQU64 (DX), Z1; \
	BODY; \
	STORE; \
	ADDQ $64, DI; \
	ADDQ $64, SI; \
	ADDQ $64, DX; \
	SUBQ $8, CX; \
	JGE loop; \
last: \
	ADDQ $8, CX; \
	JEQ done; \
	MOVL $-1, AX; \
	SHLL CX, AX; \
	NOTL AX; \
	KMOVB AX, K1; \
	VMOVDQU64.Z (SI), K1, Z0; \
	VMOVDQU64.Z (DX), K1, Z1; \
	BODY; \
	STORE_LAST; \
done:

#define NONE
#define STORE VMOVDQU64 Z0, (DI)
#define STORE_K1 VMOVDQU64 Z0, K1, (DI)

// MUL_FEW rounds toward zero on the way to the first digit. So it is not too large, and the remainder has the sign of
// P. It is less than 10242 below P/d, for 12 digits less than 9007, and leaves a remainder below 2^53. Or it does not
// fit int64 and becomes -2^63. Q fits if neither that happens nor the sum of the two digits overflows.
#define MUL_FEW \
	VCVTQQ2PD.RZ_SAE Z0, Z2; \
	VCVTQQ2PD.RZ_SAE Z1, Z3; \
	VPMULLQ Z0, Z1, Z0; \
	VMULPD.RZ_SAE Z2, Z3, Z2; \
	VMULPD.RZ_SAE Z2, Z21, Z2; \
	VCVTTPD2QQ Z2, Z2; \
	VPMULLQ Z2, Z22, Z3; \
	VPSUBQ Z3, Z0, Z0; \
	VCVTQQ2PD Z0, Z0; \
	VMULPD Z0, Z20, Z0; \
	VCVTTPD2QQ Z0, Z3; \
	VPADDQ Z3, Z2, Z0; \
	VPTERNLOGQ $0x42, Z0, Z2, Z3; \ // negative if both digits have one sign and the sum the other
	VPABSQ Z2, Z2; \ // negative for -2^63 alone
	VPTERNLOGQ $0xfe, Z2, Z3, Z15 // or

// QUOTIENT512 takes any factors. P = p + c, where p is the product of the nearest doubles and c the rest, to 2^21.
// Z8 = magic + m, where m*2^a*d*2^b is nearest to p, and Z1 = magic + n, where n*d*2^b is nearest to the remainder.
// 2^a*d*2^b is a multiple of 2^64, so what is left of P is Z0, its lower word minus n*d*2^b.
#define QUOTIENT512 \
	VCVTQQ2PD Z0, Z2; \
	VCVTQQ2PD Z1, Z3; \
	VCVTPD2QQ Z2, Z4; \
	VCVTPD2QQ Z3, Z5; \
	VPSUBQ Z4, Z0, Z4; \
	VPSUBQ Z5, Z1, Z5; \
	VPMULLQ Z0, Z1, Z0; \
	VCVTQQ2PD Z4, Z4; \
	VCVTQQ2PD Z5, Z5; \
	VMULPD Z2, Z3, Z6; \
	VMOVAPD Z28, Z8; \
	VMOVAPD Z6, Z1; \
	VFMSUB231PD Z2, Z3, Z1; \
	VFMADD231PD Z6, Z24, Z8; \
	VFMADD231PD Z4, Z3, Z1; \
	VSUBPD Z28, Z8, Z7; \
	VFMADD231PD Z5, Z2, Z1; \
	VFNMADD213PD Z6, Z25, Z7; \
	VADDPD Z1, Z7, Z1; \
	VFMADD213PD Z28, Z26, Z1; \
	VPMULLQ Z1, Z27, Z7; \
	VPSUBQ Z7, Z0, Z0

#define CONSTANTS512 \
	VBROADCASTSD drop_i1(AX), Z24; \
	VBROADCASTSD drop_e1(AX), Z25; \
	VBROADCASTSD drop_i2(AX), Z26; \
	VPBROADCASTQ drop_n2(AX), Z27; \
	SPLAT512(const_magic, Z28); \
	VPXORQ Z13, Z13, Z13; \
	VPXORQ Z14, Z14, Z14; \
	VPXORQ Z15, Z15, Z15

// With up to 12 digits, the remainder is below 2^51. The last digit is the integer nearest to (Z0 - (d-1)/2)/d, or to
// (Z0 + (d-1)/2)/d if P is negative. These are at least 1/2d away from the middle between two integers.
#define DOT_FEW \
	QUOTIENT512; \
	VPADDQ Z8, Z13, Z13; \
	VPADDQ Z1, Z14, Z14; \
	VCVTQQ2PD Z0, Z0; \
	VPTERNLOGQ $0x6c, Z23, Z21, Z6; \ // -(d-1)/2 with the sign of p flipped
	VADDPD Z6, Z0, Z0; \
	VFMADD213PD Z28, Z20, Z0; \
	VPADDQ Z0, Z15, Z15

// With more digits, b is 0 and the remainder is between -d and d. The last digit is -1, 0 or 1 and gives the remainder
// the sign of P.
#define DOT_MANY \
	QUOTIENT512; \
	VPADDQ Z8, Z13, Z13; \
	VPADDQ Z1, Z14, Z14; \
	VPSRAQ $63, Z6, Z6; \
	VPADDQ Z6, Z0, Z0; \
	VPSUBQ Z6, Z15, Z15; \
	VPSRAQ $63, Z0, Z0; \
	VPADDQ Z0, Z15, Z15

// Q is right modulo 2^64, so it fits if it is not far from p/d.
#define MUL_MANY \
	QUOTIENT512; \
	VPSRAQ $63, Z6, Z7; \
	VPSLLQ X18, Z8, Z8; \
	VPADDQ Z7, Z0, Z0; \
	VPADDQ Z8, Z1, Z1; \
	VPSUBQ Z7, Z19, Z7; \
	VPSRAQ $63, Z0, Z0; \
	VPADDQ Z7, Z1, Z1; \
	VPADDQ Z0, Z1, Z0; \
	VCVTQQ2PD Z0, Z1; \
	VFMSUB231PD Z6, Z26, Z1; \
	VRANGEPD $11, Z1, Z15, Z15 // the greater magnitude

#define SUMS512 \
	LANES512(Z13, Y13, X13, BX); \
	LANES512(Z14, Y14, X14, CX); \
	LANES512(Z15, Y15, X15, DX); \
	MOVQ BX, s1+56(FP); \
	MOVQ CX, s2+64(FP); \
	MOVQ DX, s3+72(FP); \
	VZEROUPPER; \
	RET

#define CONSTANTS256(inverse, multiple) \
	SPLAT256(const_magic-1, X15, Y15); \
	SPLAT256(0x433<<52, X14, Y14); \
	VBROADCASTSD inverse(AX), Y13; \
	VBROADCASTSD multiple(AX), Y12; \
	VBROADCASTSD drop_half(AX), Y11; \
	SPLAT256(1<<63, X10, Y10); \
	VXORPD Y10, Y11, Y10; \
	VBROADCASTSD drop_last(AX), Y9; \
	SPLAT256(0xfff<<52, X8, Y8); \
	LEAQ (SI)(CX*8), SI; \
	LEAQ (DX)(CX*8), DX; \
	NEGQ CX

// QUOTIENT256 stops at done if the high 12 bits of magic-1+x, magic-1+y or magic-1+m are not 0x433, as they are for
// numbers from 1-2^51 to 2^51. Otherwise p+e = P in Y3 and Y1, and Y4 = magic-1+m, where m*multiple is nearest to p.
// p - m*multiple is exact, and the last digit follows as in DOT_FEW: Y5 = magic-1 + it.
#define QUOTIENT256 \
	VPADDQ (SI)(CX*8), Y15, Y0; \
	VPADDQ (DX)(CX*8), Y15, Y1; \
	VPXOR Y0, Y14, Y2; \
	VPXOR Y1, Y14, Y3; \
	VPOR Y3, Y2, Y2; \
	VSUBPD Y15, Y0, Y0; \
	VSUBPD Y15, Y1, Y1; \
	VMULPD Y0, Y1, Y3; \
	VFMSUB213PD Y3, Y0, Y1; \
	VMOVAPD Y15, Y4; \
	VFMADD231PD Y3, Y13, Y4; \
	VPXOR Y4, Y14, Y5; \
	VPOR Y5, Y2, Y2; \
	VSUBPD Y15, Y4, Y5; \
	VFNMADD213PD Y3, Y12, Y5; \
	VBLENDVPD Y3, Y11, Y10, Y3; \ // by the sign of p
	VADDPD Y3, Y1, Y1; \
	VADDPD Y1, Y5, Y5; \
	VFMADD213PD Y15, Y9, Y5; \
	VPTEST Y8, Y2; \
	JNE done

TEXT ·mulFew512(SB),NOSPLIT,$0-81
	MUL_ARGS
	VBROADCASTSD drop_last(AX), Z20
	VBROADCASTSD drop_down(AX), Z21
	VPBROADCASTQ drop_d(AX), Z22
	VPXORQ Z15, Z15, Z15
	BLOCKS(MUL_FEW, STORE, STORE_K1)
	VPMOVQ2M Z15, K1
	KORTESTB K1, K1
	SETEQ ret+80(FP)
	VZEROUPPER
	RET

TEXT ·mulMany512(SB),NOSPLIT,$0-81
	MUL_ARGS
	CONSTANTS512
	VPSUBQ Z28, Z15, Z19
	VMOVQ drop_a(AX), X18
	BLOCKS(MUL_MANY, STORE, STORE_K1)
	SPLAT512(0x43e<<52, Z0) // 2^63
	VPCMPUQ $5, Z0, Z15, K1
	KORTESTB K1, K1
	SETEQ ret+80(FP)
	VZEROUPPER
	RET

TEXT ·dotFew512(SB),NOSPLIT,$0-80
	DOT_ARGS
	CONSTANTS512
	VBROADCASTSD drop_last(AX), Z20
	VBROADCASTSD drop_half(AX), Z21
	SPLAT512(1<<63, Z23)
	VPXORQ Z21, Z23, Z21
	BLOCKS(DOT_FEW, NONE, NONE)
	SUMS512

TEXT ·dotMany512(SB),NOSPLIT,$0-80
	DOT_ARGS
	CONSTANTS512
	BLOCKS(DOT_MANY, NONE, NONE)
	SUMS512

// multiple is d*2^12 here, so Q is the first digit times 2^12 plus the last one.
TEXT ·mulFew256(SB),NOSPLIT,$0-88
	MUL_ARGS
	LEAQ (DI)(CX*8), DI
	CONSTANTS256(drop_i12, drop_e12)
	SPLAT256((const_magic-1)*-4097, X7, Y7)
	PCALIGN $64
loop:
	QUOTIENT256
	VPSLLQ $12, Y4, Y4
	VPADDQ Y4, Y5, Y5
	VPADDQ Y7, Y5, Y5
	VMOVDQU Y5, (DI)(CX*8)
	ADDQ $4, CX
	JNE loop
done:
	ADDQ x_len+32(FP), CX
	MOVQ CX, ret+80(FP)
	VZEROUPPER
	RET

TEXT ·dotFew256(SB),NOSPLIT,$0-80
	DOT_ARGS
	CONSTANTS256(drop_i2, drop_e2)
	VPXOR Y6, Y6, Y6
	VPXOR Y7, Y7, Y7
	PCALIGN $64
loop:
	QUOTIENT256
	VPADDQ Y4, Y6, Y6
	VPADDQ Y5, Y7, Y7
	ADDQ $4, CX
	JNE loop
done:
	ADDQ x_len+8(FP), CX
	LANES256(Y6, X6, BX)
	LANES256(Y7, X7, DX)
	MOVQ BX, s1+56(FP)
	MOVQ DX, s2+64(FP)
	MOVQ CX, rows+72(FP)
	VZEROUPPER
	RET
