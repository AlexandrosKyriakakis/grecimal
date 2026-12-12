# grecimal

Fixed-point decimals for Go with a 128-bit magnitude, a sign and up to 19 fractional digits. Each `Decimal` is a 24-byte, pointer-free value.

The default API matches all 131 exported declarations of [zerodecimal v1.1.0](https://github.com/AlexandrosKyriakakis/zerodecimal/tree/v1.1.0). Existing zerodecimal callers can use the import alias `zerodecimal "github.com/AlexandrosKyriakakis/grecimal"`. The two packages define distinct types and error variables. New code can import `"github.com/AlexandrosKyriakakis/grecimal"` directly.

```go
func total(price string, quantity int64) (grecimal.Decimal, error) {
	d, err := grecimal.NewFromString(price)
	if err != nil {
		return grecimal.Decimal{}, err
	}
	return d.Mul(grecimal.NewFromInt(quantity))
}
```

`New(1250, -2)` represents 12.50. Arithmetic returns errors for overflow and division by zero. Use `MulExact` and `DivExact` to reject precision loss or `MulRound` and `DivRound` to choose a scale and rounding mode. The `Must` and `Require` helpers panic on errors.

Two extensions remain available. `Decimal.Append` writes to a caller-provided byte slice. `Column` uses packed `int64` coefficients at a shared scale. Keep precisions within 0–19 and results within range. Supply equally sized inputs and enough destination space. A destination can match an input exactly or be disjoint.

## Benchmarks

Apple M5 Max ran macOS ARM64. Both Linux AMD64 builds ran on one Google Cloud `c4d-standard-2` with an AMD EPYC 9B45 (Zen 5). All used Go 1.27.5 with cgo disabled and no experimental features. Each case used five 100 ms samples. Higher ratios favor grecimal.

### Individual decimals

Geometric means of median ns/op. The scalar suite measures ten operations on 256 pairs for each of three input sets with matching scales, mixed scales and wide magnitudes. Varied uses 4,096 seeded pairs with different signs and scales.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Scalar (30) | 1.529 | 3.322 | 7.939 | 2.17× | 5.19× |
| M5 Max · Varied (10) | 1.969 | 3.993 | 9.511 | 2.03× | 4.83× |
| C4D v4 · Scalar (30) | 2.887 | 5.280 | 9.343 | 1.83× | 3.24× |
| C4D v4 · Varied (10) | 2.906 | 4.765 | 11.971 | 1.64× | 4.12× |
| C4D v1 · Scalar (30) | 2.976 | 5.321 | 9.348 | 1.79× | 3.14× |
| C4D v1 · Varied (10) | 2.908 | 4.790 | 12.053 | 1.65× | 4.14× |

grecimal beat zerodecimal in 30 of 30 scalar cases on M5 Max, 29 on C4D v4 and 26 on C4D v1. zerodecimal was faster on same-scale `Mod` on v4 and on same-scale and mixed-scale `Div` and `Mod` on v1. Outside the scalar suite, zerodecimal also led on same-scale chained addition on M5 Max and same-scale `Sum` on v1.

All measured grecimal operations used zero allocations except `String`, which used one. Methods returning new byte slices or boxed SQL values can also allocate.

### Packed columns

Median ns per 4,096 values. Each bold row shows the geometric mean across five operations. grecimal uses packed coefficients and preallocated destinations. Both reference libraries use slices of decimals.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Sum | 372.0 | 2,024.0 | 17,628.0 | 5.44× | 47.39× |
| M5 Max · Add | 387.9 | 8,610.0 | 20,816.0 | 22.20× | 53.66× |
| M5 Max · Sub | 382.0 | 8,118.0 | 20,670.0 | 21.25× | 54.11× |
| M5 Max · Mul | 432.0 | 7,818.0 | 22,502.0 | 18.10× | 52.09× |
| M5 Max · Dot | 740.8 | 10,593.0 | 37,879.0 | 14.30× | 51.13× |
| **M5 Max · All (5)** | 446.0 | 6,512.6 | 23,020.4 | 14.60× | 51.62× |
| C4D v4 · Sum | 128.8 | 2,633.0 | 20,831.0 | 20.44× | 161.73× |
| C4D v4 · Add | 517.9 | 11,146.0 | 26,846.0 | 21.52× | 51.84× |
| C4D v4 · Sub | 520.1 | 10,877.0 | 28,079.0 | 20.91× | 53.99× |
| C4D v4 · Mul | 519.7 | 11,109.0 | 30,666.0 | 21.38× | 59.01× |
| C4D v4 · Dot | 298.8 | 16,612.0 | 47,961.0 | 55.60× | 160.51× |
| **C4D v4 · All (5)** | 351.8 | 8,995.7 | 29,696.4 | 25.57× | 84.42× |
| C4D v1 · Sum | 1,001.0 | 2,625.0 | 20,823.0 | 2.62× | 20.80× |
| C4D v1 · Add | 635.7 | 11,146.0 | 26,827.0 | 17.53× | 42.20× |
| C4D v1 · Sub | 637.3 | 10,955.0 | 28,044.0 | 17.19× | 44.00× |
| C4D v1 · Mul | 871.7 | 11,104.0 | 30,652.0 | 12.74× | 35.16× |
| C4D v1 · Dot | 1,378.0 | 16,561.0 | 47,963.0 | 12.02× | 34.81× |
| **C4D v1 · All (5)** | 866.0 | 8,996.7 | 29,680.0 | 10.39× | 34.27× |

The full results include `Sum`, chained addition and allocations for [M5 Max](benchmarks.csv), [C4D v4](benchmarks-c4d-zen5.csv) and [C4D v1](benchmarks-c4d.csv).

## Differential fuzzing

The suite compares values, stored precision and errors against zerodecimal v1.1.0. It also checks shared operations against [udecimal v1.13.0](https://github.com/quagmt/udecimal/tree/v1.13.0). Each target ran for 30 seconds on M5 Max and 15 seconds per C4D build. Counts are reported executions.

| Build | Decimal | DivMod | Exact | Parse | Column | Failures |
|:--|--:|--:|--:|--:|--:|--:|
| M5 Max | 2,552,823 | 3,007,872 | 2,653,512 | 1,776,955 | 85,534 | 0 |
| C4D v4 | 535,871 | 645,133 | 569,561 | 434,441 | 66,113 | 0 |
| C4D v1 | 486,865 | 594,173 | 533,454 | 498,962 | 54,278 | 0 |

The five timed targets recorded 14,495,547 executions with zero failures. The `FuzzColumn` counters stopped advancing after 3–6 seconds. A separate count-based run on M5 Max completed another 300,000 column executions without failures.

## Build and reproduce

The root module has no third-party Go dependencies. Scalar arithmetic runs in Go with fixed-width integers. In Go 1.27.5, `database/sql/driver` has a transitive dependency on `math/big`. Decimal calculations use no `big.Int`. Go links precompiled Rust kernels for selected parsing, formatting, summation and column operations. The five `.syso` files cover macOS and Linux on AMD64 and ARM64. Linux AMD64 defaults to `GOAMD64=v1`. Build with `GOAMD64=v4` only for CPUs that support it.

The [benchmarks](benchmarks/) and [fuzz tests](fuzz/) have separate modules.

```sh
export CGO_ENABLED=0 GOEXPERIMENT='' GOWORK=off
go -C benchmarks test -trimpath -run='^$' -bench=. -benchmem -count=5 -benchtime=100ms
for target in FuzzDecimal FuzzDivMod FuzzExact FuzzParse FuzzColumn; do
  go -C fuzz test -run='^$' -fuzz="^$target$" -fuzztime=30s -parallel=3
done
```

For C4D, use `-fuzztime=15s -parallel=2`. To regenerate the objects, run `make -B all` with Rust 1.100.1, the four Rust targets and Clang. Check stack usage and alignment in the assembly bridges after changing the Rust compiler.
