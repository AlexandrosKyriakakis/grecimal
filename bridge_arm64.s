#include "textflag.h"

#define RUST(fn) SUB $16, RSP; CALL fn(SB); ADD $16, RSP

#define PAIR \
	MOVD $a+0(FP), R0; \
	MOVD $b+24(FP), R1

TEXT ·div(SB),NOSPLIT|NOFRAME,$0-72
	PAIR
	MOVD $ret+48(FP), R8
	B gre_div(SB)

TEXT ·mod(SB),NOSPLIT|NOFRAME,$0-72
	PAIR
	MOVD $ret+48(FP), R8
	B gre_mod(SB)

TEXT ·Sum(SB),$0-48
	MOVD xs_base+0(FP), R0
	MOVD xs_len+8(FP), R1
	MOVD $ret+24(FP), R8
	RUST(gre_sum)
	RET

TEXT ·parse(SB),NOSPLIT|NOFRAME,$0-40
	MOVD s_base+0(FP), R0
	MOVD s_len+8(FP), R1
	MOVD $ret+16(FP), R8
	B gre_parse(SB)

TEXT ·sum64(SB),$0-56
	MOVD x_base+0(FP), R0
	MOVD x_len+8(FP), R1
	MOVBU p+24(FP), R2
	MOVD $ret+32(FP), R8
	RUST(gre_sum64)
	RET

TEXT ·dot64(SB),$0-80
	MOVD x_base+0(FP), R0
	MOVD y_base+24(FP), R1
	MOVD x_len+8(FP), R2
	MOVBU p+48(FP), R3
	MOVD $ret+56(FP), R8
	RUST(gre_dot64)
	RET

TEXT ·zip64(SB),$0-74
	MOVD dst_base+0(FP), R0
	MOVD x_base+24(FP), R1
	MOVD y_base+48(FP), R2
	MOVD x_len+32(FP), R3
	MOVB shift+72(FP), R4
	MOVBU op+73(FP), R5
	RUST(gre_zip64)
	RET

TEXT ·format(SB),NOSPLIT|NOFRAME,$0-72
	MOVD $ret+24(FP), R0
	MOVD $d+0(FP), R1
	MOVD $·quads(SB), R2
	B gre_format(SB)
