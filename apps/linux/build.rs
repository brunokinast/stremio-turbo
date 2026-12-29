//! Links libmpv from LIBMPV_DIR (scripts/libmpv-linux.sh's output), found at run time next to the
//! app: a distribution's libmpv can't draw inside the window on Wayland (deps/mpv's --wid).

fn main() {
    println!("cargo:rerun-if-env-changed=LIBMPV_DIR");
    println!("cargo:rustc-link-arg=-Wl,-rpath,$ORIGIN");
    let Ok(dir) = std::env::var("LIBMPV_DIR") else {
        println!("cargo:warning=LIBMPV_DIR is not set: linking the system's libmpv (no video inside the window)");
        return;
    };
    println!("cargo:rerun-if-changed={dir}/libmpv.so.2");
    println!("cargo:rustc-link-search=native={dir}");
    // cargo test and cargo run start from target/, where libmpv isn't next to the app.
    if std::env::var("PROFILE").as_deref() == Ok("debug") {
        println!("cargo:rustc-link-arg=-Wl,-rpath,{dir}");
    }
}
