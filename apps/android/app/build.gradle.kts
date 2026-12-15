// Stremio Turbo for Android: hosts the shared UI (ui/build, served by the engine) over mpv.
import com.android.build.api.variant.ApplicationAndroidComponentsExtension
import java.security.MessageDigest

plugins {
    id("com.android.application")
}

// The ABIs to pack: both, or what scripts/Build.psm1 passes as -PturboAbis (arm64-v8a for a phone).
val turboAbis = (findProperty("turboAbis") as String?)?.split(",") ?: listOf("arm64-v8a", "x86_64")

android {
    namespace = "br.com.kinast.stremioturbo"
    compileSdk = 37
    ndkVersion = "29.0.14206865"

    defaultConfig {
        applicationId = "br.com.kinast.stremioturbo"
        minSdk = 29
        targetSdk = 36
        // The build's version (scripts/Build.psm1 passes -PturboVersion, the same one the Windows app
        // carries); x.y.z gives the code x*10000 + y*100 + z.
        val turboVersion = (project.findProperty("turboVersion") as String?) ?: "0.0.0"
        versionName = turboVersion
        versionCode = turboVersion.split(".").map { it.toInt() }.let { (x, y, z) -> maxOf(1, x * 10000 + y * 100 + z) }
        ndk { abiFilters += turboAbis }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }

    // Native libraries unpacked on install: ffmpeg and ffprobe ship as lib*.so and are run as
    // programs (Engine.binDir), which needs them as files in nativeLibraryDir.
    packaging { jniLibs { useLegacyPackaging = true } }

    // A release build is unsigned here: the Release workflow signs it in a job of its own
    // (apksigner), with the key that signed the debug builds the phone runs, so it updates in place
    // (docs/roadmap/review-2026-12, part 10). Not debuggable: the development extras are off.
    buildTypes {
        release {
            isMinifyEnabled = false
            signingConfig = null
        }
    }

    buildFeatures { buildConfig = true }
    testOptions { unitTests.isReturnDefaultValues = true }
}

/**
 * The UI the app ships as assets (the apps/contract JSON files come with the engine module): when built,
 * the UI (ui/build without source maps) under web/, with web.stamp (a hash of every file shipped:
 * the UI's script folder is named after the commit, not the content, so an uncommitted rebuild
 * must still change it) so the app re-extracts it only when it changed.
 */
abstract class SharedAssets : DefaultTask() {
    @get:Internal abstract val ui: DirectoryProperty
    @get:OutputDirectory abstract val outputDir: DirectoryProperty

    // The UI is optional (CI's test:android builds without it), so it's tracked as files.
    @get:InputFiles @get:PathSensitive(PathSensitivity.RELATIVE)
    val uiFiles get() = ui.asFileTree.matching { exclude("**/*.map") }

    @TaskAction fun copy() {
        val out = outputDir.get().asFile
        out.deleteRecursively()
        out.mkdirs()
        val ui = ui.get().asFile
        val index = ui.resolve("index.html")
        if (!index.exists()) {
            logger.warn("ui/build is missing: the APK has no UI (run mise run build:android for a full build)")
            return
        }
        val web = out.resolve("web")
        val digest = MessageDigest.getInstance("SHA-256")
        ui.walkTopDown().filter { it.isFile && it.extension != "map" }.sortedBy { it.relativeTo(ui).invariantSeparatorsPath }.forEach {
            val path = it.relativeTo(ui).invariantSeparatorsPath
            it.copyTo(web.resolve(path))
            digest.update(path.toByteArray())
            digest.update(it.readBytes())
        }
        val hash = digest.digest().joinToString("") { "%02x".format(it) }
        out.resolve("web.stamp").writeText(hash) // beside web/: the asset packer drops dotfiles
    }
}
val sharedAssets = tasks.register<SharedAssets>("sharedAssets") {
    ui.set(rootProject.layout.projectDirectory.dir("../../ui/build"))
}
extensions.getByType<ApplicationAndroidComponentsExtension>().onVariants { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(sharedAssets, SharedAssets::outputDir)
}

dependencies {
    implementation(project(":engine"))
    // libmpv built from deps/mpv (scripts/libmpv-android.sh); Get-AndroidMediaBinaries puts it here.
    implementation(files("libs/libmpv-android.aar"))
    implementation("androidx.webkit:webkit:1.18.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")
}
