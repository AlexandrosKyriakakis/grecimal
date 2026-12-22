#include "textflag.h"

#define RUST(fn) MOVQ SP, R12; ANDQ $-16, SP; CALL fn(SB); MOVQ R12, SP
#define FORMAT_FLAGS NOSPLIT

// KERNEL calls the baseline kernel or its x86-64-v4 version. A GOAMD64=v4 build needs no test; other Linux
// builds test the flag set at start; the other systems have only the baseline kernels.
#ifdef GOOS_linux
#ifdef GOAMD64_v4
#undef FORMAT_FLAGS
#define FORMAT_FLAGS NOSPLIT|NOFRAME
#define KERNEL(base, v4) RUST(v4)
#define FORMAT_KERNEL(base, v4) CALL v4(SB)
#else
#define KERNEL(base, v4) MOVQ SP, R12; ANDQ $-16, SP; CMPB ·useAVX512(SB), $0; JNE 3(PC); CALL base(SB); JMP 2(PC); CALL v4(SB); MOVQ R12, SP
#define FORMAT_KERNEL(base, v4) KERNEL(base, v4)
#endif
#else
#define KERNEL(base, v4) RUST(base)
#define FORMAT_KERNEL(base, v4) RUST(base)
#endif

TEXT ·sum(SB),$0-48
	LEAQ ret+24(FP), DI
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), DX
	KERNEL(gre_sum, gr4_sum)
	RET

#ifdef GOOS_linux
TEXT ·parse(SB),NOSPLIT|NOFRAME,$0-40
	LEAQ ret+16(FP), DI
	MOVQ ptr+0(FP), SI
	MOVQ n+8(FP), DX
	JMP gr4_parse(SB)
#endif

TEXT ·sum64(SB),$0-56
	LEAQ ret+32(FP), DI
	MOVQ x_base+0(FP), SI
	MOVQ x_len+8(FP), DX
	MOVBLZX p+24(FP), CX
	KERNEL(gre_sum64, gr4_sum64)
	RET

TEXT ·dot64(SB),$0-80
	LEAQ ret+56(FP), DI
	MOVQ x_base+0(FP), SI
	MOVQ y_base+24(FP), DX
	MOVQ x_len+8(FP), CX
	MOVBLZX p+48(FP), R8
	KERNEL(gre_dot64, gr4_dot64)
	RET

#define FORMAT(name, base, v4) \
TEXT name(SB),FORMAT_FLAGS,$0-40; \
	MOVQ dst+0(FP), DI; \
	LEAQ d+8(FP), SI; \
	FORMAT_KERNEL(base, v4); \
	MOVQ AX, ret+32(FP); \
	RET

FORMAT(·format32, gre_format32, gr4_format32)
FORMAT(·format48, gre_format48, gr4_format48)
