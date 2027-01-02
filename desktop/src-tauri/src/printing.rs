//! Local printing: printer enumeration, paper form enumeration and SumatraPDF
//! dispatch with paper selection. Mirrors StockForge's tested implementation:
//! SumatraPDF receives `-print-settings "paper=<Form>,<orientation>,noscale,
//! monochrome,disable-auto-rotation"` so named Windows print forms and custom
//! fan-fold sizes (241x140 etc.) print upright without driver surprises.

#[cfg(windows)]
use std::path::PathBuf;
use std::process::Command;

#[cfg(any(windows, test))]
use serde::Deserialize;
use serde::Serialize;

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PrinterInfo {
    pub name: String,
    pub is_default: bool,
}

#[derive(Debug, Clone, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct PaperForm {
    pub name: String,
    pub width_mm: f64,
    pub height_mm: f64,
}

#[cfg(any(windows, test))]
const PAPER_TOL_MM: f64 = 2.0;

#[cfg(any(windows, test))]
fn approx_mm(a: f64, b: f64) -> bool {
    (a - b).abs() <= PAPER_TOL_MM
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
fn run_powershell(script: &str, extra_env: Option<(&str, &str)>) -> Result<Vec<u8>, String> {
    let mut command = powershell(script);
    if let Some((key, value)) = extra_env {
        command.env(key, value);
    }
    let output = command
        .output()
        .map_err(|e| format!("PowerShell 执行失败：{e}"))?;
    if !output.status.success() {
        return Err(format!(
            "PowerShell 执行失败：{}",
            String::from_utf8_lossy(&output.stderr).trim()
        ));
    }
    Ok(output.stdout)
}

// ---- printer enumeration ----

/// Fixed PowerShell program (no caller input) that lists GDI-installed printers
/// with the default printer flagged. Uses System.Drawing's InstalledPrinters
/// because GDI/SumatraPDF only accept those connection names.
#[cfg(windows)]
const WINDOWS_PRINTER_SCRIPT: &str = r#"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$defaultName = ''
try {
  $default = Get-CimInstance Win32_Printer -Filter "Default=True" -ErrorAction Stop | Select-Object -First 1
  if ($default) { $defaultName = [string]$default.Name }
} catch {}
$printers = @()
try {
  $printers = @([System.Drawing.Printing.PrinterSettings]::InstalledPrinters | ForEach-Object { [string]$_ })
} catch {}
if ($printers.Count -eq 0) {
  try {
    $printers = @(Get-CimInstance Win32_Printer -ErrorAction Stop | ForEach-Object { [string]$_.Name })
  } catch {}
}
$rows = @($printers | ForEach-Object { [pscustomobject]@{ name = $_; isDefault = ($_ -eq $defaultName) } })
if ($rows.Count -eq 0) { '[]' } else { $rows | ConvertTo-Json -Compress }
"#;

#[cfg(any(windows, test))]
#[derive(Debug, Deserialize)]
struct RawPrinter {
    name: String,
    #[serde(default, rename = "isDefault", alias = "is_default")]
    is_default: bool,
}

pub fn list_printers_blocking() -> Result<Vec<PrinterInfo>, String> {
    #[cfg(windows)]
    {
        let mk_err = |e: String| format!("无法获取打印机列表：{e}");
        let out = run_powershell(WINDOWS_PRINTER_SCRIPT, None).map_err(mk_err)?;
        Ok(decode_printers(&out))
    }
    #[cfg(not(windows))]
    {
        Ok(list_unix_printers())
    }
}

#[cfg(any(windows, test))]
fn decode_printers(raw: &[u8]) -> Vec<PrinterInfo> {
    let trimmed = String::from_utf8_lossy(raw);
    let trimmed = trimmed.trim();
    if trimmed.is_empty() {
        return Vec::new();
    }
    let rows: Vec<RawPrinter> = if trimmed.starts_with('[') {
        match serde_json::from_str(trimmed) {
            Ok(v) => v,
            Err(_) => return Vec::new(),
        }
    } else {
        match serde_json::from_str::<RawPrinter>(trimmed) {
            Ok(v) => vec![v],
            Err(_) => return Vec::new(),
        }
    };
    let mut seen = std::collections::HashSet::new();
    let mut out = Vec::new();
    for row in rows {
        let name = row.name.trim().to_string();
        if name.is_empty() || !seen.insert(name.clone()) {
            continue;
        }
        out.push(PrinterInfo {
            name,
            is_default: row.is_default,
        });
    }
    out.sort_by(|a, b| {
        b.is_default
            .cmp(&a.is_default)
            .then_with(|| a.name.cmp(&b.name))
    });
    out
}

#[cfg(not(windows))]
fn list_unix_printers() -> Vec<PrinterInfo> {
    let output = match Command::new("lpstat").arg("-a").output() {
        Ok(o) => o,
        Err(_) => return Vec::new(),
    };
    let raw = String::from_utf8_lossy(&output.stdout);
    let default_name = Command::new("lpstat")
        .arg("-d")
        .output()
        .ok()
        .map(|o| String::from_utf8_lossy(&o.stdout).trim().to_string())
        .and_then(|line| {
            line.rsplit([':', '：'])
                .next()
                .map(|s| s.trim().to_string())
        })
        .unwrap_or_default();
    let mut out: Vec<PrinterInfo> = raw
        .lines()
        .filter_map(|line| {
            let name = line.split_whitespace().next()?.trim().to_string();
            if name.is_empty() {
                return None;
            }
            let is_default = name == default_name;
            Some(PrinterInfo { name, is_default })
        })
        .collect();
    out.sort_by(|a, b| {
        b.is_default
            .cmp(&a.is_default)
            .then_with(|| a.name.cmp(&b.name))
    });
    out
}

// ---- paper forms ----

#[cfg(windows)]
const WINDOWS_FORMS_SCRIPT: &str = r#"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
$base = 'HKLM:\SYSTEM\CurrentControlSet\Control\Print\Forms'
if (Test-Path $base) {
  @(Get-ChildItem $base -ErrorAction Stop | ForEach-Object { [string]$_.PSChildName }) | ConvertTo-Json -Compress
} else { '[]' }
"#;

#[cfg(windows)]
const PRINTER_FORMS_SCRIPT: &str = r#"[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Add-Type -AssemblyName System.Drawing
$name = $env:DOCFORGE_PRINTER_NAME
if ([string]::IsNullOrWhiteSpace($name)) { '[]'; exit }
$settings = New-Object System.Drawing.Printing.PrinterSettings
$settings.PrinterName = $name
if (-not $settings.IsValid) { '[]'; exit }
@($settings.PaperSizes | ForEach-Object {
  [PSCustomObject]@{ name = [string]$_.PaperName; width = [double]$_.Width; height = [double]$_.Height }
}) | ConvertTo-Json -Compress
"#;

fn standard_paper_forms() -> Vec<PaperForm> {
    vec![
        PaperForm {
            name: "A3".into(),
            width_mm: 297.0,
            height_mm: 420.0,
        },
        PaperForm {
            name: "A4".into(),
            width_mm: 210.0,
            height_mm: 297.0,
        },
        PaperForm {
            name: "A5".into(),
            width_mm: 148.0,
            height_mm: 210.0,
        },
        PaperForm {
            name: "Letter".into(),
            width_mm: 215.9,
            height_mm: 279.4,
        },
        PaperForm {
            name: "Legal".into(),
            width_mm: 215.9,
            height_mm: 355.6,
        },
    ]
}

#[cfg(windows)]
#[derive(Debug, Deserialize)]
struct RawPrinterForm {
    name: String,
    width: f64,
    height: f64,
}

pub fn list_papers_blocking(printer: Option<&str>) -> Vec<PaperForm> {
    let mut forms: Vec<PaperForm> = Vec::new();
    #[cfg(windows)]
    {
        let printer_name = printer.unwrap_or("").trim();
        // Driver-exposed paper sizes win over same-named global forms.
        if !printer_name.is_empty() {
            if let Ok(out) = run_powershell(
                PRINTER_FORMS_SCRIPT,
                Some(("DOCFORGE_PRINTER_NAME", printer_name)),
            ) {
                forms.extend(decode_printer_forms(&out));
            }
        }
        if let Ok(out) = run_powershell(WINDOWS_FORMS_SCRIPT, None) {
            forms.extend(decode_global_forms(&out));
        }
    }
    #[cfg(not(windows))]
    {
        let _ = printer;
    }
    forms.extend(standard_paper_forms());
    merge_forms(forms)
}

#[cfg(windows)]
fn decode_printer_forms(raw: &[u8]) -> Vec<PaperForm> {
    let text = String::from_utf8_lossy(raw);
    let trimmed = text.trim();
    if trimmed.is_empty() || trimmed == "[]" || trimmed == "null" {
        return Vec::new();
    }
    let rows: Vec<RawPrinterForm> = if trimmed.starts_with('[') {
        match serde_json::from_str(trimmed) {
            Ok(v) => v,
            Err(_) => return Vec::new(),
        }
    } else {
        match serde_json::from_str::<RawPrinterForm>(trimmed) {
            Ok(v) => vec![v],
            Err(_) => return Vec::new(),
        }
    };
    let mut out = Vec::new();
    for row in rows {
        let name = row.name.trim().to_string();
        if name.is_empty() || row.width <= 0.0 || row.height <= 0.0 {
            continue;
        }
        // System.Drawing reports hundredths of an inch.
        out.push(PaperForm {
            name,
            width_mm: round_mm(row.width * 0.254),
            height_mm: round_mm(row.height * 0.254),
        });
    }
    out
}

#[cfg(windows)]
fn round_mm(value: f64) -> f64 {
    (value * 10.0 + 0.5).floor() / 10.0
}

#[cfg(any(windows, test))]
fn decode_global_forms(raw: &[u8]) -> Vec<PaperForm> {
    let text = String::from_utf8_lossy(raw);
    let trimmed = text.trim();
    if trimmed.is_empty() {
        return Vec::new();
    }
    let names: Vec<String> = if trimmed.starts_with('[') {
        match serde_json::from_str(trimmed) {
            Ok(v) => v,
            Err(_) => return Vec::new(),
        }
    } else {
        match serde_json::from_str::<String>(trimmed) {
            Ok(v) => vec![v],
            Err(_) => return Vec::new(),
        }
    };
    let re =
        regex::Regex::new(r"(?i)(\d+(?:\.\d+)?)\s*(?:mm|毫米|公厘)?\s*[*x×-]\s*(\d+(?:\.\d+)?)")
            .unwrap();
    let mut out = Vec::new();
    for name in names {
        let name = name.trim().to_string();
        if name.is_empty() {
            continue;
        }
        // Dimension-bearing form names such as "241*140" or "241 x 140 毫米".
        // Inch-based names parse as tiny values below and are dropped.
        let Some(caps) = re.captures(&name) else {
            continue;
        };
        let (Some(w), Some(h)) = (
            caps.get(1).and_then(|m| m.as_str().parse::<f64>().ok()),
            caps.get(2).and_then(|m| m.as_str().parse::<f64>().ok()),
        ) else {
            continue;
        };
        if w < 20.0 || h < 20.0 || w > 600.0 || h > 1000.0 {
            continue;
        }
        out.push(PaperForm {
            name,
            width_mm: w,
            height_mm: h,
        });
    }
    out
}

fn merge_forms(forms: Vec<PaperForm>) -> Vec<PaperForm> {
    let mut seen = std::collections::HashSet::new();
    let mut out = Vec::new();
    for form in forms {
        let name = form.name.trim().to_string();
        if name.is_empty() {
            continue;
        }
        if !seen.insert(name.to_lowercase()) {
            continue;
        }
        out.push(PaperForm { name, ..form });
    }
    out.sort_by_key(|p| p.name.to_lowercase());
    out
}

#[cfg(windows)]
fn find_form<'a>(forms: &'a [PaperForm], name: &str) -> Option<&'a PaperForm> {
    let want = name.trim();
    forms
        .iter()
        .find(|f| f.name.trim().eq_ignore_ascii_case(want))
}

