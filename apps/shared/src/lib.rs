//! What the desktop apps share: the bridge with the UI, the contract, the engine's process and key,
//! the player's messages. README.md has the rule for what belongs here.

pub mod bridge;
pub mod constants;
pub mod contract;
pub mod discord;
pub mod engine;
pub mod external_player;
pub mod mpv_config;
pub mod open_media;
pub mod player;
