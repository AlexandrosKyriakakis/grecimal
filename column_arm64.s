#include "textflag.h"

// VSQADD and VSQSUB set FPSR.QC, bit 27, when a result does not fit int64. The flag stays set until it is
// cleared.
#define FITS(result) MRS FPSR, R3; UBFX $27, R3, $1, R3; EOR $1, R3, R3; MOVB R3, result

#define SUMS(name, op) \
TEXT name(SB),NOSPLIT,$0-73; \
	MOVD dst_base+0(FP), R0; \
	MOVD x_base+24(FP), R1; \
	MOVD x_len+32(FP), R3; \
	MOVD y_base+48(FP), R2; \
	MSR ZR, FPSR; \
	PCALIGN $64; \
loop: \
	FLDPQ 32(R1), (F2, F3); \
	FLDPQ.P 64(R1), (F0, F1); \
	FLDPQ 32(R2), (F6, F7); \
	FLDPQ.P 64(R2), (F4, F5); \
	op V4.D2, V0.D2, V0.D2; \
	op V5.D2, V1.D2, V1.D2; \
	op V6.D2, V2.D2, V2.D2; \
	op V7.D2, V3.D2, V3.D2; \
	FSTPQ (F2, F3), 32(R0); \
	FSTPQ.P (F0, F1), 64(R0); \
	SUBS $8, R3, R3; \
	BNE loop; \
	FITS(ret+72(FP)); \
	RET

SUMS(·add64, VSQADD)
SUMS(·sub64, VSQSUB)

// PRODUCTS multiplies the four rows at offsets a and b. The lower words go to R15, R16, R17 and R19, the
// upper words to R7, R8, R11 and R12.
#define PRODUCTS(a, b) \
	LDP a(R1), (R7, R8); \
	LDP a(R2), (R9, R10); \
	LDP b(R1), (R11, R12); \
	LDP b(R2), (R13, R14); \
	MUL R7, R9, R15; \
	SMULH R7, R9, R7; \
	MUL R8, R10, R16; \
	SMULH R8, R10, R8; \
	MUL R11, R13, R17; \
	SMULH R11, R13, R11; \
	MUL R12, R14, R19; \
	SMULH R12, R14, R12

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
	CMP $0, R4
	CSET EQ, R4
	MOVB R4, ret+72(FP)
	RET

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

TEXT ·dot128(SB),NOSPLIT,$0-65
	MOVD x_base+0(FP), R1
	MOVD x_len+8(FP), R0
	MOVD y_base+24(FP), R2
	MOVD ZR, R3
	MOVD ZR, R4
	MOVD ZR, R5
	MOVD ZR, R6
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
	ADDS R5, R3, R3
	ADCS R6, R4, R4
	BVS overflow
	MOVD R3, lo+48(FP)
	MOVD R4, hi+56(FP)
	MOVD $1, R3
	MOVB R3, ok+64(FP)
	RET
overflow:
	MOVB ZR, ok+64(FP)
	RET

TEXT ·bound64(SB),NOSPLIT,$0-32
	MOVD x_base+0(FP), R0
	MOVD x_len+8(FP), R1
	VEOR V16.B16, V16.B16, V16.B16
	VEOR V17.B16, V17.B16, V17.B16
	VEOR V18.B16, V18.B16, V18.B16
	VEOR V19.B16, V19.B16, V19.B16
loop:
	VLD1.P 64(R0), [V0.D2, V1.D2, V2.D2, V3.D2]
	VLD1.P 64(R0), [V4.D2, V5.D2, V6.D2, V7.D2]
	VABS V0.D2, V0.D2
	VABS V1.D2, V1.D2
	VABS V2.D2, V2.D2
	VABS V3.D2, V3.D2
	VABS V4.D2, V4.D2
	VABS V5.D2, V5.D2
	VABS V6.D2, V6.D2
	VABS V7.D2, V7.D2
	VORR V0.B16, V16.B16, V16.B16
	VORR V1.B16, V17.B16, V17.B16
	VORR V2.B16, V18.B16, V18.B16
	VORR V3.B16, V19.B16, V19.B16
	VORR V4.B16, V16.B16, V16.B16
	VORR V5.B16, V17.B16, V17.B16
	VORR V6.B16, V18.B16, V18.B16
	VORR V7.B16, V19.B16, V19.B16
	SUBS $16, R1, R1
	BNE loop
	VORR V17.B16, V16.B16, V16.B16
	VORR V19.B16, V18.B16, V18.B16
	VORR V18.B16, V16.B16, V16.B16
	VMOV V16.D[0], R2
	VMOV V16.D[1], R3
	ORR R3, R2, R2
	MOVD R2, ret+24(FP)
	RET
