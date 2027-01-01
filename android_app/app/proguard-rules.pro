# Keep the JNI bridge class and its native methods.
-keep class com.bedrock.localbds.nativebridge.NativeBridge { *; }
-keepclasseswithmembernames class * {
    native <methods>;
}
