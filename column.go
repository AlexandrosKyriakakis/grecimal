package grecimal

type Column struct {
	Coeffs []int64
	Prec   uint8
}

func (x Column) Sum() Decimal { return sum64(x.Coeffs, x.Prec) }

func (x Column) Dot(y Column) Decimal {
	return dot64(x.Coeffs, y.Coeffs[:len(x.Coeffs)], x.Prec+y.Prec)
}

const (
	addOp = iota
	subOp
	mulOp
)

func (x Column) Add(dst []int64, y Column) Column { return x.zip(dst, y, addOp) }
func (x Column) Sub(dst []int64, y Column) Column { return x.zip(dst, y, subOp) }
func (x Column) Mul(dst []int64, y Column) Column { return x.zip(dst, y, mulOp) }

func (x Column) zip(dst []int64, y Column, op uint8) Column {
	p := max(x.Prec, y.Prec)
	shift := int8(x.Prec) - int8(y.Prec)
	if op == mulOp {
		p = min(x.Prec+y.Prec, MaxPrec)
		shift = int8(x.Prec + y.Prec - p)
	}
	n := len(x.Coeffs)
	zip64(dst[:n], x.Coeffs, y.Coeffs[:n], shift, op)
	return Column{dst[:n], p}
}

func sum64(x []int64, p uint8) Decimal
func dot64(x, y []int64, p uint8) Decimal
func zip64(dst, x, y []int64, shift int8, op uint8)