// ---- PDF page size (MediaBox mm) ----

/// Reads the first page's MediaBox (millimetres) from raw PDF bytes.
#[cfg(any(windows, test))]
pub fn pdf_page_size_mm(bytes: &[u8]) -> Option<(f64, f64)> {
    let limit = bytes.len().min(2_000_000);
    let text = String::from_utf8_lossy(&bytes[..limit]);
    let idx = text.find("/MediaBox")?;
    let after = &text[idx + "/MediaBox".len()..];
    let start = after.find('[')?;
    let rel_end = after[start..].find(']')?;
    let nums: Vec<f64> = after[start + 1..start + rel_end]
        .split_whitespace()
        .filter_map(|s| s.parse::<f64>().ok())
        .collect();
    if nums.len() < 4 {
        return None;
    }
    let w = (nums[2] - nums[0]).abs();
    let h = (nums[3] - nums[1]).abs();
    if w <= 0.0 || h <= 0.0 {
        return None;
    }
    Some((w * 25.4 / 72.0, h * 25.4 / 72.0))
}

// ---- print settings ----

#[cfg(any(windows, test))]
fn is_impact_form_paper(width_mm: f64, height_mm: f64) -> bool {
    let is_roll_width = |v: f64| {
        approx_mm(v, 210.0) || approx_mm(v, 241.0) || approx_mm(v, 345.0) || approx_mm(v, 381.0)
    };
    let is_feed_length = |v: f64| approx_mm(v, 279.4) || approx_mm(v, 140.0) || approx_mm(v, 93.0);
    (is_roll_width(width_mm) && is_feed_length(height_mm))
        || (is_roll_width(height_mm) && is_feed_length(width_mm))
}

