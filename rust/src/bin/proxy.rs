use goichi::App;
use goichi::middleware::Logger;
use goichi::proxy::Proxy;

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let github = Proxy::builder(["https://api.github.com"])
        .strip_prefix("/github")
        .host("api.github.com")
        .build();

    let mut app = App::new();
    app.wrap(Logger::new());
    app.proxy("/github", github);
    app.listen("127.0.0.1:8080").await
}
