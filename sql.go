package grecimal

import (
	"database/sql/driver"
	"fmt"
	"time"
	"unsafe"
)

var (
	errScanBool = fmt.Errorf("%w: bool", ErrScanType)
	errScanTime = fmt.Errorf("%w: time.Time", ErrScanType)
)

func (d *Decimal) Scan(src any) error {
	if d == nil {
		return ErrNilReceiver
	}
	switch v := src.(type) {
	case string:
		return d.setDecoded(NewFromString(v))
	case []byte:
		return d.setDecoded(NewFromString(view(v)))
	case int:
		*d = NewFromInt(int64(v))
	case int32:
		*d = NewFromInt32(v)
	case int64:
		*d = NewFromInt(v)
	case uint64:
		*d = NewFromUint64(v)
	case float64:
		return d.setDecoded(NewFromFloat(v))
	case bool:
		return errScanBool
	case time.Time:
		return errScanTime
	case nil:
		return ErrScanNil
	default:
		return ErrScanType
	}
	return nil
}

// Value allocates once, for the text and the string header that an interface needs in memory.
func (d Decimal) Value() (driver.Value, error) {
	v := driver.Value("")
	data := &(*[2]unsafe.Pointer)(unsafe.Pointer(&v))[1] // sync/atomic.Value relies on this layout, too
	if d.hi == 0 && d.Prec() <= 8 && d.lo < 100_000_000_000_000 {
		b := new(struct {
			text string
			buf  [16]byte
		})
		b.text = view(d.Append(b.buf[:0]))
		*data = unsafe.Pointer(b)
	} else {
		b := new(struct {
			text string
			buf  [48]byte
		})
		b.text = view(d.Append(b.buf[:0]))
		*data = unsafe.Pointer(b)
	}
	return v, nil
}

type StrictSQLDecimal struct{ Decimal }

func NewStrictSQLDecimal(d Decimal) StrictSQLDecimal { return StrictSQLDecimal{d} }

func (d *StrictSQLDecimal) Scan(src any) error {
	if d == nil {
		return ErrNilReceiver
	}
	switch v := src.(type) {
	case int8:
		d.Decimal = NewFromInt(int64(v))
	case int16:
		d.Decimal = NewFromInt(int64(v))
	case uint:
		d.Decimal = NewFromUint64(uint64(v))
	case uint8:
		d.Decimal = NewFromUint64(uint64(v))
	case uint16:
		d.Decimal = NewFromUint64(uint64(v))
	case uint32:
		d.Decimal = NewFromUint64(uint64(v))
	case float32, float64:
		return ErrScanFloat
	default:
		return d.Decimal.Scan(src)
	}
	return nil
}

func (d StrictSQLDecimal) Value() (driver.Value, error) { return d.Decimal.Value() }

func (d *StrictSQLDecimal) UnmarshalText(b []byte) error {
	if d == nil {
		return ErrNilReceiver
	}
	return d.Decimal.UnmarshalText(b)
}

func (d *StrictSQLDecimal) UnmarshalJSON(b []byte) error {
	if d == nil {
		return ErrNilReceiver
	}
	return d.Decimal.UnmarshalJSON(b)
}

func (d *StrictSQLDecimal) UnmarshalBinary(b []byte) error {
	if d == nil {
		return ErrNilReceiver
	}
	return d.Decimal.UnmarshalBinary(b)
}

type NullDecimal struct {
	Decimal Decimal
	Valid   bool
}

func NewNullDecimal(d Decimal) NullDecimal { return NullDecimal{d, true} }

func (n *NullDecimal) Scan(src any) error { return n.scan(src, false) }

func (n *NullDecimal) scan(src any, strict bool) error {
	if n == nil {
		return ErrNilReceiver
	}
	*n = NullDecimal{}
	if src == nil {
		return nil
	}
	var d StrictSQLDecimal
	var err error
	if strict {
		err = d.Scan(src)
	} else {
		err = d.Decimal.Scan(src)
	}
	if err == nil {
		*n = NewNullDecimal(d.Decimal)
	}
	return err
}

func (n NullDecimal) Value() (driver.Value, error) {
	if !n.Valid {
		return nil, nil
	}
	return n.Decimal.Value()
}

func (n NullDecimal) MarshalJSON() ([]byte, error) {
	if !n.Valid {
		return []byte("null"), nil
	}
	return n.Decimal.MarshalJSON()
}

func (n *NullDecimal) UnmarshalJSON(b []byte) error {
	if n == nil {
		return ErrNilReceiver
	}
	if string(b) == "null" {
		*n = NullDecimal{}
		return nil
	}
	if err := n.Decimal.UnmarshalJSON(b); err != nil {
		return err
	}
	n.Valid = true
	return nil
}

func (n NullDecimal) MarshalText() ([]byte, error) {
	if !n.Valid {
		return []byte{}, nil
	}
	return n.Decimal.MarshalText()
}

func (n *NullDecimal) UnmarshalText(b []byte) error {
	if n == nil {
		return ErrNilReceiver
	}
	if len(b) == 0 {
		*n = NullDecimal{}
		return nil
	}
	if err := n.Decimal.UnmarshalText(b); err != nil {
		return err
	}
	n.Valid = true
	return nil
}

type StrictNullDecimal struct {
	Decimal Decimal
	Valid   bool
}

func NewStrictNullDecimal(d Decimal) StrictNullDecimal { return StrictNullDecimal{d, true} }

func (n *StrictNullDecimal) Scan(src any) error { return (*NullDecimal)(n).scan(src, true) }

func (n StrictNullDecimal) Value() (driver.Value, error) { return NullDecimal(n).Value() }

func (n StrictNullDecimal) MarshalJSON() ([]byte, error) { return NullDecimal(n).MarshalJSON() }

func (n *StrictNullDecimal) UnmarshalJSON(b []byte) error {
	return (*NullDecimal)(n).UnmarshalJSON(b)
}

func (n StrictNullDecimal) MarshalText() ([]byte, error) { return NullDecimal(n).MarshalText() }

func (n *StrictNullDecimal) UnmarshalText(b []byte) error {
	return (*NullDecimal)(n).UnmarshalText(b)
}
