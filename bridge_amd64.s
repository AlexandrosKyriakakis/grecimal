#include "textflag.h"

#ifdef GOOS_linux
#ifdef GOAMD64_v4
#define gre_sum gr4_sum
#define gre_parse gr4_parse
#define gre_sum64 gr4_sum64
#define gre_dot64 gr4_dot64
#define gre_zip64 gr4_zip64
#define gre_format32 gr4_format32
#define gre_format48 gr4_format48
#define VECTOR 1
#define FORMAT_FLAGS NOSPLIT|NOFRAME
#define KERNEL(fn) CALL fn(SB)
#endif
#endif

#define RUST(fn) MOVQ SP, R12; ANDQ $-16, SP; CALL fn(SB); MOVQ R12, SP

#ifndef VECTOR
#define VECTOR 0
#define FORMAT_FLAGS NOSPLIT
#define KERNEL(fn) RUST(fn)
#endif

TEXT ·avx512(SB),NOSPLIT,$0-1
	MOVB $VECTOR, ret+0(FP)
	RET

TEXT ·sum(SB),$0-48
	LEAQ ret+24(FP), DI
	MOVQ xs_base+0(FP), SI
	MOVQ xs_len+8(FP), DX
	RUST(gre_sum)
	RET

TEXT ·parse(SB),NOSPLIT|NOFRAME,$0-40
#ifdef gre_parse
	LEAQ ret+16(FP), DI
	MOVQ s_base+0(FP), SI
	MOVQ s_len+8(FP), DX
	JMP gre_parse(SB)
#else
	JMP ·parseOther(SB)
#endif

TEXT ·sum64(SB),$0-56
	LEAQ ret+32(FP), DI
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), DX
	MOVBLZX p+24(FP), CX
	RUST(gre_sum64)
	RET

TEXT ·dot64(SB),$0-80
	LEAQ ret+56(FP), DI
	MOVQ x_base+0(FP), SI
	MOVQ y_base+24(FP), DX
	MOVQ x_len+8(FP), CX
	MOVBLZX p+48(FP), R8
	RUST(gre_dot64)
	RET

TEXT ·zip64(SB),$0-74
	MOVQ dst_base+0(FP), DI
	MOVQ x_base+24(FP), SI
	MOVQ y_base+48(FP), DX
	MOVQ x_len+32(FP), CX
	MOVBLSX shift+72(FP), R8
	MOVBLZX op+73(FP), R9
	RUST(gre_zip64)
	RET

#define FORMAT(name, symbol) \
TEXT name(SB),FORMAT_FLAGS,$0-40; \
	MOVQ dst+0(FP), DI; \
	LEAQ d+8(FP), SI; \
	KERNEL(symbol); \
	MOVQ AX, ret+32(FP); \
	RET

FORMAT(·format32, gre_format32)
FORMAT(·format48, gre_format48)
