#[allow(
    dead_code,
    unused_imports,
    unused_qualifications,
    clippy::all,
    non_camel_case_types
)]
mod echo {
    include!("echo.mod.rs");
}

use std::sync::Arc;

use connectrpc::{ConnectError, RequestContext, Router, ServiceRequest, ServiceResult};
use echo::{Echo, EchoExt, SayReply, SayRequest};
use goichi::App;
use goichi::middleware::{Claims, Jwt, Logger};

const SECRET: &str = "change-me-to-32-or-more-random-bytes!";

struct EchoService;

impl Echo for EchoService {
    #[allow(refining_impl_trait)]
    async fn say(
        &self,
        ctx: RequestContext,
        request: ServiceRequest<'_, SayRequest>,
    ) -> ServiceResult<SayReply> {
        let user = ctx
            .extensions()
            .get::<Claims>()
            .and_then(Claims::subject)
            .unwrap_or_default()
            .to_owned();
        if request.text.is_empty() {
            return Err(ConnectError::invalid_argument("text is empty"));
        }
        Ok(SayReply {
            text: request.text.to_owned(),
            user,
            ..Default::default()
        }
        .into())
    }
}

#[tokio::main]
async fn main() -> std::io::Result<()> {
    let mut app = App::new();
    app.wrap(Logger::new()).wrap(Jwt::new(SECRET));
    app.connect(Arc::new(EchoService).register(Router::new()));
    app.listen("127.0.0.1:8080").await
}
