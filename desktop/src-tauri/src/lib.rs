mod auth;
mod http;
mod keychain;
mod state;

use std::path::PathBuf;
use std::process::Command;
use std::sync::atomic::{AtomicU32, Ordering};

use base64::Engine;
use serde::Serialize;
use serde_json::Value;
use tauri::Manager;

use state::{AppState, ClientError};

static TEMP_SEQUENCE: AtomicU32 = AtomicU32::new(0);

#[tauri::command]
async fn auth_login(
    state: tauri::State<'_, AppState>,
    server_url: String,
    username: String,
    password: String,
) -> Result<auth::AuthLoginResult, ClientError> {
    auth::login(&state, server_url, username, password).await
}

#[tauri::command]
async fn auth_logout(state: tauri::State<'_, AppState>) -> Result<(), ClientError> {
    auth::logout(&state).await
}

#[tauri::command]
async fn auth_refresh(
    state: tauri::State<'_, AppState>,
    force: Option<bool>,
) -> Result<String, ClientError> {
    auth::refresh_access_token(&state, force.unwrap_or(true)).await
}

#[tauri::command]
async fn auth_status(
    state: tauri::State<'_, AppState>,
    server_url: Option<String>,
) -> Result<auth::AuthStatus, ClientError> {
    Ok(auth::status(&state, server_url).await)
}

