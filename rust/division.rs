const MASK: u128 = u64::MAX as u128;

#[inline(always)]
fn digit(x: u128, d: u64) -> (u64, u64) {
    let inv = (1.0 - 4.0 * f64::EPSILON) / d as f64;
    let f = join((x >> 64) as u64 as f64, x as u64 as f64);
    let q = (f * inv) as u64;
    let r = x - q as u128 * d as u128;
    let f = join((r >> 64) as u64 as f64, r as u64 as f64);
    let dq = nearest(f * inv) as u64;
    let r = r - dq as u128 * d as u128;
    let sign = (r as i128 >> 127) as u64;
    (q + dq + sign, r as u64 + (d & sign))
}

#[inline(always)]
fn narrow(hi: u128, lo: u128, d: u64) -> (u128, u128) {
    let hi = if hi >= d as u128 {
        (hi as u64).checked_rem(d).unwrap_or_default() as u128
    } else {
        hi
    };
    let top = hi << 64 | lo >> 64;
    let (upper, rem) = if hi == 0 {
        let q = (top as u64).checked_div(d).unwrap_or_default();
        (q, top as u64 - q * d)
    } else {
        digit(top, d)
    };
    let (lower, rem) = digit((rem as u128) << 64 | lo & MASK, d);
    ((upper as u128) << 64 | lower as u128, rem as u128)
}

#[inline(always)]
pub fn quotient<const REM: bool>(hi: u128, lo: u128, d: u128) -> (u128, u128) {
    if d <= MASK {
        return narrow(hi, lo, d as u64);
    }
    if (hi >> 31) | (d >> 94) == 0 {
        return fast(hi, lo, d);
    }
    const B: u128 = 1 << 43;
    let inv = B as f64 / join((d >> 64) as u64 as f64, d as u64 as f64);
    let step = |r: u128, x: u128| {
        let next = r << 43 | x & (B - 1);
        if REM && r < d >> 43 {
            return (0, next);
        }
        let y = join((r >> 64) as u64 as f64, r as u64 as f64);
        let q = nearest(y * inv) as u64;
        let (prod, carry) = d.carrying_mul(q as u128, 0);
        let (rem, borrow) = next.overflowing_sub(prod);
        let sign = (r >> 85) as u64 - carry as u64 - borrow as u64;
        ((q + sign) as u128, rem + (sign as i64 as u128 & d))
    };
    let (a, r) = step(hi >> 1, hi << 42 | lo >> 86);
    let (b, r) = step(r, lo >> 43);
    let (c, r) = step(r, lo);
    (a << 86 | b << 43 | c, r)
}

#[inline(always)]
pub fn fast(hi: u128, lo: u128, d: u128) -> (u128, u128) {
    const TWO32: f64 = (1u64 << 32) as f64;
    let inv = 1.0 / join((d >> 64) as u64 as f64, d as u64 as f64);
    let x = join(hi as u64 as f64, (lo >> 64) as u64 as f64);
    let part = unsafe { (x * TWO32 * inv).to_int_unchecked::<u64>() } as u128;
    let r = lo - (part * (d << 32));
    let q = part << 32;
    let f = join((r >> 64) as i64 as f64, r as u64 as f64);
    let dq = nearest(f * inv);
    let top = ((d + (1 << 63)) >> 64) as u64;
    let product = (dq as i128 * d as i64 as i128) as u128 + (((dq as u64 * top) as u128) << 64);
    let r = r - product;
    let sign = (r as i128 >> 127) as i64;
    (q + (dq + sign) as u128, r + (sign as u128 & d))
}

pub fn nearest(x: f64) -> i64 {
    #[cfg(target_arch = "aarch64")]
    unsafe {
        core::arch::aarch64::vcvtnd_s64_f64(x)
    }
    #[cfg(target_arch = "x86_64")]
    unsafe {
        use core::arch::x86_64::*;
        _mm_cvtsd_si64(_mm_set_sd(x))
    }
}

pub fn join(hi: f64, lo: f64) -> f64 {
    const BASE: f64 = 18446744073709551616.0;
    #[cfg(target_arch = "aarch64")]
    unsafe {
        use core::arch::aarch64::*;
        vget_lane_f64::<0>(vfma_f64(vdup_n_f64(lo), vdup_n_f64(hi), vdup_n_f64(BASE)))
    }
    #[cfg(all(target_arch = "x86_64", target_feature = "fma"))]
    unsafe {
        use core::arch::x86_64::*;
        _mm_cvtsd_f64(_mm_fmadd_sd(
            _mm_set_sd(hi),
            _mm_set_sd(BASE),
            _mm_set_sd(lo),
        ))
    }
    #[cfg(all(target_arch = "x86_64", not(target_feature = "fma")))]
    {
        hi * BASE + lo
    }
}
