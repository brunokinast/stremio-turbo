//! Taking over an engine left running by a previous run (finishing downloads).

use super::key;
use crate::constants::DEV_ENDPOINT;
use std::time::Duration;

/// It becomes this app's, and keeps running while the app does. Only an engine that proves it holds
/// this app's key (key.rs): not whatever else answers on the port (another session's, another
/// program).
pub fn adopt() -> bool {
    adopt_at(DEV_ENDPOINT, key::api_key().as_deref())
}

fn adopt_at(endpoint: &str, api_key: Option<&str>) -> bool {
    // No proxy: the system's would get the key.
    let agent: ureq::Agent = ureq::Agent::config_builder()
        .timeout_global(Some(Duration::from_secs(2)))
        .proxy(None)
        .build()
        .into();
    if let Some(api_key) = api_key {
        let nonce = key::nonce();
        let proven = agent
            .get(format!("{endpoint}/identity?nonce={nonce}"))
            .call()
            .ok()
            .and_then(|mut response| response.body_mut().read_json::<serde_json::Value>().ok())
            .is_some_and(|body| body["proof"] == key::proof(api_key, &nonce));
        if !proven {
            return false;
        }
    }
    let mut request = agent.post(format!("{endpoint}/lifecycle"));
    if let Some(api_key) = api_key {
        request = request.header(key::HEADER, api_key);
    }
    request.send_json(serde_json::json!({ "pid": std::process::id() })).is_ok()
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::{
        io::{BufRead, BufReader, Read, Write},
        net::TcpListener,
        thread,
    };

    const KEY: &str = "0123456789abcdef0123456789abcdef";

    /// An engine with `api_key`: its address, and the requests it gets.
    fn engine(api_key: &'static str) -> (String, flume::Receiver<String>) {
        let listener = TcpListener::bind(("127.0.0.1", 0)).unwrap();
        let endpoint = format!("http://{}", listener.local_addr().unwrap());
        let (sender, requests) = flume::unbounded();
        thread::spawn(move || {
            for stream in listener.incoming() {
                let mut reader = BufReader::new(stream.unwrap());
                let mut request = String::new();
                while !request.ends_with("\r\n\r\n") {
                    reader.read_line(&mut request).unwrap();
                }
                request.make_ascii_lowercase();
                let length = request.lines().find_map(|line| line.strip_prefix("content-length: "));
                let mut body = vec![0; length.map_or(0, |length| length.parse().unwrap())];
                reader.read_exact(&mut body).unwrap();
                let nonce = request.split_once("nonce=").and_then(|(_, rest)| rest.split_once(' '));
                let answer = nonce.map_or(String::new(), |(nonce, _)| {
                    serde_json::json!({ "proof": key::proof(api_key, nonce) }).to_string()
                });
                sender.send(request + std::str::from_utf8(&body).unwrap()).unwrap();
                write!(
                    reader.get_mut(),
                    "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Length: {}\r\n\r\n{answer}",
                    answer.len()
                )
                .unwrap();
            }
        });
        (endpoint, requests)
    }

    #[test]
    fn takes_over_the_engine_with_this_key() {
        // Nothing listens there: going through it would fail.
        std::env::set_var("http_proxy", "http://127.0.0.1:9");
        let (endpoint, requests) = engine(KEY);
        assert!(adopt_at(&endpoint, Some(KEY)));
        let requests: Vec<String> = requests.try_iter().collect();
        assert_eq!(requests.len(), 2, "{requests:?}");
        assert!(requests[0].starts_with("get /identity?nonce=") && !requests[0].contains(KEY));
        let (head, body) = requests[1].split_once("\r\n\r\n").unwrap();
        assert!(head.starts_with("post /lifecycle ") && head.contains(&format!("x-turbo-key: {KEY}")));
        let body: serde_json::Value = serde_json::from_str(body).unwrap();
        assert_eq!(body, serde_json::json!({ "pid": std::process::id() }));
    }

    #[test]
    fn never_sends_the_key_to_anything_else() {
        let (endpoint, requests) = engine("another engine's key, as long as it is");
        assert!(!adopt_at(&endpoint, Some(KEY)));
        let requests: Vec<String> = requests.try_iter().collect();
        assert_eq!(requests.len(), 1, "{requests:?}");
        assert!(!requests[0].contains(KEY));
    }
}
