// Managed by work-tailnet/macos/configure-firefox.sh.
// Route only PAC-matched work destinations through the work userspace Tailscale daemon.
user_pref("network.proxy.type", 2);
user_pref("network.proxy.autoconfig_url", "http://127.0.0.1:1057/proxy.pac");
