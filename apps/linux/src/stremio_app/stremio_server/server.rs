use std::{
    env, fs,
    os::unix::{fs::PermissionsExt, process::CommandExt},
    path::PathBuf,
    process::Command,
    sync::Arc,
    thread,
    time::Duration,
};
use turbo_shared::{
    constants::{DEV_ENDPOINT, STREMIO_SERVER_DEV_MODE},
    contract,
    engine::{
        key,
        process::{ServerEvent, ServerProcess},
    },
};

const STARTUP_TIMEOUT: Duration = Duration::from_secs(30);

/// The streaming server is the bundled Rivulet Engine. It lives for this app
/// (RIVULET_OWNER_PID): when the app exits, it exits too, after finishing
/// downloads if any are left. A server still finishing them when the app
/// starts again is adopted instead of starting a second one.
pub struct StremioServer {
    process: Option<Arc<ServerProcess>>,
    notify: flume::Sender<()>,
    adopted: (flume::Sender<ServerEvent>, flume::Receiver<ServerEvent>),
}

impl StremioServer {
    /// `notify` receives a message whenever `events` has something new.
    pub fn new(notify: flume::Sender<()>) -> Self {
        let development = env::var(STREMIO_SERVER_DEV_MODE).as_deref() == Ok("true");
        let sender = notify.clone();
        let process = (!development).then(|| {
            Arc::new(ServerProcess::detached(server_command, STARTUP_TIMEOUT, move || {
                sender.send(()).ok();
            }))
        });
        Self { process, notify, adopted: flume::unbounded() }
    }

    pub fn development(&self) -> bool {
        self.process.is_none()
    }

    /// Off the main thread: asking whatever answers on the port may take its 2 s timeout.
    pub fn start(&self) {
        let Some(process) = self.process.clone() else { return };
        let (adopted, notify) = (self.adopted.0.clone(), self.notify.clone());
        thread::spawn(move || {
            if adopt() {
                adopted.send(ServerEvent::Ready(format!("{DEV_ENDPOINT}/"))).ok();
                notify.send(()).ok();
            } else {
                process.start();
            }
        });
    }

    pub fn events(&self) -> Vec<ServerEvent> {
        self.adopted
            .1
            .try_iter()
            .chain(self.process.iter().flat_map(|process| process.events()))
            .collect()
    }
}

/// Takes over a server left running by a previous run (finishing downloads):
/// it becomes this app's, and keeps running while the app does.
/// Only an engine that proves it holds this app's key (engine/key.rs): not
/// whatever else answers on the port (another session's, another program).
fn adopt() -> bool {
    // No proxy: the environment's would get the key.
    let agent: ureq::Agent = ureq::Agent::config_builder()
        .timeout_global(Some(Duration::from_secs(2)))
        .proxy(None)
        .build()
        .into();
    let api_key = key::api_key();
    if let Some(api_key) = &api_key {
        let nonce = key::nonce();
        let proven = agent
            .get(format!("{DEV_ENDPOINT}/identity?nonce={nonce}"))
            .call()
            .ok()
            .and_then(|mut response| response.body_mut().read_json::<serde_json::Value>().ok())
            .is_some_and(|body| body["proof"] == key::proof(api_key, &nonce));
        if !proven {
            return false;
        }
    }
    let mut request = agent.post(format!("{DEV_ENDPOINT}/lifecycle"));
    if let Some(api_key) = &api_key {
        request = request.header(key::HEADER, api_key);
    }
    request.send_json(serde_json::json!({ "pid": std::process::id() })).is_ok()
}

/// The engine's data folder, readable by this user only: it holds the engine's key, and every user
/// of the computer can reach 127.0.0.1.
pub fn data_dir() -> Result<PathBuf, String> {
    let dir = dirs::data_local_dir()
        .ok_or("Cannot locate the local app data folder")?
        .join("rivulet-engine");
    fs::create_dir_all(&dir)
        .and_then(|_| fs::set_permissions(&dir, fs::Permissions::from_mode(0o700)))
        .map_err(|error| format!("Cannot create {}: {error}", dir.display()))?;
    Ok(dir)
}

fn server_command() -> Result<Command, String> {
    let mut dir = env::current_exe()
        .map_err(|error| format!("Cannot locate the Stremio installation: {error}"))?;
    dir.pop();
    let data = data_dir()?;
    // A development web UI (`--webui-url=...`) gets the contract's dev values.
    let dev = env::args().any(|arg| arg.starts_with("--webui-url"));
    let mut values = vec![
        ("dataDir", data.to_string_lossy().into_owned()),
        ("webuiDir", dir.join("web").to_string_lossy().into_owned()),
        ("ownerPid", std::process::id().to_string()),
    ];
    if let Some(key) = key::api_key() {
        values.push(("apiKey", key));
    }
    let mut command = Command::new(dir.join("rivulet-engine"));
    command
        // Shared by every app (apps/contract/engine-defaults.json). ffmpeg and ffprobe are the
        // system's, from PATH.
        .envs(contract::engine_env(&values, dev))
        // Outside the app's process group, so a Ctrl+C in its terminal doesn't end the downloads
        // the engine has left.
        .process_group(0);
    Ok(command)
}
