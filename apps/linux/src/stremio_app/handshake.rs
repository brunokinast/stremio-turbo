//! What this app tells the UI first: its version, and what it can do.

use turbo_shared::bridge::RPCResponse;

pub fn handshake(streaming_server_url: Option<&str>, mpv_config: Option<&str>) -> String {
    RPCResponse::get_handshake(
        env!("CARGO_PKG_VERSION"),
        &[
            ("streamingServerUrl", streaming_server_url.unwrap_or_default()),
            ("cacheDirectoryPicker", &streaming_server_url.is_some().to_string()),
            ("backgroundDownloads", "true"),
            ("nativeInterfaceScale", "true"),
            ("nativeAssSubtitles", "true"),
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
