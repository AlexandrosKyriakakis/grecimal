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
| M5 Max · Scalar (30) | 1.407 | 3.274 | 7.900 | 2.33× | 5.61× |
| M5 Max · Varied (10) | 1.762 | 3.894 | 9.373 | 2.21× | 5.32× |
| C4D v4 · Scalar (30) | 2.453 | 5.299 | 9.376 | 2.16× | 3.82× |
| C4D v4 · Varied (10) | 2.490 | 4.778 | 11.944 | 1.92× | 4.80× |
| C4D v1 · Scalar (30) | 2.449 | 5.336 | 9.352 | 2.18× | 3.82× |
| C4D v1 · Varied (10) | 2.567 | 4.831 | 11.898 | 1.88× | 4.64× |

grecimal had the lowest median time in all 30 scalar cases on each of the three builds.

All measured grecimal operations used zero allocations except `String`, which used one.

### Checked API performance

The table shows median ns/op before and after optimization. We alternated [the first checked version](https://github.com/AlexandrosKyriakakis/grecimal/commit/e6ad192a7bc2eae9768c373933590f6226f26e7b) and this build on each machine, with four 80 ms samples per version. The [paired results](benchmarks-before-after.csv) cover 26 cases per build.

| Operation | M5 Max | C4D v4 | C4D v1 |
|:--|--:|--:|--:|
| Wide `Parse` | 5.28 → 4.74 | 18.12 → 5.86 | 12.26 → 5.97 |
| Wide `Mul` | 3.90 → 2.43 | 8.52 → 3.91 | 9.01 → 3.91 |
| Mixed `Add` | 2.08 → 1.22 | 2.42 → 1.54 | 2.43 → 1.56 |
| Mixed `Sub` | 2.12 → 1.23 | 2.52 → 1.94 | 2.52 → 1.96 |

Across those 26 cases, the geometric mean speedup was 1.19× on M5 Max, 1.31× on C4D v4 and 1.32× on C4D v1. Six cases took over 1% longer. On M5 Max, mixed `Div` took 7.1% longer, varied `Mod` 5.4%, varied `Div` 2.6% and same-scale `Mod` 1.2%. On C4D v4, wide `Mod` took 1.7% longer and same-scale chained addition 1.2%.

### Packed columns

Median ns per 4,096 values. Each bold row shows the geometric mean across five operations. grecimal uses packed coefficients and preallocated destinations. Both reference libraries use slices of decimals.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Sum | 241.4 | 1,998.0 | 17,859.0 | 8.28× | 73.98× |
| M5 Max · Add | 389.4 | 7,737.0 | 20,317.0 | 19.87× | 52.18× |
| M5 Max · Sub | 402.4 | 7,693.0 | 20,696.0 | 19.12× | 51.43× |
| M5 Max · Mul | 437.0 | 7,404.0 | 22,199.0 | 16.94× | 50.80× |
| M5 Max · Dot | 549.2 | 10,506.0 | 37,365.0 | 19.13× | 68.04× |
| **M5 Max · All (5)** | 390.5 | 6,212.0 | 22,849.7 | 15.91× | 58.52× |
| C4D v4 · Sum | 128.2 | 2,612.0 | 20,900.0 | 20.37× | 163.03× |
| C4D v4 · Add | 519.2 | 11,160.0 | 26,715.0 | 21.49× | 51.45× |
| C4D v4 · Sub | 519.0 | 10,953.0 | 27,937.0 | 21.10× | 53.83× |
| C4D v4 · Mul | 521.5 | 11,125.0 | 30,637.0 | 21.33× | 58.75× |
| C4D v4 · Dot | 306.2 | 16,794.0 | 48,302.0 | 54.85× | 157.75× |
| **C4D v4 · All (5)** | 353.5 | 9,018.3 | 29,693.3 | 25.51× | 84.01× |
| C4D v1 · Sum | 128.3 | 2,631.0 | 21,002.0 | 20.51× | 163.69× |
| C4D v1 · Add | 519.7 | 11,148.0 | 26,725.0 | 21.45× | 51.42× |
| C4D v1 · Sub | 520.2 | 10,948.0 | 27,805.0 | 21.05× | 53.45× |
| C4D v1 · Mul | 523.2 | 11,131.0 | 30,500.0 | 21.27× | 58.30× |
| C4D v1 · Dot | 302.7 | 16,803.0 | 48,141.0 | 55.51× | 159.04× |
| **C4D v1 · All (5)** | 353.2 | 9,030.6 | 29,649.9 | 25.57× | 83.96× |

The full results include `Sum`, chained addition and allocations for [M5 Max](benchmarks.csv), [C4D v4](benchmarks-c4d-zen5.csv) and [C4D v1](benchmarks-c4d.csv).

## Differential fuzzing

The suite compares values, stored precision and errors against zerodecimal v1.1.0. It also checks shared operations against [udecimal v1.13.0](https://github.com/quagmt/udecimal/tree/v1.13.0). Each target ran for 30 seconds on M5 Max and 15 seconds per C4D build. Counts are reported executions.

| Build | Decimal | DivMod | Exact | Parse | Column | Failures |
|:--|--:|--:|--:|--:|--:|--:|
| M5 Max | 2,138,888 | 3,472,068 | 2,514,966 | 3,925,010 | 2,119,807 | 0 |
| C4D v4 | 144,033 | 619,699 | 170,523 | 586,839 | 305,002 | 0 |
| C4D v1 | 129,054 | 551,874 | 148,209 | 532,891 | 256,776 | 0 |

The timed runs recorded 17,615,639 executions with zero failures.

## Build and reproduce

The root module has no third-party Go dependencies. Scalar arithmetic runs in Go with fixed-width integers. Some division paths use a floating-point estimate followed by integer correction. Decimal calculations use no `big.Int`. In Go 1.27.5, `database/sql/driver` has a transitive dependency on `math/big`.

Go links precompiled Rust kernels for selected parsing, formatting, summation and column operations. The five `.syso` files cover macOS and Linux on AMD64 and ARM64. On Linux AMD64, a program picks its AVX-512 kernels at startup on Ice Lake, Zen 4 and newer CPUs. `GODEBUG=cpu.avx512f=off` turns them off. Older CPUs use AVX2 for columns, sums and text, unless `GODEBUG=cpu.avx2=off` is set. A `GOAMD64=v4` build always uses AVX-512, so build it only for CPUs that support it.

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
