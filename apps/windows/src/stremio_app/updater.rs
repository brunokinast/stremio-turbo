use std::{
    fs::{self, File, OpenOptions},
    io::{Read, Seek, SeekFrom, Write},
    os::windows::{fs::OpenOptionsExt, process::CommandExt},
    path::{Path, PathBuf},
    process::{self, Command, Stdio},
    time::{SystemTime, UNIX_EPOCH},
};

use anyhow::{anyhow, ensure, Context, Result};
use semver::Version;
use serde::Deserialize;
use sha2::{Digest, Sha256};
use url::Url;
use winapi::um::{winbase::CREATE_BREAKAWAY_FROM_JOB, winnt::FILE_SHARE_READ};

use super::constants::APP_NAME;

pub struct Update {
    pub version: Version,
    file: PathBuf,
    staging_dir: PathBuf,
    checksum: String,
}

impl Update {
    pub fn install(&self) -> Result<()> {
        // Checked again: the download may have waited here for days. Nobody can write to it from
        // the check until the installer has started.
        let mut file = open_locked(&self.file)?;
        verify_checksum(&mut file, &self.checksum)?;
        for entry in fs::read_dir(&self.staging_dir)? {
            let entry = entry?;
            ensure!(
                entry.path() == self.file && entry.file_type()?.is_file(),
                "Unexpected entry in update directory"
            );
        }
        let installer = Command::new(&self.file)
            .current_dir(&self.staging_dir)
            .args([
                "/SILENT",
                "/NOCANCEL",
                "/FORCECLOSEAPPLICATIONS",
                "/MERGETASKS=runapp",
            ])
            .creation_flags(CREATE_BREAKAWAY_FROM_JOB)
            .stdin(Stdio::null())
            .stdout(Stdio::null())
            .stderr(Stdio::null())
            .spawn()?;
        drop(file);
        println!("Updater started. (PID {})", installer.id());
        Ok(())
    }

    pub fn cleanup(self) {
        remove_staging_dir(&self.staging_dir);
    }
}

fn updates_dir() -> Result<PathBuf> {
    let dir = dirs::data_local_dir()
        .context("Local app data directory is unavailable")?
        .join(APP_NAME)
        .join("updates");
    fs::create_dir_all(&dir)?;
    ensure!(
        fs::symlink_metadata(&dir)?.is_dir(),
        "Invalid updates directory"
    );
    Ok(dir)
}

fn remove_staging_dir(dir: &Path) {
    if let Err(error) = fs::remove_dir_all(dir) {
        eprintln!("Failed to remove {}: {error}", dir.display());
    }
}

pub fn cleanup_updates() -> Result<()> {
    for entry in fs::read_dir(updates_dir()?)? {
        let entry = entry?;
        if entry.file_type()?.is_dir() {
            remove_staging_dir(&entry.path());
        }
    }
    Ok(())
}

#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
struct UpdateResponse {
    version_desc: Url,
    version: String,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct FileItem {
    // name: String,
    pub url: Url,
    pub checksum: String,
    os: String,
    // "x64" or "arm64"; descriptors before it was named had x64 only.
    #[serde(default = "x64")]
    arch: String,
}

fn x64() -> String {
    "x64".to_string()
}

/// This build's architecture in the descriptor's words.
fn this_arch() -> &'static str {
    match std::env::consts::ARCH {
        "aarch64" => "arm64",
        _ => "x64",
    }
}
#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
struct Descriptor {
    version: String,
    files: Vec<FileItem>,
}

/// The latest release, downloaded and checked, ready to install.
pub fn autoupdate(endpoint: &Url, force_update: bool) -> Result<Update> {
    let current_version: Version = env!("CARGO_PKG_VERSION").parse()?;
    println!("Fetching updates for v{current_version}");
    println!("Using updater endpoint {endpoint}");
    let response = reqwest::blocking::get(endpoint.clone())?.json::<UpdateResponse>()?;
    let descriptor = fetch_signed_descriptor(&response.version_desc)?;
    ensure!(
        response.version == descriptor.version,
        "Mismatched update versions"
    );
    let installer = descriptor
        .files
        .iter()
        .find(|file_item| file_item.os == std::env::consts::OS && file_item.arch == this_arch())
        .context("No update for this OS and architecture")?;
    let version = Version::parse(&descriptor.version)?;
    ensure!(
        force_update || version > current_version,
        "No release newer than v{current_version}"
    );
    println!("Found update v{version}");

    let now = SystemTime::now().duration_since(UNIX_EPOCH)?;
    let staging_dir = updates_dir()?.join(format!("{}-{}", process::id(), now.as_nanos()));
    fs::create_dir(&staging_dir)?;
    let file = download_and_verify(installer, &staging_dir)
        .inspect_err(|_| remove_staging_dir(&staging_dir))?;
    Ok(Update {
        version,
        file,
        staging_dir,
        checksum: installer.checksum.clone(),
    })
}

fn download_and_verify(installer: &FileItem, staging_dir: &Path) -> Result<PathBuf> {
    let file_name = Path::new(installer.url.path())
        .file_name()
        .context("Invalid file name")?;
    let dest = staging_dir.join(file_name);
    println!("Downloading {} to {}", installer.url, dest.display());
    let mut response = reqwest::blocking::Client::builder()
        .timeout(None) // the whole download's: a slow line needs more than the default 30 s
        .build()?
        .get(installer.url.clone())
        .send()?
        .error_for_status()?;
    let mut file = File::create(&dest)?;
    response.copy_to(&mut file)?;
    file.flush()?;
    drop(file);
    verify_checksum(&mut open_locked(&dest)?, &installer.checksum)?;
    println!("Checksum verified.");
    Ok(dest)
}

