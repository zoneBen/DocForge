use serde::Serialize;
use serde_json::{json, Value};

use crate::http::{send_once, ClientError};
use crate::keychain;
use crate::state::{normalize_base_url, AppState};

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AuthLoginResult {
    pub access_token: String,
    pub expires_in: i64,
    pub user: Value,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct AuthStatus {
    pub authenticated: bool,
    pub server_url: Option<String>,
}

fn parse_login(resp: &Value) -> Result<(String, Option<String>, i64, Value), ClientError> {
    let access = resp
        .get("access_token")
        .and_then(|v| v.as_str())
        .map(|s| s.to_string())
        .ok_or_else(|| ClientError::internal("登录响应缺少 access_token"))?;
    let refresh = resp
        .get("refresh_token")
        .and_then(|v| v.as_str())
        .map(|s| s.to_string());
    let expires = resp
        .get("expires_in")
        .and_then(|v| v.as_i64())
        .unwrap_or(900);
    let user = resp.get("user").cloned().unwrap_or(Value::Null);
    Ok((access, refresh, expires, user))
}

pub async fn login(
    state: &AppState,
    server_url: String,
    username: String,
    password: String,
) -> Result<AuthLoginResult, ClientError> {
    let base = normalize_base_url(&server_url)?;
    state.set_base_url(Some(base));
    state.set_access_token(None);
    let body = json!({
        "username": username,
        "password": password,
        "device_name": "DocForge Desktop"
    });
    let (_, resp) = send_once(
        state,
        "POST",
        "/api/v1/auth/login",
        Some(&body),
        None,
        false,
    )
    .await
    .inspect_err(|e| {
        // Keep the normalized URL only when the server answered (so the user can retry).
        if e.status.is_none() {
            state.set_base_url(None);
        }
    })?;
    let (access, refresh, expires, user) = parse_login(&resp)?;
    state.set_access_token(Some(access.clone()));
    keychain::save_refresh_token(refresh).await?;
    Ok(AuthLoginResult {
        access_token: access,
        expires_in: expires,
        user,
    })
}

/// Refreshes the access token using the keychain refresh token.
pub async fn refresh_access_token(state: &AppState, force: bool) -> Result<String, ClientError> {
    let _guard = state.refresh_lock.lock().await;
    if !force {
        if let Some(token) = state.access_token() {
            return Ok(token);
        }
    }
    let refresh_token = keychain::load_refresh_token()
        .await?
        .ok_or_else(|| ClientError::new("UNAUTHORIZED", "登录已失效，请重新登录"))?;
    let body = json!({ "refresh_token": refresh_token, "device_name": "DocForge Desktop" });
    let result = send_once(
        state,
        "POST",
        "/api/v1/auth/refresh",
        Some(&body),
        None,
        false,
    )
    .await;
    match result {
        Ok((_, resp)) => {
            let (access, refresh, _, _) = parse_login(&resp)?;
            state.set_access_token(Some(access.clone()));
            keychain::save_refresh_token(refresh).await?;
            Ok(access)
        }
        Err(err) => {
            if err.code == "UNAUTHORIZED" {
                state.set_access_token(None);
                let _ = keychain::save_refresh_token(None).await;
            }
            Err(err)
        }
    }
}

pub async fn logout(state: &AppState) -> Result<(), ClientError> {
    if let Ok(Some(refresh_token)) = keychain::load_refresh_token().await {
        let body = json!({ "refresh_token": refresh_token });
        let _ = send_once(
            state,
            "POST",
            "/api/v1/auth/logout",
            Some(&body),
            None,
            false,
        )
        .await;
    }
    state.set_access_token(None);
    let _ = keychain::save_refresh_token(None).await;
    Ok(())
}

pub async fn status(state: &AppState, server_url: Option<String>) -> AuthStatus {
    if let Some(raw) = server_url {
        if let Ok(base) = normalize_base_url(&raw) {
            if state.base_url().is_none() {
                state.set_base_url(Some(base));
            }
        }
    }
    let has_refresh = keychain::load_refresh_token()
        .await
        .ok()
        .flatten()
        .is_some();
    AuthStatus {
        authenticated: state.base_url().is_some() && has_refresh,
        server_url: state.base_url(),
    }
}
