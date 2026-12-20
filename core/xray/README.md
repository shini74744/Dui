# DUI Xray vx-26.18

Based on official XTLS/Xray-core v26.9.9. Complete reproducible modified source, platform binaries and SHA256 checksums are published together.

- vx-26.18 fixes missing TCP listener registration with the per-instance Linux CLOSE-WAIT guard. This covers both startup and API-added inbounds. Outbound handling and existing timeout values are unchanged. Update the core separately when using the panel updater.
- The guard is optional. Set `policy.system.duiCloseWaitTimeout` to 0 to disable it or 1–600 seconds to enable it. Allow time for legitimate responses after a half-close and for the one-second polling interval.

[中文设置与验证说明](https://github.com/shini74744/Dui/blob/vx-26.18/docs/verified-updates.md#close-wait)

- vx-26.17 supports UDP over TCP for Shadowsocks and Shadowsocks 2022. Upgrade the receiving end first. Set `uot` to `true` and select `UoTVersion` 2 or 1 on the sender. An unversioned flag from an older import retains the previous UDP behavior until you select a version. With Mux enabled, TCP streams still use Mux, UDP uses UoT and the UDP/443 rejection policy remains effective. If the peer cannot handle UoT, the request fails without automatic direct or native UDP fallback.

[UDP over TCP 配置与升级说明](https://github.com/shini74744/Dui/blob/vx-26.18/docs/shadowsocks-uot.md)

- vx-26.16 updates Go to 1.27.4 and the affected DTLS, WebSocket, compression and Go networking libraries. REALITY and uTLS include the upstream ECH validation fix for GO-2026-6607. REALITY's two background TLS probes now apply a 10-second I/O deadline.

- vx-26.15 supports a panel-managed, exact-tag outbound monitor. It records connectivity for outbounds without an existing probe. Routing and fallback keep their configured health sources.

- vx-26.14 rotates regular access and error log files at 64 MiB per file, retaining the three latest archives alongside each active file. The writer switches files while connections continue. If the filesystem cannot create an archive, the writer keeps appending to the current file and retries. The new active file and archives stay in the same directory and retain the original log permissions.

- vx-26.13 reports native TCP connection lifetimes to the managing panel through a private inherited pipe on Linux. It records the first and latest connection starts and merges overlapping intervals per inbound and per authenticated user. UDP sessions and separate helper processes do not contribute to these totals.

- vx-26.11 forwards UDP endpoint-override close and interrupt operations to the underlying pipes, allowing cancelled or timed-out forwarding tasks to exit. Regression tests cover cancellation, idle timeout, response errors, response draining and endpoint metadata. Existing routes, probe intervals and user settings remain unchanged.

- vx-26.10 adds route fallbackTag backed by exact-tag strategyObservatory.outbound probes, and priority balancing with ordered settings.levels. A level uses an exact selector list and one existing strategy. Only known healthy candidates are eligible; all unavailable returns the fail-closed routing error. Direct must be an explicit level. Recovery affects subsequent connections, not existing flows. New panel probe defaults and the omitted least-ping core interval are one minute; explicit configured intervals remain unchanged.

- vx-26.9 lets older panels validate existing WARP/WireGuard configurations while the installed core keeps running. CLI `-test` checks WireGuard using a userspace TUN and closes it before exiting; saved `noKernelTun` settings are unchanged and normal startup still uses the selected backend. Invalid configuration remains rejected. Linux kernel TUN allocation now inspects successive IPv6 tables instead of repeatedly checking an occupied table, and reports netlink failures explicitly. Isolated integration tests cover both legacy CLI forms, unchanged live interfaces/routes/rules/sysctls, invalid configuration, and normal kernel startup beside a running core.

- vx-26.8 makes fallback optional for health-based failover in all four balancing strategies. A matched balancer with no usable candidate uses only an explicitly configured fallback. Without one, the new connection is rejected instead of using the default outbound; probes continue and recovered candidates are reused automatically. Existing connections are not migrated. Detection follows the configured probe schedule and sample window. Random/round-robin configurations without probes retain ordinary selection; probe coverage is required for failure detection. Unmatched routing retains its ordinary default behavior.

- vx-26.7 restores support for VLESS outbounds with `encryption: "none"` and no TLS/REALITY to public IPs and domains. No extra option is required. This does not add encryption; it accepts the operator-selected transport. VLESS encryption/flow validation, TLS/REALITY settings and Trojan transport-security requirements remain unchanged. Regression tests cover public IPv4, IPv6, domains, private addresses, default transport, TLS/REALITY, invalid VLESS settings, and unchanged Trojan validation.

- REALITY defaults to accepting legacy X25519 and modern hybrid client fingerprints. Set `realitySettings.duiRequireHybridKeyShare: true` on a server inbound to require the upstream X25519MLKEM768 fingerprint. This changes the ClientHello requirement, not VLESS Encryption authentication, node keys, or normal TLS cipher negotiation. Key, short ID, SNI, user and time/version validation remain in effect. Both modes can coexist on different inbounds. The patched REALITY module is included in the source asset and verified independently during preparation.

- Adds optional strategyObservatory: independent leastPing, leastLoad, random, roundRobin and standalone outbound probe settings. In vx-26.10 identical effective probe configurations share one scheduler and measurements across consumers, with scope-filtered results and history. Different methods or parameters remain separate. leastPing accepts the existing Observatory fields; the other three accept Burst Observatory fields. Burst intervals must be at least 10 seconds, timeouts positive, and sampling 1–1000. Old configurations are unchanged. When only some strategies have overrides, remaining active strategies retain legacy selector coverage. Starting with vx-26.8, random and round-robin use available probe results to exclude failed outbounds even without a fallback tag. This detects path health, not server CPU or bandwidth load. The panel prevents saving these settings on older cores and prevents a downgrade while they are in use.

- Optional allowInsecure is restored, disabled by default, with a warning. Explicit certificate pin/name checks remain effective.
- Real per-user upload and download rate limits, shared across all connections, are enforced independently. DUI stores speedLimitMbps; 300 means 300 Mbps upload and 300 Mbps download. Zero is unlimited. Legacy speedLimit KiB/s values are converted without changing units silently.
- Reserved protocol user levels (high bit plus bytes/second) carry DUI rates through static configuration and the existing user API. Normal policy levels are unchanged. Reserved rate levels inherit policy level 0 timeouts; uplinkOnly/downlinkOnly remain seconds.
- SS2022 user levels accept uint32, and the panel uses the new SS2022 Account protobuf. Limited Vision traffic cannot bypass the limiter via splice.
- Retains the DUI CLOSE-WAIT fix: propagate write EOF while allowing the response direction to finish; full close interrupts blocked reads and ends the activity timer.
- Adds optional Linux `policy.system.duiCloseWaitTimeout` (integer seconds, 0 disables, 1–600 enables). One scanner per core instance checks native accepted and dialed TCP sockets every second using TCP_INFO. It closes only sockets continuously observed in CLOSE-WAIT for the configured duration, including when application reads are blocked. Detection adds up to roughly two polling intervals; this is not a real-time deadline. ESTABLISHED connections, UDP and other processes are unaffected. A long legitimate response after a peer half-close can be truncated; leave 0 unless this behavior is wanted. No sysctl is changed. Default-off works on all release platforms; enabling on a non-Linux core returns a validation error. API-added inbounds inherit the setting, independently of user rates and uplinkOnly/downlinkOnly. Panel-managed helper processes are outside its scope.
- Hysteria 2 user removal also revokes established QUIC sessions, including idle sessions, so disabling or exhausting a user cannot leave an authenticated tunnel usable. Authentication identities are shared with per-user statistics and DUI upload/download limits.
- Panel compatibility uses current TLS certificate field names, removes retired echForceQuery from generated configuration, and preserves explicit trustedXForwardedFor proxy settings. Only add trusted reverse proxy addresses; the empty default trusts none.

Tests cover limiter sharing and independent directions, cancellation, UDP buffer metadata, real multi-connection VLESS, Mux, REALITY/Vision and SS2022 TCP throughput plus SS2022 UDP packet integrity/throughput, TLS strict/insecure/pinned handshakes, and connection close/half-close. Per-platform compilation does not imply a live network test on every OS.

This release does not incorporate post-v26.9.9 upstream commits such as the later SS2022 rewrite. An RSS reduction is not guaranteed.

Hysteria 2, Mixed and TUN use the corresponding Xray v26.9.9 implementations. TUIC, MTProto and AmneziaWG are panel-managed components, not additional Xray protocols. See `core/helpers/README.md` in the DUI repository for packaging and capability boundaries.

DUI vx-26.6 records completed strategy probes in a bounded per-instance buffer and exposes a read-only history API through the existing StatsService listener. DUI 26.9.45 stores these records for seven days, up to 100,000 rows, for authenticated panel viewing. Probe URLs, credentials, and connection addresses are not included in history records.
