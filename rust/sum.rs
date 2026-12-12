use super::{scale, Decimal};

#[no_mangle]
pub unsafe extern "C" fn gre_sum(ptr: *const Decimal, len: usize) -> Decimal {
    let mut p = if len > 0 { (*ptr).prec() } else { 0 };
    let mut prefix = 0i128;
    let mut i = 0;
    #[cfg(target_feature = "avx512f")]
    if len <= i32::MAX as usize {
        use core::arch::x86_64::*;
        let zero = _mm512_setzero_si512();
        let mask = _mm512_set1_epi64(u32::MAX as i64);
        let mut low = zero;
        let mut high = zero;
        while i + 8 <= len {
            let v = ptr.add(i).cast::<i32>();
            let a = _mm512_maskz_loadu_epi32(0xf7df, v);
            let b = _mm512_maskz_loadu_epi32(0xdf7d, v.add(16));
            let c = _mm512_maskz_loadu_epi32(0x7df7, v.add(32));
            let field = |k| {
                let first = _mm512_setr_epi64(k, k + 3, k + 6, k + 9, k + 12, k + 15, 0, 0);
                let next = if k == 0 { 5 } else { k + 7 };
                let last = _mm512_setr_epi64(0, 1, 2, 3, 4, next, k + 10, k + 13);
                _mm512_permutex2var_epi64(_mm512_permutex2var_epi64(a, first, b), last, c)
            };
            let (lo, hi, flags) = (field(0), field(1), field(2));
            let prec = _mm512_and_si512(flags, _mm512_set1_epi64(255));
            if _mm512_test_epi64_mask(hi, hi)
                | _mm512_cmpneq_epi64_mask(prec, _mm512_set1_epi64(p as i64))
                != 0
            {
                break;
            }
            let neg = _mm512_test_epi64_mask(flags, _mm512_set1_epi64(1 << 31));
            let signed = |n| _mm512_mask_sub_epi64(n, neg, zero, n);
            low = _mm512_add_epi64(low, signed(_mm512_and_si512(lo, mask)));
            high = _mm512_add_epi64(high, signed(_mm512_srli_epi64::<32>(lo)));
            i += 8;
        }
        prefix =
            _mm512_reduce_add_epi64(low) as i128 + ((_mm512_reduce_add_epi64(high) as i128) << 32);
    }
    #[cfg(not(target_feature = "avx512f"))]
    while i + 8 <= len {
        let mut mismatch = 0u64;
        let mut chunk = 0i128;
        for j in i..i + 8 {
            let x = *ptr.add(j);
            mismatch |= x.hi | (x.prec() ^ p) as u64;
            let sign = -(x.neg() as i64);
            let value = if x.neg() { x.lo.wrapping_neg() } else { x.lo };
            chunk += ((sign as i128) << 64) | value as i128;
        }
        if mismatch != 0 {
            break;
        }
        prefix += chunk;
        i += 8;
    }
    if i == 0 && len >= 32 && len <= i32::MAX as usize {
        let mut bins = [0i64; 32];
        let mut mismatch = 0u64;
        let mut seen = 0u32;
        for j in 0..len {
            let x = *ptr.add(j);
            mismatch |= x.hi | x.lo >> 32;
            let v = x.lo as i64;
            bins[(x.prec() & 31) as usize] += if x.neg() { -v } else { v };
            seen |= 1u32 << x.prec();
        }
        if mismatch == 0 {
            p = (31 - seen.leading_zeros()) as u8;
            for &n in bins.iter().take(p as usize + 1) {
                prefix = prefix * 10 + n as i128;
            }
            return Decimal::new(prefix.unsigned_abs(), prefix < 0, p);
        }
    }
    let mut total = prefix as u128;
    let mut top = (prefix >> 127) as i64;
    for i in i..len {
        let x = *ptr.add(i);
        let (lo, hi) = if x.hi == 0 && x.prec() <= p {
            (x.lo as u128 * scale(p - x.prec()) as u64 as u128, 0)
        } else if x.prec() <= p {
            x.aligned(p)
        } else {
            let factor = scale(x.prec() - p) as u64;
            let (n, carry) = total.carrying_mul(factor as u128, 0);
            total = n;
            top = top * factor as i64 + carry as i64;
            p = x.prec();
            (x.coef(), 0)
        };
        if x.neg() {
            let (n, borrow) = total.overflowing_sub(lo);
            total = n;
            top -= hi as i64 + borrow as i64;
        } else {
            let (n, carry) = total.overflowing_add(lo);
            total = n;
            top += hi as i64 + carry as i64;
        }
    }
    Decimal::new(
        if top < 0 { total.wrapping_neg() } else { total },
        top < 0,
        p,
    )
}
