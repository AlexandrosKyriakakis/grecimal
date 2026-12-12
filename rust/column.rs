use super::{scale, scale::shrink, Decimal, MAX_PREC};

#[no_mangle]
pub unsafe extern "C" fn gre_sum64(x: *const i64, n: usize, p: u8) -> Decimal {
    let (mut lo, mut hi) = (0u64, 0i64);
    for i in 0..n {
        let v = *x.add(i);
        lo += v as u32 as u64;
        hi += v >> 32;
    }
    let total = ((hi as i128) << 32) + lo as i128;
    Decimal::new(total.unsigned_abs(), total < 0, p)
}

fn product(x: i64, y: i64, shift: u8) -> i128 {
    let v = x as i128 * y as i128;
    if shift == 0 {
        return v;
    }
    let q = shrink(v.unsigned_abs(), shift) as i128;
    if v < 0 {
        -q
    } else {
        q
    }
}

#[no_mangle]
pub unsafe extern "C" fn gre_dot64(x: *const i64, y: *const i64, n: usize, p: u8) -> Decimal {
    if cfg!(target_feature = "avx512f") && p <= MAX_PREC && n <= u32::MAX as usize {
        let (mut lo, mut hi, mut wide) = (0u64, 0i64, 0i64);
        for i in 0..n {
            let (a, b) = (*x.add(i), *y.add(i));
            wide |= (a ^ (a >> 63)) | (b ^ (b >> 63));
            let v = a as i32 as i64 * b as i32 as i64;
            lo += v as u32 as u64;
            hi += v >> 32;
        }
        if wide <= i32::MAX as i64 {
            let total = ((hi as i128) << 32) + lo as i128;
            return Decimal::new(total.unsigned_abs(), total < 0, p);
        }
    }
    if cfg!(target_feature = "avx512f") && p <= MAX_PREC && n <= u32::MAX as usize / 3 {
        let (mut s0, mut s1, mut s2) = (0u64, 0u64, 0u64);
        let mask = u32::MAX as u64;
        for i in 0..n {
            let (a, b) = (*x.add(i) as u64, *y.add(i) as u64);
            let lo = (a & mask) * (b & mask);
            let ab = (a >> 32) * (b & mask);
            let ba = (b >> 32) * (a & mask);
            s0 += lo & mask;
            s1 += (lo >> 32) + (ab & mask) + (ba & mask);
            s2 += (ab >> 32) + (ba >> 32) + (a >> 32) * (b >> 32);
            s2 -= (a >> 63) * b + (b >> 63) * a;
        }
        let total = (s0 as i128) + ((s1 as i128) << 32) + ((s2 as i128) << 64);
        return Decimal::new(total.unsigned_abs(), total < 0, p);
    }
    let mut total = 0i128;
    for i in 0..n {
        total += product(*x.add(i), *y.add(i), p.saturating_sub(MAX_PREC));
    }
    Decimal::new(total.unsigned_abs(), total < 0, p.min(MAX_PREC))
}

#[repr(u8)]
pub enum Op {
    Add,
    Sub,
    Mul,
}

#[no_mangle]
pub unsafe extern "C" fn gre_zip64(
    dst: *mut i64,
    x: *const i64,
    y: *const i64,
    n: usize,
    shift: i8,
    op: Op,
) {
    match op {
        Op::Mul if shift != 0 => {
            for i in 0..n {
                *dst.add(i) = product(*x.add(i), *y.add(i), shift as u8) as i64;
            }
        }
        Op::Add | Op::Sub if shift != 0 => {
            let a = scale((-shift).max(0) as u8) as i64;
            let b = scale(shift.max(0) as u8) as i64;
            let b = if matches!(op, Op::Sub) { -b } else { b };
            for i in 0..n {
                *dst.add(i) = *x.add(i) * a + *y.add(i) * b;
            }
        }
        _ => {
            for i in 0..n {
                let (a, b) = (*x.add(i), *y.add(i));
                *dst.add(i) = match op {
                    Op::Add => a + b,
                    Op::Sub => a - b,
                    Op::Mul => a * b,
                };
            }
        }
    }
}
