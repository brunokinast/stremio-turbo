//! Stremio Turbo's shared contract (apps/contract): the engine environment and the mpv options
//! every app uses, and the tests that keep this app in step with the bridge schema.

use serde::Deserialize;

const ENGINE_DEFAULTS: &str = include_str!("../../../contract/engine-defaults.json");
const PLAYER_DEFAULTS: &str = include_str!("../../../contract/player-defaults.json");

#[derive(Deserialize)]
struct Setting {
    name: String,
    value: String,
}

#[derive(Deserialize)]
struct EngineDefaults {
    env: Vec<Setting>,
    app: Vec<Setting>,
    dev: Vec<Setting>,
}

#[derive(Deserialize)]
struct PlayerDefaults {
    init: Vec<Setting>,
    enforced: Vec<Setting>,
}

fn pairs(settings: Vec<Setting>) -> Vec<(String, String)> {
    settings.into_iter().map(|s| (s.name, s.value)).collect()
}

fn player_defaults() -> PlayerDefaults {
    serde_json::from_str(PLAYER_DEFAULTS).expect("apps/contract/player-defaults.json is invalid")
}

fn engine_defaults() -> EngineDefaults {
    serde_json::from_str(ENGINE_DEFAULTS).expect("apps/contract/engine-defaults.json is invalid")
}

/// The environment the engine starts with: the shared values, this app's (`app`, with its
/// placeholders filled from `values`; an entry with an unknown placeholder is left out) and, for
/// a development UI, `dev`.
pub fn engine_env(values: &[(&str, String)], dev: bool) -> Vec<(String, String)> {
    let defaults = engine_defaults();
    let fill = |value: &str| -> Option<String> {
        let mut out = value.to_string();
        for (key, v) in values {
            out = out.replace(&format!("{{{key}}}"), v);
        }
        (!out.contains('{')).then_some(out)
    };
    let mut env = pairs(defaults.env);
    env.extend(defaults.app.into_iter().filter_map(|s| fill(&s.value).map(|v| (s.name, v))));
    if dev {
        env.extend(pairs(defaults.dev));
    }
    env
}

/// The engine's URL, from the contract's address and port.
pub fn engine_url() -> String {
    let env = pairs(engine_defaults().env);
    let get = |name: &str| env.iter().find(|(n, _)| n == name).map(|(_, v)| v.clone()).unwrap_or_default();
    format!("http://{}:{}", get("BIND_ADDRESS"), get("HTTP_PORT"))
}

/// mpv options applied before the user's mpv.conf.
pub fn player_init() -> Vec<(String, String)> {
    pairs(player_defaults().init)
}

