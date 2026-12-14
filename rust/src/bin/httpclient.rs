use std::time::Duration;

use goichi::httpclient::{Client, Config as ClientConfig, ErrorKind};
use goichi::{App, Context, Error, Response, Result, StatusCode};

fn refused(err: goichi::httpclient::Error) -> Error {
    match err.kind() {
        ErrorKind::Invalid => Error::bad_request("url must be an http or https URL"),
        ErrorKind::Forbidden => Error::new(StatusCode::FORBIDDEN, "destination not allowed"),
        ErrorKind::Timeout => Error::new(StatusCode::GATEWAY_TIMEOUT, err.to_string()),
        _ => Error::new(StatusCode::BAD_GATEWAY, err.to_string()),
    }
}

async fn fetch(c: Context, client: Client) -> Result<Response> {
    let url = c
        .query("url")
        .ok_or_else(|| Error::bad_request("url is required"))?;
    let res = client.get(&url).await.map_err(refused)?;
    c.json(&serde_json::json!({
        "status": res.status.as_u16(),
        "content_type": res.header("content-type").unwrap_or_default(),
        "bytes": res.body.len(),
    }))
}

async fn zen(c: Context, client: Client) -> Result<Response> {
    let res = client
        .get("https://api.github.com/zen")
        .await
        .map_err(refused)?;
    if !res.ok() {
        return Err(Error::new(StatusCode::BAD_GATEWAY, "upstream refused"));
    }
    c.text(String::from_utf8_lossy(&res.body).into_owned())
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let client = Client::new(ClientConfig {
        timeout: Duration::from_secs(10),
        max_response_size: 1 << 20,
        max_redirects: 3,
        user_agent: "goichi-examples".into(),
        ..ClientConfig::default()
    });
    let mut app = App::new();
    let for_fetch = client.clone();
    app.get("/fetch", move |c: Context| fetch(c, for_fetch.clone()))
        .get("/zen", move |c: Context| zen(c, client.clone()));
    app.listen("127.0.0.1:8080").await
}
