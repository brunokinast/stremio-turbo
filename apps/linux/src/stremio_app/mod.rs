//! The app's modules. Those with a `path` are apps/windows' own files: what an app must do whatever
//! its platform (the bridge's messages, the contract, the engine's process and key, Discord), with
//! their tests. They name each other as `crate::stremio_app::…`, so this app keeps that layout.

#[path = "../../../windows/src/stremio_app/api_key.rs"]
pub mod api_key;
pub mod app;
pub mod backdrop;
#[allow(dead_code)] // the updater's and the tray's values: Windows only
#[path = "../../../windows/src/stremio_app/constants.rs"]
pub mod constants;
#[allow(dead_code)] // engine_url: its tests
#[path = "../../../windows/src/stremio_app/contract.rs"]
pub mod contract;
#[path = "../../../windows/src/stremio_app/discord.rs"]
pub mod discord;
pub mod external_player;
pub mod gpu;
pub mod ipc;
pub mod mpris;
#[path = "../../../windows/src/stremio_app/mpv_config.rs"]
pub mod mpv_config;
#[path = "../../../windows/src/stremio_app/open_media.rs"]
pub mod open_media;
pub mod stremio_player;
pub mod stremio_server;
pub mod web_view;
pub mod window_settings;
pub use ipc::RPCResponse;
