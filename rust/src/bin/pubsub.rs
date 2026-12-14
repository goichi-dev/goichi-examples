use goichi::pubsub::{Config as HubConfig, Hub};
use goichi::sse::SseEvent;
use goichi::{App, Context, Response, Result};

fn topic(c: &Context) -> String {
    format!("room:{}", c.param("room").unwrap_or_default())
}

async fn listen(c: Context, hub: Hub) -> Result<Response> {
    let mut sub = hub.subscribe([topic(&c)])?;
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
    let topic = topic(&c);
    let body = c.body().await?;
    hub.publish(&topic, body).await?;
    c.json(&serde_json::json!({ "listeners": hub.subscribers(&topic) }))
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let hub = Hub::new(HubConfig::default());
    let mut app = App::new();
    let for_listen = hub.clone();
    app.get("/rooms/:room", move |c: Context| {
        listen(c, for_listen.clone())
    })
    .post("/rooms/:room", move |c: Context| say(c, hub.clone()));
    app.listen("127.0.0.1:8080").await
}
