// Package grecimal provides fixed-point decimals with a 128-bit magnitude and up
// to 19 fractional digits. It has the declarations and the documented behavior of
// zerodecimal v1.1.0 with its default precision and adds Decimal.Append and Column.
//
// Mul, Div and Avg drop fractional digits that do not fit, without an error. Mul
// keeps 19 of them. Div and Avg keep as many as fit 128 bits, but at most 19.
// MulExact, DivExact and AvgExact report lost digits. MulRound, DivRound and
// AvgRound round once at a chosen scale.
//
// Two decimals can be equal and differ in their stored scale. Compare values with
// Equal or Cmp, not with ==.
//
// Column works on packed int64 coefficients. Its methods return an error when a
// result does not fit.
//
// The Must and Require functions panic with the error of the function they wrap. No
// other function panics. Only functions that return new text or bytes allocate.
package grecimal
