use std::sync::RwLock;
use std::time::Duration;

use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct FieldError {
    pub field: String,
    pub message: String,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ClientError {
    pub code: String,
    pub message: String,
    pub trace_id: Option<String>,
    pub status: Option<u16>,
    pub retryable: bool,
    pub field_errors: Option<Vec<FieldError>>,
}

impl ClientError {
    pub fn new(code: &str, message: impl Into<String>) -> Self {
        Self {
            code: code.to_string(),
            message: message.into(),
            trace_id: None,
            status: None,
            retryable: false,
            field_errors: None,
        }
    }

    pub fn internal(message: impl Into<String>) -> Self {
        Self::new("INTERNAL", message)
    }
}

pub struct AppState {
    base_url: RwLock<Option<String>>,
    access_token: RwLock<Option<String>>,
    pub http: reqwest::Client,
    pub refresh_lock: tokio::sync::Mutex<()>,
}

impl AppState {
    pub fn new() -> Self {
        let http = reqwest::Client::builder()
            .connect_timeout(Duration::from_secs(10))
            .timeout(Duration::from_secs(120))
            .user_agent(format!("DocForge-Desktop/{}", env!("CARGO_PKG_VERSION")))
            .build()
            .expect("build http client");
        Self {
            base_url: RwLock::new(None),
            access_token: RwLock::new(None),
            http,
            refresh_lock: tokio::sync::Mutex::new(()),
        }
    }

    pub fn set_base_url(&self, url: Option<String>) {
        if let Ok(mut guard) = self.base_url.write() {
            *guard = url;
        }
    }

    pub fn base_url(&self) -> Option<String> {
        self.base_url.read().ok().and_then(|g| g.clone())
    }

    pub fn set_access_token(&self, token: Option<String>) {
        if let Ok(mut guard) = self.access_token.write() {
            *guard = token;
        }
    }

    pub fn access_token(&self) -> Option<String> {
        self.access_token.read().ok().and_then(|g| g.clone())
    }
}

impl Default for AppState {
    fn default() -> Self {
        Self::new()
    }
}

/// Normalizes a server address: adds http:// when missing, strips trailing
/// slashes and a trailing /api/v1, rejects credentials and query strings.
pub fn normalize_base_url(raw: &str) -> Result<String, ClientError> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err(ClientError::new(
            "SERVER_NOT_CONFIGURED",
            "请填写服务器地址",
        ));
    }
    if trimmed.contains(char::is_whitespace) || trimmed.contains('?') || trimmed.contains('#') {
        return Err(ClientError::new("INVALID_SERVER_URL", "服务器地址格式无效"));
    }
    if trimmed.contains('@') || trimmed.contains('\\') {
        return Err(ClientError::new(
            "INVALID_SERVER_URL",
            "服务器地址不能包含凭据或反斜杠",
        ));
    }
    let with_scheme = if trimmed.contains("://") {
        trimmed.to_string()
    } else {
        format!("http://{trimmed}")
    };
    let parsed = reqwest::Url::parse(&with_scheme)
        .map_err(|_| ClientError::new("INVALID_SERVER_URL", "服务器地址格式无效"))?;
    match parsed.scheme() {
        "http" | "https" => {}
        _ => {
            return Err(ClientError::new(
                "INVALID_SERVER_URL",
                "服务器地址仅支持 http 或 https",
            ))
        }
    }
    if parsed.host_str().map(|h| h.is_empty()).unwrap_or(true) {
        return Err(ClientError::new(
            "INVALID_SERVER_URL",
            "服务器地址缺少主机名",
        ));
    }
    let mut s = parsed.as_str().trim_end_matches('/').to_string();
    if let Some(stripped) = s.strip_suffix("/api/v1") {
        s = stripped.trim_end_matches('/').to_string();
    }
    Ok(s)
}
