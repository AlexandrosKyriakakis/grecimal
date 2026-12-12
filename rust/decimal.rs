#![no_std]

#[cfg(target_arch = "aarch64")]
mod arm64;
pub mod column;
mod division;
mod format;
mod parse;
mod scale;
pub mod sum;
#[cfg(target_arch = "x86_64")]
mod x86;
use division::quotient;
use scale::scale;

const MAX_PREC: u8 = 19;

#[repr(C)]
#[derive(Clone, Copy)]
pub struct Decimal {
    lo: u64,
    hi: u64,
    flags: u32,
}

impl Decimal {
    fn new(n: u128, neg: bool, prec: u8) -> Self {
        Self {
            lo: n as u64,
            hi: (n >> 64) as u64,
            flags: if n == 0 {
                0
            } else {
                (neg as u32) << 31 | prec as u32
            },
        }
    }

    fn prec(self) -> u8 {
        self.flags as u8
    }

    fn neg(self) -> bool {
        self.flags >> 31 != 0
    }

    fn coef(self) -> u128 {
        (self.hi as u128) << 64 | self.lo as u128
    }

    fn aligned(self, p: u8) -> (u128, u128) {
        self.coef()
            .carrying_mul(scale(p - self.prec()) as u64 as u128, 0)
    }
}

#[no_mangle]
pub extern "C" fn gre_div(a: &Decimal, b: &Decimal) -> Decimal {
    if cfg!(target_arch = "x86_64") && (1..1 << 30).contains(&b.hi) && b.prec() <= a.prec() {
        let mut ans = Decimal {
            flags: (a.flags ^ b.flags) & (1 << 31) | MAX_PREC as u32,
            lo: 0,
            hi: 0,
        };
        let (lo, hi) = a.aligned(MAX_PREC + b.prec());
        if (hi as u64) >> 31 == 0 {
            let q = division::fast(hi, lo, b.coef()).0;
            ans.lo = q as u64;
            ans.hi = (q >> 64) as u64;
            if q == 0 {
                ans.flags = 0;
            }
            return ans;
        }
    }
    divide(a, b)
}

#[cfg_attr(target_arch = "x86_64", cold)]
fn divide(a: &Decimal, b: &Decimal) -> Decimal {
    let d = b.coef();
    let mut p = MAX_PREC;
    let (lo, hi) = loop {
        let k = p + b.prec() - a.prec();
        let factor = scale(k);
        if k <= MAX_PREC {
            let (low, carry) = a.lo.carrying_mul(factor as u64, 0);
            let (mid, top) = a.hi.carrying_mul(factor as u64, carry);
            if b.hi != 0 || top < b.lo || p == 0 {
                break ((mid as u128) << 64 | low as u128, top as u128);
            }
        } else {
            let product = a.coef().carrying_mul(factor, 0);
            if product.1 < d || p == 0 {
                break product;
            }
        }
        p -= 1;
    };
    Decimal::new(quotient::<false>(hi, lo, d).0, a.neg() ^ b.neg(), p)
}

#[no_mangle]
pub extern "C" fn gre_mod(a: &Decimal, b: &Decimal) -> Decimal {
    if cfg!(target_arch = "x86_64") && b.hi < 1 << 63 && a.prec() <= b.prec() {
        let mut ans = Decimal {
            lo: 0,
            hi: 0,
            flags: a.flags & (1 << 31) | b.prec() as u32,
        };
        let factor = scale(b.prec() - a.prec()) as u64;
        let x = division::join(a.hi as f64, a.lo as f64) * factor as f64;
        let y = division::join(b.hi as f64, b.lo as f64);
        let q = x / y;
        if q < (1u64 << 48) as f64 {
            let q = division::nearest(q) as u64;
            let r = a.coef() * factor as u128 - q as u128 * b.coef();
            let r = r + (((r as i128) >> 127) as u128 & b.coef());
            ans.lo = r as u64;
            ans.hi = (r >> 64) as u64;
            if r == 0 {
                ans.flags = 0;
            }
            return ans;
        }
    }
    remainder(a, b)
}

#[cfg_attr(target_arch = "x86_64", cold)]
fn remainder(a: &Decimal, b: &Decimal) -> Decimal {
    let p = a.prec().max(b.prec());
    let (d, carry) = b.aligned(p);
    if carry != 0 {
        return *a;
    }
    let (lo, hi) = a.aligned(p);
    Decimal::new(quotient::<true>(hi, lo, d).1, a.neg(), p)
}
