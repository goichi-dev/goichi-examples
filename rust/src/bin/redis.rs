use std::sync::Arc;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::Duration;

use goichi::middleware::{Cache, Idempotency, RateLimit};
use goichi::pubsub::{Config as HubConfig, Hub};
use goichi::session::{self, Sessions};
use goichi::sse::SseEvent;
use goichi::{App, Context, Error, Response, Result, StatusCode};
use goichi_redis::redis::aio::ConnectionManager;
use serde::Deserialize;

#[derive(Deserialize)]
struct Login {
    user: String,
}

#[derive(Deserialize)]
struct NewOrder {
    product: String,
    qty: u32,
}

async fn login(mut c: Context) -> Result<Response> {
    let form: Login = c.bind_json().await?;
    if form.user.is_empty() {
        return Err(Error::bad_request("user is required"));
    }
    let s = session::get(&c);
    s.regenerate();
    s.set("user", &form.user)?;
    c.json(&serde_json::json!({ "user": form.user }))
}

async fn me(c: Context, port: u16) -> Result<Response> {
    let user: String = session::get(&c)
        .get("user")?
        .ok_or_else(Error::unauthorized)?;
    c.json(&serde_json::json!({ "user": user, "served_by": port }))
}

async fn products(c: Context, port: u16) -> Result<Response> {
    tokio::time::sleep(Duration::from_millis(300)).await;
    c.json(&serde_json::json!({
        "products": [{ "id": "tea", "price": 40 }, { "id": "coffee", "price": 55 }],
        "built_by": port,
    }))
}

async fn create_order(mut c: Context, port: u16, next_id: Arc<AtomicU64>) -> Result<Response> {
    let order: NewOrder = c.bind_json().await?;
    if order.product.is_empty() || order.qty == 0 {
        return Err(Error::bad_request("product and qty are required"));
    }
    let id = next_id.fetch_add(1, Ordering::Relaxed) + 1;
    c.status(StatusCode::CREATED).json(&serde_json::json!({
        "id": format!("{port}-{id}"),
        "product": order.product,
        "qty": order.qty,
    }))
}

async fn listen(c: Context, hub: Hub) -> Result<Response> {
    let room = c.param("room").unwrap_or_default();
    let mut sub = hub.subscribe([format!("room:{room}")])?;
    c.sse(|stream| async move {
        loop {
            tokio::select! {
                message = sub.recv() => {
                    let Some(message) = message else {
                        return Ok(());
                    };
                    let event = SseEvent {
                        event: "message".to_owned(),
                        data: String::from_utf8_lossy(&message.data).into_owned(),
                        ..SseEvent::default()
                    };
                    stream.send(&event).await?;
                }
                _ = stream.closed() => return Ok(()),
            }
        }
    })
}

async fn say(mut c: Context, hub: Hub) -> Result<Response> {
    let room = c.param("room").unwrap_or_default();
    let body = c.body().await?;
    hub.publish(&format!("room:{room}"), body).await?;
    c.no_content()
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let url = std::env::var("REDIS_URL").unwrap_or_else(|_| "redis://127.0.0.1:6379/".to_owned());
    let port: u16 = std::env::var("PORT")
        .ok()
        .and_then(|p| p.parse().ok())
        .unwrap_or(8080);
    let client = goichi_redis::redis::Client::open(url).map_err(std::io::Error::other)?;
    let conn = ConnectionManager::new(client.clone())
        .await
        .map_err(std::io::Error::other)?;
    let hub = Hub::new(HubConfig {
        broker: Some(Arc::new(goichi_redis::pubsub::Broker::new(client))),
        ..HubConfig::default()
    });
    let next_id = Arc::new(AtomicU64::new(0));

    let mut app = App::new();
    app.wrap(
        RateLimit::new(120, Duration::from_secs(60))
            .store("api", goichi_redis::ratelimit::Store::new(conn.clone())),
    )
    .wrap(Sessions::new(goichi_redis::session::Store::new(
        conn.clone(),
    )));
    app.post("/login", login)
        .get("/me", move |c: Context| me(c, port));
    app.get("/products", move |c: Context| products(c, port))
        .wrap(
            Cache::new()
                .ttl(Duration::from_secs(10))
                .store(goichi_redis::cache::Store::new(conn.clone())),
        );
    app.post("/orders", move |c: Context| {
        create_order(c, port, next_id.clone())
    })
    .wrap(
        Idempotency::new()
            .required()
            .store(goichi_redis::idempotency::Store::new(conn)),
    );
    let for_listen = hub.clone();
    app.get("/rooms/:room", move |c: Context| {
        listen(c, for_listen.clone())
    })
    .post("/rooms/:room", move |c: Context| say(c, hub.clone()));
    app.listen(&format!("127.0.0.1:{port}")).await
}
