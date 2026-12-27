#[path = "../../../../windows/src/stremio_app/stremio_server/process.rs"]
mod process;
pub mod server;
pub use process::ServerEvent;
pub use server::StremioServer;
