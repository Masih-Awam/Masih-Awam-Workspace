package sourcefiles

func rustAxumStarterOps(name string) []ChangeOp {
	agents := agentsMarkdown(name, "rust_axum",
		"- Cargo workspace at the repository root with the real member crate `apps/api/`.\n- `apps/api/src/main.rs` is a thin entrypoint; `src/lib.rs` composes feature modules under `src/features/<feature>/`.\n- Shared workspace lockfile lives at the root `Cargo.lock` after dependency restore.",
		"- `cargo test --workspace --offline --locked` (after authorized restore)\n- `cargo build --workspace`\n- `cargo check --workspace`",
		"repository root")
	readme := readmeTree(name, "rust_axum",
		"Cargo.toml\napps/api/Cargo.toml\napps/api/src/main.rs\napps/api/src/lib.rs\napps/api/src/app.rs\napps/api/src/features/{mod.rs,health.rs,items.rs,problem.rs}\nopenapi.json",
		"Restore dependencies in an authorized environment (`cargo fetch` / `cargo generate-lockfile`) and commit the root `Cargo.lock`. Then run `cargo test --workspace` and `cargo run -p axum-api`.")
	return []ChangeOp{
		{Op: "upsert", Path: "AGENTS.md", Content: agents},
		{Op: "upsert", Path: "README.md", Content: readme},
		{Op: "upsert", Path: "mawam.workspace.json", Content: `{"schemaVersion":1,"profile":"rust_axum","workloadKind":"api","language":"rust","openapiPath":"openapi.json","dependenciesInstalled":false}` + "\n"},
		{Op: "upsert", Path: "Cargo.toml", Content: `[workspace]
resolver = "2"
members = ["apps/api"]

[workspace.dependencies]
axum = "0.7"
tokio = { version = "1", features = ["full"] }
serde_json = "1"
`},
		{Op: "upsert", Path: "openapi.json", Content: openapiSpecJSON(name)},
		{Op: "upsert", Path: "apps/api/Cargo.toml", Content: `[package]
name = "axum-api"
version = "0.1.0"
edition = "2021"

[dependencies]
axum.workspace = true
tokio.workspace = true
serde_json.workspace = true
`},
		{Op: "upsert", Path: "apps/api/src/main.rs", Content: `use axum_api::app;

#[tokio::main]
async fn main() {
    let listener = tokio::net::TcpListener::bind("127.0.0.1:3000").await.unwrap();
    axum::serve(listener, app()).await.unwrap();
}
`},
		{Op: "upsert", Path: "apps/api/src/lib.rs", Content: `pub mod app;
pub mod features;
`},
		{Op: "upsert", Path: "apps/api/src/app.rs", Content: `use axum::{routing::get, Router};

use crate::features::{health, items, problem};

pub fn app() -> Router {
    Router::new()
        .route("/health", get(health::health))
        .route("/api/items", get(items::items))
        .route("/api/error-demo", get(problem::error_demo))
}
`},
		{Op: "upsert", Path: "apps/api/src/features/mod.rs", Content: `pub mod health;
pub mod items;
pub mod problem;
`},
		{Op: "upsert", Path: "apps/api/src/features/health.rs", Content: `use axum::Json;

pub async fn health() -> Json<serde_json::Value> {
    Json(serde_json::json!({"status": "ok", "framework": "axum"}))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn health_returns_ok() {
        let Json(value) = health().await;
        assert_eq!(value["status"], "ok");
    }
}
`},
		{Op: "upsert", Path: "apps/api/src/features/items.rs", Content: `use axum::Json;

pub async fn items() -> Json<serde_json::Value> {
    Json(serde_json::json!({"items": [{"id": "1", "name": "Sample"}]}))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn items_returns_sample() {
        let Json(value) = items().await;
        assert_eq!(value["items"][0]["name"], "Sample");
    }
}
`},
		{Op: "upsert", Path: "apps/api/src/features/problem.rs", Content: `use axum::{http::{header, StatusCode}, response::IntoResponse, Json};

pub async fn error_demo() -> impl IntoResponse {
    (
        StatusCode::BAD_REQUEST,
        [(header::CONTENT_TYPE, "application/problem+json")],
        Json(serde_json::json!({"type": "about:blank", "title": "Bad Request", "status": 400})),
    )
}
`},
	}
}
