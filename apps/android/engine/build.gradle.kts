// The shared engine (engine/) inside the Android apps: librivulet-engine.so (built by
// `mise run build:engine-android` into src/main/jniLibs, gitignored), a JNI shim that loads it,
// and Engine.kt, which starts it with apps/contract/engine-defaults.json. It also packages every
// apps/contract/*.json for the apps that use it (app, playerlab).
import com.android.build.api.variant.LibraryAndroidComponentsExtension

plugins {
    id("com.android.library")
}

// The ABIs to pack: both, or what scripts/Build.psm1 passes as -PturboAbis (arm64-v8a for a phone).
val turboAbis = (findProperty("turboAbis") as String?)?.split(",") ?: listOf("arm64-v8a", "x86_64")

android {
    namespace = "br.com.kinast.stremioturbo.engine"
    compileSdk = 37
    ndkVersion = "29.0.14206865"
    defaultConfig {
        minSdk = 29
        ndk { abiFilters += turboAbis }
    }
    externalNativeBuild { cmake { path = file("src/main/cpp/CMakeLists.txt") } }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_21
        targetCompatibility = JavaVersion.VERSION_21
    }
}

// apps/contract/*.json (engine and player defaults, the bridge schema), packaged as assets.
abstract class ContractAssets : DefaultTask() {
    @get:InputFiles abstract val sources: ConfigurableFileCollection
    @get:OutputDirectory abstract val outputDir: DirectoryProperty
    @TaskAction fun copy() {
        val out = outputDir.get().asFile
        out.deleteRecursively()
        out.mkdirs()
        sources.forEach { it.copyTo(out.resolve(it.name)) }
    }
}
val contractAssets = tasks.register<ContractAssets>("contractAssets") {
    sources.from(rootProject.layout.projectDirectory.dir("../contract").asFileTree.matching { include("*.json") })
}
extensions.getByType<LibraryAndroidComponentsExtension>().onVariants { variant ->
    variant.sources.assets?.addGeneratedSourceDirectory(contractAssets, ContractAssets::outputDir)
}
