use crate::state::ClientError;

const SERVICE: &str = "com.docforge.app.desktop";
const ACCOUNT: &str = "refresh_token";

fn entry() -> Result<keyring::Entry, ClientError> {
    keyring::Entry::new(SERVICE, ACCOUNT)
        .map_err(|e| ClientError::internal(format!("无法访问系统凭据存储: {e}")))
}

fn save_blocking(token: String) -> Result<(), ClientError> {
    let e = entry()?;
    e.set_password(&token)
        .map_err(|err| ClientError::internal(format!("保存登录凭据失败: {err}")))
}

fn load_blocking() -> Result<Option<String>, ClientError> {
    let e = entry()?;
    match e.get_password() {
        Ok(v) if !v.is_empty() => Ok(Some(v)),
        Ok(_) => Ok(None),
        Err(keyring::Error::NoEntry) => Ok(None),
        Err(err) => Err(ClientError::internal(format!("读取登录凭据失败: {err}"))),
    }
}

fn delete_blocking() -> Result<(), ClientError> {
    let e = entry()?;
    match e.delete_credential() {
        Ok(()) => Ok(()),
        Err(keyring::Error::NoEntry) => Ok(()),
        Err(err) => Err(ClientError::internal(format!("清除登录凭据失败: {err}"))),
    }
}

pub async fn save_refresh_token(token: Option<String>) -> Result<(), ClientError> {
    tokio::task::spawn_blocking(move || match token {
        Some(v) => save_blocking(v),
        None => delete_blocking(),
    })
    .await
    .map_err(|e| ClientError::internal(format!("凭据存储任务失败: {e}")))?
}

pub async fn load_refresh_token() -> Result<Option<String>, ClientError> {
    tokio::task::spawn_blocking(load_blocking)
        .await
        .map_err(|e| ClientError::internal(format!("凭据存储任务失败: {e}")))?
}
