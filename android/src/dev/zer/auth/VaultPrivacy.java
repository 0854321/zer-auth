package dev.zer.auth;

import android.app.Activity;
import android.app.Application;
import android.app.KeyguardManager;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.os.SystemClock;
import android.view.WindowManager;

import java.lang.ref.WeakReference;

/** Protects the task preview and expires the native vault even when the JS engine is idle. */
final class VaultPrivacy implements Application.ActivityLifecycleCallbacks {
    private static final long BACKGROUND_LIMIT_MS = 30_000;
    private static VaultPrivacy instance;

    private final Handler main = new Handler(Looper.getMainLooper());
    private final Runnable expire = this::lock;
    private final Class<?> activityType;
    private WeakReference<Activity> activity;
    private long backgroundAt = -1;
    private String expiredClipboardMarker;

    private VaultPrivacy(Activity activity) {
        this.activity = new WeakReference<>(activity);
        this.activityType = activity.getClass();
        watchClipboardFocus(activity);
        Application app = activity.getApplication();
        app.registerActivityLifecycleCallbacks(this);
        BroadcastReceiver screenOff = new BroadcastReceiver() {
            @Override public void onReceive(Context context, Intent intent) {
                if (Intent.ACTION_SCREEN_OFF.equals(intent.getAction())) lock();
            }
        };
        IntentFilter filter = new IntentFilter(Intent.ACTION_SCREEN_OFF);
        if (Build.VERSION.SDK_INT >= 33) {
            app.registerReceiver(screenOff, filter, Context.RECEIVER_NOT_EXPORTED);
        } else {
            app.registerReceiver(screenOff, filter);
        }
    }

    static void attach(Activity activity) {
        if (instance == null) instance = new VaultPrivacy(activity);
        if (instance.activity.get() != activity) {
            instance.watch(activity);
        }
        protectPreview(activity);
    }

    static boolean canPresent(Activity activity) {
        return instance != null && instance.activity.get() == activity && instance.backgroundAt < 0
                && !activity.isFinishing() && !activity.isDestroyed() && isUnlocked(activity);
    }

    static void clearPasswordWhenFocused(Activity activity, String marker) {
        if (instance != null && instance.activity.get() == activity) {
            instance.expiredClipboardMarker = marker;
            instance.clearExpiredClipboard(activity);
        }
    }

    private void watchClipboardFocus(Activity candidate) {
        candidate.getWindow().getDecorView().getViewTreeObserver().addOnWindowFocusChangeListener(focused -> {
            if (focused) clearExpiredClipboard(candidate);
        });
    }

    private void clearExpiredClipboard(Activity candidate) {
        if (activity.get() == candidate && candidate.hasWindowFocus() && expiredClipboardMarker != null) {
            BiometricBridge.clearMarkedClip(candidate, expiredClipboardMarker);
            expiredClipboardMarker = null;
        }
    }

    private static boolean isUnlocked(Activity activity) {
        PowerManager power = activity.getSystemService(PowerManager.class);
        KeyguardManager keyguard = activity.getSystemService(KeyguardManager.class);
        return power != null && power.isInteractive() && keyguard != null && !keyguard.isDeviceLocked();
    }

    private static void protectPreview(Activity activity) {
        if (Build.VERSION.SDK_INT >= 33) {
            activity.setRecentsScreenshotEnabled(false);
        } else {
            activity.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
        }
    }

    private void watch(Activity candidate) {
        if (activity.get() != null) lock();
        main.removeCallbacks(expire);
        backgroundAt = -1;
        activity = new WeakReference<>(candidate);
        watchClipboardFocus(candidate);
    }

    private void lock() {
        main.removeCallbacks(expire);
        BiometricBridge.onVaultLock();
        Activity current = activity.get();
        if (current != null) BiometricBridge.cancelPrompt(current);
    }

    @Override public void onActivityCreated(Activity candidate, Bundle saved) {
        if (candidate.getClass() == activityType) protectPreview(candidate);
    }

    @Override public void onActivityResumed(Activity candidate) {
        if (activity.get() != candidate) return;
        if (!isUnlocked(candidate)
                || (backgroundAt >= 0 && SystemClock.elapsedRealtime() - backgroundAt >= BACKGROUND_LIMIT_MS)) {
            lock();
        }
        main.removeCallbacks(expire);
        backgroundAt = -1;
    }

    @Override public void onActivityStopped(Activity candidate) {
        if (activity.get() != candidate) return;
        backgroundAt = SystemClock.elapsedRealtime();
        BiometricBridge.cancelPrompt(candidate);
        if (!isUnlocked(candidate)) {
            lock();
        } else {
            main.removeCallbacks(expire);
            main.postDelayed(expire, BACKGROUND_LIMIT_MS);
        }
    }

    @Override public void onActivityDestroyed(Activity candidate) {
        if (activity.get() == candidate) {
            lock();
            activity.clear();
        }
    }

    @Override public void onActivityStarted(Activity activity) {}
    @Override public void onActivityPaused(Activity activity) {}
    @Override public void onActivitySaveInstanceState(Activity activity, Bundle state) {}
}
