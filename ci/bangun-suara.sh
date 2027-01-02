#!/bin/bash
# Membangun mesin suara yang mirip (ZONOS3-Mini dari Zyphra, Apache 2.0) untuk Android. Versinya dikunci, dan hanya
# bagian pembuat suaranya yang diambil.
set -e
ZONOS_SHA=9d9dfaae33f8b8303f22966e7b047fb976f261b2
NDK=${ANDROID_NDK_LATEST_HOME:-$ANDROID_NDK_HOME}
ROOT=$(pwd)
Z=/tmp/zonos

git init -q $Z
git -C $Z fetch -q --depth 1 https://github.com/Zyphra/ZONOS3-Mini "$ZONOS_SHA"
git -C $Z checkout -q FETCH_HEAD
git -C $Z submodule update -q --init --depth 1 servers/ggml/ggml
for p in $Z/servers/ggml/patches/*.patch; do git -C $Z/servers/ggml/ggml apply "$p"; done

bangun() { # abi, nama pustaka, lalu pilihan prosesornya
  local abi=$1 nama=$2
  shift 2
  cmake -S app/src/main/cpp -B /tmp/bangun-$nama-$abi -G Ninja -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_TOOLCHAIN_FILE="$NDK/build/cmake/android.toolchain.cmake" -DANDROID_ABI=$abi -DANDROID_PLATFORM=android-26 \
    -DANDROID_STL=c++_static -DZONOS=$Z -DNAMA=$nama "$@" > /tmp/susun.log 2>&1 || { tail -40 /tmp/susun.log; exit 1; }
  cmake --build /tmp/bangun-$nama-$abi --target $nama > /tmp/susun.log 2>&1 || { grep -E 'error|undefined' -A6 /tmp/susun.log | head -80; exit 1; }
  mkdir -p app/src/main/jniLibs/$abi
  cp /tmp/bangun-$nama-$abi/lib$nama.so app/src/main/jniLibs/$abi/
  ls -la app/src/main/jniLibs/$abi/lib$nama.so
}
command -v ninja > /dev/null || sudo apt-get install -y -q ninja-build
bangun arm64-v8a suara -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod+fp16
bangun arm64-v8a suara_i8mm -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod+fp16+i8mm
bangun x86_64 suara -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON -DGGML_BMI2=ON

mkdir -p app/src/main/assets/lisensi
cp $Z/LICENSE app/src/main/assets/lisensi/zonos3-mini.txt
cp $Z/NOTICE app/src/main/assets/lisensi/zonos3-mini-pihak-ketiga.txt
cp $Z/servers/ggml/ggml/LICENSE app/src/main/assets/lisensi/ggml.txt
