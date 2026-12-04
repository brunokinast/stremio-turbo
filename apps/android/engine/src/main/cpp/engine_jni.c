// JNI shim for librivulet-engine.so (engine/cmd/librivulet-engine): loads it with dlopen, so this
// module builds without it, and forwards ServerStart / ServerStop / ServerVersion.
#include <dlfcn.h>
#include <jni.h>
#include <android/log.h>

typedef int (*start_fn)(const char *log_path, const char *env_json);
typedef int (*stop_fn)(void);
typedef const char *(*version_fn)(void);

static void *lib;

static void *sym(JNIEnv *env, const char *name) {
    if (!lib) lib = dlopen("librivulet-engine.so", RTLD_NOW);
    if (!lib) {
        __android_log_print(ANDROID_LOG_ERROR, "Engine", "dlopen: %s", dlerror());
        return NULL;
    }
    return dlsym(lib, name);
}

JNIEXPORT jint JNICALL
Java_br_com_kinast_stremioturbo_engine_Engine_nativeStart(JNIEnv *env, jclass cls, jstring log_path, jstring env_json) {
    start_fn start = (start_fn) sym(env, "ServerStart");
    if (!start) return -1;
    const char *log = (*env)->GetStringUTFChars(env, log_path, NULL);
    const char *json = (*env)->GetStringUTFChars(env, env_json, NULL);
    int ret = start(log, json); // blocks until ServerStop
    (*env)->ReleaseStringUTFChars(env, log_path, log);
    (*env)->ReleaseStringUTFChars(env, env_json, json);
    return ret;
}

JNIEXPORT jint JNICALL
Java_br_com_kinast_stremioturbo_engine_Engine_nativeStop(JNIEnv *env, jclass cls) {
    stop_fn stop = (stop_fn) sym(env, "ServerStop");
    return stop ? stop() : -1;
}

JNIEXPORT jstring JNICALL
Java_br_com_kinast_stremioturbo_engine_Engine_nativeVersion(JNIEnv *env, jclass cls) {
    version_fn version = (version_fn) sym(env, "ServerVersion");
    return version ? (*env)->NewStringUTF(env, version()) : NULL;
}
