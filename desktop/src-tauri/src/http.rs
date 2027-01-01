use serde_json::Value;

use crate::state::AppState;
pub use crate::state::{ClientError, FieldError};

/// Basic validation so the WebView can only call API paths on the configured server.
pub fn validate_api_path(path: &str) -> Result<(), ClientError> {
    if !path.starts_with("/api/") {
        return Err(ClientError::new(
            "INVALID_PATH",
            "接口路径必须以 /api/ 开头",
        ));
    }
    if path.contains("//") || path.contains("://") || path.contains('\\') || path.contains("..") {
        return Err(ClientError::new("INVALID_PATH", "接口路径无效"));
    }
    if path.chars().any(|c| c.is_whitespace() || c.is_control()) {
        return Err(ClientError::new("INVALID_PATH", "接口路径无效"));
    }
    Ok(())
}

pub fn parse_error(status: u16, body: &[u8]) -> ClientError {
    let parsed: Option<Value> = serde_json::from_slice(body).ok();
    if let Some(v) = parsed {
        let code = v
            .get("code")
            .and_then(|c| c.as_str())
            .unwrap_or("")
            .to_string();
        let message = v
            .get("message")
            .and_then(|c| c.as_str())
            .unwrap_or("")
            .to_string();
        let trace_id = v
            .get("trace_id")
            .and_then(|c| c.as_str())
            .map(|s| s.to_string());
        let field_errors = v.get("field_errors").and_then(|arr| {
            arr.as_array().map(|items| {
                items
                    .iter()
                    .map(|it| FieldError {
                        field: it
                            .get("field")
                            .and_then(|f| f.as_str())
                            .unwrap_or("")
                            .to_string(),
                        message: it
                            .get("message")
                            .and_then(|f| f.as_str())
                            .unwrap_or("")
                            .to_string(),
                    })
                    .collect::<Vec<_>>()
            })
        });
        if !code.is_empty() || !message.is_empty() {
            return ClientError {
                code: if code.is_empty() {
                    default_code(status).to_string()
                } else {
                    code
                },
                message: if message.is_empty() {
                    default_message(status).to_string()
                } else {
                    message
                },
                trace_id,
                status: Some(status),
                retryable: status == 429 || status >= 500,
                field_errors,
            };
        }
    }
    ClientError {
        code: default_code(status).to_string(),
        message: default_message(status).to_string(),
        trace_id: None,
        status: Some(status),
        retryable: status == 429 || status >= 500,
        field_errors: None,
    }
}

fn default_code(status: u16) -> &'static str {
    match status {
        400 | 422 => "VALIDATION_FAILED",
        401 => "UNAUTHORIZED",
        403 => "FORBIDDEN",
        404 => "NOT_FOUND",
        409 => "CONFLICT",
        429 => "RATE_LIMITED",
        503 => "PRINT_RENDERER_UNAVAILABLE",
        _ if status >= 500 => "INTERNAL",
        _ => "REQUEST_FAILED",
    }
}

fn default_message(status: u16) -> &'static str {
    match status {
        400 | 422 => "请求参数有误",
        401 => "登录已过期，请重新登录",
        403 => "没有权限执行此操作",
        404 => "请求的资源不存在",
        409 => "数据冲突，请刷新后重试",
        429 => "操作过于频繁，请稍后再试",
        503 => "服务暂时不可用",
        _ => "请求失败",
    }
}

pub fn build_url(base: &str, path: &str, query: Option<&str>) -> String {
    let mut url = format!("{}{}", base.trim_end_matches('/'), path);
    if let Some(q) = query {
        let q = q.trim().trim_start_matches('?');
        if !q.is_empty() {
            url.push('?');
            url.push_str(q);
        }
    }
    url
}

fn add_common_headers(req: reqwest::RequestBuilder) -> reqwest::RequestBuilder {
    req.header("X-Client", "docforge-desktop")
        .header("X-Client-Version", env!("CARGO_PKG_VERSION"))
        .header("Accept", "application/json")
}

/// Sends one JSON request with the current access token and returns the parsed body.
pub async fn send_once(
    state: &AppState,
    method: &str,
    path: &str,
    body: Option<&Value>,
    query: Option<&str>,
    with_auth: bool,
) -> Result<(u16, Value), ClientError> {
    validate_api_path(path)?;
    let base = state
        .base_url()
        .ok_or_else(|| ClientError::new("SERVER_NOT_CONFIGURED", "请先配置服务器地址"))?;
    let url = build_url(&base, path, query);
    let method_parsed = reqwest::Method::from_bytes(method.to_uppercase().as_bytes())
        .map_err(|_| ClientError::new("INVALID_METHOD", "请求方法无效"))?;
    let mut req = add_common_headers(state.http.request(method_parsed, url));
    if with_auth {
        if let Some(token) = state.access_token() {
            req = req.header("Authorization", format!("Bearer {token}"));
        }
    }
    if let Some(b) = body {
        req = req.json(b);
    }
    let resp = req.send().await.map_err(|e| ClientError {
        code: "NETWORK_ERROR".into(),
        message: format!("无法连接服务器：{e}"),
        trace_id: None,
        status: None,
        retryable: true,
        field_errors: None,
    })?;
    let status = resp.status().as_u16();
    let bytes = resp.bytes().await.unwrap_or_default();
    if status >= 400 {
        return Err(parse_error(status, &bytes));
    }
    let value = if bytes.is_empty() {
        Value::Null
    } else {
        serde_json::from_slice(&bytes).unwrap_or(Value::Null)
    };
    Ok((status, value))
}

/// Sends a request, transparently refreshing the access token once on 401.
pub async fn send_authed(
    state: &AppState,
    method: &str,
    path: &str,
    body: Option<&Value>,
    query: Option<&str>,
) -> Result<Value, ClientError> {
    match send_once(state, method, path, body, query, true).await {
        Ok((_, v)) => Ok(v),
        Err(err) if err.code == "UNAUTHORIZED" => {
            crate::auth::refresh_access_token(state, true).await?;
            let (_, v) = send_once(state, method, path, body, query, true).await?;
            Ok(v)
        }
        Err(err) => Err(err),
    }
}