#[cfg(any(windows, test))]
fn format_mm(value: f64) -> String {
    let rounded = (value * 10.0).round() / 10.0;
    if (rounded - rounded.round()).abs() < f64::EPSILON {
        format!("{}", rounded.round() as i64)
    } else {
        format!("{rounded}")
    }
}

#[cfg(windows)]
fn match_form(forms: &[PaperForm], width_mm: f64, height_mm: f64) -> Option<(&PaperForm, bool)> {
    for form in forms {
        if form.name.contains(',') || form.name.contains('=') {
            continue;
        }
        if approx_mm(form.width_mm, width_mm) && approx_mm(form.height_mm, height_mm) {
            return Some((form, true));
        }
        if approx_mm(form.width_mm, height_mm) && approx_mm(form.height_mm, width_mm) {
            return Some((form, false));
        }
    }
    None
}

/// Builds the SumatraPDF `-print-settings` value. `Ok(None)` means "let the
/// driver decide" (non-impact paper with no explicit selection).
#[cfg(windows)]
pub fn build_print_settings(
    pdf_mm: Option<(f64, f64)>,
    printer: &str,
    paper: &str,
) -> Result<Option<String>, String> {
    let paper = paper.trim();
    let printer_opt = if printer.trim().is_empty() {
        None
    } else {
        Some(printer.trim())
    };
    if !paper.is_empty() {
        let forms = list_papers_blocking(printer_opt);
        let Some(form) = find_form(&forms, paper) else {
            let names: Vec<String> = forms.iter().map(|f| f.name.clone()).collect();
            let available = if names.is_empty() {
                "未读取到".to_string()
            } else {
                names.join("、")
            };
            return Err(format!(
                "打印纸张「{paper}」已不存在或已改名。当前可用纸张：{available}。请在打印设置中重新选择纸张，或重新创建该纸张规格。"
            ));
        };
        let orientation = match pdf_mm {
            Some((w, h))
                if approx_mm(form.width_mm, h)
                    && approx_mm(form.height_mm, w)
                    && !(approx_mm(form.width_mm, w) && approx_mm(form.height_mm, h)) =>
            {
                "landscape"
            }
            _ => "portrait",
        };
        return Ok(Some(format!(
            "paper={},{},noscale,monochrome,disable-auto-rotation",
            form.name, orientation
        )));
    }
    let Some((w, h)) = pdf_mm else {
        return Ok(None);
    };
    if !is_impact_form_paper(w, h) {
        return Ok(None);
    }
    let forms = list_papers_blocking(printer_opt);
    if let Some((form, portrait)) = match_form(&forms, w, h) {
        let orientation = if portrait { "portrait" } else { "landscape" };
        return Ok(Some(format!(
            "paper={},{},noscale,monochrome,disable-auto-rotation",
            form.name, orientation
        )));
    }
    let short = w.min(h);
    let long = w.max(h);
    let orientation = if w > h { "landscape" } else { "portrait" };
    Ok(Some(format!(
        "paper={}mm x {}mm,{},noscale,monochrome,disable-auto-rotation",
        format_mm(short),
        format_mm(long),
        orientation
    )))
}

