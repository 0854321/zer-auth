package dev.zer.auth;

import android.app.Activity;
import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.SharedPreferences;
import android.hardware.biometrics.BiometricManager;
import android.hardware.biometrics.BiometricPrompt;
import android.os.Build;
import android.os.CancellationSignal;
import android.os.PersistableBundle;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyPermanentlyInvalidatedException;
import android.security.keystore.KeyProperties;
import android.util.AtomicFile;

import java.io.DataInputStream;
import java.io.EOFException;
import java.io.File;
import java.io.FileNotFoundException;
import java.io.FileOutputStream;
import java.io.IOException;
import java.security.GeneralSecurityException;
import java.security.KeyStore;
import java.util.Arrays;

import javax.crypto.AEADBadTagException;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/** Main-thread bridge to an Android Keystore key that requires strong biometrics for each use. */
public final class BiometricBridge {
    private static final int UNLOCKED = 0;
    private static final int AUTHORIZED_TO_ENROLL = 1;
    private static final int CANCELED = 2;
    private static final int USE_PASSWORD = 3;
    private static final int RETRY = 4;
    private static final int CHANGED = 5;
    private static final int FAILED = 6;

    private static final int MATERIAL_SIZE = 64;
    private static final int NONCE_SIZE = 12;
    private static final int TAG_SIZE = 16;
    private static final String STORE = "AndroidKeyStore";
    private static final String TRANSFORMATION = "AES/GCM/NoPadding";
    private static final String SUGGESTION_SEEN = "biometric_suggestion_seen";
    private static final String REBIND_SEEN = "biometric_rebind_seen";
    private static final String CLIP_MARKER = "dev.zer.auth.clipboard";
    private static Prompt active;
    private static long enrollmentRevision;

    private BiometricBridge() {}

    static void attach(Activity activity) {
        VaultPrivacy.attach(activity);
    }

