# grecimal

Fixed-point decimal arithmetic for Go with Rust kernels. A `Decimal` stores a 128-bit magnitude, a sign and up to 19 fractional digits. A `Column` holds signed 64-bit coefficients at one scale.

```go
price := grecimal.NewFromString("12.50")
total := price.Mul(grecimal.NewFromInt(3))
fmt.Println(total.String())
```

## Benchmarks

Apple M5 Max on macOS ARM64 and Google Cloud `c4d-standard-2` on Linux (AMD EPYC 9B45, Zen 5). The v4 build uses AVX-512. The v1 build targets baseline AMD64.

Times are geometric means of five-run medians in ns/op. Scalar covers 10 operations at matching scales, mixed scales and wide magnitudes. Varied applies the same operations to 4,096 seeded pairs with different signs and scales. Higher speedups favor grecimal.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Scalar (30) | 1.306 | 3.279 | 7.889 | 2.51× | 6.04× |
| M5 Max · Varied (10) | 1.628 | 3.902 | 9.607 | 2.40× | 5.90× |
| C4D v4 · Scalar (30) | 2.553 | 5.277 | 9.299 | 2.07× | 3.64× |
| C4D v4 · Varied (10) | 2.705 | 4.801 | 11.971 | 1.77× | 4.43× |
| C4D v1 · Scalar (30) | 2.733 | 5.315 | 9.356 | 1.95× | 3.42× |
| C4D v1 · Varied (10) | 2.778 | 4.809 | 11.998 | 1.73× | 4.32× |

grecimal beat zerodecimal in 30 of 30 scalar cases on M5 Max, 29 on C4D v4 and 28 on C4D v1. zerodecimal was faster on same-scale `Mod` on both C4D builds and mixed-scale `Mod` on v1.

### Column SIMD

Median nanoseconds per 4,096 values. The last row for each CPU is the geometric mean. Columns use packed coefficients and preallocated destinations. The other libraries operate on slices of decimals.

| Workload | grecimal | zerodecimal | udecimal | vs zerodecimal | vs udecimal |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Sum | 381.3 | 2,013.0 | 18,203.0 | 5.28× | 47.74× |
| M5 Max · Add | 376.6 | 8,790.0 | 20,762.0 | 23.34× | 55.13× |
| M5 Max · Sub | 366.1 | 8,154.0 | 21,197.0 | 22.27× | 57.90× |
| M5 Max · Mul | 769.1 | 7,753.0 | 22,377.0 | 10.08× | 29.10× |
| M5 Max · Dot | 736.4 | 10,947.0 | 38,543.0 | 14.87× | 52.34× |
| **M5 Max · All (5)** | 495.186 | 6,570.428 | 23,328.498 | 13.27× | 47.11× |
| C4D v4 · Sum | 128.6 | 2,601.0 | 20,846.0 | 20.23× | 162.10× |
| C4D v4 · Add | 523.0 | 11,248.0 | 26,956.0 | 21.51× | 51.54× |
| C4D v4 · Sub | 521.2 | 11,018.0 | 28,146.0 | 21.14× | 54.00× |
| C4D v4 · Mul | 531.7 | 11,225.0 | 30,796.0 | 21.11× | 57.92× |
| C4D v4 · Dot | 297.7 | 16,547.0 | 48,014.0 | 55.58× | 161.28× |
| **C4D v4 · All (5)** | 353.866 | 9,024.950 | 29,770.862 | 25.50× | 84.13× |
| C4D v1 · Sum | 1,002.0 | 2,635.0 | 20,888.0 | 2.63× | 20.85× |
| C4D v1 · Add | 633.5 | 11,162.0 | 26,848.0 | 17.62× | 42.38× |
| C4D v1 · Sub | 634.3 | 10,941.0 | 28,060.0 | 17.25× | 44.24× |
| C4D v1 · Mul | 1,225.0 | 11,127.0 | 30,696.0 | 9.08× | 25.06× |
| C4D v1 · Dot | 1,380.0 | 16,620.0 | 48,022.0 | 12.04× | 34.80× |
| **C4D v1 · All (5)** | 925.944 | 9,014.004 | 29,722.388 | 9.73× | 32.10× |

[M5 Max](benchmarks.csv) · [C4D v4](benchmarks-c4d-zen5.csv) · [C4D v1](benchmarks-c4d.csv)

### Zen 5 selection

Six interleaved runs per variant, reported as geometric means of median ns/op.

| Workload | Selected | Alternatives |
|:--|:--|:--|
| Parse · 11 cases | Inlined unsigned-first 4.64 | Separate signed fallback 4.98, branchless offset 4.99 |
| String and Append · 22 cases | SIMD 14.64 | Hybrid 15.35, previous formatter 16.56 |

The hybrid was faster for short same-scale and mixed-scale `String` calls. ARM64 keeps its own formatter.

### Differential fuzzing

Each target had a 15-second budget per build and compared results with [zerodecimal v1.1.0](https://github.com/AlexandrosKyriakakis/zerodecimal) and [udecimal v1.13.0](https://github.com/quagmt/udecimal).

| Build | FuzzDecimal | FuzzDivMod | FuzzColumn | Failures |
|:--|--:|--:|--:|--:|
| M5 Max | 3,943,407 | 4,342,655 | 2,909,124 | 0 |
| C4D v4 | 569,643 | 693,252 | 160,633 | 0 |
| C4D v1 | 535,191 | 634,228 | 33,960 | 0 |

The v1 column run reported all 33,960 executions in the first three seconds and passed with no further executions recorded.

## Reproduce

The library requires Go 1.27.5 and has no external Go dependencies. The [benchmarks](benchmarks/) and [fuzz tests](fuzz/) have separate modules that use the local checkout. The published timings were measured with Go 1.27.4 and cgo disabled.

The repository includes five Rust objects for macOS and Linux on ARM64 and AMD64. Rebuild them with `make -B all` using Rust 1.100.1, the four Rust targets and Clang. When changing the Rust toolchain, recheck stack usage and alignment in the frame-free assembly bridges.

```sh
CGO_ENABLED=0 go -C benchmarks test -run='^$' -bench=. -benchmem -count=5 -benchtime=100ms
for target in FuzzDecimal FuzzDivMod FuzzColumn; do
  go -C fuzz test -run='^$' -fuzz="$target" -fuzztime=15s
done
```

On Linux AMD64, set `GOAMD64=v1` for the portable build or `GOAMD64=v4` on a compatible AVX-512 CPU.