// ---- SumatraPDF dispatch ----

#[cfg(windows)]
fn resolve_sumatra() -> Option<PathBuf> {
    let mut candidates: Vec<PathBuf> = Vec::new();
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            candidates.push(dir.join("SumatraPDF.exe"));
            candidates.push(dir.join("..").join("bin").join("SumatraPDF.exe"));
            candidates.push(dir.join("tools").join("SumatraPDF.exe"));
        }
    }
    if let Ok(pf) = std::env::var("ProgramFiles") {
        candidates.push(
            PathBuf::from(pf)
                .join("DocForge")
                .join("bin")
                .join("SumatraPDF.exe"),
        );
    }
    for candidate in &candidates {
        if candidate.is_file() {
            return Some(candidate.clone());
        }
    }
    if let Ok(path_var) = std::env::var("PATH") {
        for dir in std::env::split_paths(&path_var) {
            for name in ["SumatraPDF.exe", "SumatraPDF"] {
                let p = dir.join(name);
                if p.is_file() {
                    return Some(p);
                }
            }
        }
    }
    None
}

/// Sends one PDF file to the printer. `paper` is a Windows print form name
/// (empty = auto: impact forms matched by size, otherwise driver default).
#[cfg(windows)]
pub fn send_to_printer(file: &str, printer: &str, paper: &str) -> Result<(), String> {
    let pdf_mm = std::fs::read(file).ok().and_then(|b| pdf_page_size_mm(&b));
    let settings = build_print_settings(pdf_mm, printer, paper)?;
    if let Some(sumatra) = resolve_sumatra() {
        let mut cmd = Command::new(&sumatra);
        cmd.arg("-silent").arg("-exit-when-done");
        if printer.trim().is_empty() {
            cmd.arg("-print-to-default");
        } else {
            cmd.arg("-print-to").arg(printer.trim());
        }
        if let Some(settings) = settings {
            cmd.arg("-print-settings").arg(settings);
        }
        cmd.arg(file);
        let output = cmd
            .output()
            .map_err(|e| format!("无法启动 SumatraPDF 打印：{e}"))?;
        if output.status.success() {
            return Ok(());
        }
        let stderr = String::from_utf8_lossy(&output.stderr);
        let stdout = String::from_utf8_lossy(&output.stdout);
        let detail = if !stderr.trim().is_empty() {
            stderr
        } else {
            stdout
        };
        return Err(format!(
            "SumatraPDF 打印失败（退出码 {}）：{}",
            output.status.code().unwrap_or(-1),
            detail.trim()
        ));
    }
    // Fallback: system shell print verb (no paper selection).
    fallback_print(file, printer)
}

