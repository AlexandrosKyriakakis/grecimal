use super::{scale, Decimal};

fn digits(word: u64) -> u64 {
    let d = word & 0x0f0f_0f0f_0f0f_0f0f;
    let pairs = d * 10 + (d >> 8);
    let even = pairs & 0xff_0000_00ff;
    let odd = (pairs >> 16) & 0xff_0000_00ff;
    (even.wrapping_mul(1_000_000 << 32 | 100) + odd.wrapping_mul(10_000 << 32 | 1)) >> 32
}

unsafe fn chunk(ptr: *const u8, end: &mut usize, skip: usize, point: &mut usize) -> (u64, u64) {
    const ZEROS: u64 = 0x3030_3030_3030_3030;
    let first = ptr.add(*end).cast::<u64>().read_unaligned();
    let mut word = ((first ^ ZEROS) << (skip * 8)) ^ ZEROS;
    *end += 8 - skip;
    let dot = (!word & 0x1010_1010_1010_1010) >> 4;
    if dot != 0 {
        *point = *end + (dot.trailing_zeros() / 8) as usize - 7;
        let mask = dot.wrapping_neg() << 8;
        word = (word & mask) | (word << 8 & !mask);
    }
    (
        digits(word),
        if dot == 0 { 100_000_000 } else { 10_000_000 },
    )
}

#[no_mangle]
pub unsafe extern "C" fn gre_parse(ptr: *const u8, len: usize) -> Decimal {
    let first = if len == 0 { 0 } else { *ptr };
    #[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
    if (17..=32).contains(&len) && *ptr.add(len - 1) != b'0' {
        return wide(ptr, len, first == b'-');
    }
    #[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
    if (8..=16).contains(&len) {
        return narrow(ptr, len, first == b'-');
    }
    let i = matches!(first, b'+' | b'-') as usize;
    #[cfg(target_feature = "avx512f")]
    {
        let n = len - i;
        if (17..=32).contains(&n) && *ptr.add(len - 1) != b'0' {
            return wide(ptr.add(i), n, first == b'-');
        }
        if (8..=16).contains(&n) {
            return narrow(ptr.add(i), n, first == b'-');
        }
    }
    scalar(ptr, len, first, i)
}

#[cfg_attr(target_feature = "avx512f", cold)]
#[cfg_attr(not(target_feature = "avx512f"), inline(always))]
unsafe fn scalar(ptr: *const u8, len: usize, first: u8, mut i: usize) -> Decimal {
    let mut end = len;
    while end > i && *ptr.add(end - 1) == b'0' {
        end -= 1;
    }
    let mut point = len;
    let mut n = 0u64;
    if end - i < 8 {
        while i < end {
            let c = *ptr.add(i);
            i += 1;
            if c == b'.' {
                point = i;
            } else {
                n = n * 10 + (c - b'0') as u64;
            }
        }
    } else {
        let skip = (end - i).wrapping_neg() & 7;
        n = chunk(ptr, &mut i, skip, &mut point).0;
        if i < end {
            let (tail, factor) = chunk(ptr, &mut i, 0, &mut point);
            n = n * factor + tail;
        }
    }
    let mut n = n as u128;
    while i < end {
        let (tail, factor) = chunk(ptr, &mut i, 0, &mut point);
        n = n * factor as u128 + tail as u128;
    }
    if point > end {
        n *= scale((point - end) as u8);
        point = end;
    }
    Decimal::new(n, first == b'-', (end - point) as u8)
}

#[cfg(target_feature = "avx512f")]
const SHUF: [u8; 32] = [
    128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 128, 0, 1, 2, 3, 4,
    5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
];

#[cfg(target_feature = "avx512f")]
unsafe fn narrow(ptr: *const u8, len: usize, neg: bool) -> Decimal {
    use core::arch::x86_64::*;
    let shuffle = |n| _mm_loadu_si128(SHUF.as_ptr().add(n).cast());
    let a = _mm_shuffle_epi8(_mm_loadl_epi64(ptr.cast()), shuffle(len));
    let b = _mm_loadl_epi64(ptr.add(len - 8).cast());
    let bytes = _mm_unpacklo_epi64(a, b);
    let dot = _mm_cmpeq_epi8_mask(bytes, _mm_set1_epi8(b'.' as i8));
    let nz = _mm_cmpneq_epi8_mask(bytes, _mm_set1_epi8(b'0' as i8));
    let frac = dot.leading_zeros();
    let trim = if dot == 0 { 0 } else { nz.leading_zeros() };
    let mask = (0xffffu32 >> frac) as u16;
    let ordered = _mm_mask_blend_epi8(mask, bytes, _mm_bslli_si128::<1>(bytes));
    let raw = _mm_shuffle_epi8(ordered, shuffle(16 - trim as usize));
    let digits = _mm_and_si128(raw, _mm_set1_epi8(15));
    let two = _mm_maddubs_epi16(digits, _mm_set1_epi16(256 + 10));
    let four = _mm_madd_epi16(two, _mm_set1_epi32(65_536 + 100));
    let eight = _mm_madd_epi16(
        _mm_packus_epi32(four, four),
        _mm_set1_epi32(65_536 + 10_000),
    );
    let v = _mm_cvtsi128_si64(eight) as u64;
    let n = (v as u32 as u64) * 100_000_000 + (v >> 32);
    Decimal::new(n as u128, neg, ((frac - trim) & 15) as u8)
}

