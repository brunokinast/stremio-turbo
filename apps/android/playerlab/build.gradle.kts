// Player lab (debug only, never shipped): plays one stream with one player backend behind a
// transparent WebView, the real app's layout, and logs what happened (logcat tag PlayerLab).
// Driven by research/lab/android/playerlab.mjs; the method and results: research/findings/47.
plugins {
    id("com.android.application")
}

// The ABIs to pack: both, or what scripts/Build.psm1 passes as -PturboAbis (arm64-v8a for a phone).
val turboAbis = (findProperty("turboAbis") as String?)?.split(",") ?: listOf("arm64-v8a", "x86_64")

android {
    namespace = "br.com.kinast.stremioturbo.lab"
    compileSdk = 37
    defaultConfig {
        applicationId = "br.com.kinast.stremioturbo.lab"
        minSdk = 29
        targetSdk = 36
        versionCode = 1
        versionName = "0.0.0"
        ndk { abiFilters += turboAbis }
    }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }
}

dependencies {
    implementation(project(":engine"))
    implementation("io.github.makd:libmpv:1.2.0")
    implementation("androidx.media3:media3-exoplayer:1.11.1")
    implementation("org.jellyfin.media3:media3-ffmpeg-decoder:1.9.0+1")
}
