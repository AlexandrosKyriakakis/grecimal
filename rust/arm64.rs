use super::format::{split16, split32, BASE};
use super::Decimal;

type Digits = [u32; 10_000];

#[repr(C)]
pub struct Text {
    start: u8,
    end: u8,
    bytes: [u8; 46],
}

const ZERO: u64 = 0x3030_3030_3030_3030;

fn ascii8(n: u32, digits: &Digits) -> u64 {
    let a = digits[((n / 10_000) as usize).min(9_999)];
    let b = digits[(n % 10_000) as usize];
    a as u64 | (b as u64) << 32
}

fn ascii16(n: u64, digits: &Digits) -> (u64, u64) {
    let split = |shift: u32, base: u128| {
        n.carrying_mul(((1u128 << (64 + shift)) / base + 1) as u64, 0)
            .1
            >> shift
    };
    let (a, b, c) = (
        split(39, 1_000_000_000_000),
        split(26, 100_000_000),
        split(13, 10_000),
    );
    let q = |v: u64| unsafe { *digits.get_unchecked(v as usize) as u64 };
    (
        q(a) | q(b - a * 10_000) << 32,
        q(c - b * 10_000) | q(n - c * 10_000) << 32,
    )
}

fn padding(a: u64, b: u64) -> u8 {
    if a == ZERO {
        8 + ((b ^ ZERO).trailing_zeros() / 8) as u8
    } else {
        ((a ^ ZERO).trailing_zeros() / 8) as u8
    }
}

const MASKS: [u8; 56] = {
    let mut m = [0; 56];
    m.split_at_mut(24).0.copy_from_slice(&[255; 24]);
    m
};

fn insert(x: u64, y: u64, i: usize) -> [u8; 8] {
    let mut m = [0; 8];
    m.copy_from_slice(&MASKS[i..i + 8]);
    let m = u64::from_le_bytes(m);
    (x & !m | (x >> 8 | y << 56) & m).to_le_bytes()
}

#[no_mangle]
pub extern "C" fn gre_format(out: &mut core::mem::MaybeUninit<Text>, d: &Decimal, digits: &Digits) {
    let p = (d.prec() & 31) as usize;
    let point = 45 - p;
    let t = out.write(Text {
        bytes: [b'0'; 46],
        start: 13,
        end: 46,
    });
    let n = d.coef();
    let (b, c, e, first) = if n < BASE as u128 {
        let (c, e) = ascii16(d.lo, digits);
        (ZERO, c, e, 29 + padding(c, e))
    } else {
        let (high, body) = split32(n);
        let (mid, low) = split16(body);
        let (a, b) = ascii16(mid, digits);
        let (c, e) = ascii16(low, digits);
        t.bytes[13..21].copy_from_slice(&a.to_le_bytes());
        t.bytes[21] = b as u8;
        let first = if high != 0 {
            let w = ascii8(high as u32, digits);
            t.bytes[5..13].copy_from_slice(&w.to_le_bytes());
            5 + ((w ^ ZERO).trailing_zeros() / 8) as u8
        } else {
            13 + padding(a, b)
        };
        (b, c, e, first)
    };
    t.bytes[22..30].copy_from_slice(&insert(b, c, p));
    t.bytes[30..38].copy_from_slice(&insert(c, e, p + 8));
    t.bytes[38..46].copy_from_slice(&insert(e, 0, p + 16));
    let tail = if e != ZERO {
        ((e ^ ZERO).leading_zeros() / 8) as u8
    } else if c != ZERO {
        8 + ((c ^ ZERO).leading_zeros() / 8) as u8
    } else {
        16 + ((b ^ ZERO).leading_zeros() / 8) as u8
    };

    t.start = first.min(point as u8 - 1);
    t.end = if tail >= p as u8 {
        point as u8
    } else {
        46 - tail
    };
    t.bytes[point] = b'.';
    if d.neg() {
        t.start -= 1;
        t.bytes[(t.start as usize).min(45)] = b'-';
    }
}
