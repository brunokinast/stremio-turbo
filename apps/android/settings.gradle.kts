// Stremio Turbo for Android: a thin app that hosts the shared UI (ui/), starts the shared engine
// (engine/) and plays video, answering the bridge defined in apps/contract/.
pluginManagement {
    repositories {
        google()
        mavenCentral()
        gradlePluginPortal()
    }
}
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        google()
        mavenCentral()
    }
}
rootProject.name = "stremio-turbo"
include(":app", ":engine", ":playerlab")
