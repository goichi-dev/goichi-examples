use goichi::autotls::{self, AutoTls};
use goichi::{App, Context, Response, Result};

async fn home(c: Context) -> Result<Response> {
    c.json(&serde_json::json!({
        "host": c.header("host").unwrap_or_default(),
        "https": c.is_https(),
    }))
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let hosts: Vec<String> = std::env::var("AUTOTLS_HOSTS")
        .unwrap_or_default()
        .split([',', ' '])
        .filter(|h| !h.is_empty())
        .map(String::from)
        .collect();
    if hosts.is_empty() {
        eprintln!(
            "set AUTOTLS_HOSTS to the names that point at this machine, e.g. AUTOTLS_HOSTS=example.com,www.example.com"
        );
        std::process::exit(1);
    }
    let cache_dir = std::env::var("AUTOTLS_CACHE").unwrap_or_else(|_| "certs".into());

    // Let's Encrypt's staging CA until AUTOTLS_PRODUCTION=1: its certificates
    // are not trusted by browsers, but its rate limits are far higher, so a
    // wrong setup cannot lock the names out for a week.
    let directory = if std::env::var("AUTOTLS_PRODUCTION").as_deref() == Ok("1") {
        autotls::LETS_ENCRYPT
    } else {
        autotls::LETS_ENCRYPT_STAGING
    };

    let mut builder = AutoTls::builder(hosts.clone())
        .cache_dir(cache_dir)
        .accept_tos(true)
        .directory_url(directory);
    if let Ok(email) = std::env::var("AUTOTLS_EMAIL")
        && !email.is_empty()
    {
        builder = builder.email(&email);
    }
    let certs = builder.build()?;

    let mut app = App::new();
    app.get("/", home);

    // Port 80 answers the HTTP-01 challenge and sends everything else for the
    // listed names to https. It is optional: the CA can prove the names on
    // port 443 alone.
    let port80 = certs.clone();
    tokio::spawn(async move {
        if let Err(e) = port80.listen_http(":80").await {
            eprintln!("port 80: {e}");
        }
    });

    // Get the certificates now rather than on the first visit, so a wrong DNS
    // record shows up in the log at once.
    let tls = certs.tls_config();
    let ready = certs.clone();
    tokio::spawn(async move {
        match ready.obtain().await {
            Ok(()) => eprintln!("certificates ready for {}", hosts.join(", ")),
            Err(e) => eprintln!("certificates: {e}"),
        }
    });

    app.listen_tls(":443", tls).await
}
