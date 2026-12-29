use std::fs;
use std::net::Ipv4Addr;
use std::path::PathBuf;
use std::process::Command;

#[cfg(windows)]
use std::os::windows::process::CommandExt;

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x0800_0000;

const HOSTS_PATH: &str = r"C:\Windows\System32\drivers\etc\hosts";
const MARKER_COMMENT: &str = "# Farmacia HLO - dominio local";

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum FirewallState {
    Checking,
    Open,
    Closed,
    Unknown,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DomainState {
    Checking,
    Configured(String), // currently mapped IP
    NotConfigured,
}

pub fn firewall_rule_name(port: u16) -> String {
    format!("Farmacia HLO LAN (TCP {port})")
}

pub fn validate_domain(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim().to_ascii_lowercase();
    if trimmed.is_empty() {
        return Err("El dominio local no puede estar vacío.".to_string());
    }
    if trimmed.len() > 253 || trimmed.contains("..") {
        return Err("El dominio local no es válido (ej. farmacia.local).".to_string());
    }
    if trimmed.starts_with('.')
        || trimmed.ends_with('.')
        || trimmed.starts_with('-')
        || trimmed.ends_with('-')
    {
        return Err("El dominio no puede empezar ni terminar con punto o guión.".to_string());
    }
    if !trimmed
        .bytes()
        .all(|b| b.is_ascii_alphanumeric() || b == b'-' || b == b'.')
    {
        return Err(
            "El dominio solo puede tener letras, números, puntos y guiones (sin http:// ni espacios)."
                .to_string(),
        );
    }
    Ok(trimmed)
}

pub fn validate_ipv4(raw: &str) -> Result<Ipv4Addr, String> {
    raw.trim()
        .parse::<Ipv4Addr>()
        .map_err(|_| "La IP debe ser una dirección IPv4 válida (ej. 192.168.100.175).".to_string())
}

/// Finds the first active (non-comment) IPv4 mapping for `domain` in a hosts file text.
pub fn find_hosts_entry(content: &str, domain: &str) -> Option<String> {
    let target = domain.trim().to_ascii_lowercase();
    if target.is_empty() {
        return None;
    }
    for line in content.lines() {
        let no_comment = line.split('#').next().unwrap_or("").trim();
        if no_comment.is_empty() {
            continue;
        }
        let mut parts = no_comment.split_whitespace();
        let Some(ip) = parts.next() else {
            continue;
        };
        if parts.any(|h| h.eq_ignore_ascii_case(&target)) {
            return Some(ip.to_string());
        }
    }
    None
}

/// Returns updated hosts file text mapping `domain` to `ip`, preserving all unrelated lines.
pub fn upsert_hosts_entry(content: &str, ip: &str, domain: &str) -> String {
    let target = domain.trim().to_ascii_lowercase();
    let mut lines: Vec<String> = Vec::new();
    let mut skip_prev_marker = false;

    for raw_line in content.lines() {
        let trimmed = raw_line.trim();
        if trimmed == MARKER_COMMENT {
            skip_prev_marker = true;
            continue;
        }

        let no_comment = raw_line.split('#').next().unwrap_or("").trim();
        let matches_domain = if no_comment.is_empty() {
            false
        } else {
            let mut parts = no_comment.split_whitespace();
            let _ip_part = parts.next();
            parts.any(|h| h.eq_ignore_ascii_case(&target))
        };

        if matches_domain {
            // If this line had other hostnames besides `target`, keep the others cleanly.
            let mut parts = no_comment.split_whitespace();
            if let Some(existing_ip) = parts.next() {
                let others: Vec<&str> = parts
                    .filter(|h| !h.eq_ignore_ascii_case(&target))
                    .collect();
                if !others.is_empty() {
                    lines.push(format!("{existing_ip} {}", others.join(" ")));
                }
            }
            skip_prev_marker = false;
            continue;
        }

        if skip_prev_marker && trimmed.is_empty() {
            skip_prev_marker = false;
            continue;
        }
        skip_prev_marker = false;
        lines.push(raw_line.to_string());
    }

    while lines.last().map(|l| l.trim().is_empty()).unwrap_or(false) {
        lines.pop();
    }

    if !lines.is_empty() {
        lines.push(String::new());
    }
    lines.push(MARKER_COMMENT.to_string());
    lines.push(format!("{ip} {target}"));

    let mut out = lines.join("\r\n");
    out.push_str("\r\n");
    out
}

pub fn check_domain_state(domain: &str) -> DomainState {
    let Ok(domain) = validate_domain(domain) else {
        return DomainState::NotConfigured;
    };
    let Ok(content) = fs::read_to_string(HOSTS_PATH) else {
        return DomainState::NotConfigured;
    };
    match find_hosts_entry(&content, &domain) {
        Some(ip) => DomainState::Configured(ip),
        None => DomainState::NotConfigured,
    }
}

pub fn check_firewall_port(port: u16) -> FirewallState {
    #[cfg(not(windows))]
    {
        let _ = port;
        return FirewallState::Unknown;
    }

    #[cfg(windows)]
    {
        let rule_name = firewall_rule_name(port);
        // Locale-independent check via PowerShell NetSecurity cmdlets.
        let ps_check = format!(
            "$r = Get-NetFirewallRule -DisplayName '{rule_name}' -ErrorAction SilentlyContinue | Where-Object {{ $_.Enabled -eq 'True' -and $_.Action -eq 'Allow' -and $_.Direction -eq 'Inbound' }}; if ($r) {{ 'OPEN' }} else {{ 'CLOSED' }}"
        );
        let mut cmd = Command::new("powershell.exe");
        cmd.creation_flags(CREATE_NO_WINDOW);
        cmd.args(["-NoProfile", "-Command", &ps_check]);

        match cmd.output() {
            Ok(out) if out.status.success() => {
                let txt = String::from_utf8_lossy(&out.stdout);
                if txt.trim() == "OPEN" {
                    FirewallState::Open
                } else {
                    FirewallState::Closed
                }
            }
            _ => FirewallState::Unknown,
        }
    }
}

pub fn open_firewall_port_elevated(port: u16) -> Result<(), String> {
    #[cfg(not(windows))]
    {
        let _ = port;
        return Err("Esta función solo está disponible en Windows.".to_string());
    }

    #[cfg(windows)]
    {
        if port == 0 {
            return Err("El puerto debe ser mayor que 0.".to_string());
        }
        let rule_name = firewall_rule_name(port);
        let script = format!(
            "$ErrorActionPreference = 'Stop'\r\n\
             Get-NetFirewallRule -DisplayName '{rule_name}' -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction SilentlyContinue\r\n\
             New-NetFirewallRule -DisplayName '{rule_name}' -Direction Inbound -Protocol TCP -LocalPort {port} -Action Allow -Profile Private,Domain | Out-Null\r\n"
        );
        let tmp_script = temp_file_path(&format!("farmacia_hlo_fw_{port}.ps1"));
        fs::write(&tmp_script, script)
            .map_err(|e| format!("No se pudo preparar el script de firewall: {e}"))?;

        let run_res = run_elevated_ps_script(&tmp_script);
        let _ = fs::remove_file(&tmp_script);
        run_res?;

        if check_firewall_port(port) == FirewallState::Open {
            Ok(())
        } else {
            Err("No se pudo confirmar la regla del firewall. Revisa los permisos de administrador.".to_string())
        }
    }
}

pub fn apply_hosts_domain_elevated(ip_raw: &str, domain_raw: &str) -> Result<String, String> {
    #[cfg(not(windows))]
    {
        let _ = (ip_raw, domain_raw);
        return Err("Esta función solo está disponible en Windows.".to_string());
    }

    #[cfg(windows)]
    {
        let ip = validate_ipv4(ip_raw)?;
        let domain = validate_domain(domain_raw)?;

        let existing = fs::read_to_string(HOSTS_PATH)
            .map_err(|e| format!("No se pudo leer el archivo hosts de Windows: {e}"))?;
        let updated = upsert_hosts_entry(&existing, &ip.to_string(), &domain);

        let tmp_hosts = temp_file_path("farmacia_hlo_hosts.tmp");
        fs::write(&tmp_hosts, updated)
            .map_err(|e| format!("No se pudo preparar el archivo hosts temporal: {e}"))?;

        let tmp_hosts_str = tmp_hosts.to_string_lossy().replace('\'', "''");
        let hosts_path_str = HOSTS_PATH.replace('\'', "''");
        let script = format!(
            "$ErrorActionPreference = 'Stop'\r\n\
             Copy-Item -LiteralPath '{tmp_hosts_str}' -Destination '{hosts_path_str}' -Force\r\n\
             ipconfig /flushdns | Out-Null\r\n"
        );
        let tmp_script = temp_file_path("farmacia_hlo_domain.ps1");
        let write_res = fs::write(&tmp_script, script);
        if let Err(e) = write_res {
            let _ = fs::remove_file(&tmp_hosts);
            return Err(format!("No se pudo preparar el script de dominio: {e}"));
        }

        let run_res = run_elevated_ps_script(&tmp_script);
        let _ = fs::remove_file(&tmp_script);
        let _ = fs::remove_file(&tmp_hosts);
        run_res?;

        match check_domain_state(&domain) {
            DomainState::Configured(mapped) if mapped == ip.to_string() => Ok(mapped),
            _ => Err("No se pudo confirmar el dominio en el archivo hosts.".to_string()),
        }
    }
}

#[cfg(windows)]
fn temp_file_path(filename: &str) -> PathBuf {
    std::env::temp_dir().join(filename)
}

#[cfg(windows)]
fn run_elevated_ps_script(script_path: &std::path::Path) -> Result<(), String> {
    let escaped = script_path.to_string_lossy().replace('\'', "''");
    let launcher = format!(
        "$ErrorActionPreference = 'Stop'; \
         try {{ \
           $p = Start-Process -FilePath 'powershell.exe' -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-File','{escaped}'); \
           if ($null -eq $p) {{ exit 1223 }}; \
           exit $p.ExitCode \
         }} catch {{ \
           exit 1223 \
         }}"
    );

    let mut cmd = Command::new("powershell.exe");
    cmd.creation_flags(CREATE_NO_WINDOW);
    cmd.args(["-NoProfile", "-Command", &launcher]);

    let status = cmd
        .status()
        .map_err(|e| format!("No se pudo solicitar permisos de administrador: {e}"))?;

    match status.code() {
        Some(0) => Ok(()),
        Some(1223) => Err("Se canceló el permiso de administrador (UAC).".to_string()),
        Some(code) => Err(format!("Windows devolvió un error (código {code}) al aplicar el cambio.")),
        None => Err("La operación de administrador fue interrumpida.".to_string()),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn validates_local_domains() {
        assert_eq!(validate_domain("Farmacia.Local").unwrap(), "farmacia.local");
        assert_eq!(validate_domain("almacen-hlo.lan").unwrap(), "almacen-hlo.lan");
        assert!(validate_domain("").is_err());
        assert!(validate_domain("http://farmacia.local").is_err());
        assert!(validate_domain("farmacia local").is_err());
        assert!(validate_domain(".farmacia.local").is_err());
        assert!(validate_domain("farmacia..local").is_err());
    }

    #[test]
    fn upserts_hosts_entry_cleanly_and_preserves_other_lines() {
        let initial = "# Header comment\r\n127.0.0.1 localhost\r\n10.0.0.1 old.local\r\n";
        let added = upsert_hosts_entry(initial, "192.168.100.175", "farmacia.local");
        assert!(added.contains("# Header comment"));
        assert!(added.contains("127.0.0.1 localhost"));
        assert!(added.contains("10.0.0.1 old.local"));
        assert_eq!(find_hosts_entry(&added, "farmacia.local"), Some("192.168.100.175".to_string()));

        // Updating IP must replace cleanly without duplicating the domain
        let updated = upsert_hosts_entry(&added, "192.168.1.50", "farmacia.local");
        assert_eq!(find_hosts_entry(&updated, "farmacia.local"), Some("192.168.1.50".to_string()));
        assert_eq!(updated.matches("farmacia.local").count(), 1);
    }

    #[test]
    fn preserves_other_hostnames_on_shared_line() {
        let initial = "192.168.1.2 router.local farmacia.local\r\n";
        let updated = upsert_hosts_entry(initial, "192.168.100.175", "farmacia.local");
        assert_eq!(find_hosts_entry(&updated, "router.local"), Some("192.168.1.2".to_string()));
        assert_eq!(find_hosts_entry(&updated, "farmacia.local"), Some("192.168.100.175".to_string()));
    }
}
