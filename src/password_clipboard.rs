use crate::{biometric, native::VaultCell};

const WRITE_ERROR: &str = "无法写入剪贴板";

pub(crate) async fn write(
    vault: VaultCell,
    id: String,
    history_index: Option<u32>,
) -> Result<String, String> {
    let mut random = [0; 16];
    getrandom::fill(&mut random).map_err(|_| WRITE_ERROR)?;
    let marker = format!("{:032x}", u128::from_be_bytes(random));
    platform::write(vault, id, history_index, marker.clone()).await?;
    Ok(marker)
}

pub(crate) use platform::clear;

fn with_password<T>(
    vault: &VaultCell,
    id: &str,
    history_index: Option<u32>,
    copy: impl FnOnce(&str) -> Result<T, String>,
) -> Result<T, String> {
    let vault = vault.lock().unwrap_or_else(|e| e.into_inner());
    let credential = vault
        .as_ref()
        .ok_or(biometric::LOCKED)?
        .credential(id)
        .ok_or("密码条目已不存在")?;
    copy(
        credential
            .password_at(history_index)
            .ok_or("历史密码已不存在")?,
    )
}

#[cfg(target_os = "macos")]
mod platform {
    use nsh_core::prelude::run_on_main_thread;
    use objc2::runtime::ProtocolObject;
    use objc2_app_kit::{
        NSPasteboard, NSPasteboardContentsOptions, NSPasteboardItem, NSPasteboardTypeString,
    };
    use objc2_foundation::{NSArray, NSString};

    use super::{VaultCell, WRITE_ERROR, with_password};

    const CLIP_MARKER: &str = "dev.zer.auth.clipboard";

    pub(super) async fn write(
        vault: VaultCell,
        id: String,
        history_index: Option<u32>,
        marker: String,
    ) -> Result<(), String> {
        run_on_main_thread(move || {
            with_password(&vault, &id, history_index, |password| {
                write_item(&NSPasteboard::generalPasteboard(), password, &marker)
            })
        })
        .await
        .map_err(|_| WRITE_ERROR)?
    }

    pub(crate) async fn clear(marker: String) {
        let _ = run_on_main_thread(move || clear_item(&NSPasteboard::generalPasteboard(), &marker))
            .await;
    }

    fn write_item(board: &NSPasteboard, password: &str, marker: &str) -> Result<(), String> {
        let item = NSPasteboardItem::new();
        if !item.setString_forType(
            &NSString::from_str(""),
            &NSString::from_str("org.nspasteboard.ConcealedType"),
        ) || !item.setString_forType(
            &NSString::from_str(marker),
            &NSString::from_str(CLIP_MARKER),
        ) || !item.setString_forType(&NSString::from_str(password), unsafe {
            NSPasteboardTypeString
        }) {
            return Err(WRITE_ERROR.into());
        }
        let items = NSArray::from_slice(&[ProtocolObject::from_ref(&*item)]);
        board.prepareForNewContentsWithOptions(NSPasteboardContentsOptions::CurrentHostOnly);
        if !board.writeObjects(&items) {
            return Err(WRITE_ERROR.into());
        }
        Ok(())
    }

    fn clear_item(board: &NSPasteboard, marker: &str) {
        let kind = NSString::from_str(CLIP_MARKER);
        if board
            .availableTypeFromArray(&NSArray::from_slice(&[&*kind]))
            .is_some()
            && board
                .stringForType(&kind)
                .is_some_and(|found| *found == *NSString::from_str(marker))
        {
            board.clearContents();
        }
    }

    #[cfg(test)]
    mod tests {
        use super::*;

        #[test]
        fn marks_password_and_only_clears_the_matching_copy() {
            let board = NSPasteboard::pasteboardWithUniqueName();
            let kind = unsafe { NSPasteboardTypeString };
            let password = "  a password 🔐  ";
            write_item(&board, password, "first").unwrap();
            assert_eq!(board.stringForType(kind).unwrap().to_string(), password);
            assert!(
                board
                    .stringForType(&NSString::from_str("org.nspasteboard.ConcealedType"))
                    .is_some()
            );

            write_item(&board, password, "second").unwrap();
            clear_item(&board, "first");
            assert_eq!(board.stringForType(kind).unwrap().to_string(), password);
            clear_item(&board, "second");
            assert!(board.stringForType(kind).is_none());
        }
    }
}

#[cfg(target_os = "android")]
mod platform {
    use nsh::jni::objects::JValue;

    use super::{VaultCell, WRITE_ERROR, with_password};
    use crate::biometric::on_activity;

    pub(super) async fn write(
        vault: VaultCell,
        id: String,
        history_index: Option<u32>,
        marker: String,
    ) -> Result<(), String> {
        on_activity(move |env, class, activity| {
            let result = with_password(&vault, &id, history_index, |password| {
                let write = || -> nsh::jni::errors::Result<bool> {
                    let value = env.new_string(password)?;
                    let marker = env.new_string(marker)?;
                    env.call_static_method(
                        class,
                        "copyPassword",
                        "(Landroid/app/Activity;Ljava/lang/String;Ljava/lang/String;)Z",
                        &[
                            JValue::Object(activity),
                            JValue::Object(&value),
                            JValue::Object(&marker),
                        ],
                    )?
                    .z()
                };
                match write() {
                    Ok(true) => Ok(()),
                    _ => Err(WRITE_ERROR.into()),
                }
            });
            Ok(result)
        })
        .await
        .map_err(|_| WRITE_ERROR)?
    }

    pub(crate) async fn clear(marker: String) {
        let _ = on_activity(move |env, class, activity| {
            let marker = env.new_string(marker)?;
            env.call_static_method(
                class,
                "clearPasswordCopy",
                "(Landroid/app/Activity;Ljava/lang/String;)V",
                &[JValue::Object(activity), JValue::Object(&marker)],
            )?;
            Ok(())
        })
        .await;
    }
}