/// mpv options applied after the user's mpv.conf: the bridge depends on them.
pub fn player_enforced() -> Vec<(String, String)> {
    pairs(player_defaults().enforced)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::stremio_app::stremio_player::communication::MpvCmd;
    use crate::stremio_app::stremio_player::PropKey;
    use crate::stremio_app::RPCResponse;
    use serde_json::{json, Value};

    const SCHEMA: &str = include_str!("../../../contract/bridge.schema.json");

    fn owned(list: &[(&str, &str)]) -> Vec<(String, String)> {
        list.iter().map(|(n, v)| (n.to_string(), v.to_string())).collect()
    }

    // The values this app used before they moved to apps/contract: moving them changed nothing.
    #[test]
    fn engine_env_is_unchanged() {
        let values = [("dataDir", "C:/data".to_string()), ("webuiDir", "C:/app/web".to_string()), ("ownerPid", "42".to_string())];
        let shared = [
            ("BIND_ADDRESS", "127.0.0.1"),
            ("HTTP_PORT", "11470"),
            ("HTTPS_PORT", "0"),
            ("BT_LISTEN_PORT", "49881"),
            ("RIVULET_ENABLE_DLNA", "1"),
            ("RIVULET_TRANSCODE_TONEMAP", "fast"),
            ("RIVULET_TRANSCODE_MAX_HEIGHT", "1080"),
            ("RIVULET_HLS_SEEK_PREROLL", "0"),
            ("RIVULET_HLS_TRANSCODE_AHEAD", "2"),
            ("RIVULET_SPEED_LIMITS", "0"),
            ("APP_PATH", "C:/data"),
            ("RIVULET_LOG_FILE", "C:/data/rivulet.log"),
            ("RIVULET_WEBUI_DIR", "C:/app/web"),
            ("RIVULET_OWNER_PID", "42"),
        ];
        assert_eq!(engine_env(&values, false), owned(&shared));
        let mut dev = shared.to_vec();
        dev.extend([("RIVULET_ALLOWED_ORIGINS", "http://127.0.0.1:8080"), ("RIVULET_PPROF", "127.0.0.1:6060")]);
        assert_eq!(engine_env(&values, true), owned(&dev));
        // No owner: left out.
        assert!(!engine_env(&values[..2], false).iter().any(|(n, _)| n == "RIVULET_OWNER_PID"));
    }

    // The app's engine URL is the contract's.
    #[test]
    fn engine_url_is_the_contracts() {
        use crate::stremio_app::constants::{DEV_ENDPOINT, WEB_ENDPOINT};
        assert_eq!(DEV_ENDPOINT, engine_url());
        assert_eq!(WEB_ENDPOINT, format!("{}/web/", engine_url()));
    }

    #[test]
    fn player_defaults_are_unchanged() {
        assert_eq!(
            player_init(),
            owned(&[
                ("audio-fallback-to-null", "yes"),
                ("hwdec", "auto"),
                (
                    "stream-lavf-o",
                    "reconnect=1,reconnect_on_network_error=1,reconnect_on_http_error=%23%408,429,500,502,503,504,reconnect_delay_max=15"
                ),
            ])
        );
        assert_eq!(player_enforced(), owned(&[("keep-open", "no"), ("loop-file", "no")]));
    }

    // Every mpv property the schema requires is one this app accepts, with the schema's type.
    #[test]
    fn mpv_properties_match_the_schema() {
        let schema: Value = serde_json::from_str(SCHEMA).unwrap();
        for (name, prop) in schema["mpv"]["properties"].as_object().unwrap() {
            if prop["required"] != json!(true) {
                continue;
            }
            let key: PropKey = serde_json::from_value(json!(name))
                .unwrap_or_else(|_| panic!("the schema requires mpv property {}, which this app rejects", name));
            let kind = match key {
                PropKey::Bool(_) => "bool",
                PropKey::Int(_) => "int",
                PropKey::Fp(_) => "double",
                PropKey::Str(_) => "string",
            };
            let expected = match prop["type"].as_str().unwrap() {
                "json" => "string", // parsed from mpv's JSON string
                other => other,
            };
            assert_eq!(kind, expected, "mpv property {}", name);
        }
    }

    #[test]
    fn mpv_commands_match_the_schema() {
        let schema: Value = serde_json::from_str(SCHEMA).unwrap();
        for (name, command) in schema["mpv"]["commands"].as_object().unwrap() {
            if command["required"] == json!(true) {
                assert!(name.parse::<MpvCmd>().is_ok(), "the schema requires mpv command {}", name);
            }
        }
    }

    // The handshake carries every required property and only properties the schema knows.
    #[test]
    fn handshake_matches_the_schema() {
        let schema: Value = serde_json::from_str(SCHEMA).unwrap();
        let known = schema["initProperties"].as_object().unwrap();
        let handshake: Value =
            serde_json::from_str(&RPCResponse::get_handshake(Some("http://127.0.0.1:11470/"), Some(""))).unwrap();
        let sent: Vec<String> = handshake["data"]["transport"]["properties"]
            .as_array()
            .unwrap()
            .iter()
            .filter_map(|row| row.get(1).and_then(Value::as_str).map(str::to_string))
            .collect();
        for name in &sent {
            assert!(known.contains_key(name), "the handshake sends {}, which the schema lacks", name);
        }
        for (name, property) in known {
            if property["required"] == json!(true) {
                assert!(sent.contains(name), "the handshake lacks required property {}", name);
            }
        }
    }
}
