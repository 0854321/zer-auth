mod biometric;
mod native;
mod otp;
#[cfg(any(target_os = "macos", target_os = "android"))]
mod password_clipboard;
mod providers;
mod qr;
mod vault;

use nsh_core::prelude::*;

#[native_module("zerauth/native")]
fn native(registry: &mut Registry) {
    registry.module::<native::Auth>().class::<native::Session>();
}
