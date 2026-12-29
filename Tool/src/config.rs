use std::collections::HashMap;
use std::fs;
use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};

use crate::network;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum ServerMode {
    LocalDocker,
    RemoteUbuntu,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
struct ToolPrefs {
    server_ip: String,
    project_dir: String,
    server_mode: ServerMode,
}

#[derive(Debug, Clone)]
pub struct AppSettings {
    pub server_ip: String,
    pub app_domain: String,
    pub app_port: u16,
    pub project_dir: String,
    pub session_days: u32,
    pub cookie_secure: bool,
    pub server_mode: ServerMode,
}

impl Default for AppSettings {
    fn default() -> Self {
        let detected_ip = network::detect_lan_ip().unwrap_or_else(|_| "127.0.0.1".to_string());
        Self {
            server_ip: detected_ip,
            app_domain: "farmacia.local".to_string(),
            app_port: 80,
            project_dir: detect_project_dir().to_string_lossy().to_string(),
            session_days: 30,
            cookie_secure: false,
            server_mode: ServerMode::LocalDocker,
        }
    }
}

impl AppSettings {
    pub fn load() -> Self {
        let mut settings = Self::default();

        if let Some(prefs_path) = prefs_file_path() {
            if let Ok(content) = fs::read_to_string(prefs_path) {
                if let Ok(prefs) = serde_json::from_str::<ToolPrefs>(&content) {
                    if !prefs.server_ip.trim().is_empty() {
                        settings.server_ip = prefs.server_ip.trim().to_string();
                    }
                    if !prefs.project_dir.trim().is_empty()
                        && Path::new(prefs.project_dir.trim()).exists()
                    {
                        settings.project_dir = prefs.project_dir.trim().to_string();
                    }
                    settings.server_mode = prefs.server_mode;
                }
            }
        }

        let env_path = Path::new(&settings.project_dir).join(".env");
        if let Ok(env_text) = fs::read_to_string(&env_path) {
            let map = parse_env_map(&env_text);
            if let Some(v) = map.get("APP_DOMAIN") {
                if !v.trim().is_empty() {
                    settings.app_domain = v.trim().to_string();
                }
            }
            if let Some(v) = map.get("APP_PORT") {
                if let Ok(port) = v.trim().parse::<u16>() {
                    if port > 0 {
                        settings.app_port = port;
                    }
                }
            }
            if let Some(v) = map.get("SESSION_TTL") {
                if let Some(days) = session_ttl_to_days(v) {
                    settings.session_days = days;
                }
            }
            if let Some(v) = map.get("COOKIE_SECURE") {
                settings.cookie_secure = matches!(v.trim().to_ascii_lowercase().as_str(), "true" | "1" | "yes");
            }
        }

        settings
    }

    pub fn save(&self) -> Result<(), String> {
        let project_path = Path::new(&self.project_dir);
        if !project_path.join("docker-compose.yml").exists() {
            return Err("La carpeta seleccionada no contiene docker-compose.yml.".to_string());
        }

        // Save UI preferences
        let prefs = ToolPrefs {
            server_ip: self.server_ip.trim().to_string(),
            project_dir: self.project_dir.trim().to_string(),
            server_mode: self.server_mode,
        };
        if let Some(prefs_path) = prefs_file_path() {
            if let Some(parent) = prefs_path.parent() {
                let _ = fs::create_dir_all(parent);
            }
            let json = serde_json::to_string_pretty(&prefs)
                .map_err(|e| format!("No se pudo preparar la configuración: {e}"))?;
            fs::write(&prefs_path, json)
                .map_err(|e| format!("No se pudo guardar las preferencias: {e}"))?;
        }

        // Update managed keys inside project .env without deleting unrelated keys/comments
        let env_path = project_path.join(".env");
        let existing = fs::read_to_string(&env_path).unwrap_or_default();
        let updates = [
            ("APP_PORT", self.app_port.to_string()),
            ("APP_DOMAIN", self.app_domain.trim().to_string()),
            ("SESSION_TTL", days_to_session_ttl(self.session_days)),
            ("COOKIE_SECURE", if self.cookie_secure { "true" } else { "false" }.to_string()),
        ];
        let updated = upsert_env_keys(&existing, &updates);
        fs::write(&env_path, updated)
            .map_err(|e| format!("No se pudo escribir el archivo .env: {e}"))?;

        Ok(())
    }

    pub fn ip_url(&self) -> String {
        network::build_access_url(&self.server_ip, self.app_port)
    }

    pub fn domain_url(&self) -> String {
        network::build_access_url(&self.app_domain, self.app_port)
    }
}

pub fn detect_project_dir() -> PathBuf {
    if let Ok(exe) = std::env::current_exe() {
        let mut cursor = exe.parent();
        for _ in 0..5 {
            if let Some(dir) = cursor {
                if dir.join("docker-compose.yml").exists() {
                    return dir.to_path_buf();
                }
                cursor = dir.parent();
            } else {
                break;
            }
        }
    }

    if let Ok(cwd) = std::env::current_dir() {
        if cwd.join("docker-compose.yml").exists() {
            return cwd;
        }
        if let Some(parent) = cwd.parent() {
            if parent.join("docker-compose.yml").exists() {
                return parent.to_path_buf();
            }
        }
    }

    PathBuf::from(".")
}

fn prefs_file_path() -> Option<PathBuf> {
    if let Ok(exe) = std::env::current_exe() {
        if let Some(dir) = exe.parent() {
            return Some(dir.join("tool_config.json"));
        }
    }
    None
}

pub fn parse_env_map(content: &str) -> HashMap<String, String> {
    let mut map = HashMap::new();
    for line in content.lines() {
        let trimmed = line.trim();
        if trimmed.is_empty() || trimmed.starts_with('#') {
            continue;
        }
        if let Some((k, v)) = trimmed.split_once('=') {
            map.insert(k.trim().to_string(), v.trim().to_string());
        }
    }
    map
}

pub fn upsert_env_keys(existing: &str, updates: &[(&str, String)]) -> String {
    let mut handled = vec![false; updates.len()];
    let mut out_lines: Vec<String> = Vec::new();

    for line in existing.lines() {
        let trimmed = line.trim();
        let mut replaced = false;
        if !trimmed.is_empty() && !trimmed.starts_with('#') {
            if let Some((key, _)) = trimmed.split_once('=') {
                let key = key.trim();
                for (idx, (uk, uv)) in updates.iter().enumerate() {
                    if key == *uk {
                        out_lines.push(format!("{uk}={uv}"));
                        handled[idx] = true;
                        replaced = true;
                        break;
                    }
                }
            }
        }
        if !replaced {
            out_lines.push(line.to_string());
        }
    }

    for (idx, (uk, uv)) in updates.iter().enumerate() {
        if !handled[idx] {
            out_lines.push(format!("{uk}={uv}"));
        }
    }

    let mut result = out_lines.join("\n");
    if !result.ends_with('\n') {
        result.push('\n');
    }
    result
}

pub fn days_to_session_ttl(days: u32) -> String {
    let safe_days = days.max(1);
    format!("{}h", safe_days * 24)
}

pub fn session_ttl_to_days(raw: &str) -> Option<u32> {
    let trimmed = raw.trim();
    if let Some(hours_str) = trimmed.strip_suffix('h') {
        let hours: u32 = hours_str.parse().ok()?;
        let days = (hours + 23) / 24;
        return Some(days.max(1));
    }
    None
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn upsert_preserves_comments_and_unrelated_keys() {
        let existing = "# Comentario importante\nBOOTSTRAP_ADMIN_CI=30911509\nAPP_PORT=8080\n";
        let updated = upsert_env_keys(
            existing,
            &[
                ("APP_PORT", "80".to_string()),
                ("APP_DOMAIN", "farmacia.local".to_string()),
            ],
        );
        assert!(updated.contains("# Comentario importante"));
        assert!(updated.contains("BOOTSTRAP_ADMIN_CI=30911509"));
        assert!(updated.contains("APP_PORT=80"));
        assert!(!updated.contains("APP_PORT=8080"));
        assert!(updated.contains("APP_DOMAIN=farmacia.local"));
    }

    #[test]
    fn converts_days_and_ttl() {
        assert_eq!(days_to_session_ttl(30), "720h");
        assert_eq!(session_ttl_to_days("720h"), Some(30));
        assert_eq!(session_ttl_to_days("24h"), Some(1));
        assert_eq!(session_ttl_to_days("invalid"), None);
    }
}
