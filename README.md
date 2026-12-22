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

`New(1250, -2)` represents 12.50. Arithmetic returns errors for overflow and division by zero. `Mul`, `Div` and `Avg` keep at most 19 fractional digits and drop the rest without an error, as in zerodecimal. Use `MulExact`, `DivExact` and `AvgExact` to reject that loss or `MulRound`, `DivRound` and `AvgRound` to choose a scale and rounding mode. Compare values with `Equal` or `Cmp`. `==` also compares the stored scale, so 0.5 + 0.5 differs from 1.

The `Must` and `Require` helpers panic with the error of the function they wrap. No other function panics. Only functions that return new text or bytes allocate: `String`, `StringFixed`, `Value` and the `Marshal` methods. `Append`, `AppendText`, `AppendFixed` and `AppendBinary` write to a caller-provided slice instead.

Two extensions remain available. `Decimal.Append` writes to a caller-provided byte slice. `Column` uses packed `int64` coefficients at a shared scale. Its methods return `ErrOverflow` when a result does not fit, `ErrLengthMismatch` when the columns differ in length or the destination is too short, and `ErrPrecOutOfRange` for a precision above 19. `Mul` adds the precisions up to 19 and drops further digits, so two columns with 8 decimals can hold products up to 922.3372036854775807. A destination can match an input exactly or be disjoint. Its values are undefined after an error.

## Benchmarks

Apple M5 Max ran macOS ARM64. Both Linux AMD64 builds ran on one Google Cloud `c4d-standard-2` with an AMD EPYC 9B45 (Zen 5). All used Go 1.27.5 with cgo disabled and no experimental features. Each case used five 100 ms samples. Higher ratios favor grecimal.

### Individual decimals

Geometric means of median ns/op. The scalar suite measures ten operations on 256 pairs for each of three input sets with matching scales, mixed scales and wide magnitudes. Varied uses 4,096 seeded pairs with different signs and scales.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Scalar (30) | 1.411 | 3.277 | 7.899 | 2.32× | 5.60× |
| M5 Max · Varied (10) | 1.825 | 3.942 | 9.363 | 2.16× | 5.13× |
| C4D v4 · Scalar (30) | 2.473 | 5.304 | 9.385 | 2.14× | 3.79× |
| C4D v4 · Varied (10) | 2.757 | 4.780 | 12.174 | 1.73× | 4.42× |
| C4D v1 · Scalar (30) | 2.534 | 5.344 | 9.405 | 2.11× | 3.71× |
| C4D v1 · Varied (10) | 2.733 | 4.813 | 12.131 | 1.76× | 4.44× |

grecimal had the lowest median time in all 30 scalar cases on each of the three builds.

All measured grecimal operations used zero allocations except `String`, which used one.

### Checked API performance

