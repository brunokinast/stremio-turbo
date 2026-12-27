//! Links libmpv from LIBMPV_DIR (scripts/libmpv-linux.sh's output), found at run time next to the
//! app: a distribution's libmpv can't draw inside the window on Wayland (deps/mpv's --wid).
use std::{env, path::Path};

fn main() {
    println!("cargo:rerun-if-env-changed=LIBMPV_DIR");
    println!("cargo:rustc-link-arg=-Wl,-rpath,$ORIGIN");
    let Ok(dir) = env::var("LIBMPV_DIR") else {
        println!("cargo:warning=LIBMPV_DIR is not set: linking the system's libmpv (no video inside the window)");
        return;
    };
    // The linker looks for libmpv.so; the library itself is only known by its soname.
    let out = env::var("OUT_DIR").unwrap();
    let link = Path::new(&out).join("libmpv.so");
    let library = Path::new(&dir).join("libmpv.so.2");
    println!("cargo:rerun-if-changed={}", library.display());
    std::fs::remove_file(&link).ok();
    std::os::unix::fs::symlink(&library, &link).expect("cannot link libmpv.so");
    println!("cargo:rustc-link-search=native={out}");
    // cargo test and cargo run start from target/, where libmpv isn't next to the app.
    if env::var("PROFILE").as_deref() == Ok("debug") {
        println!("cargo:rustc-link-arg=-Wl,-rpath,{dir}");
    }
}
