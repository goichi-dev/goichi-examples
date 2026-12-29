//! Notifications for the browsers of the staff, also while the board is closed.

use std::sync::LazyLock;

use goichi::d1::Db;
use goichi::webpush::{Config, Error, Keys, Message, Sender, Subscription, Urgency};
use goichi::workers::{self, Job};
use goichi::{Context, Response, Result};
use serde::{Deserialize, Serialize};
use serde_json::json;
use worker::Env;

static SENDER: LazyLock<Sender> = LazyLock::new(|| {
    let contact = workers::env().var("CONTACT").map(|v| v.to_string());
    Sender::new(Config {
        private_key: crate::secret("VAPID_PRIVATE_KEY"),
        subject: contact.unwrap_or_default(),
        ..Config::default()
    })
    .unwrap_or_else(|err| panic!("{err}"))
});

/// What the queue carries.
#[derive(Deserialize, Serialize)]
pub struct News {
    pub text: String,
}

#[derive(Deserialize, Serialize)]
struct Row {
    endpoint: String,
    p256dh: String,
    auth: String,
}

pub async fn key(c: Context) -> Result<Response> {
    c.text(SENDER.public_key())
}

pub async fn subscribe(mut c: Context) -> Result<Response> {
    let Subscription { endpoint, keys } = c.bind_json().await?;
    let row = Row {
        endpoint,
        p256dh: keys.p256dh,
        auth: keys.auth,
    };
    Db::of(&c, "DB")?
        .insert("subscriptions", &row)
        .push(
            " ON CONFLICT (endpoint) DO UPDATE SET p256dh = excluded.p256dh, auth = excluded.auth",
        )
        .run()
        .await?;
    c.no_content()
}

/// Works through one message of the queue. A browser that cannot be reached holds up nobody
/// else, so its error is logged only and the message is done.
pub async fn deliver(env: Env, job: Job<News>) -> Result<()> {
    let db = Db::new(env.d1("DB")?);
    let rows: Vec<Row> = db
        .query("SELECT endpoint, p256dh, auth FROM subscriptions LIMIT 40")
        .all()
        .await?;
    let body = json!({ "title": "ออเดอร์ใหม่", "body": job.body.text }).to_string();
    let message = Message::new(body).urgency(Urgency::High);
    for Row {
        endpoint,
        p256dh,
        auth,
    } in rows
    {
        let to = Subscription {
            endpoint,
            keys: Keys { p256dh, auth },
        };
        match SENDER.send(&to, &message).await {
            Ok(()) => {}
            Err(Error::Gone | Error::Invalid(_)) => {
                db.query("DELETE FROM subscriptions WHERE endpoint = ?")
                    .bind(to.endpoint)
                    .run()
                    .await?;
            }
            Err(err) => worker::console_error!("{err}"),
        }
    }
    Ok(())
}
