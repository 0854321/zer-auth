use std::{
    ffi::c_void,
    sync::{
        Arc, Mutex, OnceLock, Weak,
        atomic::{AtomicI64, Ordering},
    },
};

use nsh::jni::{
    self, JNIEnv, NativeMethod,
    objects::{GlobalRef, JByteArray, JClass, JObject, JValue},
    sys::{jint, jlong},
};
use nsh_core::prelude::run_on_main_thread;
use tokio::sync::oneshot;
use zeroize::Zeroizing;

use super::{Binding, BiometricResult, BiometricSettings, LOCKED};
use crate::{native::VaultCell, vault::Vault};

const BRIDGE: &str = "dev.zer.auth.BiometricBridge";
const UNAVAILABLE: &str = "暂时无法使用生物识别，请使用主密码";
const SETUP_ERROR: &str = "无法设置生物识别解锁";

struct Privacy {
    generation: u64,
    current: Weak<Mutex<Option<Vault>>>,
}

static PRIVACY: Mutex<Privacy> = Mutex::new(Privacy {
    generation: 0,
    current: Weak::new(),
});
static CLASS: OnceLock<GlobalRef> = OnceLock::new();
static NEXT_PROMPT: AtomicI64 = AtomicI64::new(1);
static PENDING: Mutex<Option<(jlong, oneshot::Sender<Prompt>)>> = Mutex::new(None);

pub(super) enum Prompt {
    Enroll(GlobalRef),
    Unlock(Zeroizing<[u8; 64]>),
    End(BiometricResult),
    Failed,
}

pub(crate) async fn on_activity<R: Send + 'static>(
    call: impl FnOnce(&mut JNIEnv<'_>, &JClass<'_>, &JObject<'_>) -> jni::errors::Result<R>
    + Send
    + 'static,
) -> Result<R, String> {
    run_on_main_thread(move || {
        nsh::with_env(|env| {
            let activity = nsh::presenting_activity(env)?
                .ok_or(jni::errors::Error::NullPtr("presenting activity"))?;
            let class = bridge_class(env, activity.as_obj())?;
            env.call_static_method(
                class,
                "attach",
                "(Landroid/app/Activity;)V",
                &[JValue::Object(activity.as_obj())],
            )?;
            call(env, class, activity.as_obj())
        })
    })
    .await
    .map_err(|_| UNAVAILABLE.to_owned())?
    .map_err(|_| UNAVAILABLE.to_owned())
}

fn bridge_class(
    env: &mut JNIEnv<'_>,
    activity: &JObject<'_>,
) -> jni::errors::Result<&'static JClass<'static>> {
    if let Some(class) = CLASS.get() {
        return Ok(class.as_obj().into());
    }
    let loader = env
        .call_method(activity, "getClassLoader", "()Ljava/lang/ClassLoader;", &[])?
        .l()?;
    let name = env.new_string(BRIDGE)?;
    let class = JClass::from(
        env.call_method(
            loader,
            "loadClass",
            "(Ljava/lang/String;)Ljava/lang/Class;",
            &[JValue::Object(&name)],
        )?
        .l()?,
    );
    env.register_native_methods(
        &class,
        &[
            NativeMethod {
                name: "onVaultLock".into(),
                sig: "()V".into(),
                fn_ptr: lock_from_system as *mut c_void,
            },
            NativeMethod {
                name: "onPromptResult".into(),
                sig: "(JILjava/lang/Object;)V".into(),
                fn_ptr: prompt_result as *mut c_void,
            },
        ],
    )?;
    let class = env.new_global_ref(&class)?;
    Ok(CLASS.get_or_init(|| class).as_obj().into())
}

pub(crate) async fn settings() -> Result<BiometricSettings, String> {
    on_activity(|env, class, activity| {
        let state = env
            .call_static_method(
                class,
                "settings",
                "(Landroid/app/Activity;)I",
                &[JValue::Object(activity)],
            )?
            .i()?;
        Ok(BiometricSettings {
            binding: match state & 3 {
                1 => Binding::On,
                2 => Binding::Changed,
                _ => Binding::Off,
            },
            available: state & 4 != 0,
            suggest: state & 8 != 0,
        })
    })
    .await
}

pub(crate) async fn attach() -> Result<(), String> {
    on_activity(|_, _, _| Ok(())).await
}

pub(crate) async fn dismiss_suggestion() -> Result<(), String> {
    on_activity(|env, class, activity| {
        env.call_static_method(
            class,
            "dismissSuggestion",
            "(Landroid/app/Activity;)V",
            &[JValue::Object(activity)],
        )?;
        Ok(())
    })
    .await
}

pub(crate) async fn disable() -> Result<(), String> {
    let disabled = on_activity(|env, class, activity| {
        env.call_static_method(
            class,
            "disable",
            "(Landroid/app/Activity;)Z",
            &[JValue::Object(activity)],
        )?
        .z()
    })
    .await?;
    if disabled {
        Ok(())
    } else {
        Err("无法关闭生物识别解锁".into())
    }
}

pub(crate) async fn invalidate() {
    let _ = on_activity(|env, class, activity| {
        env.call_static_method(
            class,
            "invalidate",
            "(Landroid/app/Activity;)V",
            &[JValue::Object(activity)],
        )?;
        Ok(())
    })
    .await;
}