The table shows median ns/op before and after optimization. We alternated [the first checked version](https://github.com/AlexandrosKyriakakis/grecimal/commit/e6ad192a7bc2eae9768c373933590f6226f26e7b) and this build on each machine, with four 80 ms samples per version. The [paired results](benchmarks-before-after.csv) cover 26 cases per build.

| Operation | M5 Max | C4D v4 | C4D v1 |
|:--|--:|--:|--:|
| Wide `Parse` | 4.93 → 4.35 | 18.20 → 7.42 | 12.32 → 10.08 |
| Wide `Mul` | 3.49 → 2.34 | 8.56 → 3.93 | 9.04 → 3.93 |
| Mixed `Add` | 2.11 → 1.17 | 2.44 → 1.55 | 2.44 → 1.55 |
| Mixed `Sub` | 1.96 → 1.16 | 2.54 → 1.81 | 2.54 → 1.80 |

Across those 26 cases, the geometric mean speedup was 1.17× on M5 Max and 1.25× on both C4D builds. Three cases took over 1% longer. On M5 Max, wide `Mod` took 5.3% longer and varied `Div` took 5.5% longer. Same-scale chained addition took 7.6% longer on C4D v4.

### Packed columns

Median ns per 4,096 values. Each bold row shows the geometric mean across five operations. grecimal uses packed coefficients and preallocated destinations. Both reference libraries use slices of decimals. These results predate the overflow checks of `Column`.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Sum | 368.8 | 2,037.0 | 17,575.0 | 5.52× | 47.65× |
| M5 Max · Add | 388.1 | 7,912.0 | 20,729.0 | 20.39× | 53.41× |
| M5 Max · Sub | 385.5 | 7,898.0 | 20,649.0 | 20.49× | 53.56× |
| M5 Max · Mul | 415.9 | 7,644.0 | 22,353.0 | 18.38× | 53.75× |
| M5 Max · Dot | 735.9 | 10,553.0 | 37,467.0 | 14.34× | 50.91× |
| **M5 Max · All (5)** | 442.1 | 6,343.1 | 22,901.9 | 14.35× | 51.80× |
| C4D v4 · Sum | 129.0 | 2,645.0 | 20,964.0 | 20.50× | 162.51× |
| C4D v4 · Add | 522.5 | 11,215.0 | 26,833.0 | 21.46× | 51.36× |
| C4D v4 · Sub | 518.7 | 11,054.0 | 28,016.0 | 21.31× | 54.01× |
| C4D v4 · Mul | 519.6 | 11,159.0 | 30,640.0 | 21.48× | 58.97× |
| C4D v4 · Dot | 299.9 | 16,881.0 | 48,399.0 | 56.29× | 161.38× |
| **C4D v4 · All (5)** | 352.6 | 9,081.4 | 29,767.0 | 25.76× | 84.43× |
| C4D v1 · Sum | 1,005.0 | 2,639.0 | 20,903.0 | 2.63× | 20.80× |
| C4D v1 · Add | 639.3 | 11,207.0 | 26,944.0 | 17.53× | 42.15× |
| C4D v1 · Sub | 639.2 | 10,996.0 | 28,132.0 | 17.20× | 44.01× |
| C4D v1 · Mul | 878.5 | 11,155.0 | 30,822.0 | 12.70× | 35.08× |
| C4D v1 · Dot | 1,385.0 | 16,627.0 | 48,156.0 | 12.01× | 34.77× |
| **C4D v1 · All (5)** | 870.4 | 9,038.4 | 29,804.1 | 10.38× | 34.24× |

The full results include `Sum`, chained addition and allocations for [M5 Max](benchmarks.csv), [C4D v4](benchmarks-c4d-zen5.csv) and [C4D v1](benchmarks-c4d.csv).

## Differential fuzzing

The suite compares values, stored precision and errors against zerodecimal v1.1.0. It also checks shared operations against [udecimal v1.13.0](https://github.com/quagmt/udecimal/tree/v1.13.0). Each target ran for 30 seconds on M5 Max and 15 seconds per C4D build. Counts are reported executions.

| Build | Decimal | DivMod | Exact | Parse | Column | Failures |
|:--|--:|--:|--:|--:|--:|--:|
| M5 Max | 2,514,395 | 3,007,057 | 2,589,462 | 3,108,512 | 128,415 | 0 |
| C4D v4 | 530,827 | 636,674 | 557,539 | 623,179 | 20,754 | 0 |
| C4D v1 | 480,419 | 590,911 | 517,126 | 516,629 | 79,506 | 0 |

The timed runs recorded 15,901,405 executions with zero failures. The `FuzzColumn` counters paused during the timed runs. Separate count-based passes completed another 900,000 column executions with zero failures.

## Build and reproduce

The root module has no third-party Go dependencies. Scalar arithmetic runs in Go with fixed-width integers. Some division paths use a floating-point estimate followed by integer correction. Decimal calculations use no `big.Int`. In Go 1.27.5, `database/sql/driver` has a transitive dependency on `math/big`.

Go links precompiled Rust kernels for selected parsing, formatting, summation and column operations. The five `.syso` files cover macOS and Linux on AMD64 and ARM64. On Linux AMD64, a program picks its AVX-512 kernels at startup on Ice Lake, Zen 4 and newer CPUs. `GODEBUG=cpu.avx512f=off` turns them off. A `GOAMD64=v4` build always uses them, so build it only for CPUs that support it.

The [benchmarks](benchmarks/) and [fuzz tests](fuzz/) have separate modules.

```sh
export CGO_ENABLED=0 GOEXPERIMENT='' GOWORK=off
go test . && go -C fuzz test .
go -C benchmarks test -trimpath -run='^$' -bench=. -benchmem -count=5 -benchtime=100ms
for target in FuzzDecimal FuzzDivMod FuzzExact FuzzParse FuzzColumn; do
  go -C fuzz test -run='^$' -fuzz="^$target$" -fuzztime=30s -fuzzminimizetime=100x -parallel=3
done
```

Without the `-fuzzminimizetime` limit, Go shrinks each new `FuzzColumn` input for up to a minute, and the counters stop. For C4D, use `-fuzztime=15s -parallel=2`. To regenerate the objects, run `make -B all` with Rust 1.100.1, the four Rust targets and Clang. Check stack usage and alignment in the assembly bridges after changing the Rust compiler.