#[cfg(windows)]
fn fallback_print(file: &str, printer: &str) -> Result<(), String> {
    let quoted_file = format!("'{}'", file.replace('\'', "''"));
    let script = if printer.trim().is_empty() {
        format!(
            "try {{ Start-Process -FilePath {quoted_file} -Verb Print -ErrorAction Stop }} catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}"
        )
    } else {
        let quoted_printer = format!("'{}'", printer.trim().replace('\'', "''"));
        format!(
            "try {{ Start-Process -FilePath {quoted_file} -Verb PrintTo -ArgumentList @({quoted_printer}) -ErrorAction Stop }} catch {{ [Console]::Error.WriteLine($_.Exception.Message); exit 1 }}"
        )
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
pub fn send_to_printer(file: &str, printer: &str, _paper: &str) -> Result<(), String> {
    let mut cmd = Command::new("lp");
    if !printer.trim().is_empty() {
        cmd.arg("-d").arg(printer.trim());
    }
    cmd.arg(file);
    let status = cmd.status().map_err(|e| format!("无法调用系统打印：{e}"))?;
    if status.success() {
        Ok(())
    } else {
        Err("打印命令执行失败".into())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_media_box_from_chromium_pdf() {
        let pdf =
            b"%PDF-1.4\n1 0 obj\n<< /Type /Page /MediaBox [ 0 0 683.03998 396.95999 ] >>\nendobj";
        let (w, h) = pdf_page_size_mm(pdf).expect("media box");
        assert!((w - 241.0).abs() < 0.5, "width {w}");
        assert!((h - 140.0).abs() < 0.5, "height {h}");
    }

    #[test]
    fn formats_paper_names() {
        assert_eq!(format_mm(210.0), "210");
        assert_eq!(format_mm(279.4), "279.4");
    }

    #[test]
    fn decodes_printer_list_shapes() {
        let arr = br#"[{"name":"Epson LQ-630K","isDefault":false},{"name":"Microsoft Print to PDF","isDefault":true}]"#;
        let printers = decode_printers(arr);
        assert_eq!(printers.len(), 2);
        assert_eq!(printers[0].name, "Microsoft Print to PDF");
        assert!(printers[0].is_default);
        let single = br#"{"name":"Only","isDefault":true}"#;
        assert_eq!(decode_printers(single).len(), 1);
        assert!(decode_printers(b"[]").is_empty());
    }

    #[test]
    fn decodes_global_forms_with_dimensions() {
        let raw = br#"["A4 Fanfold","241*140","241 x 93","4 x 3 inchs"]"#;
        let forms = decode_global_forms(raw);
        assert_eq!(forms.len(), 2);
        assert_eq!(forms[0].name, "241*140");
        assert_eq!(forms[0].width_mm, 241.0);
        assert_eq!(forms[0].height_mm, 140.0);
    }

    #[test]
    fn impact_paper_detection() {
        assert!(is_impact_form_paper(241.0, 140.0));
        assert!(is_impact_form_paper(210.0, 279.4));
        assert!(!is_impact_form_paper(210.0, 297.0));
    }
}