#[tauri::command]
async fn api_request(
    state: tauri::State<'_, AppState>,
    method: String,
    path: String,
    body: Option<Value>,
    query: Option<String>,
) -> Result<Value, ClientError> {
    http::send_authed(&state, &method, &path, body.as_ref(), query.as_deref()).await
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct DownloadPayload {
    base64: String,
    content_type: String,
}

#[tauri::command]
async fn api_download(
    state: tauri::State<'_, AppState>,
    path: String,
    body: Option<Value>,
) -> Result<DownloadPayload, ClientError> {
    http::validate_api_path(&path)?;
    let base = state
        .base_url()
        .ok_or_else(|| ClientError::new("SERVER_NOT_CONFIGURED", "请先配置服务器地址"))?;
    let url = http::build_url(&base, &path, None);
    let mut attempt = 0;
    loop {
        attempt += 1;
        let mut req = match &body {
            Some(b) => state.http.post(&url).json(b),
            None => state.http.get(&url),
        }
        .header("X-Client", "docforge-desktop")
        .header("Accept", "application/pdf");
        if let Some(token) = state.access_token() {
            req = req.header("Authorization", format!("Bearer {token}"));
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
        let content_type = resp
            .headers()
            .get(reqwest::header::CONTENT_TYPE)
            .and_then(|v| v.to_str().ok())
            .unwrap_or("application/octet-stream")
            .to_string();
        let bytes = resp.bytes().await.unwrap_or_default();
        if status == 401 && attempt == 1 {
            auth::refresh_access_token(&state, true).await?;
            continue;
        }
        if status >= 400 {
            return Err(http::parse_error(status, &bytes));
        }
        return Ok(DownloadPayload {
            base64: base64::engine::general_purpose::STANDARD.encode(&bytes),
            content_type,
        });
    }
}

#[tauri::command]
async fn api_upload(
    state: tauri::State<'_, AppState>,
    path: String,
    kind: String,
    file_name: String,
    mime: String,
    base64_data: String,
) -> Result<Value, ClientError> {
    http::validate_api_path(&path)?;
    let bytes = base64::engine::general_purpose::STANDARD
        .decode(base64_data.trim())
        .map_err(|_| ClientError::new("VALIDATION_FAILED", "文件数据不是有效的 Base64"))?;
    let base = state
        .base_url()
        .ok_or_else(|| ClientError::new("SERVER_NOT_CONFIGURED", "请先配置服务器地址"))?;
    let url = http::build_url(&base, &path, None);
    let mut attempt = 0;
    loop {
        attempt += 1;
        let part = reqwest::multipart::Part::bytes(bytes.clone())
            .file_name(file_name.clone())
            .mime_str(if mime.is_empty() {
                "application/octet-stream"
            } else {
                &mime
            })
            .map_err(|_| ClientError::new("VALIDATION_FAILED", "文件类型无效"))?;
        let form = reqwest::multipart::Form::new()
            .part("file", part)
            .text("kind", kind.clone());
        let mut req = state
            .http
            .post(&url)
            .header("X-Client", "docforge-desktop")
            .header("Accept", "application/json")
            .multipart(form);
        if let Some(token) = state.access_token() {
            req = req.header("Authorization", format!("Bearer {token}"));
        }
        let resp = req.send().await.map_err(|e| ClientError {
            code: "NETWORK_ERROR".into(),
            message: format!("上传失败：{e}"),
            trace_id: None,
            status: None,
            retryable: true,
            field_errors: None,
        })?;
        let status = resp.status().as_u16();
        let body = resp.bytes().await.unwrap_or_default();
        if status == 401 && attempt == 1 {
            auth::refresh_access_token(&state, true).await?;
            continue;
        }
        if status >= 400 {
            return Err(http::parse_error(status, &body));
        }
        return Ok(if body.is_empty() {
            Value::Null
        } else {
            serde_json::from_slice(&body).unwrap_or(Value::Null)
        });
    }
}

// ---- PDF helpers ----

fn decode_pdf_base64(pdf_base64: &str) -> Result<Vec<u8>, String> {
    let compact: String = pdf_base64.chars().filter(|c| !c.is_whitespace()).collect();
    if compact.is_empty() {
        return Err("PDF 数据为空".into());
    }
    let bytes = base64::engine::general_purpose::STANDARD
        .decode(&compact)
        .map_err(|_| "PDF 数据不是有效的 Base64".to_string())?;
    if !looks_like_pdf(&bytes) {
        return Err("文件内容不是有效的 PDF".into());
    }
    Ok(bytes)
}

fn looks_like_pdf(bytes: &[u8]) -> bool {
    let limit = bytes.len().min(1024);
    bytes[..limit].windows(5).any(|w| w == b"%PDF-")
}

fn sanitize_pdf_file_name(name: &str) -> String {
    let base = name.rsplit(['/', '\\']).next().unwrap_or(name);
    let replaced: String = base
        .chars()
        .map(|c| match c {
            '<' | '>' | ':' | '"' | '|' | '?' | '*' => '_',
            c if c.is_control() => '_',
            c => c,
        })
        .collect();
    let trimmed = replaced.trim().trim_matches('.').trim();
    let mut out: String = trimmed.chars().take(120).collect();
    if out.is_empty() {
        out = "document".into();
    }
    if !out.to_lowercase().ends_with(".pdf") {
        out.push_str(".pdf");
    }
    out
}

fn temp_pdf_path(file_name: &str) -> PathBuf {
    let seq = TEMP_SEQUENCE.fetch_add(1, Ordering::Relaxed);
    let nanos = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .map(|d| d.as_nanos())
        .unwrap_or(0);
    let name = format!(
        "docforge-{}-{}-{}-{}",
        std::process::id(),
        nanos,
        seq,
        sanitize_pdf_file_name(file_name)
    );
    std::env::temp_dir().join(name)
}

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

#[cfg(windows)]
fn powershell(script: &str) -> Command {
    use std::os::windows::process::CommandExt;
    let mut cmd = Command::new("powershell.exe");
    cmd.args([
        "-NoLogo",
        "-NoProfile",
        "-STA",
        "-NonInteractive",
        "-ExecutionPolicy",
        "Bypass",
        "-Command",
        script,
    ]);
    cmd.creation_flags(CREATE_NO_WINDOW);
    cmd
}

#[cfg(windows)]
fn ps_quote(value: &str) -> String {
    format!("'{}'", value.replace('\'', "''"))
}

#[cfg(windows)]
fn choose_save_path(suggested: &str) -> Result<Option<PathBuf>, String> {
    let script = format!(
        "[Console]::OutputEncoding = [System.Text.Encoding]::UTF8; \
         Add-Type -AssemblyName System.Windows.Forms | Out-Null; \
         $dialog = New-Object System.Windows.Forms.SaveFileDialog; \
         $dialog.Filter = 'PDF 文件 (*.pdf)|*.pdf'; \
         $dialog.DefaultExt = 'pdf'; \
         $dialog.FileName = {}; \
         if ($dialog.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) {{ [Console]::Out.Write($dialog.FileName) }} else {{ exit 2 }}",
        ps_quote(suggested)
    );
    let output = powershell(&script)
        .output()
        .map_err(|e| format!("无法打开保存对话框：{e}"))?;
    if output.status.code() == Some(2) {
        return Ok(None);
    }
    if !output.status.success() {
        return Err(format!(
            "保存对话框失败：{}",
            String::from_utf8_lossy(&output.stderr).trim()
        ));
    }
    let path = String::from_utf8_lossy(&output.stdout).trim().to_string();
    if path.is_empty() {
        Ok(None)
    } else {
        Ok(Some(PathBuf::from(path)))
    }
}

#[cfg(not(windows))]
fn choose_save_path(_suggested: &str) -> Result<Option<PathBuf>, String> {
    Err("当前系统请使用系统打印对话框另存为 PDF".into())
}

fn with_pdf_extension(path: PathBuf) -> PathBuf {
    let has_pdf = path
        .extension()
        .and_then(|e| e.to_str())
        .map(|e| e.eq_ignore_ascii_case("pdf"))
        .unwrap_or(false);
    if has_pdf {
        return path;
    }
    let mut raw = path.into_os_string();
    raw.push(".pdf");
    PathBuf::from(raw)
}

#[tauri::command]
async fn save_pdf(pdf_base64: String, file_name: String) -> Result<Option<String>, ClientError> {
    tauri::async_runtime::spawn_blocking(move || -> Result<Option<String>, String> {
        let bytes = decode_pdf_base64(&pdf_base64)?;
        let suggested = sanitize_pdf_file_name(&file_name);
        match choose_save_path(&suggested)? {
            Some(path) => {
                let dest = with_pdf_extension(path);
                std::fs::write(&dest, &bytes).map_err(|e| format!("写入 PDF 失败：{e}"))?;
                Ok(Some(dest.to_string_lossy().into_owned()))
            }
            None => Ok(None),
        }
    })
    .await
    .map_err(|e| ClientError::internal(format!("保存 PDF 任务失败：{e}")))?
    .map_err(ClientError::internal)
}

#[tauri::command]
async fn open_pdf(pdf_base64: String, file_name: String) -> Result<(), ClientError> {
    tauri::async_runtime::spawn_blocking(move || -> Result<(), String> {
        let bytes = decode_pdf_base64(&pdf_base64)?;
        let path = temp_pdf_path(&file_name);
        std::fs::write(&path, &bytes).map_err(|e| format!("写入临时 PDF 失败：{e}"))?;
        open_file_detached(&path)
    })
    .await
    .map_err(|e| ClientError::internal(format!("打开 PDF 任务失败：{e}")))?
    .map_err(ClientError::internal)
}

#[cfg(windows)]
fn open_file_detached(path: &std::path::Path) -> Result<(), String> {
    let script = format!(
        "try {{ Start-Process -FilePath {} -ErrorAction Stop }} catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}",
        ps_quote(&path.to_string_lossy())
    );
    let output = powershell(&script)
        .output()
        .map_err(|e| format!("无法打开 PDF：{e}"))?;
    if output.status.success() {
        Ok(())
    } else {
        let _ = std::fs::remove_file(path);
        Err(format!(
            "无法打开 PDF：{}",
            String::from_utf8_lossy(&output.stderr).trim()
        ))
    }
}

#[cfg(target_os = "macos")]
fn open_file_detached(path: &std::path::Path) -> Result<(), String> {
    Command::new("open")
        .arg(path)
        .spawn()
        .map(|_| ())
        .map_err(|e| format!("无法打开 PDF：{e}"))
}

#[cfg(all(unix, not(target_os = "macos")))]
fn open_file_detached(path: &std::path::Path) -> Result<(), String> {
    Command::new("xdg-open")
        .arg(path)
        .spawn()
        .map(|_| ())
        .map_err(|e| format!("无法打开 PDF：{e}"))
}

#[tauri::command]
async fn print_pdf(
    pdf_base64: String,
    file_name: String,
    printer: Option<String>,
) -> Result<(), ClientError> {
    tauri::async_runtime::spawn_blocking(move || -> Result<(), String> {
        let bytes = decode_pdf_base64(&pdf_base64)?;
        let path = temp_pdf_path(&file_name);
        std::fs::write(&path, &bytes).map_err(|e| format!("写入临时 PDF 失败：{e}"))?;
        print_file(&path, printer.as_deref())
    })
    .await
    .map_err(|e| ClientError::internal(format!("打印任务失败：{e}")))?
    .map_err(ClientError::internal)
}

#[cfg(windows)]
fn print_file(path: &std::path::Path, printer: Option<&str>) -> Result<(), String> {
    let file = ps_quote(&path.to_string_lossy());
    let script = match printer {
        Some(p) if !p.trim().is_empty() => format!(
            "try {{ Start-Process -FilePath {file} -Verb PrintTo -ArgumentList @({}) -ErrorAction Stop }} catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}",
            ps_quote(p.trim())
        ),
        _ => format!(
            "try {{ Start-Process -FilePath {file} -Verb Print -ErrorAction Stop }} catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}"
        ),
    };
    let output = powershell(&script)
        .output()
        .map_err(|e| format!("无法启动打印：{e}"))?;
    if output.status.success() {
        Ok(())
    } else {
        Err(format!(
            "无法调用系统打印：{}（可改用「打开」后在阅读器中打印）",
            String::from_utf8_lossy(&output.stderr).trim()
        ))
    }
}

#[cfg(not(windows))]
fn print_file(path: &std::path::Path, printer: Option<&str>) -> Result<(), String> {
    let mut cmd = Command::new("lp");
    if let Some(p) = printer {
        if !p.trim().is_empty() {
            cmd.arg("-d").arg(p.trim());
        }
    }
    cmd.arg(path);
    let status = cmd.status().map_err(|e| format!("无法调用系统打印：{e}"))?;
    if status.success() {
        Ok(())
    } else {
        Err("打印命令执行失败".into())
    }
}

#[tauri::command]
async fn list_printers() -> Result<Vec<String>, ClientError> {
    tauri::async_runtime::spawn_blocking(query_printers)
        .await
        .map_err(|e| ClientError::internal(format!("获取打印机失败：{e}")))?
        .map_err(ClientError::internal)
}

#[cfg(windows)]
fn query_printers() -> Result<Vec<String>, String> {
    let output = powershell("Get-Printer | Select-Object -ExpandProperty Name")
        .output()
        .map_err(|e| format!("无法获取打印机列表：{e}"))?;
    if !output.status.success() {
        return Err("无法获取打印机列表".into());
    }
    let raw = String::from_utf8_lossy(&output.stdout);
    let mut names: Vec<String> = raw
        .lines()
        .map(|l| l.trim().to_string())
        .filter(|l| !l.is_empty())
        .collect();
    names.sort();
    names.dedup();
    Ok(names)
}

#[cfg(not(windows))]
fn query_printers() -> Result<Vec<String>, String> {
    let output = Command::new("lpstat")
        .arg("-a")
        .output()
        .map_err(|e| format!("无法获取打印机列表：{e}"))?;
    let raw = String::from_utf8_lossy(&output.stdout);
    Ok(raw
        .lines()
        .filter_map(|l| l.split_whitespace().next().map(|s| s.to_string()))
        .collect())
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct SystemInfo {
    name: String,
    version: String,
    tauri_version: String,
    os: String,
    arch: String,
    debug: bool,
}

#[tauri::command]
fn system_info() -> SystemInfo {
    SystemInfo {
        name: "DocForge".into(),
        version: env!("CARGO_PKG_VERSION").into(),
        tauri_version: tauri::VERSION.into(),
        os: std::env::consts::OS.into(),
        arch: std::env::consts::ARCH.into(),
        debug: cfg!(debug_assertions),
    }
}

#[cfg_attr(mobile, tauri::mobile_entry_point)]
pub fn run() {
    tauri::Builder::default()
        .setup(|app| {
            app.manage(AppState::new());
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            auth_login,
            auth_logout,
            auth_refresh,
            auth_status,
            api_request,
            api_download,
            api_upload,
            save_pdf,
            open_pdf,
            print_pdf,
            list_printers,
            system_info
        ])
        .run(tauri::generate_context!())
        .expect("error while running DocForge desktop");
}
