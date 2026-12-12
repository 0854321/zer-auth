#!/bin/sh
set -eu

cd "$(dirname "$0")/.."
sdk_dir=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}
android_jar="$sdk_dir/platforms/android-35/android.jar"
if [ ! -f "$android_jar" ]; then
    echo "Set ANDROID_HOME to an Android SDK with Platform 35 installed." >&2
    exit 1
fi

classes_dir=$(mktemp -d "${TMPDIR:-/tmp}/zerauth-bridge.XXXXXX")
trap 'rm -rf -- "$classes_dir"' EXIT
mkdir -p .nsh/android
"${JAVA_HOME:+$JAVA_HOME/bin/}javac" --release 11 -classpath "$android_jar" -d "$classes_dir" android/src/dev/zer/auth/*.java
"${JAVA_HOME:+$JAVA_HOME/bin/}jar" --create --file .nsh/android/vault-bridge.jar -C "$classes_dir" .
