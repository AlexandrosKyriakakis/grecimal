package grecimal

import "unsafe"

func format32(dst uintptr, d Decimal) uint64
func format48(dst uintptr, d Decimal) uint64

func (d Decimal) longText() string {
	if d.isDigit() {
		return d.digitText()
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

func (d Decimal) appendWide(dst []byte) []byte {
	if d.hi >= 1e30>>64 {
		return d.appendFull(dst)
	}
	var buf [32]byte
	se := format32(uintptr(unsafe.Pointer(&buf)), d)
	return append(dst, unsafe.Slice(&buf[se&31], uint8(se>>8))...)
}

func (d Decimal) appendFull(dst []byte) []byte {
	var buf [48]byte
	se := format48(uintptr(unsafe.Pointer(&buf)), d)
	return append(dst, unsafe.Slice(&buf[se&31], uint8(se>>8))...)
}
