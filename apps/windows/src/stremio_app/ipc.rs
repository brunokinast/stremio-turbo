//! The bridge: its messages are shared (apps/shared/src/bridge.rs); here is what only this app has,
//! its handshake and the channel to the window's parts.

use std::cell::RefCell;

use crate::stremio_app::gpu_video_processing;
pub use turbo_shared::bridge::{CacheDirectoryRequest, RPCRequest, RPCResponse};

pub type Channel = RefCell<Option<(flume::Sender<String>, flume::Receiver<String>)>>;

/// The app's version, and what it can do.
pub fn handshake(streaming_server_url: Option<&str>, mpv_config: Option<&str>) -> String {
    RPCResponse::get_handshake(
        env!("CARGO_PKG_VERSION"),
        &[
            (
                "gpuVideoProcessing",
                &gpu_video_processing::gpu_video_processing_supported().to_string(),
            ),
            ("cacheDirectoryPicker", &streaming_server_url.is_some().to_string()),
            ("streamingServerUrl", streaming_server_url.unwrap_or_default()),
            ("backgroundDownloads", "true"),
            ("mirrorScreen", "true"),
            ("nativeInterfaceScale", "true"),
            ("nativeAssSubtitles", "true"),
            ("audioPassthrough", "true"),
            ("mpvConfig", mpv_config.unwrap_or_default()),
        ],
    )
}

#[cfg(test)]
mod tests {
    #[test]
    fn handshake_matches_the_schema() {
        turbo_shared::contract::assert_handshake(&super::handshake(Some("http://127.0.0.1:11470/"), Some("")));
    }
}