/// Opens a file that others can read, but not write to or delete, while it's open.
fn open_locked(path: &Path) -> Result<File> {
    Ok(OpenOptions::new()
        .read(true)
        .share_mode(FILE_SHARE_READ)
        .open(path)?)
}

fn verify_checksum(file: &mut File, checksum: &str) -> Result<()> {
    file.seek(SeekFrom::Start(0))?;
    let mut sha256 = Sha256::new();
    let mut chunk = [0u8; 64 * 1024];
    loop {
        let size = file.read(&mut chunk)?;
        if size == 0 {
            break;
        }
        sha256.update(&chunk[..size]);
    }
    ensure!(
        format!("{:x}", sha256.finalize()) == checksum,
        "Checksum verification failed"
    );
    Ok(())
}

/// The public half of the key Stremio Turbo's releases are signed with.
const UPDATE_PUBLIC_KEY: &str = include_str!("../../update-key.pub");

/// Fetches the update descriptor and its detached signature
/// (`<descriptor url>.sig`, base64 ed25519 over the descriptor's bytes), and
/// parses the descriptor only when the signature matches our key. The
/// descriptor holds the installer's checksum, so this covers the installer.
fn fetch_signed_descriptor(url: &Url) -> Result<Descriptor, anyhow::Error> {
    let descriptor = reqwest::blocking::get(url.clone())?
        .error_for_status()?
        .bytes()?;
    let signature_url = Url::parse(&format!("{url}.sig"))?;
    let signature = reqwest::blocking::get(signature_url)?
        .error_for_status()?
        .text()?;
    verify_descriptor(&descriptor, &signature, UPDATE_PUBLIC_KEY)?;
    Ok(serde_json::from_slice(&descriptor)?)
}

fn verify_descriptor(
    descriptor: &[u8],
    signature: &str,
    public_key: &str,
) -> Result<(), anyhow::Error> {
    use base64::Engine;
    use ed25519_dalek::{Signature, Verifier, VerifyingKey};
    use std::convert::TryInto;
    let b64 = base64::engine::general_purpose::STANDARD;
    let key: [u8; 32] = b64
        .decode(public_key.trim())?
        .try_into()
        .map_err(|_| anyhow!("Invalid update public key"))?;
    let signature: [u8; 64] = b64
        .decode(signature.trim())?
        .try_into()
        .map_err(|_| anyhow!("Invalid update signature"))?;
    VerifyingKey::from_bytes(&key)?
        .verify(descriptor, &Signature::from_bytes(&signature))
        .map_err(|_| anyhow!("Update signature verification failed"))
}

#[cfg(test)]
mod tests {
    use super::*;
    use base64::Engine;
    use ed25519_dalek::{Signer, SigningKey};

    fn keys() -> (SigningKey, String) {
        let signing = SigningKey::from_bytes(&[7u8; 32]);
        let public =
            base64::engine::general_purpose::STANDARD.encode(signing.verifying_key().to_bytes());
        (signing, public)
    }

    fn sign(signing: &SigningKey, data: &[u8]) -> String {
        base64::engine::general_purpose::STANDARD.encode(signing.sign(data).to_bytes())
    }

    // An older descriptor names no architecture: its one installer is x64.
    #[test]
    fn descriptor_files_name_their_architecture() {
        let item: FileItem = serde_json::from_str(r#"{"url":"https://x/a.exe","checksum":"c","os":"windows"}"#).unwrap();
        assert_eq!(item.arch, "x64");
        let arm: FileItem = serde_json::from_str(r#"{"url":"https://x/b.exe","checksum":"c","os":"windows","arch":"arm64"}"#).unwrap();
        assert_eq!(arm.arch, "arm64");
        assert_eq!(this_arch(), if cfg!(target_arch = "aarch64") { "arm64" } else { "x64" });
    }

    #[test]
    fn signed_descriptor_is_accepted() {
        let (signing, public) = keys();
        let descriptor = br#"{"version":"1.0.1","files":[]}"#;
        assert!(verify_descriptor(descriptor, &sign(&signing, descriptor), &public).is_ok());
    }

    #[test]
    fn tampered_descriptor_is_refused() {
        let (signing, public) = keys();
        let signature = sign(&signing, br#"{"version":"1.0.1","files":[]}"#);
        assert!(
            verify_descriptor(br#"{"version":"9.9.9","files":[]}"#, &signature, &public).is_err()
        );
    }

    #[test]
    fn other_key_is_refused() {
        let (_, public) = keys();
        let other = SigningKey::from_bytes(&[9u8; 32]);
        let descriptor = br#"{"version":"1.0.1","files":[]}"#;
        assert!(verify_descriptor(descriptor, &sign(&other, descriptor), &public).is_err());
    }

    #[test]
    fn a_changed_or_locked_installer() {
        let path = std::env::temp_dir().join(format!("turbo-updater-test-{}", process::id()));
        fs::write(&path, b"installer").unwrap();
        let checksum = format!("{:x}", Sha256::digest(b"installer"));
        let mut file = open_locked(&path).unwrap();
        assert!(verify_checksum(&mut file, &checksum).is_ok());
        assert!(fs::write(&path, b"other").is_err(), "it's locked while open");
        drop(file);
        fs::write(&path, b"other").unwrap();
        assert!(verify_checksum(&mut open_locked(&path).unwrap(), &checksum).is_err());
        fs::remove_file(&path).unwrap();
    }

    #[test]
    fn shipped_public_key_is_valid() {
        let key = base64::engine::general_purpose::STANDARD
            .decode(UPDATE_PUBLIC_KEY.trim())
            .unwrap();
        assert_eq!(key.len(), 32);
    }
}
