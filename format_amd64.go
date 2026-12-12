package grecimal

import "unsafe"

func format16(dst uintptr, d Decimal) uint64
func format32(dst uintptr, d Decimal) uint64
func format48(dst uintptr, d Decimal) uint64

func (d Decimal) short() bool { return d.hi == 0 && d.Prec() <= 8 && d.lo < 100_000_000_000_000 }

func (d Decimal) String() string {
	if d.short() {
		buf := new([16]byte)
		se := format16(uintptr(unsafe.Pointer(buf)), d)
		return unsafe.String(&buf[se&15], uint8(se>>8))
	}
	if d.hi < 1e30>>64 {
		buf := new([32]byte)
		se := format32(uintptr(unsafe.Pointer(buf)), d)
		return unsafe.String(&buf[se&31], uint8(se>>8))
	}
	buf := new([48]byte)
	se := format48(uintptr(unsafe.Pointer(buf)), d)
	return unsafe.String(&buf[se&31], uint8(se>>8))
}

func (d Decimal) Append(dst []byte) []byte {
	if d.hi >= 1e30>>64 {
		return d.appendFull(dst)
	}
	var buf [32]byte
	var se uint64
	if d.short() {
		se = format16(uintptr(unsafe.Pointer(&buf)), d)
	} else {
		se = format32(uintptr(unsafe.Pointer(&buf)), d)
	}
	return append(dst, unsafe.Slice(&buf[se&31], uint8(se>>8))...)
}

func (d Decimal) appendFull(dst []byte) []byte {
	var buf [48]byte
	se := format48(uintptr(unsafe.Pointer(&buf)), d)
	return append(dst, unsafe.Slice(&buf[se&31], uint8(se>>8))...)
}
