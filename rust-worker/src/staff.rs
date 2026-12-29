//! What the staff reach after a login. The token is in a cookie, as a page cannot set a
//! header on a WebSocket.

use goichi::d1::Db;
use goichi::middleware::{Claims, Jwt, KeyAuth};
use goichi::workers::{Bucket, Connection, Hub};
use goichi::{Context, Cookie, Error, Response, Result, SameSite};
use serde::{Deserialize, Serialize};
use serde_json::{Value, json};

const COOKIE: &str = "staff";
const SHIFT: u64 = 12 * 60 * 60;

pub fn tokens() -> Jwt {
    Jwt::new(crate::secret("JWT_SECRET")).cookie(COOKIE)
}

pub fn key() -> KeyAuth {
    KeyAuth::new([crate::secret("STAFF_KEY")])
}

pub async fn login(c: Context) -> Result<Response> {
    let exp = worker::Date::now().as_millis() / 1000 + SHIFT;
    let token = tokens().sign(&json!({ "sub": "staff", "exp": exp }))?;
    let mut res = c.no_content()?;
    let cookie = Cookie {
        max_age: SHIFT as i64,
        same_site: SameSite::Strict,
        ..Cookie::new(COOKIE, token)
    };
    c.set_cookie(&mut res, &cookie)?;
    Ok(res)
}

#[derive(Deserialize, Serialize)]
struct Order {
    id: i64,
    name: String,
    count: i64,
}

pub async fn orders(c: Context) -> Result<Response> {
    let orders: Vec<Order> = Db::of(&c, "DB")?
        .query(
            "SELECT orders.id, dishes.name, orders.count FROM orders
             JOIN dishes ON dishes.code = orders.dish ORDER BY orders.id DESC LIMIT 50",
        )
        .all()
        .await?;
    c.json(&orders)
}

/// The board: every order arrives here while the page is open, until the token expires.
pub async fn live(c: Context) -> Result<Response> {
    let exp = c.get::<Claims>().and_then(|claims| claims.get("exp"));
    let exp = exp.and_then(Value::as_u64).unwrap_or_default();
    let connection = Connection::new().tags(["staff"]).until(exp);
    Hub::of(&c, "BOARD", "shop")?.connect(&c, connection).await
}

pub async fn set_photo(mut c: Context) -> Result<Response> {
    let kind = c.header("content-type").unwrap_or_default().to_owned();
    if !["image/jpeg", "image/png", "image/webp"].contains(&kind.as_str()) {
        return Err(Error::bad_request("send a JPEG, PNG or WebP"));
    }
    let code = c.param("code").unwrap_or_default();
    let known: Option<i64> = Db::of(&c, "DB")?
        .query("SELECT 1 FROM dishes WHERE code = ?")
        .bind(code.as_str())
        .one()
        .await?;
    if known.is_none() {
        return Err(Error::not_found("dish"));
    }
    let photo = c.body().await?;
    Bucket::of(&c, "PHOTOS")?.put(&code, photo, &kind).await?;
    c.no_content()
}
