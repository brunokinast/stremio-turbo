#[path = "../../../../windows/src/stremio_app/stremio_player/communication.rs"]
pub mod communication;
pub mod player;
mod subtitles;
mod video_ready;
pub use communication::{
    CmdVal, InMsg, InMsgArgs, InMsgFn, PlayerEnded, PlayerEvent, PlayerProprChange, PlayerResponse,
    PropKey, PropVal,
};
#[cfg(test)]
#[path = "../../../../windows/src/stremio_app/stremio_player/communication_tests.rs"]
mod communication_tests;
pub use player::{Facts, Player};
