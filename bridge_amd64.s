#include "textflag.h"

#ifdef GOOS_linux
#ifdef GOAMD64_v4
#define gre_div gr4_div
#define gre_mod gr4_mod
#define gre_sum gr4_sum
#define gre_parse gr4_parse
#define gre_sum64 gr4_sum64
#define gre_dot64 gr4_dot64
#define gre_zip64 gr4_zip64
#define gre_format16 gr4_format16
#define gre_format32 gr4_format32
#define gre_format48 gr4_format48
#define SCALAR NOSPLIT|NOFRAME
#define RETURN(fn) JMP fn(SB)
#define FORMAT_FLAGS NOSPLIT|NOFRAME
#define KERNEL(fn) CALL fn(SB)
#endif
#endif

#define RUST(fn) MOVQ SP, R12; ANDQ $-16, SP; CALL fn(SB); MOVQ R12, SP

#ifndef SCALAR
#define SCALAR 0
#define RETURN(fn) RUST(fn); RET
#define FORMAT_FLAGS NOSPLIT
#define KERNEL(fn) RUST(fn)
#endif

#define BINARY(name, symbol) \
TEXT name(SB),SCALAR,$0-72; \
	LEAQ ret+48(FP), DI; \
	LEAQ a+0(FP), SI; \
	LEAQ b+24(FP), DX; \
	RETURN(symbol)

BINARY(·div, gre_div)
BINARY(·mod, gre_mod)

TEXT ·Sum(SB),$0-48
	LEAQ ret+24(FP), DI
	MOVQ xs_base+0(FP), SI
	MOVQ xs_len+8(FP), DX
	RUST(gre_sum)
	RET

TEXT ·parse(SB),SCALAR,$0-40
	LEAQ ret+16(FP), DI
	MOVQ s_base+0(FP), SI
	MOVQ s_len+8(FP), DX
	RETURN(gre_parse)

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

FORMAT(·format16, gre_format16)
FORMAT(·format32, gre_format32)
FORMAT(·format48, gre_format48)
