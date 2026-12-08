use std::time::Duration;

use goichi::middleware::{Compress, RateLimit, Timeout};
use goichi::sse::SseEvent;
use goichi::{App, Context, Cookie, Response, Result, StatusCode};

const PUBLIC: &str = concat!(env!("CARGO_MANIFEST_DIR"), "/public");
const ASSETS: &[(&str, &[u8])] = &[("index.html", include_bytes!("../../public/index.html"))];

async fn login(c: Context) -> Result<Response> {
    let mut res = c.text("welcome")?;
    c.set_cookie(&mut res, &Cookie::new("sid", "opaque-session-id"))?;
    Ok(res)
}

async fn me(c: Context) -> Result<Response> {
    let sid = c.cookie("sid").unwrap_or_default().to_owned();
    c.json(&serde_json::json!({ "sid": sid }))
}

async fn logout(c: Context) -> Result<Response> {
    let mut res = c.no_content()?;
    c.clear_cookie(&mut res, &["sid"]);
    Ok(res)
}

async fn static_file(c: Context) -> Result<Response> {
    let path = c.param("path").unwrap_or_default();
    c.send_file(PUBLIC, &path).await
}

async fn download(c: Context) -> Result<Response> {
    c.download(PUBLIC, "hello.txt", "สวัสดี.txt").await
}

async fn page(c: Context) -> Result<Response> {
    c.send_embedded(ASSETS, "index.html").await
}

async fn continue_to(c: Context) -> Result<Response> {
    let next = c.query("next").unwrap_or_else(|| "/".to_owned());
    c.redirect(&next, StatusCode::SEE_OTHER)
}

async fn docs(c: Context) -> Result<Response> {
    c.redirect_external("https://docs.rs/goichi", &["docs.rs"], StatusCode::FOUND)
}

async fn events(c: Context) -> Result<Response> {
    c.sse(|stream| async move {
        let mut ticks = tokio::time::interval(Duration::from_secs(1));
        let mut n = 0u64;
        loop {
            tokio::select! {
                _ = ticks.tick() => {
                    n += 1;
                    let event = SseEvent {
                        id: n.to_string(),
                        event: "tick".to_owned(),
                        data: format!("tick {n}"),
                        ..SseEvent::default()
                    };
                    stream.send(&event).await?;
                }
                _ = stream.closed() => return Ok(()),
            }
        }
    })
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let mut app = App::new();
    app.wrap(RateLimit::new(120, Duration::from_secs(60)))
        .wrap(Timeout::new(Duration::from_secs(10)))
        .wrap(Compress::new());
    app.post("/login", login)
        .get("/me", me)
        .post("/logout", logout)
        .get("/static/*path", static_file)
        .get("/download", download)
        .get("/", page)
        .get("/continue", continue_to)
        .get("/docs", docs)
        .get("/events", events);
    app.listen("127.0.0.1:8080").await
}
