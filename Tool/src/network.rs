use std::net::{IpAddr, Ipv4Addr, UdpSocket};
use std::time::Duration;

/// Detects the machine's active LAN IPv4 address using the OS routing table
/// (no packets are actually transmitted). Falls back to 127.0.0.1 if offline.
pub fn detect_lan_ip() -> Result<String, String> {
    // Probes multiple targets so it works even on isolated LANs without internet.
    for target in ["192.168.1.1:80", "10.0.0.1:80", "8.8.8.8:80"] {
        if let Ok(sock) = UdpSocket::bind("0.0.0.0:0") {
            if sock.connect(target).is_ok() {
                if let Ok(local) = sock.local_addr() {
                    if let IpAddr::V4(ip) = local.ip() {
                        if is_preferred_lan_ipv4(ip) {
                            return Ok(ip.to_string());
                        }
                    }
                }
            }
        }
    }

    Err("No se pudo detectar una IP de red local activa. Verifica tu conexión Wi-Fi o cable.".to_string())
}

pub fn is_preferred_lan_ipv4(ip: Ipv4Addr) -> bool {
    if ip.is_loopback() || ip.is_link_local() || ip.is_unspecified() || ip.is_multicast() {
        return false;
    }
    true
}

pub fn validate_ip_or_host(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim();
    if trimmed.is_empty() {
        return Err("La IP del servidor no puede estar vacía.".to_string());
    }
    if trimmed.contains(' ') || trimmed.contains('/') {
        return Err("Ingresa solo la IP o nombre del equipo (sin http:// ni espacios).".to_string());
    }
    Ok(trimmed.to_string())
}

pub fn validate_port(raw: &str) -> Result<u16, String> {
    let trimmed = raw.trim();
    let port: u16 = trimmed
        .parse()
        .map_err(|_| "El puerto debe ser un número entre 1 y 65535.".to_string())?;
    if port == 0 {
        return Err("El puerto debe ser mayor que 0.".to_string());
    }
    Ok(port)
}

pub fn build_access_url(host: &str, port: u16) -> String {
    if port == 80 {
        format!("http://{host}")
    } else {
        format!("http://{host}:{port}")
    }
}

pub fn check_health(port: u16) -> bool {
    check_health_host("127.0.0.1", port)
}

pub fn check_health_host(host: &str, port: u16) -> bool {
    let clean_host = host.trim();
    if clean_host.is_empty() {
        return false;
    }
    let url = format!("http://{clean_host}:{port}/api/health");
    let agent = ureq::AgentBuilder::new()
        .timeout_connect(Duration::from_secs(1))
        .timeout_read(Duration::from_secs(2))
        .timeout_write(Duration::from_secs(1))
        .build();

    match agent.get(&url).call() {
        Ok(resp) => resp.status() == 200,
        Err(_) => false,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn prefers_real_lan_addresses() {
        assert!(!is_preferred_lan_ipv4(Ipv4Addr::new(127, 0, 0, 1)));
        assert!(!is_preferred_lan_ipv4(Ipv4Addr::new(169, 254, 1, 10)));
        assert!(!is_preferred_lan_ipv4(Ipv4Addr::new(0, 0, 0, 0)));
        assert!(is_preferred_lan_ipv4(Ipv4Addr::new(192, 168, 100, 175)));
        assert!(is_preferred_lan_ipv4(Ipv4Addr::new(10, 0, 0, 5)));
    }

    #[test]
    fn builds_clean_urls() {
        assert_eq!(build_access_url("192.168.100.175", 80), "http://192.168.100.175");
        assert_eq!(build_access_url("farmacia.local", 80), "http://farmacia.local");
        assert_eq!(build_access_url("192.168.100.175", 8080), "http://192.168.100.175:8080");
    }

    #[test]
    fn validates_ports_and_hosts() {
        assert_eq!(validate_port("80").unwrap(), 80);
        assert_eq!(validate_port("8080").unwrap(), 8080);
        assert!(validate_port("0").is_err());
        assert!(validate_port("abc").is_err());
        assert!(validate_port("70000").is_err());

        assert_eq!(validate_ip_or_host("192.168.1.5").unwrap(), "192.168.1.5");
        assert!(validate_ip_or_host("http://192.168.1.5").is_err());
        assert!(validate_ip_or_host("").is_err());
    }
}