#[cfg(target_feature = "avx512f")]
unsafe fn wide(ptr: *const u8, len: usize, neg: bool) -> Decimal {
    use core::arch::x86_64::*;
    let load = |p: *const u8| _mm_loadu_si128(p.cast());
    let a = _mm_shuffle_epi8(load(ptr), load(SHUF.as_ptr().add(len - 16)));
    let b = load(ptr.add(len - 16));
    let bytes = _mm256_set_m128i(b, a);
    let k = _mm256_cmpeq_epi8_mask(bytes, _mm256_set1_epi8(b'.' as i8));
    let prec = (k.leading_zeros() & 31) as u8;
    let sel = if k as u16 != 0 {
        0xffff
    } else if k >= 1 << 16 {
        0xffff_0000
    } else {
        0
    };
    let m = (k ^ k.wrapping_sub(1)) & sel;
    let ordered = _mm256_mask_blend_epi8(m, bytes, _mm256_bslli_epi128::<1>(bytes));
    let digits = _mm256_and_si256(ordered, _mm256_set1_epi8(15));
    let two = _mm256_maddubs_epi16(digits, _mm256_set1_epi16(256 + 10));
    let four = _mm256_madd_epi16(two, _mm256_set1_epi32(65_536 + 100));
    let eight = _mm256_madd_epi16(
        _mm256_packus_epi32(four, four),
        _mm256_set1_epi32(65_536 + 10_000),
    );
    let combine = |v: u64| (v as u32 as u64) * 100_000_000 + (v >> 32);
    let hi = combine(_mm256_extract_epi64::<0>(eight) as u64);
    let lo = combine(_mm256_extract_epi64::<2>(eight) as u64);
    let scale = if k < 1 << 16 {
        10_000_000_000_000_000
    } else {
        1_000_000_000_000_000
    };
    Decimal::new(hi as u128 * scale + lo as u128, neg, prec)
}

#[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
use core::arch::aarch64::*;

#[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
unsafe fn groups(digits: uint8x16_t) -> uint32x4_t {
    let scale = vreinterpretq_s8_s32(vdupq_n_s32(3));
    let weight = vreinterpretq_u8_u32(vdupq_n_u32(0x010a_647d));
    let four = vdotq_u32(vdupq_n_u32(0), vshlq_u8(digits, scale), weight);
    vmulq_u32(four, vreinterpretq_u32_u64(vdupq_n_u64(1 << 32 | 10_000)))
}

#[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
unsafe fn compact(bytes: uint8x16_t, positions: uint8x16_t, dot: u8) -> uint8x16_t {
    let digits = vqsubq_u8(bytes, vdupq_n_u8(b'0'));
    let shifted = vextq_u8::<15>(vdupq_n_u8(0), digits);
    vbslq_u8(vcgeq_u8(vdupq_n_u8(dot), positions), shifted, digits)
}

#[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
unsafe fn wide(ptr: *const u8, len: usize, neg: bool) -> Decimal {
    let positions = vld1q_u8([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16].as_ptr());
    let a = vld1q_u8(ptr);
    let b = vld1q_u8(ptr.add(len - 16));
    let offset = vsubq_u8(positions, vdupq_n_u8((33 - len) as u8));
    let dot = |v| vmaxvq_u8(vandq_u8(vceqq_u8(v, vdupq_n_u8(b'.')), positions));
    let db = dot(b);
    let da = if db == 0 { dot(a) } else { 0 };
    let prec = if db != 0 {
        16 - db
    } else if da != 0 {
        len as u8 - da
    } else {
        0
    };
    let idx = vaddq_u8(offset, vcgtq_u8(vdupq_n_u8(da), offset));
    let a = vqtbl1q_u8(vqsubq_u8(a, vdupq_n_u8(b'0')), idx);
    let b = compact(b, positions, db);
    let nums = vpaddq_u32(groups(a), groups(b));
    let lhs = vget_low_u32(vuzp1q_u32(nums, nums));
    let rhs = vget_low_u32(vuzp2q_u32(nums, nums));
    let x = vmlal_n_u32(vmovl_u32(rhs), lhs, 100_000_000);
    let hi = vgetq_lane_u64::<0>(x);
    let lo = vgetq_lane_u64::<1>(x);
    let scale = if db == 0 {
        10_000_000_000_000_000
    } else {
        1_000_000_000_000_000
    };
    Decimal::new(hi as u128 * scale + lo as u128, neg, prec)
}

#[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
unsafe fn narrow(ptr: *const u8, len: usize, neg: bool) -> Decimal {
    let positions = vld1q_u8([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16].as_ptr());
    let a = vshl_u64(
        vreinterpret_u64_u8(vld1_u8(ptr)),
        vdup_n_s64(((16 - len) * 8) as i64),
    );
    let bytes = vcombine_u8(vreinterpret_u8_u64(a), vld1_u8(ptr.add(len - 8)));
    let dot = vmaxvq_u8(vandq_u8(positions, vceqq_u8(bytes, vdupq_n_u8(b'.'))));
    let last = vmaxvq_u8(vbicq_u8(positions, vceqq_u8(bytes, vdupq_n_u8(b'0'))));
    let count = vbslq_u8(
        vceqq_u8(vdupq_n_u8(dot), vdupq_n_u8(0)),
        vdupq_n_u8(16),
        vdupq_n_u8(last),
    );
    let prec = (vgetq_lane_u8::<0>(count) - dot) & 15;
    let bytes = compact(bytes, positions, dot);
    let idx = vaddq_u8(positions, vsubq_u8(count, vdupq_n_u8(17)));
    let digits = vqtbl1q_u8(bytes, idx);
    let nums = groups(digits);
    let pair = vpadd_u32(vget_low_u32(nums), vget_high_u32(nums));
    let n = vget_lane_u32::<0>(pair) as u64 * 100_000_000 + vget_lane_u32::<1>(pair) as u64;
    Decimal::new(n as u128, neg, prec)
}
