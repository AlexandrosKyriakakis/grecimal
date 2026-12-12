use super::format::{split16, split32};
use super::Decimal;
use core::arch::x86_64::*;

const BASE: u64 = 100_000_000;

#[inline(always)]
unsafe fn digits(n: u64) -> __m128i {
    let x = _mm_set_epi64x((n % BASE) as i64, (n / BASE) as i64);
    let q = _mm_srli_epi64::<45>(_mm_mul_epu32(x, _mm_set1_epi32(0xd1b7_1759u32 as i32)));
    let r = _mm_sub_epi16(x, _mm_mullo_epi16(q, _mm_set1_epi16(10_000)));
    let quads = _mm_shuffle_epi32::<0x88>(_mm_or_si128(q, _mm_slli_epi32::<16>(r)));
    let q = _mm_srli_epi16::<3>(_mm_mulhi_epu16(quads, _mm_set1_epi16(5243)));
    let r = _mm_sub_epi16(quads, _mm_mullo_epi16(q, _mm_set1_epi16(100)));
    let pairs = _mm_unpacklo_epi16(q, r);
    let q = _mm_mulhi_epu16(pairs, _mm_set1_epi16(6554));
    let bytes = _mm_add_epi16(
        _mm_slli_epi16::<8>(pairs),
        _mm_mullo_epi16(q, _mm_set1_epi16(1 - (10 << 8))),
    );
    _mm_add_epi8(bytes, _mm_set1_epi8(b'0' as i8))
}

#[cfg(not(target_feature = "avx512f"))]
mod sse {
    use super::*;

    unsafe fn nonzero(x: __m128i) -> u32 {
        _mm_movemask_epi8(_mm_cmpgt_epi8(x, _mm_set1_epi8(b'0' as i8))) as u32
    }

    unsafe fn shift(x: __m128i, y: __m128i, point: u32, offset: i8) -> __m128i {
        let i = _mm_setr_epi8(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15);
        let mask = _mm_cmpgt_epi8(
            _mm_set1_epi8(point as i8),
            _mm_add_epi8(i, _mm_set1_epi8(offset)),
        );
        let left = _mm_or_si128(_mm_srli_si128::<1>(x), _mm_slli_si128::<15>(y));
        _mm_or_si128(_mm_and_si128(mask, left), _mm_andnot_si128(mask, x))
    }

    #[inline(always)]
    pub unsafe fn short(dst: *mut u8, n: u64, point: u32) -> (u32, u32) {
        let a = digits(n);
        let nz = nonzero(a);
        _mm_storeu_si128(dst.cast(), shift(a, _mm_setzero_si128(), point, 0));
        ((nz | 1 << 16).trailing_zeros(), 32 - nz.leading_zeros())
    }

    #[inline(always)]
    pub unsafe fn long(dst: *mut u8, n: u128, point: u32) -> (u32, u32, u8) {
        let (a, b) = split16(n);
        let first = b'0' + (a / 1_000_000_000_000_000) as u8;
        let (a, b) = (digits(a), digits(b));
        let nz = nonzero(a) | (nonzero(b) << 16);
        _mm_storeu_si128(dst.cast(), shift(a, b, point, 0));
        _mm_storeu_si128(dst.add(16).cast(), shift(b, _mm_setzero_si128(), point, 16));
        (nz.trailing_zeros(), 32 - nz.leading_zeros(), first)
    }
}

#[cfg(not(target_feature = "avx512f"))]
pub use self::sse::{long, short};

#[cfg(target_feature = "avx512f")]
mod avx {
    use super::*;

