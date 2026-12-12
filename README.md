# grecimal

Fixed-point decimal arithmetic for Go with Rust kernels. A `Decimal` stores a 128-bit magnitude, a sign and up to 19 fractional digits. A `Column` holds signed 64-bit coefficients at one scale.

```go
price := grecimal.NewFromString("12.50")
total := price.Mul(grecimal.NewFromInt(3))
fmt.Println(total.String())
```

## Benchmarks

The M5 Max results cover this revision. The C4D numbers are **historical** measurements of an earlier build on Google Cloud `c4d-standard-2` (AMD EPYC 9B45, Zen 5). The v4 build uses AVX-512. The v1 build targets baseline AMD64.

Times are geometric means of median nanoseconds per operation across five runs. Scalar covers 10 operations at matching scales, mixed scales and wide magnitudes. Varied runs the same operations on 4,096 shuffled signed pairs. Speedups divide the other library’s time by grecimal’s.

| Workload | grecimal | zerodecimal | udecimal | vs zero | vs u |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Scalar (30) | 1.306 | 3.279 | 7.889 | 2.51× | 6.04× |
| M5 Max · Varied (10) | 1.628 | 3.902 | 9.607 | 2.40× | 5.90× |
| C4D v4 · Scalar (30) | 2.430 | 5.331 | 9.337 | 2.19× | 3.84× |
| C4D v4 · Varied (10) | 2.752 | 4.789 | 11.942 | 1.74× | 4.34× |
| C4D v1 · Scalar (30) | 2.544 | 5.346 | 9.370 | 2.10× | 3.68× |

### Column SIMD

Median nanoseconds per 4,096 values. The last row for each CPU is the geometric mean. Columns use packed coefficients and preallocated destinations. The other libraries operate on slices of decimals.

| Workload | grecimal | zerodecimal | udecimal | vs zero | vs u |
|:--|--:|--:|--:|--:|--:|
| M5 Max · Sum | 381.3 | 2,013.0 | 18,203.0 | 5.28× | 47.74× |
| M5 Max · Add | 376.6 | 8,790.0 | 20,762.0 | 23.34× | 55.13× |
| M5 Max · Sub | 366.1 | 8,154.0 | 21,197.0 | 22.27× | 57.90× |
| M5 Max · Mul | 769.1 | 7,753.0 | 22,377.0 | 10.08× | 29.10× |
| M5 Max · Dot | 736.4 | 10,947.0 | 38,543.0 | 14.87× | 52.34× |
| **M5 Max · All (5)** | 495.186 | 6,570.428 | 23,328.498 | 13.27× | 47.11× |
| C4D v4 · Sum | 129.0 | 2,630.0 | 20,945.0 | 20.39× | 162.36× |
| C4D v4 · Add | 523.7 | 11,189.0 | 26,786.0 | 21.37× | 51.15× |
| C4D v4 · Sub | 523.4 | 11,008.0 | 27,951.0 | 21.03× | 53.40× |
| C4D v4 · Mul | 527.6 | 11,148.0 | 30,583.0 | 21.13× | 57.97× |
| C4D v4 · Dot | 304.2 | 16,847.0 | 48,281.0 | 55.38× | 158.71× |
| **C4D v4 · All (5)** | 355.463 | 9,053.885 | 29,711.760 | 25.47× | 83.59× |
| C4D v1 · Sum | 760.0 | 2,674.0 | 20,992.0 | 3.52× | 27.62× |
| C4D v1 · Add | 637.7 | 11,219.0 | 26,852.0 | 17.59× | 42.11× |
| C4D v1 · Sub | 640.1 | 11,005.0 | 27,943.0 | 17.19× | 43.65× |
| C4D v1 · Mul | 1,229.0 | 11,178.0 | 30,625.0 | 9.10× | 24.92× |
| C4D v1 · Dot | 1,387.0 | 16,867.0 | 48,330.0 | 12.16× | 34.84× |
| **C4D v1 · All (5)** | 880.362 | 9,095.394 | 29,752.213 | 10.33× | 33.80× |

[M5 Max](benchmarks.csv) · [C4D v4](benchmarks-c4d-zen5.csv) · [C4D v1](benchmarks-c4d.csv)

### Differential fuzzing

The three targets compare results with [zerodecimal v1.1.0](https://github.com/AlexandrosKyriakakis/zerodecimal) and [udecimal v1.13.0](https://github.com/quagmt/udecimal).

| Build | FuzzDecimal | FuzzDivMod | FuzzColumn | Failures |
|:--|--:|--:|--:|--:|
| M5 Max | 3,943,407 | 4,342,655 | 2,909,124 | 0 |
| C4D v4 | 1,148,304 | 1,416,036 | 253,395 | 0 |
| C4D v1 | 1,089,975 | 1,304,412 | 150,814 | 0 |

## Reproduce

The five Rust objects are included for macOS and Linux on ARM64 and AMD64. Go 1.27.4 ran the benchmarks with CGO disabled. To rebuild the objects, use `make -B all` with Rust 1.100.1, the four Rust targets and Clang.

```sh
CGO_ENABLED=0 go test -run='^$' -bench=. -benchmem -count=5 -benchtime=100ms
make fuzz
```

On Linux AMD64, set `GOAMD64=v1` for the portable build or `GOAMD64=v4` on a compatible AVX-512 CPU.
