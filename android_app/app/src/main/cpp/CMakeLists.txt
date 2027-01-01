cmake_minimum_required(VERSION 3.22.1)
project(bds_ctrl_jni CXX)

# libbds_ctrl_jni.so - pure utility JNI bridge for the controller UI:
# config read/write, log parsing/filtering, properties parsing, SHA-256,
# AF_UNIX socket exchange.  It NEVER loads libminecraftpe.so or libpairipcore.so.

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

add_library(bds_ctrl_jni SHARED bds_ctrl_jni.cpp)

target_include_directories(bds_ctrl_jni PRIVATE
    ${CMAKE_CURRENT_SOURCE_DIR}/../../../../../native_bds
)

target_compile_options(bds_ctrl_jni PRIVATE -O2 -Wall -Wextra -fvisibility=hidden)
target_link_libraries(bds_ctrl_jni PRIVATE log)
