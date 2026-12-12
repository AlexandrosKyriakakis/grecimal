use super::Decimal;

#[cfg(target_feature = "avx512f")]
#[no_mangle]
pub unsafe extern "C" fn gre_parse(ptr: *const u8) -> Decimal {
    use core::arch::x86_64::*;
    let bytes = _mm256_loadu_si256(ptr.cast());
    let k = _mm256_cmpeq_epi8_mask(bytes, _mm256_set1_epi8(30));
    let prec = (k.leading_zeros() & 31) as u8;
    let bad = _mm256_cmpgt_epu8_mask(bytes, _mm256_set1_epi8(9));
    if bad != k || k & k.wrapping_sub(1) != 0 || prec > super::MAX_PREC {
        return Decimal::new(1, false, 255);
    }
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
    Decimal::new(hi as u128 * scale + lo as u128, false, prec)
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
unsafe fn compact(digits: uint8x16_t, positions: uint8x16_t, dot: u8) -> uint8x16_t {
    let shifted = vextq_u8::<15>(vdupq_n_u8(0), digits);
    vbslq_u8(vcgeq_u8(vdupq_n_u8(dot), positions), shifted, digits)
}

#[cfg(all(target_arch = "aarch64", target_feature = "dotprod"))]
#[no_mangle]
pub unsafe extern "C" fn gre_parse(ptr: *const u8) -> Decimal {
    let positions = vld1q_u8([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16].as_ptr());
    let a = vld1q_u8(ptr);
    let b = vld1q_u8(ptr.add(16));
    let ma = vceqq_u8(a, vdupq_n_u8(30));
    let mb = vceqq_u8(b, vdupq_n_u8(30));
    let db = vmaxvq_u8(vandq_u8(mb, positions));
    let da = vmaxvq_u8(vandq_u8(ma, positions));
    let max = vmaxvq_u8(vmaxq_u8(vbicq_u8(a, ma), vbicq_u8(b, mb)));
    let count = vaddvq_u8(vaddq_u8(ma, mb));
    if max > 9 || count.wrapping_neg() > 1 {
        return Decimal::new(1, false, 255);
    }
    let prec = if db != 0 { 16 - db } else { (32 - da) & 31 };
    let a = compact(a, positions, da);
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
    Decimal::new(hi as u128 * scale + lo as u128, false, prec)
}
