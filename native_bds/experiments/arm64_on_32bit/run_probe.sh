#!/system/bin/sh
# Experimental arm64-v8a loader probe on an Android device with 32-bit userspace
# (tested on RMX3235, Android 11 / SDK 30, arm64 kernel 4.14, armeabi-v7a userspace).
#
# 64-bit bionic in sys64r11/ comes from the official Android 11 arm64 system image
# (linker64, libc.so, libdl.so, libm.so from com.android.runtime.apex; libz.so,
# libc++.so and liblog.so from /system/lib64). libandroid.so remains an NDK r27c
# link-time stub (no-op). Extra args are passed through, e.g.: run_probe.sh --verbose
# --jni-gameactivity returns rc=0 (fake JNIEnv); --run is expected to SIGSEGV at
# +0xecca468 (cold trap); --run --fake-context is the opt-in object-graph experiment.
# Override the device base dir with BDS64_BASE=/path (default /data/local/tmp/native_bds64).
# NOTE: the interpreter path /data/local/tmp/lk11 is baked into PT_INTERP of
# bds_android_loader_r11 by patch_interp.py; BDS64_BASE only moves the bundle dir.
BASE=${BDS64_BASE:-/data/local/tmp/native_bds64}
export LD_LIBRARY_PATH="$BASE/sys64r11:$BASE/stubs:$BASE/lib"
export BDS_BASE="$BASE"
exec "$BASE/bds_android_loader_r11" --no-reexec --probe --no-ipc \
  --lib-dir "$BASE/lib" --stub-dir "$BASE/stubs" \
  --data-dir "$BASE/data" --assets-dir "$BASE/assets" \
  --offsets "$BASE/bds_offsets.json" "$@"
