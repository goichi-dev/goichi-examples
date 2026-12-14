use std::time::Duration;

use goichi::middleware::RateLimit;
use goichi::session::{self, MemoryStore, Sessions};
use goichi::{App, Context, Error, Response, Result};
use serde::Deserialize;

#[derive(Deserialize)]
struct Login {
    user: String,
}

fn signed_in(c: &Context) -> Result<String> {
    session::get(c)
        .get::<String>("user")?
        .ok_or_else(Error::unauthorized)
}

async fn login(mut c: Context) -> Result<Response> {
    let form: Login = c.bind_json().await?;
    if form.user.is_empty() {
        return Err(Error::bad_request("user is required"));
    }
    let s = session::get(&c);
    s.regenerate();
    s.set("user", &form.user)?;
    s.set("cart", &Vec::<String>::new())?;
    c.json(&serde_json::json!({ "user": form.user }))
}

async fn me(c: Context) -> Result<Response> {
    let user = signed_in(&c)?;
    let cart = session::get(&c)
        .get::<Vec<String>>("cart")?
        .unwrap_or_default();
    c.json(&serde_json::json!({ "user": user, "cart": cart }))
}

async fn add_to_cart(c: Context) -> Result<Response> {
    signed_in(&c)?;
    let item = c.param("item").unwrap_or_default();
    let s = session::get(&c);
    let mut cart = s.get::<Vec<String>>("cart")?.unwrap_or_default();
    cart.push(item);
    s.set("cart", &cart)?;
    c.json(&serde_json::json!({ "cart": cart }))
}

async fn logout(c: Context) -> Result<Response> {
    session::get(&c).destroy();
    c.no_content()
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let mut app = App::new();
    app.wrap(RateLimit::new(120, Duration::from_secs(60)))
        .wrap(Sessions::new(MemoryStore::new()).idle_timeout(Duration::from_secs(15 * 60)));
    app.post("/login", login)
        .get("/me", me)
        .post("/cart/:item", add_to_cart)
        .post("/logout", logout);
    app.listen("127.0.0.1:8080").await
}
