use nsh_core::prelude::*;

#[cfg(target_os = "android")]
mod android;
#[cfg(target_os = "android")]
pub(crate) use android::*;

#[derive(PropEnum, Clone, Copy, Default, PartialEq, Eq)]
pub enum Binding {
    #[default]
    Off,
    On,
    Changed,
}

#[derive(JsObject, Default)]
pub struct BiometricSettings {
    pub binding: Binding,
    pub available: bool,
    pub suggest: bool,
}

#[derive(PropEnum, Clone, Copy, PartialEq, Eq)]
pub enum BiometricResult {
    Done,
    Canceled,
    UsePassword,
    Retry,
    Changed,
}

pub const LOCKED: &str = "保险库已锁定";
