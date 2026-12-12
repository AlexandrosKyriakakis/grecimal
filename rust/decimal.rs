#![no_std]

#[cfg(target_arch = "aarch64")]
mod arm64;
pub mod column;
mod format;
#[cfg(any(
    target_feature = "avx512f",
    all(target_arch = "aarch64", target_feature = "dotprod")
))]
mod parse;
mod scale;
pub mod sum;
#[cfg(target_arch = "x86_64")]
mod x86;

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
}
