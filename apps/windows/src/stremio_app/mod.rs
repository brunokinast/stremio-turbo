pub mod app;
pub use app::MainWindow;
pub mod audio_output;
pub mod external_player;
pub mod gpu_video_processing;
pub mod ipc;
pub mod stremio_player;
pub mod stremio_server;
pub mod stremio_wevbiew;
pub use ipc::RPCResponse;
pub mod named_pipe;
pub mod splash;
pub mod systray;
pub mod window_helper;
pub mod window_settings;
pub use named_pipe::{acquire_single_instance, PipeServer, SingleInstance};
pub mod updater;
// Shared with the Linux app (apps/shared), by the names Stremio's files use.
pub use turbo_shared::{
    constants, contract, discord, engine::key as api_key, mpv_config, open_media,
};
