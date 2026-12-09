package sysproxy

import (
	"errors"
	"fmt"
	"net/url"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// WinHTTP's calls, which golang.org/x/sys/windows doesn't wrap, and
// GlobalFree, which frees the strings they return.
var (
	winhttp              = windows.NewLazySystemDLL("winhttp.dll")
	procGetIEProxyConfig = winhttp.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	procOpen             = winhttp.NewProc("WinHttpOpen")
	procSetTimeouts      = winhttp.NewProc("WinHttpSetTimeouts")
	procGetProxyForURL   = winhttp.NewProc("WinHttpGetProxyForUrl")
	procGlobalFree       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

// WinHTTP's constants (winhttp.h).
const (
	errAutodetectionFailed     = syscall.Errno(12180) // ERROR_WINHTTP_AUTODETECTION_FAILED: no PAC file found
	winhttpAccessTypeNoProxy   = 1                    // WINHTTP_ACCESS_TYPE_NO_PROXY
	winhttpAutoProxyAutoDetect = 0x1                  // WINHTTP_AUTOPROXY_AUTO_DETECT
	winhttpAutoProxyConfigURL  = 0x2                  // WINHTTP_AUTOPROXY_CONFIG_URL
	winhttpAutoDetectDHCPDNS   = 0x1 | 0x2            // WINHTTP_AUTO_DETECT_TYPE_DHCP | _DNS_A
)

// ieProxyConfig is WINHTTP_CURRENT_USER_IE_PROXY_CONFIG.
type ieProxyConfig struct {
	AutoDetect    int32
	AutoConfigURL *uint16
	Proxy         *uint16
	ProxyBypass   *uint16
}

// autoProxyOptions is WINHTTP_AUTOPROXY_OPTIONS.
type autoProxyOptions struct {
	Flags                 uint32
	AutoDetectFlags       uint32
	AutoConfigURL         *uint16
	Reserved              uintptr
	ReservedDword         uint32
	AutoLogonIfChallenged int32
}

// proxyInfo is WINHTTP_PROXY_INFO.
type proxyInfo struct {
	AccessType  uint32
	Proxy       *uint16
	ProxyBypass *uint16
}

// userSettings is the user's proxy settings, as
// WinHttpGetIEProxyConfigForCurrentUser reads them.
func userSettings() (winSettings, error) {
	var c ieProxyConfig
	if r, _, err := procGetIEProxyConfig.Call(uintptr(unsafe.Pointer(&c))); r == 0 { //nolint:gosec // the call fills in the struct at this address
		return winSettings{}, fmt.Errorf("WinHttpGetIEProxyConfigForCurrentUser: %w", err)
	}
	return winSettings{
		autoDetect: c.AutoDetect != 0,
		configURL:  taken(c.AutoConfigURL),
		proxy:      taken(c.Proxy),
		bypass:     taken(c.ProxyBypass),
	}, nil
}

// autoProxy asks WinHTTP what the PAC file says for asked (only a scheme,
// host and port): the settings' setup script, else the one auto-detect
// (WPAD: DHCP, then DNS) finds. WinHTTP fetches the script directly and
// runs it in its own service, never offering the user's Windows logon to
// the server it comes from. No script found by auto-detect alone is
// errNoScript.
func autoProxy(asked *url.URL, s winSettings) ([]*url.URL, error) {
	session, err := winhttpSession()
	if err != nil {
		return nil, err
	}
	target, err := windows.UTF16PtrFromString(asked.String())
	if err != nil {
		return nil, err
	}
	// Both on: WinHTTP tries auto-detect first, then the setup script, as
	// Windows' own settings do.
	opts := autoProxyOptions{}
	if s.autoDetect {
		opts.Flags |= winhttpAutoProxyAutoDetect
		opts.AutoDetectFlags = winhttpAutoDetectDHCPDNS
	}
	if s.configURL != "" {
		opts.Flags |= winhttpAutoProxyConfigURL
		if opts.AutoConfigURL, err = windows.UTF16PtrFromString(s.configURL); err != nil {
			return nil, fmt.Errorf("the setup script's address: %w", err)
		}
	}
	var info proxyInfo
	if r, _, err := procGetProxyForURL.Call(session, uintptr(unsafe.Pointer(target)), //nolint:gosec // the call reads the URL and options and fills in info
		uintptr(unsafe.Pointer(&opts)), uintptr(unsafe.Pointer(&info))); r == 0 { //nolint:gosec // as above
		if errors.Is(err, errAutodetectionFailed) && s.configURL == "" {
			return nil, errNoScript
		}
		return nil, fmt.Errorf("WinHttpGetProxyForUrl: %w", err)
	}
	list := taken(info.Proxy)
	_ = taken(info.ProxyBypass)
	if info.AccessType == winhttpAccessTypeNoProxy || list == "" {
		return []*url.URL{nil}, nil
	}
	proxies := pacProxies(list)
	if len(proxies) == 0 {
		return nil, errors.New("the PAC file named no proxy Nushi can use")
	}
	return proxies, nil
}

// shared is the one WinHTTP session the lookups share, opened on the
// first: WinHTTP keeps what it learned of a PAC file there, its download
// and its auto-detect, for the next host's lookup.
var shared struct {
	sync.Mutex
	h uintptr
}

// winhttpSession opens the shared session the first time it is asked for;
// a failed open is tried again on the next lookup.
func winhttpSession() (uintptr, error) {
	shared.Lock()
	defer shared.Unlock()
	if shared.h != 0 {
		return shared.h, nil
	}
	agent, _ := windows.UTF16PtrFromString("Nushi")
	h, _, err := procOpen.Call(uintptr(unsafe.Pointer(agent)), winhttpAccessTypeNoProxy, 0, 0, 0) //nolint:gosec // the agent's name, as a pointer
	if h == 0 {
		return 0, fmt.Errorf("WinHttpOpen: %w", err)
	}
	ms := uintptr(timeout.Milliseconds())   //nolint:gosec // seconds, never negative
	procSetTimeouts.Call(h, ms, ms, ms, ms) //nolint:errcheck // WinHTTP's defaults stand if it fails
	shared.h = h
	return h, nil
}

// taken is a string WinHTTP allocated, which it frees.
func taken(p *uint16) string {
	if p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	procGlobalFree.Call(uintptr(unsafe.Pointer(p))) //nolint:errcheck,gosec // GlobalFree takes WinHTTP's pointer; nothing to do if it fails
	return s
}