    #[inline(always)]
    pub unsafe fn long(dst: *mut u8, n: u128, point: u32) -> (u32, u32, u8) {
        let (a, b) = split16(n);
        let x = _mm256_setr_epi64x(
            (a / BASE) as i64,
            (a % BASE) as i64,
            (b / BASE) as i64,
            (b % BASE) as i64,
        );
        let q = _mm256_srli_epi64::<45>(_mm256_mul_epu32(x, _mm256_set1_epi64x(0xd1b7_1759)));
        let r = _mm256_sub_epi16(x, _mm256_mullo_epi16(q, _mm256_set1_epi16(10_000)));
        let index = _mm256_setr_epi16(0, 16, 4, 20, 0, 0, 0, 0, 8, 24, 12, 28, 0, 0, 0, 0);
        let quads = _mm256_permutex2var_epi16(q, index, r);
        let q = _mm256_srli_epi16::<3>(_mm256_mulhi_epu16(quads, _mm256_set1_epi16(5243)));
        let r = _mm256_sub_epi16(quads, _mm256_mullo_epi16(q, _mm256_set1_epi16(100)));
        let pairs = _mm256_unpacklo_epi16(q, r);
        let q = _mm256_mulhi_epu16(pairs, _mm256_set1_epi16(6554));
        let bytes = _mm256_add_epi16(
            _mm256_slli_epi16::<8>(pairs),
            _mm256_mullo_epi16(q, _mm256_set1_epi16(1 - (10 << 8))),
        );
        let zero = _mm256_set1_epi8(b'0' as i8);
        let digits = _mm256_add_epi8(bytes, zero);
        let nz = _mm256_cmpneq_epi8_mask(digits, zero);
        let hi = _mm256_permute2x128_si256::<1>(digits, digits);
        let shifted = _mm256_mask_alignr_epi8::<1>(digits, (1 << point) - 1, hi, digits);
        _mm256_storeu_si256(dst.cast(), shifted);
        (
            nz.trailing_zeros(),
            32 - nz.leading_zeros(),
            _mm256_extract_epi8::<0>(digits) as u8,
        )
    }

    #[inline(always)]
    pub unsafe fn short(dst: *mut u8, n: u64, point: u32) -> (u32, u32) {
        let a = digits(n);
        let nz = _mm_cmpneq_epi8_mask(a, _mm_set1_epi8(b'0' as i8)) as u32;
        let shifted = _mm_mask_alignr_epi8::<1>(a, (1 << point) - 1, a, a);
        _mm_storeu_si128(dst.cast(), shifted);
        (nz.trailing_zeros(), 32 - nz.leading_zeros())
    }
}

#[cfg(target_feature = "avx512f")]
pub use self::avx::{long, short};

unsafe fn finish(dst: *mut u8, d: &Decimal, point: u32, pad: u32, last: u32) -> u64 {
    let first = pad.min(point) - 1;
    let end = if last <= point + 1 { point } else { last };
    *dst.add(point as usize) = b'.';
    *dst.add((first - 1) as usize) = b'-';
    let start = first - (d.flags >> 31);
    (start | ((end - start) << 8)) as u64
}

#[no_mangle]
pub unsafe extern "C" fn gre_format16(dst: *mut u8, d: &Decimal) -> u64 {
    let point = 15 - d.prec() as u32;
    let (pad, last) = short(dst, d.lo, point);
    finish(dst, d, point, pad, last)
}

#[no_mangle]
pub unsafe extern "C" fn gre_format32(dst: *mut u8, d: &Decimal) -> u64 {
    let point = 31 - d.prec().min(super::MAX_PREC) as u32;
    let (pad, last, _) = long(dst, d.coef(), point);
    finish(dst, d, point, pad, last)
}

#[no_mangle]
pub unsafe extern "C" fn gre_format48(dst: *mut u8, d: &Decimal) -> u64 {
    let (top, n) = split32(d.coef());
    let point = 47 - d.prec().min(super::MAX_PREC) as u32;
    let (pad, last, first) = long(dst.add(16), n, point - 16);
    let start = if top != 0 {
        short(dst, top as u64, 15).0
    } else {
        pad + 16
    };
    *dst.add(15) = first;
    finish(dst, d, point, start, last + 16)
}
