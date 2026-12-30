/// Ultra-lightweight POSIX shell loop executed on a single persistent SSH channel.
/// Reads kernel virtual files (/proc/stat, /proc/meminfo, /proc/uptime, /sys/class/thermal)
/// every 1.5s without spawning heavy tools (top/htop/ps). Disk (`df`) and Docker state
/// are refreshed every 5 ticks (~7.5s) to keep CPU and I/O impact virtually zero.
pub const REMOTE_METRICS_SCRIPT: &str = r#"sh -c '
CORES=$(nproc 2>/dev/null || grep -c ^processor /proc/cpuinfo 2>/dev/null || echo 1)
DISK_USED=0
DISK_TOT=0
CSTATE="unknown|"
TICK=0
while true; do
  read _ u n s id io irq sirq st _ < /proc/stat
  CPU="$u $n $s $id $io $irq $sirq $st"
  read LOAD1 _ < /proc/loadavg
  read UP _ < /proc/uptime
  MTOT=0
  MAVAIL=0
  while IFS=": " read k v _; do
    case "$k" in
      MemTotal) MTOT=$v ;;
      MemAvailable) MAVAIL=$v ;;
    esac
    [ "$MTOT" -gt 0 ] && [ "$MAVAIL" -gt 0 ] && break
  done < /proc/meminfo
  TEMP="-1"
  for z in /sys/class/thermal/thermal_zone*/temp; do
    if [ -r "$z" ]; then
      read t < "$z" 2>/dev/null
      case "$t" in
        [0-9]*)
          if [ "$t" -gt 1000 ] && [ "$t" -lt 150000 ]; then
            TEMP="$t"
            break
          fi
          ;;
      esac
    fi
  done
  if [ $((TICK % 5)) -eq 0 ]; then
    DF_OUT=$(df -kP / 2>/dev/null | tail -n 1)
    if [ -n "$DF_OUT" ]; then
      set -- $DF_OUT
      DISK_TOT=${2:-0}
      DISK_USED=${3:-0}
    fi
    CSTATE=$(docker inspect -f "{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}" inventario_farmacia_hlo 2>/dev/null || echo "stopped|")
  fi
  printf "M|%s|%s|%s|%s|%s|%s|%s|%s|%s|%s\n" "$CPU" "$CORES" "$LOAD1" "$MTOT" "$MAVAIL" "$UP" "$TEMP" "$DISK_USED" "$DISK_TOT" "$CSTATE"
  TICK=$((TICK + 1))
  sleep 1.5
done
'"#;

#[derive(Debug, Clone, Copy, Default)]
pub struct CpuSample {
    pub total: u64,
    pub idle: u64,
}

#[derive(Debug, Clone, Default)]
pub struct ServerMetrics {
    pub cpu_percent: f32,
    pub cpu_cores: u32,
    pub load_1m: f32,
    pub mem_used_kb: u64,
    pub mem_total_kb: u64,
    pub disk_used_kb: u64,
    pub disk_total_kb: u64,
    pub uptime_secs: u64,
    pub temp_celsius: Option<f32>,
    pub container_status: String,
    pub container_health: String,
}

impl ServerMetrics {
    pub fn mem_percent(&self) -> f32 {
        if self.mem_total_kb == 0 {
            return 0.0;
        }
        ((self.mem_used_kb as f64 / self.mem_total_kb as f64) * 100.0).clamp(0.0, 100.0) as f32
    }

    pub fn disk_percent(&self) -> f32 {
        if self.disk_total_kb == 0 {
            return 0.0;
        }
        ((self.disk_used_kb as f64 / self.disk_total_kb as f64) * 100.0).clamp(0.0, 100.0) as f32
    }

    pub fn is_container_running(&self) -> bool {
        self.container_status.eq_ignore_ascii_case("running")
    }

    pub fn container_display(&self) -> String {
        match self.container_status.as_str() {
            "running" => {
                if self.container_health.is_empty() {
                    "Activo".to_string()
                } else if self.container_health == "healthy" {
                    "Activo (saludable)".to_string()
                } else if self.container_health == "starting" {
                    "Iniciando...".to_string()
                } else {
                    format!("Activo ({})", self.container_health)
                }
            }
            "restarting" => "Reiniciando...".to_string(),
            "exited" | "stopped" => "Detenido".to_string(),
            "unknown" | "" => "Sin datos".to_string(),
            other => other.to_string(),
        }
    }
}

