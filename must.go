package grecimal

func must(d Decimal, err error) Decimal {
	if err != nil {
		panic(err)
	}
	return d
}

func MustNew(value int64, exp int32) Decimal         { return must(New(value, exp)) }
func MustSum(first Decimal, rest ...Decimal) Decimal { return must(Sum(first, rest...)) }
func MustAvg(first Decimal, rest ...Decimal) Decimal { return must(Avg(first, rest...)) }

func (d Decimal) MustAdd(e Decimal) Decimal      { return must(d.Add(e)) }
func (d Decimal) MustSub(e Decimal) Decimal      { return must(d.Sub(e)) }
func (d Decimal) MustMul(e Decimal) Decimal      { return must(d.Mul(e)) }
func (d Decimal) MustDiv(e Decimal) Decimal      { return must(d.Div(e)) }
func (d Decimal) MustMod(e Decimal) Decimal      { return must(d.Mod(e)) }
func (d Decimal) MustRescale(prec uint8) Decimal { return must(d.Rescale(prec)) }

func (d Decimal) MustQuoRem(e Decimal) (Decimal, Decimal) {
	q, r, err := d.QuoRem(e)
	if err != nil {
		panic(err)
	}
	return q, r
}
