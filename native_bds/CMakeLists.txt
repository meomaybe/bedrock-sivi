cmake_minimum_required(VERSION 3.18)
project(bds_android_loader C CXX ASM)

# Cross-compile with the Android NDK toolchain, for example:
#   cmake -S native_bds -B native_bds/build-cmake \
#     -DCMAKE_TOOLCHAIN_FILE=$ANDROID_NDK_HOME/build/cmake/android.toolchain.cmake \
#     -DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM=android-34 \
#     -DCMAKE_BUILD_TYPE=Release
#   cmake --build native_bds/build-cmake -j
#
# build_loader.sh runs the same compilation steps directly with the NDK
# clang wrappers and does not require CMake.

set(CMAKE_C_STANDARD 11)
set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_POSITION_INDEPENDENT_CODE ON)

if(NOT ANDROID)
  message(FATAL_ERROR
    "This project targets Android arm64-v8a. Configure with the NDK toolchain file:\n"
    "  -DCMAKE_TOOLCHAIN_FILE=<ndk>/build/cmake/android.toolchain.cmake -DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM=android-34")
endif()

if(NOT CMAKE_BUILD_TYPE)
  set(CMAKE_BUILD_TYPE Release CACHE STRING "" FORCE)
endif()

if(ANDROID_ABI STREQUAL "arm64-v8a")
  set(BDS_TRAMPOLINE loader/trampoline.S)
  set(BDS_ABI_LINK_OPTIONS -Wl,-z,max-page-size=16384)
elseif(ANDROID_ABI STREQUAL "armeabi-v7a")
  set(BDS_TRAMPOLINE loader/trampoline_arm.cpp)
  set(BDS_ABI_LINK_OPTIONS -Wl,--fix-cortex-a8)
else()
  message(FATAL_ERROR "Unsupported ANDROID_ABI='${ANDROID_ABI}' (supported: arm64-v8a, armeabi-v7a)")
endif()

add_compile_options(-O2 -Wall -Wextra -D_GNU_SOURCE)
add_link_options(${BDS_ABI_LINK_OPTIONS})

# ---------------------------------------------------------------------------
# Loader executable
# ---------------------------------------------------------------------------
add_executable(bds_android_loader
  loader/bds_android_loader.cpp
  loader/app_platform_headless.cpp
  loader/server_properties.cpp
  loader/recon_offsets.cpp
  loader/signal_guard.cpp
  loader/control_server.cpp
  loader/pairip_check.cpp
  loader/jni_host.cpp
  ${BDS_TRAMPOLINE}
)
target_include_directories(bds_android_loader PRIVATE loader ${CMAKE_CURRENT_SOURCE_DIR})
target_compile_definitions(bds_android_loader PRIVATE BDS_TARGET_ABI="${ANDROID_ABI}")
# Do NOT link -landroid (same reason as build_loader.sh): the loader uses no
# libandroid symbol and the system libandroid.so pulls libgui.so, which fails
# to resolve eglDestroySyncKHR against the stub libEGL.so after re-exec.
target_link_libraries(bds_android_loader PRIVATE log dl)
target_link_options(bds_android_loader PRIVATE -fPIE -pie -static-libstdc++)
set_target_properties(bds_android_loader PROPERTIES
  OUTPUT_NAME "bds_android_loader"
  BUILD_RPATH "$ORIGIN"
)

# ---------------------------------------------------------------------------
# Privileged helper daemon (started once via su -c / Magisk, never by the UI)
# ---------------------------------------------------------------------------
add_executable(bds_rootd rootd/bds_rootd.cpp)
target_include_directories(bds_rootd PRIVATE ${CMAKE_CURRENT_SOURCE_DIR})
target_link_libraries(bds_rootd PRIVATE log)
target_link_options(bds_rootd PRIVATE -fPIE -pie -static-libstdc++)
set_target_properties(bds_rootd PROPERTIES OUTPUT_NAME "bds_rootd")

# ---------------------------------------------------------------------------
# Headless stub libraries (SONAMEs must match libminecraftpe.so DT_NEEDED)
# ---------------------------------------------------------------------------
function(add_bds_stub target source soname)
  add_library(${target} SHARED ${source})
  target_compile_options(${target} PRIVATE -fvisibility=hidden)
  target_link_options(${target} PRIVATE
    "-Wl,-soname,${soname}"
    -Wl,--allow-shlib-undefined
  )
  set_target_properties(${target} PROPERTIES OUTPUT_NAME "${target}")
endfunction()

add_bds_stub(EGL      stubs/egl_stub.c  libEGL.so)
add_bds_stub(GLESv2   stubs/gles_stub.c libGLESv2.so)
add_bds_stub(fmod     stubs/fmod_stub.c libfmod.so)
add_bds_stub(bdsshims stubs/tls_stub.c  libbdsshims.so)

# ---------------------------------------------------------------------------
# Install layout (mirrors the runtime layout used by build_loader.sh)
# ---------------------------------------------------------------------------
install(TARGETS bds_android_loader bds_rootd RUNTIME DESTINATION .)
install(TARGETS EGL GLESv2 fmod bdsshims LIBRARY DESTINATION stubs)
install(FILES bds_offsets.json DESTINATION .)
install(FILES config/server.properties DESTINATION config)
install(PROGRAMS run_native_bds.sh DESTINATION .)
if(EXISTS "${CMAKE_CURRENT_SOURCE_DIR}/../android_app/scripts/root_daemon.sh")
  install(PROGRAMS ../android_app/scripts/root_daemon.sh DESTINATION .)
endif()
