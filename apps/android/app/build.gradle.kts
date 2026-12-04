// Stremio Turbo for Android: hosts the shared UI (ui/build, served by the engine) over mpv.
import com.android.build.api.variant.ApplicationAndroidComponentsExtension
import java.security.MessageDigest

plugins {
    id("com.android.application")
}

android {
    namespace = "br.com.kinast.stremioturbo"
    compileSdk = 37
    ndkVersion = "29.0.14206865"

    defaultConfig {
        applicationId = "br.com.kinast.stremioturbo"
        minSdk = 29
        targetSdk = 36
        versionCode = 1
        versionName = "0.0.0"
        ndk { abiFilters += listOf("arm64-v8a", "x86_64") }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }

    buildFeatures { buildConfig = true }
    testOptions { unitTests.isReturnDefaultValues = true }
}

/**
 * The shared files the app ships as assets: apps/contract/player-defaults.json and, when built,
 * the UI (ui/build without source maps) under web/, with web.stamp (a hash of its index.html,
 * whose script names are content-hashed) so the app re-extracts it only when it changed.
 */
abstract class SharedAssets : DefaultTask() {
    @get:InputFile abstract val playerDefaults: RegularFileProperty
    @get:Internal abstract val ui: DirectoryProperty
    @get:OutputDirectory abstract val outputDir: DirectoryProperty

    // The UI is optional (CI's test:android builds without it), so it's tracked as files.
    @get:InputFiles @get:PathSensitive(PathSensitivity.RELATIVE)
    val uiFiles get() = ui.asFileTree.matching { exclude("**/*.map") }

    @TaskAction fun copy() {
        val out = outputDir.get().asFile
        out.deleteRecursively()
        out.mkdirs()
        playerDefaults.get().asFile.copyTo(out.resolve("player-defaults.json"))
        val ui = ui.get().asFile
        val index = ui.resolve("index.html")
        if (!index.exists()) {
            logger.warn("ui/build is missing: the APK has no UI (run mise run build:android for a full build)")
            return
        }
        val web = out.resolve("web")
        ui.walkTopDown().filter { it.isFile && it.extension != "map" }.forEach {
            it.copyTo(web.resolve(it.relativeTo(ui).path))
        }
        val hash = MessageDigest.getInstance("SHA-256").digest(index.readBytes()).joinToString("") { "%02x".format(it) }
        out.resolve("web.stamp").writeText(hash) // beside web/: the asset packer drops dotfiles
    }
}
val sharedAssets = tasks.register<SharedAssets>("sharedAssets") {
    playerDefaults.set(rootProject.layout.projectDirectory.file("../contract/player-defaults.json"))
    ui.set(rootProject.layout.projectDirectory.dir("../../ui/build"))
}
extensions.getByType<ApplicationAndroidComponentsExtension>().onVariants { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(sharedAssets, SharedAssets::outputDir)
}

dependencies {
    implementation(project(":engine"))
    implementation("io.github.makd:libmpv:1.2.0")
    implementation("androidx.webkit:webkit:1.18.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20250517")
}
