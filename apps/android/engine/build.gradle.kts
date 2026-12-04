// The shared engine (engine/) inside the Android apps: librivulet-engine.so (built by
// `mise run build:engine-android` into src/main/jniLibs, gitignored), a JNI shim that loads it,
// and Engine.kt, which starts it with apps/contract/engine-defaults.json.
import com.android.build.api.variant.LibraryAndroidComponentsExtension

plugins {
    id("com.android.library")
}

android {
    namespace = "br.com.kinast.stremioturbo.engine"
    compileSdk = 37
    ndkVersion = "29.0.14206865"
    defaultConfig {
        minSdk = 29
        ndk { abiFilters += listOf("arm64-v8a", "x86_64") }
    }
    externalNativeBuild { cmake { path = file("src/main/cpp/CMakeLists.txt") } }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }
}

// apps/contract/engine-defaults.json, packaged as an asset.
abstract class ContractAssets : DefaultTask() {
    @get:InputFile abstract val source: RegularFileProperty
    @get:OutputDirectory abstract val outputDir: DirectoryProperty
    @TaskAction fun copy() {
        source.get().asFile.copyTo(outputDir.get().file("engine-defaults.json").asFile, overwrite = true)
    }
}
val contractAssets = tasks.register<ContractAssets>("contractAssets") {
    source.set(rootProject.layout.projectDirectory.file("../contract/engine-defaults.json"))
}
extensions.getByType<LibraryAndroidComponentsExtension>().onVariants { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(contractAssets, ContractAssets::outputDir)
}
