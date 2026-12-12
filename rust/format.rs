pub(super) const BASE: u64 = 10_000_000_000_000_000;

pub(super) fn split32(n: u128) -> (u128, u128) {
    const TOP: u128 = BASE as u128 * BASE as u128;
    if n < TOP {
        return (0, n);
    }
    let q = (n >> 64) * (u128::MAX / TOP) >> 64;
    let r = n - q * TOP;
    if r >= TOP {
        (q + 1, r - TOP)
    } else {
        (q, r)
    }
}

pub(super) fn split16(n: u128) -> (u64, u64) {
    let m = (1u128 << 108) / BASE as u128;
    let q = ((n >> 44) as u64).carrying_mul(m as u64, 0).1;
    let r = n as u64 - q * BASE;
    if r >= BASE {
        (q + 1, r - BASE)
    } else {
        (q, r)
    }
}