pub(crate) fn generation() -> u64 {
    PRIVACY.lock().unwrap_or_else(|e| e.into_inner()).generation
}

pub(crate) fn register(vault: &VaultCell, generation: u64) -> Result<(), String> {
    let mut privacy = PRIVACY.lock().unwrap_or_else(|e| e.into_inner());
    if privacy.generation != generation {
        return Err(LOCKED.into());
    }
    privacy.current = Arc::downgrade(vault);
    Ok(())
}

extern "system" fn lock_from_system(_: JNIEnv<'_>, _: JClass<'_>) {
    let mut privacy = PRIVACY.lock().unwrap_or_else(|e| e.into_inner());
    privacy.generation = privacy.generation.wrapping_add(1);
    if let Some(vault) = std::mem::take(&mut privacy.current).upgrade() {
        vault.lock().unwrap_or_else(|e| e.into_inner()).take();
    }
}

pub(crate) async fn authenticate() -> Result<Zeroizing<[u8; 64]>, BiometricResult> {
    match start_prompt(false)
        .await
        .map_err(|_| BiometricResult::Retry)?
    {
        Prompt::Unlock(material) => Ok(material),
        Prompt::End(result) => Err(result),
        _ => Err(BiometricResult::Retry),
    }
}

pub(crate) async fn enroll(vault: VaultCell) -> Result<BiometricResult, String> {
    let lease = match start_prompt(true).await? {
        Prompt::Enroll(lease) => lease,
        Prompt::End(result) => return Ok(result),
        _ => return Err(SETUP_ERROR.into()),
    };
    let success = on_activity(move |env, class, activity| {
        let vault = vault.lock().unwrap_or_else(|e| e.into_inner());
        let Some(vault) = vault.as_ref() else {
            return Ok(None);
        };
        let material = vault.biometric_material();
        let bytes = env.byte_array_from_slice(material.as_ref())?;
        env.call_static_method(
            class,
            "finishEnrollment",
            "(Landroid/app/Activity;Ljava/lang/Object;[B)Z",
            &[
                JValue::Object(activity),
                JValue::Object(lease.as_obj()),
                JValue::Object(&bytes),
            ],
        )?
        .z()
        .map(Some)
    })
    .await?;
    match success {
        Some(true) => Ok(BiometricResult::Done),
        None => Ok(BiometricResult::Canceled),
        Some(false) => Err(SETUP_ERROR.into()),
    }
}

async fn start_prompt(enroll: bool) -> Result<Prompt, String> {
    let request = NEXT_PROMPT.fetch_add(1, Ordering::Relaxed);
    let (sender, reply) = oneshot::channel();
    {
        let mut pending = PENDING.lock().unwrap_or_else(|e| e.into_inner());
        if pending.is_some() {
            return Ok(Prompt::End(BiometricResult::Retry));
        }
        *pending = Some((request, sender));
    }
    let _pending = PendingRequest(request);
    on_activity(move |env, class, activity| {
        env.call_static_method(
            class,
            "prompt",
            "(Landroid/app/Activity;ZJ)V",
            &[
                JValue::Object(activity),
                JValue::Bool(enroll.into()),
                JValue::Long(request),
            ],
        )?;
        Ok(())
    })
    .await?;
    Ok(reply
        .await
        .unwrap_or(Prompt::End(BiometricResult::Canceled)))
}

struct PendingRequest(jlong);

impl Drop for PendingRequest {
    fn drop(&mut self) {
        let mut pending = PENDING.lock().unwrap_or_else(|e| e.into_inner());
        if pending.as_ref().is_some_and(|(id, _)| *id == self.0) {
            pending.take();
        }
    }
}

extern "system" fn prompt_result(
    env: JNIEnv<'_>,
    _: JClass<'_>,
    request: jlong,
    code: jint,
    value: JObject<'_>,
) {
    let sender = {
        let mut pending = PENDING.lock().unwrap_or_else(|e| e.into_inner());
        if pending.as_ref().is_none_or(|(id, _)| *id != request) {
            return;
        }
        pending.take().map(|(_, sender)| sender)
    };
    let Some(sender) = sender else { return };
    let result = match code {
        0 => read_material(&env, JByteArray::from(value)).map(Prompt::Unlock),
        1 => env.new_global_ref(value).map(Prompt::Enroll),
        2 => Ok(Prompt::End(BiometricResult::Canceled)),
        3 => Ok(Prompt::End(BiometricResult::UsePassword)),
        4 => Ok(Prompt::End(BiometricResult::Retry)),
        5 => Ok(Prompt::End(BiometricResult::Changed)),
        _ => Ok(Prompt::Failed),
    };
    let _ = sender.send(result.unwrap_or(Prompt::Failed));
}

fn read_material(
    env: &JNIEnv<'_>,
    bytes: JByteArray<'_>,
) -> jni::errors::Result<Zeroizing<[u8; 64]>> {
    if env.get_array_length(&bytes)? != 64 {
        return Err(jni::errors::Error::JniCall(
            jni::errors::JniError::InvalidArguments,
        ));
    }
    let mut raw = Zeroizing::new([0i8; 64]);
    env.get_byte_array_region(&bytes, 0, raw.as_mut())?;
    let mut material = Zeroizing::new([0; 64]);
    for (word, byte) in material.iter_mut().zip(raw.iter()) {
        *word = *byte as u8;
    }
    Ok(material)
}
