# grecimal

Fixed-point arithmetic for Go. A `Decimal` stores a 128-bit magnitude, a sign and up to 19 fractional digits. A `Column` stores signed 64-bit coefficients at one scale.

```go
price := grecimal.NewFromString("12.50")
total := price.Mul(grecimal.NewFromInt(3))
fmt.Println(total.String())
```

All scalar arithmetic runs in Go, including wide division and remainder. Go also handles short formatting and most parsing. Precompiled Rust kernels accelerate selected parsing, formatting, summation and packed column operations. The root module has no Go dependencies outside the standard library.

## Benchmarks

Apple M5 Max on macOS ARM64 and Google Cloud `c4d-standard-2` on Linux AMD64 with an AMD EPYC 9B45 (Zen 5). Both C4D builds ran on the same VM. All builds used Go 1.27.5 with cgo disabled and no experimental features.

### Individual decimals

Times are geometric means of median ns/op. The M5 Max ran ten samples across two sessions. Each C4D build ran five samples. The scalar suite covers ten operations on 256 pairs at matching scales, mixed scales and wide magnitudes. Varied uses 4,096 seeded pairs with different signs and scales. Higher speedups favor grecimal.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Scalar (30) | 1.541 | 3.814 | 9.154 | 2.48× | 5.94× |
| M5 Max · Varied (10) | 2.185 | 5.108 | 12.481 | 2.34× | 5.71× |
| C4D v4 · Scalar (30) | 2.520 | 5.289 | 9.333 | 2.10× | 3.70× |
| C4D v4 · Varied (10) | 2.691 | 4.783 | 11.967 | 1.78× | 4.45× |
| C4D v1 · Scalar (30) | 2.657 | 5.344 | 9.371 | 2.01× | 3.53× |
| C4D v1 · Varied (10) | 2.753 | 4.826 | 12.212 | 1.75× | 4.44× |

grecimal was faster than zerodecimal in 30 of 30 scalar cases on M5 Max, 29 on C4D v4 and 26 on C4D v1. zerodecimal won same-scale `Mod` on v4 and both same-scale and mixed-scale `Div` and `Mod` on v1.

### Packed columns

Median nanoseconds per 4,096 values. Each bold row gives the geometric mean across five operations. grecimal uses packed coefficients and preallocated destinations. The other libraries use slices of decimals. For `Add`, `Sub` and `Mul`, use a separate destination or overwrite an input in place. Partial overlap can change the result.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Sum | 373.6 | 2,028.0 | 18,323.5 | 5.43× | 49.05× |
| M5 Max · Add | 427.7 | 8,172.5 | 20,521.5 | 19.11× | 47.98× |
| M5 Max · Sub | 409.1 | 8,130.5 | 20,486.0 | 19.87× | 50.08× |
| M5 Max · Mul | 426.2 | 7,592.0 | 22,447.5 | 17.81× | 52.67× |
| M5 Max · Dot | 735.5 | 10,838.0 | 37,881.0 | 14.74× | 51.51× |
| **M5 Max · All (5)** | 459.5 | 6,441.2 | 23,080.9 | 14.02× | 50.23× |
| C4D v4 · Sum | 128.5 | 2,668.0 | 20,914.0 | 20.76× | 162.75× |
| C4D v4 · Add | 518.5 | 11,177.0 | 26,713.0 | 21.56× | 51.52× |
| C4D v4 · Sub | 520.4 | 10,974.0 | 27,911.0 | 21.09× | 53.63× |
| C4D v4 · Mul | 512.9 | 11,157.0 | 30,529.0 | 21.75× | 59.52× |
| C4D v4 · Dot | 305.3 | 16,814.0 | 48,185.0 | 55.07× | 157.83× |
| **C4D v4 · All (5)** | 352.3 | 9,070.2 | 29,656.0 | 25.74× | 84.17× |
| C4D v1 · Sum | 1,004.0 | 2,618.0 | 20,913.0 | 2.61× | 20.83× |
| C4D v1 · Add | 634.4 | 11,172.0 | 26,748.0 | 17.61× | 42.16× |
| C4D v1 · Sub | 633.9 | 10,899.0 | 27,917.0 | 17.19× | 44.04× |
| C4D v1 · Mul | 875.0 | 11,127.0 | 30,538.0 | 12.72× | 34.90× |
| C4D v1 · Dot | 1,392.0 | 16,636.0 | 48,202.0 | 11.95× | 34.63× |
| **C4D v1 · All (5)** | 867.7 | 8,998.8 | 29,668.6 | 10.37× | 34.19× |

