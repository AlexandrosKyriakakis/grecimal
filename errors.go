package grecimal

import "errors"

type underflowError struct{}

func (underflowError) Error() string {
	return "zerodecimal: nonzero exact result is below minimum precision"
}

func (underflowError) Is(target error) bool {
	return target == ErrInexact
}

var (
	ErrOverflow                  = errors.New("zerodecimal: value overflows 128-bit coefficient")
	ErrDivideByZero              = errors.New("zerodecimal: division by zero")
	ErrInexact                   = errors.New("zerodecimal: exact result is not representable")
	ErrUnderflow           error = underflowError{}
	ErrInvalidRoundingMode       = errors.New("zerodecimal: invalid rounding mode")
	ErrPrecOutOfRange            = errors.New("zerodecimal: precision out of range")
	ErrInvalidFormat             = errors.New("zerodecimal: invalid format")
	ErrEmptyString               = errors.New("zerodecimal: empty input")
	ErrMaxStrLen                 = errors.New("zerodecimal: input exceeds 200 bytes")
	ErrJSONNull                  = errors.New("zerodecimal: cannot unmarshal JSON null into Decimal")
	ErrNilReceiver               = errors.New("zerodecimal: nil receiver")
	ErrInvalidFloat              = errors.New("zerodecimal: NaN or Infinity")
	ErrIntPartOverflow           = errors.New("zerodecimal: integer part overflows int64")
	ErrInvalidBinaryData         = errors.New("zerodecimal: invalid binary data")
	ErrScanNil                   = errors.New("zerodecimal: cannot scan nil into Decimal")
	ErrScanType                  = errors.New("zerodecimal: unsupported Scan source type")
	ErrScanFloat                 = errors.New("zerodecimal: floating-point Scan source rejected by strict SQL policy")
	ErrLengthMismatch            = errors.New("grecimal: columns differ in length or destination is too short")
)
