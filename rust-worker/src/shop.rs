//! What every visitor can reach.

use goichi::d1::Db;
use goichi::workers::{Bucket, Hub, Queue};
use goichi::{Context, Error, Response, Result, StatusCode, Validate};
use serde::{Deserialize, Serialize};
use serde_json::json;
use worker::Env;

use crate::push::News;

#[derive(Deserialize, Serialize)]
struct Dish {
    code: String,
    name: String,
    price: i64,
}

#[derive(Deserialize, Serialize, Validate)]
struct NewOrder {
    #[validate(required, max = 20)]
    dish: String,
    #[validate(gte = 1, lte = 20)]
    count: i64,
}

pub async fn dishes(c: Context) -> Result<Response> {
    let dishes: Vec<Dish> = Db::of(&c, "DB")?
        .query("SELECT code, name, price FROM dishes ORDER BY name LIMIT 100")
        .all()
        .await?;
    c.json(&dishes)
}

pub async fn photo(c: Context) -> Result<Response> {
    let code = c.param("code").unwrap_or_default();
    Bucket::of(&c, "PHOTOS")?.send(&c, &code).await
}

pub async fn order(mut c: Context) -> Result<Response> {
    let new: NewOrder = c.bind().await?;
    let db = Db::of(&c, "DB")?;
    let name: Option<String> = db
        .query("SELECT name FROM dishes WHERE code = ?")
        .bind(new.dish.as_str())
        .one()
        .await?;
    let Some(name) = name else {
        return Err(Error::bad_request("no such dish"));
    };
    let id: Option<i64> = db
        .insert("orders", &new)
        .push(" RETURNING id")
        .one()
        .await?;

    let order = json!({ "id": id, "name": name, "count": new.count });
    Hub::of(&c, "BOARD", "shop")?
        .send(["staff"], &order)
        .await?;
    let text = format!("{} x {name}", new.count);
    Queue::of(&c, "NEWS")?.send(&News { text }).await?;
    c.status(StatusCode::CREATED).json(&order)
}

pub async fn forget_old_orders(env: &Env) -> Result<()> {
    Db::new(env.d1("DB")?)
        .query("DELETE FROM orders WHERE created_at < unixepoch() - 90 * 86400")
        .run()
        .await?;
    Ok(())
}
