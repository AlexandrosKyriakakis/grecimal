const POWERS: [u128; 32] = {
    let mut powers = [1; 32];
    let mut i = 1;
    while i <= 19 {
        powers[i] = powers[i - 1] * 10;
        i += 1;
    }
    powers
};

#[cfg(target_feature = "avx512f")]
pub fn scale(p: u8) -> u128 {
    POWERS[p as usize & 31]
}

const RECIP: [(u128, u32); 32] = {
    let mut table = [(0, 0); 32];
    let mut i = 1;
    while i <= 19 {
        let d = POWERS[i];
        let shift = 127 - d.leading_zeros();
        let top = 1u128 << (64 + shift);
        let m = (top / d << 64) | ((top % d) << 64) / d;
        table[i] = (m + 1, shift - 1);
        i += 1;
    }
    table
};

pub fn shrink(n: u128, p: u8) -> u128 {
    let (inv, shift) = RECIP[p as usize & 31];
    (n >> 1).carrying_mul(inv, 0).1 >> (shift & 63)
}
