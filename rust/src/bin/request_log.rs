use std::time::Duration;

use goichi::middleware::{Logger, RequestLog};
use goichi::{App, Context, Error, Response, Result};
use goichi_mongo::Writer;
use goichi_mongo::mongodb::bson::{Document, doc};
use goichi_mongo::mongodb::{Client, Collection};

#[derive(serde::Deserialize)]
struct Login {
    user: String,
    #[serde(rename = "password")]
    _password: String,
}

// The password is stored as "***".
async fn login(mut c: Context) -> Result<Response> {
    let login: Login = c.bind_json().await?;
    RequestLog::note(&c, "user", login.user.clone());
    c.json(&serde_json::json!({ "user": login.user }))
}

// A value of the client goes into the filter as a string, never as a document, so it cannot bring
// an operator such as $ne.
async fn calls(c: Context, calls: Collection<Document>) -> Result<Response> {
    let filter = match c.query("path") {
        Some(path) => doc! { "path": path },
        None => doc! {},
    };
    let mut found = calls
        .find(filter)
        .sort(doc! { "time": -1 })
        .limit(20)
        .await
        .map_err(failed)?;
    let mut list = Vec::new();
    while found.advance().await.map_err(failed)? {
        let call = found.deserialize_current().map_err(failed)?;
        list.push(serde_json::json!({
            "method": call.get_str("method").ok(),
            "path": call.get_str("path").ok(),
            "status": call.get_i32("status").ok(),
            "duration_ms": call.get_f64("duration_ms").ok(),
            "request": call.get_str("request_body").ok(),
            "response": call.get_str("response_body").ok(),
            "user": call.get_document("fields").and_then(|f| f.get_str("user")).ok(),
        }));
    }
    c.json(&serde_json::json!({ "calls": list }))
}

// The client gets a plain 500, the server's log the reason.
fn failed(err: goichi_mongo::mongodb::error::Error) -> Error {
    Error::internal(err.to_string())
}

#[tokio::main]
async fn main() -> std::result::Result<(), Box<dyn std::error::Error>> {
    let uri = std::env::var("MONGO_URI")
        .unwrap_or_else(|_| "mongodb://127.0.0.1:27017/?w=majority&timeoutMS=5000".to_owned());
    let client = Client::with_uri_str(uri).await?;
    let requests: Collection<Document> = client.database("goichi_example").collection("requests");

    // MongoDB deletes records older than a week by itself.
    let writer = Writer::new(requests.clone());
    writer.keep_for(Duration::from_secs(7 * 24 * 3600)).await?;
    let log = RequestLog::new(writer)
        .bodies(true)
        .secrets(["national_id"])
        .skip_paths(["/calls"]);

    let mut app = App::new();
    app.wrap(Logger::new()).wrap(log.clone());
    app.post("/login", login);
    app.get("/calls", move |c: Context| calls(c, requests.clone()));
    app.listen("127.0.0.1:8080").await?;

    // The last records are written before the client goes.
    log.close().await;
    client.shutdown().await;
    Ok(())
}