/// Parses one compact line emitted by `REMOTE_METRICS_SCRIPT` and updates `prev_cpu`
/// to compute accurate delta-based CPU percentage between ticks.
pub fn parse_metrics_line(line: &str, prev_cpu: &mut Option<CpuSample>) -> Option<ServerMetrics> {
    let trimmed = line.trim();
    if !trimmed.starts_with("M|") {
        return None;
    }
    let parts: Vec<&str> = trimmed.split('|').collect();
    if parts.len() < 12 {
        return None;
    }

    // parts[1]: CPU fields "u n s id io irq sirq st"
    let cpu_nums: Vec<u64> = parts[1]
        .split_whitespace()
        .filter_map(|v| v.parse::<u64>().ok())
        .collect();
    if cpu_nums.len() < 4 {
        return None;
    }
    let idle = cpu_nums[3].saturating_add(*cpu_nums.get(4).unwrap_or(&0));
    let total: u64 = cpu_nums.iter().copied().sum();
    let curr_cpu = CpuSample { total, idle };

    let cpu_percent = if let Some(prev) = *prev_cpu {
        let d_total = curr_cpu.total.saturating_sub(prev.total);
        let d_idle = curr_cpu.idle.saturating_sub(prev.idle);
        if d_total > 0 {
            let active = d_total.saturating_sub(d_idle);
            ((active as f64 / d_total as f64) * 100.0).clamp(0.0, 100.0) as f32
        } else {
            0.0
        }
    } else {
        0.0
    };
    *prev_cpu = Some(curr_cpu);

    let cpu_cores = parts[2].trim().parse::<u32>().unwrap_or(1).max(1);
    let load_1m = parts[3].trim().parse::<f32>().unwrap_or(0.0);
    let mem_total_kb = parts[4].trim().parse::<u64>().unwrap_or(0);
    let mem_avail_kb = parts[5].trim().parse::<u64>().unwrap_or(0);
    let mem_used_kb = mem_total_kb.saturating_sub(mem_avail_kb);

    let uptime_secs = parts[6]
        .trim()
        .split('.')
        .next()
        .and_then(|s| s.parse::<u64>().ok())
        .unwrap_or(0);

    let temp_milli = parts[7].trim().parse::<i64>().unwrap_or(-1);
    let temp_celsius = if temp_milli > 1000 && temp_milli < 150_000 {
        Some(temp_milli as f32 / 1000.0)
    } else {
        None
    };

    let disk_used_kb = parts[8].trim().parse::<u64>().unwrap_or(0);
    let disk_total_kb = parts[9].trim().parse::<u64>().unwrap_or(0);
    let container_status = parts[10].trim().to_string();
    let container_health = parts[11].trim().to_string();

    Some(ServerMetrics {
        cpu_percent,
        cpu_cores,
        load_1m,
        mem_used_kb,
        mem_total_kb,
        disk_used_kb,
        disk_total_kb,
        uptime_secs,
        temp_celsius,
        container_status,
        container_health,
    })
}

pub fn format_kb(kb: u64) -> String {
    const KB_PER_MB: f64 = 1024.0;
    const KB_PER_GB: f64 = 1024.0 * 1024.0;
    if kb as f64 >= KB_PER_GB {
        format!("{:.1} GB", kb as f64 / KB_PER_GB)
    } else {
        format!("{:.0} MB", kb as f64 / KB_PER_MB)
    }
}

pub fn format_uptime(secs: u64) -> String {
    let days = secs / 86_400;
    let hours = (secs % 86_400) / 3_600;
    let mins = (secs % 3_600) / 60;
    if days > 0 {
        format!("{days}d {hours}h {mins}m")
    } else if hours > 0 {
        format!("{hours}h {mins}m")
    } else {
        format!("{mins}m")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn computes_cpu_delta_ram_disk_and_temp() {
        let mut prev = None;
        let line1 = "M|100 0 50 850 0 0 0 0|2|0.25|4194304|2097152|93780.42|46500|15728640|62914560|running|healthy";
        let m1 = parse_metrics_line(line1, &mut prev).expect("line1 should parse");
        assert_eq!(m1.cpu_cores, 2);
        assert_eq!(m1.cpu_percent, 0.0); // first tick has no previous baseline
        assert!((m1.mem_percent() - 50.0).abs() < 0.1);
        assert!((m1.disk_percent() - 25.0).abs() < 0.1);
        assert_eq!(m1.temp_celsius, Some(46.5));
        assert_eq!(format_uptime(m1.uptime_secs), "1d 2h 3m");
        assert_eq!(m1.container_display(), "Activo (saludable)");

        // Second tick: +25 user, +5 sys, +70 idle -> 30/100 = 30% CPU
        let line2 = "M|125 0 55 920 0 0 0 0|2|0.31|4194304|1048576|93782.00|-1|15728640|62914560|running|";
        let m2 = parse_metrics_line(line2, &mut prev).expect("line2 should parse");
        assert!((m2.cpu_percent - 30.0).abs() < 0.1);
        assert!((m2.mem_percent() - 75.0).abs() < 0.1);
        assert_eq!(m2.temp_celsius, None);
        assert_eq!(m2.container_display(), "Activo");
    }

    #[test]
    fn ignores_malformed_or_non_metric_lines() {
        let mut prev = None;
        assert!(parse_metrics_line("random output", &mut prev).is_none());
        assert!(parse_metrics_line("M|incomplete|line", &mut prev).is_none());
    }

    #[test]
    fn formats_sizes_and_uptime_cleanly() {
        assert_eq!(format_kb(512 * 1024), "512 MB");
        assert_eq!(format_kb(4 * 1024 * 1024), "4.0 GB");
        assert_eq!(format_uptime(45 * 60), "45m");
        assert_eq!(format_uptime(3 * 3600 + 12 * 60), "3h 12m");
    }
}
