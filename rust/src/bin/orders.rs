use std::sync::Arc;
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::Duration;

use goichi::middleware::{Cache, Idempotency, RateLimit};
use goichi::{App, Context, Error, Response, Result, StatusCode};
use serde::Deserialize;

#[derive(Deserialize)]
struct NewOrder {
    product: String,
    qty: u32,
}

async fn products(c: Context, built: Arc<AtomicU64>) -> Result<Response> {
    let n = built.fetch_add(1, Ordering::Relaxed) + 1;
    tokio::time::sleep(Duration::from_millis(300)).await;
    c.json(&serde_json::json!({
        "products": [
            { "id": "tea", "price": 40 },
            { "id": "coffee", "price": 55 },
        ],
        "built": n,
    }))
}

async fn create_order(mut c: Context, next_id: Arc<AtomicU64>) -> Result<Response> {
    let order: NewOrder = c.bind_json().await?;
    if order.product.is_empty() || order.qty == 0 {
        return Err(Error::bad_request("product and qty are required"));
    }
    tokio::time::sleep(Duration::from_secs(2)).await;
    let id = next_id.fetch_add(1, Ordering::Relaxed) + 1;
    c.status(StatusCode::CREATED).json(&serde_json::json!({
        "id": id,
        "product": order.product,
        "qty": order.qty,
    }))
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let built = Arc::new(AtomicU64::new(0));
    let next_id = Arc::new(AtomicU64::new(0));
    let mut app = App::new();
    app.wrap(RateLimit::new(120, Duration::from_secs(60)));
    app.get("/products", move |c: Context| products(c, built.clone()))
        .wrap(Cache::new().ttl(Duration::from_secs(10)));
    app.post("/orders", move |c: Context| {
        create_order(c, next_id.clone())
    })
    .wrap(Idempotency::new().required());
    app.listen("127.0.0.1:8080").await
}