The CSVs include timings, allocation counts, `Sum` and chained addition for [M5 Max](benchmarks.csv), [C4D v4](benchmarks-c4d-zen5.csv) and [C4D v1](benchmarks-c4d.csv).

### Go and Rust

A separate comparison covered 84 cases per build. The table shows median ns/op for the [previous build](https://github.com/AlexandrosKyriakakis/grecimal/commit/d7e6109c0155cc8a870fc9b9e06445f6553fa612), a pure Go candidate and the selected implementation. The M5 Max rows use six interleaved runs of all three. C4D rows use six interleaved runs for the first two builds and four separate runs for the selected build. Column rows cover 4,096 values.

| Workload | Previous | Pure Go | Selected |
|:--|--:|--:|--:|
| M5 Max · 128-bit division | 10.12 | 6.52 | 6.57 |
| M5 Max · Wide parse | 2.94 | 4.43 | 3.12 |
| M5 Max · Column multiply | 776.25 | 421.65 | 423.35 |
| M5 Max · Column dot product | 761.20 | 1,281.50 | 747.40 |
| C4D v4 · Wide division | 9.01 | 7.41 | 7.95 |
| C4D v4 · Short append | 12.55 | 7.35 | 7.29 |
| C4D v4 · Wide parse | 6.30 | 7.54 | 6.75 |
| C4D v4 · Column dot product | 305.15 | 2,760.00 | 298.50 |
| C4D v1 · Wide parse | 11.45 | 7.82 | 8.85 |
| C4D v1 · Column multiply | 1,227.00 | 878.80 | 873.30 |

In a separate four-run comparison, switching mixed-scale wide `Mod` from the interim Rust implementation to Go reduced the median from 7.29 to 6.36 ns on v4. The v1 Go path improved from 7.21 to 6.36 ns. Wide parsing on M5 Max and v4 remained faster than pure Go but slower than the previous build.

Go handles column addition, subtraction and multiplication below 32 values and multiplication that needs rescaling. Larger unscaled column products use Rust on Linux AMD64 v4 and Go elsewhere. Rust handles column sums and dot products on all supported builds. Wide parsing uses SIMD on macOS ARM64 and Linux AMD64 v4 for eligible inputs. AMD64 uses Rust for wide formatting. ARM64 uses Go for `String` and Rust for wide `Append`.

### Differential fuzzing

Each target ran with a 15-second budget per build against [zerodecimal v1.1.0](https://github.com/AlexandrosKyriakakis/zerodecimal) and [udecimal v1.13.0](https://github.com/quagmt/udecimal). Counts are reported fuzz executions.

| Build | FuzzDecimal | FuzzDivMod | FuzzColumn | Failures |
|:--|--:|--:|--:|--:|
| M5 Max | 2,824,507 | 3,705,015 | 88,724 | 0 |
| C4D v4 | 578,897 | 726,432 | 147,130 | 0 |
| C4D v1 | 595,103 | 751,395 | 66,909 | 0 |

`FuzzColumn` passed on all builds. Its execution count stopped increasing after 6 seconds on M5 Max, 12 seconds on v4 and 3 seconds on v1. Three additional targets checked parsing, mixed-scale remainder and wide quotients with six seconds per target on each build. All passed.

## Reproduce

The [benchmarks](benchmarks/) and [fuzz tests](fuzz/) use separate Go modules pointing to the local checkout. The commands below run the standard suites.

```sh
export CGO_ENABLED=0 GOEXPERIMENT='' GOWORK=off
go -C benchmarks test -trimpath -run='^$' -bench=. -benchmem -count=5 -benchtime=100ms
for target in FuzzDecimal FuzzDivMod FuzzColumn; do
  go -C fuzz test -run='^$' -fuzz="$target" -fuzztime=15s
done
```

Run the benchmark command twice to collect ten samples on M5 Max.

The five `.syso` files cover Linux and macOS on AMD64 and ARM64. Go links them automatically. On Linux AMD64, the default `GOAMD64=v1` works on baseline CPUs. Build with `GOAMD64=v4` only for machines that support that level. Selection happens at build time.

To regenerate the objects, run `make -B all` with Rust 1.100.1, the four Rust targets and Clang. Check stack usage and alignment in the assembly bridges after changing the Rust compiler.
