//! The engine's key (apps/contract/engine-defaults.json, RIVULET_API_KEY).
//! Every session on the PC shares 127.0.0.1, so the engine answers its API
//! only with this key: made once, kept in the engine's data folder (the
//! user's own), never logged. The WebView sends it as a header on every
//! request to the engine, the app's own calls too; before adopting an
//! engine already running, the app asks it to prove it holds the key
//! (GET /identity?nonce=: HMAC-SHA256) without sending it.

use rand::RngCore;
use sha2::{Digest, Sha256};
use std::{env, fs, path::PathBuf};

use crate::stremio_app::constants::STREMIO_SERVER_DEV_MODE;

pub const HEADER: &str = "X-Turbo-Key";

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

fn key_file() -> Option<PathBuf> {
    Some(dirs::data_local_dir()?.join("rivulet-engine").join("api-key"))
}

/// The key, made on first use. None for a development run (another web UI
/// or a server started by hand): those engines run without one.
pub fn api_key() -> Option<String> {
    let dev = env::args().any(|arg| arg.starts_with("--webui-url"))
        || env::var(STREMIO_SERVER_DEV_MODE).as_deref() == Ok("true");
    if dev {
        return None;
    }
    let file = key_file()?;
    if let Ok(key) = fs::read_to_string(&file) {
        let key = key.trim().to_string();
        if key.len() >= 32 {
            return Some(key);
        }
    }
    let mut bytes = [0u8; 32];
    rand::thread_rng().fill_bytes(&mut bytes);
    let key = hex(&bytes);
    fs::create_dir_all(file.parent()?).ok()?;
    fs::write(&file, &key).ok()?;
    Some(key)
}

/// A fresh nonce for an identity check.
pub fn nonce() -> String {
    let mut bytes = [0u8; 16];
    rand::thread_rng().fill_bytes(&mut bytes);
    hex(&bytes)
}

/// HMAC-SHA256(key, nonce), hex: what the engine's /identity answers.
pub fn proof(key: &str, nonce: &str) -> String {
    const BLOCK: usize = 64;
    let mut k = key.as_bytes().to_vec();
    if k.len() > BLOCK {
        k = Sha256::digest(&k).to_vec();
    }
    k.resize(BLOCK, 0);
    let pad = |byte: u8| k.iter().map(|b| b ^ byte).collect::<Vec<u8>>();
    let inner = Sha256::new().chain_update(pad(0x36)).chain_update(nonce.as_bytes()).finalize();
    hex(&Sha256::new().chain_update(pad(0x5c)).chain_update(inner).finalize())
}

#[cfg(test)]
mod tests {
    // The engine's TestIdentityProofVector: both sides compute it alike.
    #[test]
    fn proof_matches_the_engine() {
        assert_eq!(
            super::proof("0123456789abcdef0123456789abcdef", "abcdefabcdefabcdef"),
            "bcccae8d683c616b121b42a0cf38ff631160560bf2005e5d62a40c0e044e51e3"
        );
    }
}
