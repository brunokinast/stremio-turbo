//! The bridge's envelopes (apps/contract/bridge.md), and this app's handshake: the capabilities it
//! has. apps/windows/src/stremio_app/ipc.rs is the same for Windows.

use serde::{Deserialize, Serialize};
use serde_json::{json, Value};

const VERSION: &str = env!("CARGO_PKG_VERSION");

#[derive(Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct CacheDirectoryRequest {
    pub request_id: u64,
    pub server_url: String,
    pub directory: Option<String>,
}

#[derive(Deserialize, Debug)]
pub struct RPCRequest {
    pub id: u64,
    pub args: Option<Vec<Value>>,
}

impl RPCRequest {
    pub fn is_handshake(&self) -> bool {
        self.id == 0
    }
    pub fn get_method(&self) -> Option<&str> {
        self.args.as_ref()?.first()?.as_str()
    }
    pub fn get_params(&self) -> Option<&Value> {
        self.args.as_ref()?.get(1)
    }
}

#[derive(Default, Serialize)]
pub struct RPCResponse {
    pub id: u64,
    pub object: &'static str,
    #[serde(rename = "type")]
    pub response_type: u32,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub data: Option<Value>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub args: Option<Value>,
}

impl RPCResponse {
    pub fn get_handshake(streaming_server_url: Option<&str>, mpv_config: Option<&str>) -> String {
        let properties = [
            ("shellVersion", VERSION),
            // apps/contract/bridge.schema.json's version (the conformance page checks it).
            ("bridgeVersion", "1"),
            ("streamingServerUrl", streaming_server_url.unwrap_or_default()),
            ("cacheDirectoryPicker", if streaming_server_url.is_some() { "true" } else { "false" }),
            ("backgroundDownloads", "true"),
            ("nativeInterfaceScale", "true"),
            ("nativeAssSubtitles", "true"),
            ("mpvConfig", mpv_config.unwrap_or_default()),
        ];
        // The UI skips the first row (Qt's own property).
        let rows: Vec<Vec<&str>> = std::iter::once(vec![])
            .chain(properties.iter().map(|(name, value)| vec!["", name, "", value]))
            .collect();
        serde_json::to_string(&RPCResponse {
            id: 0,
            object: "transport",
            response_type: 3,
            data: Some(json!({ "transport": {
                "properties": rows, "signals": [], "methods": [["onEvent", ""]],
            } })),
            ..Default::default()
        })
        .expect("Cannot build response")
    }
    pub fn response_message(msg: Option<Value>) -> String {
        serde_json::to_string(&RPCResponse {
            id: 1,
            object: "transport",
            response_type: 1,
            args: msg,
            ..Default::default()
        })
        .expect("Cannot build response")
    }
    pub fn visibility_change(visible: bool, is_full_screen: bool) -> String {
        Self::response_message(Some(json!(["win-visibility-changed", {
            "visible": visible,
            "visibility": is_full_screen as u32,
            "isFullscreen": is_full_screen,
        }])))
    }
    pub fn state_change(state: u32) -> String {
        Self::response_message(Some(json!(["win-state-changed", { "state": state }])))
    }
    pub fn discord_status(connected: bool) -> String {
        Self::response_message(Some(json!(["discord-status", { "connected": connected }])))
    }
    pub fn media_key(action: &str) -> String {
        Self::response_message(Some(json!(["media-key", action])))
    }
    pub fn cache_directory_selected(request_id: u64, result: Result<Option<String>, String>) -> String {
        Self::path_selected("cache-directory-selected", request_id, result)
    }
    pub fn mpv_config_selected(request_id: u64, result: Result<Option<String>, String>) -> String {
        Self::path_selected("mpv-config-selected", request_id, result)
    }
    fn path_selected(event: &str, request_id: u64, result: Result<Option<String>, String>) -> String {
        let (path, error) = match result {
            Ok(path) => (path, None),
            Err(error) => (None, Some(error)),
        };
        Self::response_message(Some(json!([event, {
            "requestId": request_id, "path": path, "error": error,
        }])))
    }
}
