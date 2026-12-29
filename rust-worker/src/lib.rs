//! A small shop on Cloudflare: orders in D1, photos in R2, a live board for the staff and
//! notifications in their browsers, sent from a queue.

mod push;
mod shop;
mod staff;

use std::sync::LazyLock;

use goichi::App;
use goichi::middleware::{Csrf, Logger};
use goichi::workers::{self, RateLimiter, Worker};
use worker::{
    Env, HttpRequest, HttpResponse, MessageBatch, ScheduleContext, ScheduledEvent, event,
};

static APP: LazyLock<Worker> = LazyLock::new(|| {
    let mut app = App::new();
    app.wrap(Logger::new());
    app.wrap(Csrf::new());

    app.get("/photos/:code", shop::photo);
    app.get("/api/dishes", shop::dishes);
    app.post("/api/orders", shop::order)
        .wrap(RateLimiter::new("ORDER_LIMIT"));
    app.post("/api/login", staff::login)
        .wrap(RateLimiter::new("LOGIN_LIMIT"))
        .wrap(staff::key());

    let mut api = app.group("/api/staff");
    api.wrap(staff::tokens());
    api.get("/orders", staff::orders);
    api.get("/live", staff::live);
    api.put("/dishes/:code/photo", staff::set_photo);
    api.get("/push-key", push::key);
    api.post("/subscriptions", push::subscribe);
    app.into_worker()
});

#[event(start)]
fn start() {
    APP.warm();
}

#[event(fetch)]
async fn fetch(req: HttpRequest, env: Env, ctx: worker::Context) -> worker::Result<HttpResponse> {
    APP.fetch(req, env, ctx).await
}

#[event(queue)]
async fn queue(batch: MessageBatch<()>, env: Env, _: worker::Context) -> worker::Result<()> {
    workers::consume(&batch, |job| push::deliver(env.clone(), job)).await;
    Ok(())
}

#[event(scheduled)]
async fn scheduled(event: ScheduledEvent, env: Env, _: ScheduleContext) {
    if let Err(err) = shop::forget_old_orders(&env).await {
        worker::console_error!("{}: {err}", event.cron());
    }
}

fn secret(name: &str) -> String {
    match workers::env().secret(name) {
        Ok(value) => value.to_string(),
        Err(_) => panic!("set {name}: in .dev.vars, or with wrangler secret put"),
    }
}
