# DeskPeer v1 keeps WebRTC JNI entry points and kotlinx.serialization generated code.
-keep class org.webrtc.** { *; }
-keep class kotlinx.serialization.** { *; }
-keep class top.syngnat.deskpeer.host.privileged.** { *; }
-keepattributes *Annotation*, InnerClasses
-dontwarn org.bouncycastle.**