    static boolean copyPassword(Activity activity, String password, String marker) {
        if (!VaultPrivacy.canPresent(activity) || !activity.hasWindowFocus()) return false;
        ClipboardManager clipboard = activity.getSystemService(ClipboardManager.class);
        if (clipboard == null) return false;
        try {
            ClipData clip = ClipData.newPlainText("ZerAuth", password);
            PersistableBundle extras = new PersistableBundle();
            extras.putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true);
            extras.putString(CLIP_MARKER, marker);
            clip.getDescription().setExtras(extras);
            clipboard.setPrimaryClip(clip);
            return true;
        } catch (RuntimeException unavailable) {
            return false;
        }
    }

    static void clearPasswordCopy(Activity activity, String marker) {
        VaultPrivacy.clearPasswordWhenFocused(activity, marker);
    }

    static void clearMarkedClip(Activity activity, String marker) {
        ClipboardManager clipboard = activity.getSystemService(ClipboardManager.class);
        if (clipboard == null) return;
        try {
            ClipDescription clip = clipboard.getPrimaryClipDescription();
            PersistableBundle extras = clip == null ? null : clip.getExtras();
            if (extras == null || !marker.equals(extras.getString(CLIP_MARKER))) return;
            if (Build.VERSION.SDK_INT >= 28) {
                clipboard.clearPrimaryClip();
            } else {
                clipboard.setPrimaryClip(ClipData.newPlainText("", ""));
            }
        } catch (RuntimeException unavailable) {
            // Clipboard access can change while a window loses focus.
        }
    }

    static int settings(Activity activity) {
        boolean available = canAuthenticate(activity);
        int binding = 0;
        try {
            Binding existing = readBinding(activity);
            if (existing != null) {
                binding = 1;
                if (Build.VERSION.SDK_INT >= 30) decryptCipher(existing);
            }
        } catch (ChangedBinding | KeyPermanentlyInvalidatedException error) {
            binding = 2;
        } catch (GeneralSecurityException | IOException | RuntimeException error) {
            // A temporarily unavailable Keystore does not revoke an existing binding.
            binding = file(activity).getBaseFile().exists() ? 1 : 0;
        }
        SharedPreferences preferences = preferences(activity);
        boolean suggest = available && ((binding == 0 && !preferences.getBoolean(SUGGESTION_SEEN, false))
                || (binding == 2 && !preferences.getBoolean(REBIND_SEEN, false)));
        return binding | (available ? 4 : 0) | (suggest ? 8 : 0);
    }

    static void dismissSuggestion(Activity activity) {
        preferences(activity).edit().putBoolean(SUGGESTION_SEEN, true).putBoolean(REBIND_SEEN, true).apply();
    }

    static void prompt(Activity activity, boolean enroll, long request) {
        if (active != null || Build.VERSION.SDK_INT < 30 || !VaultPrivacy.canPresent(activity)) {
            onPromptResult(request, RETRY, null);
            return;
        }
        try {
            Binding binding;
            try {
                binding = readBinding(activity);
            } catch (ChangedBinding error) {
                if (!enroll) throw error;
                binding = null;
            }
            if (!enroll && binding == null) {
                onPromptResult(request, CHANGED, null);
                return;
            }
            if (!canAuthenticate(activity)) {
                onPromptResult(request, RETRY, null);
                return;
            }

            Prompt operation;
            Cipher cipher;
            if (enroll) {
                if (binding != null) {
                    try {
                        decryptCipher(binding);
                        onPromptResult(request, RETRY, null);
                        return;
                    } catch (ChangedBinding | KeyPermanentlyInvalidatedException changed) {
                        // Replace it in the other slot. The old file is valid until commit.
                    }
                }
                int slot = binding == null ? 0 : 1 - binding.slot;
                cipher = newEncryptionCipher(slot);
                operation = new Prompt(activity, request, null, slot, ++enrollmentRevision);
            } else {
                cipher = decryptCipher(binding);
                operation = new Prompt(activity, request, binding, -1, 0);
            }

            BiometricPrompt dialog = new BiometricPrompt.Builder(activity)
                    .setTitle(enroll ? "启用生物识别解锁" : "解锁 ZerAuth")
                    .setSubtitle(enroll ? "仅在此设备启用快捷解锁" : "验证后打开保险库")
                    .setAllowedAuthenticators(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                    .setNegativeButton(enroll ? "取消" : "使用主密码", activity.getMainExecutor(),
                            (ignored, which) -> operation.finish(enroll ? CANCELED : USE_PASSWORD, null))
                    .build();
            active = operation;
            try {
                dialog.authenticate(new BiometricPrompt.CryptoObject(cipher), operation.cancellation,
                        activity.getMainExecutor(), operation);
            } catch (RuntimeException error) {
                operation.finish(FAILED, null);
            }
        } catch (ChangedBinding | KeyPermanentlyInvalidatedException error) {
            onPromptResult(request, CHANGED, null);
        } catch (GeneralSecurityException | IOException | RuntimeException error) {
            onPromptResult(request, FAILED, null);
        }
    }

    static boolean finishEnrollment(Activity activity, Object approved, byte[] material) {
        try {
            if (!(approved instanceof Enrollment) || material.length != MATERIAL_SIZE
                    || !VaultPrivacy.canPresent(activity)) {
                return false;
            }
            Enrollment enrollment = (Enrollment) approved;
            if (enrollment.activity != activity || enrollment.revision != enrollmentRevision) {
                return false;
            }
            byte[] nonce = enrollment.cipher.getIV();
            byte[] ciphertext = enrollment.cipher.doFinal(material);
            if (nonce.length != NONCE_SIZE || ciphertext.length != MATERIAL_SIZE + TAG_SIZE) {
                return false;
            }
            writeBinding(activity, new Binding(enrollment.slot, nonce, ciphertext));
            preferences(activity).edit().putBoolean(SUGGESTION_SEEN, true).remove(REBIND_SEEN).apply();
            return true;
        } catch (GeneralSecurityException | IOException | RuntimeException error) {
            return false;
        } finally {
            Arrays.fill(material, (byte) 0);
        }
    }

    static boolean disable(Activity activity) {
        ++enrollmentRevision;
        cancelPrompt(activity);
        try {
            KeyStore store = keyStore();
            store.deleteEntry(alias(0));
            store.deleteEntry(alias(1));
            AtomicFile saved = file(activity);
            saved.delete();
            dismissSuggestion(activity);
            return !saved.getBaseFile().exists();
        } catch (GeneralSecurityException | IOException | RuntimeException error) {
            return false;
        }
    }

    static void invalidate(Activity activity) {
        ++enrollmentRevision;
        try {
            Binding binding = readBinding(activity);
            if (binding != null) keyStore().deleteEntry(alias(binding.slot));
        } catch (GeneralSecurityException | IOException | RuntimeException ignored) {
            // A malformed binding or absent key will be reported as changed on the next read.
        }
    }

    static void cancelPrompt(Activity activity) {
        if (Build.VERSION.SDK_INT < 30) return;
        Prompt prompt = active;
        if (prompt != null && prompt.activity == activity) {
            prompt.finish(CANCELED, null);
            prompt.cancellation.cancel();
        }
    }

    static native void onVaultLock();

    private static native void onPromptResult(long request, int result, Object value);

    private static boolean canAuthenticate(Activity activity) {
        if (Build.VERSION.SDK_INT < 30) return false;
        BiometricManager manager = activity.getSystemService(BiometricManager.class);
        return manager != null && manager.canAuthenticate(BiometricManager.Authenticators.BIOMETRIC_STRONG)
                == BiometricManager.BIOMETRIC_SUCCESS;
    }

    private static KeyStore keyStore() throws GeneralSecurityException, IOException {
        KeyStore store = KeyStore.getInstance(STORE);
        store.load(null);
        return store;
    }

    private static String alias(int slot) {
        return "dev.zer.auth.vault-biometric.v1." + slot;
    }

    private static Cipher newEncryptionCipher(int slot) throws GeneralSecurityException, IOException {
        String keyAlias = alias(slot);
        keyStore().deleteEntry(keyAlias);
        KeyGenerator generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE);
        generator.init(new KeyGenParameterSpec.Builder(keyAlias,
                KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT)
                .setKeySize(256)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setUserAuthenticationRequired(true)
                .setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG)
                .setInvalidatedByBiometricEnrollment(true)
                .build());
        Cipher cipher = Cipher.getInstance(TRANSFORMATION);
        cipher.init(Cipher.ENCRYPT_MODE, generator.generateKey());
        return cipher;
    }

    private static Cipher decryptCipher(Binding binding) throws GeneralSecurityException, IOException {
        SecretKey key = (SecretKey) keyStore().getKey(alias(binding.slot), null);
        if (key == null) throw new ChangedBinding();
        Cipher cipher = Cipher.getInstance(TRANSFORMATION);
        cipher.init(Cipher.DECRYPT_MODE, key, new GCMParameterSpec(8 * TAG_SIZE, binding.nonce));
        return cipher;
    }

    private static AtomicFile file(Activity activity) {
        return new AtomicFile(new File(activity.getNoBackupFilesDir(), "vault-biometric-v1"));
    }

    private static SharedPreferences preferences(Activity activity) {
        return activity.getSharedPreferences("vault_security", Context.MODE_PRIVATE);
    }

    private static Binding readBinding(Activity activity) throws IOException, ChangedBinding {
        try (DataInputStream input = new DataInputStream(file(activity).openRead())) {
            int slot = input.readUnsignedByte();
            byte[] nonce = new byte[NONCE_SIZE];
            byte[] ciphertext = new byte[MATERIAL_SIZE + TAG_SIZE];
            input.readFully(nonce);
            input.readFully(ciphertext);
            if (slot > 1 || input.read() != -1) throw new ChangedBinding();
            return new Binding(slot, nonce, ciphertext);
        } catch (FileNotFoundException error) {
            if (file(activity).getBaseFile().exists()) throw error;
            return null;
        } catch (EOFException error) {
            throw new ChangedBinding();
        }
    }

    private static void writeBinding(Activity activity, Binding binding) throws IOException, ChangedBinding {
        AtomicFile saved = file(activity);
        FileOutputStream output = saved.startWrite();
        try {
            output.write(binding.slot);
            output.write(binding.nonce);
            output.write(binding.ciphertext);
            output.getFD().sync();
        } catch (IOException error) {
            saved.failWrite(output);
            throw error;
        }
        saved.finishWrite(output);
        Binding committed = readBinding(activity);
        if (committed == null || committed.slot != binding.slot
                || !Arrays.equals(committed.nonce, binding.nonce)
                || !Arrays.equals(committed.ciphertext, binding.ciphertext)) {
            throw new IOException("Biometric binding was not committed");
        }
    }

    private static final class ChangedBinding extends GeneralSecurityException {}

    private static final class Binding {
        final int slot;
        final byte[] nonce;
        final byte[] ciphertext;

        Binding(int slot, byte[] nonce, byte[] ciphertext) {
            this.slot = slot;
            this.nonce = nonce;
            this.ciphertext = ciphertext;
        }
    }

    private static final class Enrollment {
        final Activity activity;
        final int slot;
        final long revision;
        final Cipher cipher;

        Enrollment(Activity activity, int slot, long revision, Cipher cipher) {
            this.activity = activity;
            this.slot = slot;
            this.revision = revision;
            this.cipher = cipher;
        }
    }

    private static final class Prompt extends BiometricPrompt.AuthenticationCallback {
        final Activity activity;
        final long request;
        final Binding binding;
        final int slot;
        final long revision;
        final CancellationSignal cancellation = new CancellationSignal();

        Prompt(Activity activity, long request, Binding binding, int slot, long revision) {
            this.activity = activity;
            this.request = request;
            this.binding = binding;
            this.slot = slot;
            this.revision = revision;
        }

        @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
            if (active != this) return;
            if (!VaultPrivacy.canPresent(activity) || result.getCryptoObject() == null
                    || result.getCryptoObject().getCipher() == null) {
                finish(CANCELED, null);
                return;
            }
            Cipher approved = result.getCryptoObject().getCipher();
            if (binding == null) {
                finish(AUTHORIZED_TO_ENROLL, new Enrollment(activity, slot, revision, approved));
                return;
            }
            try {
                byte[] material = approved.doFinal(binding.ciphertext);
                try {
                    finish(UNLOCKED, material);
                } finally {
                    Arrays.fill(material, (byte) 0);
                }
            } catch (AEADBadTagException error) {
                invalidate(activity);
                finish(CHANGED, null);
            } catch (GeneralSecurityException | RuntimeException error) {
                finish(FAILED, null);
            }
        }

        @Override public void onAuthenticationError(int error, CharSequence ignored) {
            switch (error) {
                case BiometricPrompt.BIOMETRIC_ERROR_CANCELED:
                case BiometricPrompt.BIOMETRIC_ERROR_USER_CANCELED:
                    finish(CANCELED, null);
                    break;
                default:
                    finish(RETRY, null);
            }
        }

        void finish(int result, Object value) {
            if (active != this) return;
            active = null;
            onPromptResult(request, result, value);
        }
    }
}
