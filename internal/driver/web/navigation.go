package web

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/elforama/testbuddy/internal/driver"
)

var navRetryFor = 3 * time.Second

const (
	navBackoffFirst = 100 * time.Millisecond
	navBackoffMax   = 500 * time.Millisecond
)

func isURL(s string) bool {
	return strings.Contains(s, "://") || strings.HasPrefix(s, "about:") || strings.HasPrefix(s, "data:")
}

func isLoopback(u *url.URL) bool {
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func hostPort(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443", "ws": "80", "wss": "443"}[u.Scheme]
	}
	if port == "" {
		return u.Hostname()
	}
	return net.JoinHostPort(u.Hostname(), port)
}

func navFailure(link, errorText string) (retry bool, hint string) {
	if errorText != "net::ERR_CONNECTION_REFUSED" {
		return false, ""
	}
	u, err := url.Parse(link)
	if err != nil || !isLoopback(u) {
		return false, ""
	}
	return true, fmt.Sprintf("nothing is listening on %s; start the app's dev server before the flow", hostPort(u))
}

func (d *Driver) navigate(ctx context.Context, link string) error {
	deadline := time.Now().Add(navRetryFor)
	backoff := navBackoffFirst
	for {
		errorText, err := d.navigateOnce(ctx, link)
		if err != nil || errorText == "" {
			return err
		}
		retry, hint := navFailure(link, errorText)
		if !retry {
			return fmt.Errorf("could not open %s: %s", link, errorText)
		}
		left := time.Until(deadline)
		if left <= 0 {
			return fmt.Errorf("could not open %s: %s for %s: %s", link, errorText, navRetryFor, hint)
		}
		t := time.NewTimer(min(backoff, left))
		select {
		case <-ctx.Done():
			t.Stop()
			return fmt.Errorf("could not open %s: %s: %w", link, errorText, ctx.Err())
		case <-t.C:
		}
		backoff = min(2*backoff, navBackoffMax)
	}
}

func (d *Driver) navigateOnce(ctx context.Context, link string) (string, error) {
	d.mu.Lock()
	before, readyBefore := d.loads, d.readies
	d.mu.Unlock()
	var r struct {
		ErrorText string `json:"errorText"`
		LoaderID  string `json:"loaderId"`
	}
	if err := d.page.call(ctx, "Page.navigate", map[string]any{"url": link}, &r); err != nil {
		return "", err
	}
	if r.ErrorText != "" {
		return r.ErrorText, nil
	}
	if r.LoaderID == "" {
		return "", nil
	}
	d.waitUntil(ctx, loadTimeout, func() bool {
		return d.loads > before || (d.readies > readyBefore && d.ready && d.stale)
	})
	return "", nil
}

func (d *Driver) LaunchApp(ctx context.Context, appID string, o driver.LaunchOpts) error {
	if !isURL(appID) {
		return fmt.Errorf("%q is not a URL the browser can open (a web flow needs `url: https://...`)", appID)
	}
	d.closeOtherTabs(ctx)
	if o.ClearState {
		if err := d.ClearState(ctx, appID); err != nil {
			return err
		}
	}
	if len(o.Permissions) > 0 {
		if err := d.SetPermissions(ctx, appID, o.Permissions); err != nil {
			return err
		}
	}
	return d.navigate(ctx, appID)
}

func (d *Driver) StopApp(ctx context.Context, appID string) error {
	return d.navigate(ctx, "about:blank")
}

func (d *Driver) KillApp(ctx context.Context, appID string) error {
	return d.navigate(ctx, "about:blank")
}

func origin(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (d *Driver) ClearState(ctx context.Context, appID string) error {
	o := origin(appID)
	if o == "" {
		return nil
	}
	return d.page.call(ctx, "Storage.clearDataForOrigin", map[string]any{"origin": o, "storageTypes": "all"}, nil)
}

func (d *Driver) ClearKeychain(ctx context.Context) error { return nil }

func (d *Driver) OpenLink(ctx context.Context, link, appID string, autoVerify, browser bool) error {
	return d.navigate(ctx, link)
}

var webPermissions = map[string][]string{
	"location": {"geolocation"}, "camera": {"camera"}, "microphone": {"microphone"},
	"notifications": {"notifications"}, "clipboard": {"clipboard-read", "clipboard-write"},
	"sensors": {"accelerometer"}, "midi": {"midi"},
}

var grantedInFreshChrome = map[string]bool{"clipboard-write": true, "accelerometer": true}

func webSetting(permission, value string) string {
	switch value {
	case "allow", "always", "inuse", "whileinuse":
		return "granted"
	case "deny", "never":
		return "denied"
	case "unset":
		if grantedInFreshChrome[permission] {
			return "granted"
		}
		return "prompt"
	}
	return ""
}

func webSettings(perms map[string]string) map[string]string {
	values := map[string]string{}
	for name, v := range perms {
		if strings.EqualFold(name, "all") {
			for p := range webPermissions {
				values[p] = strings.ToLower(v)
			}
		}
	}
	for name, v := range perms {
		name = strings.ToLower(name)
		if _, ok := webPermissions[name]; ok {
			values[name] = strings.ToLower(v)
		}
	}
	settings := map[string]string{}
	for name, v := range values {
		for _, p := range webPermissions[name] {
			if setting := webSetting(p, v); setting != "" {
				settings[p] = setting
			}
		}
	}
	return settings
}

func (d *Driver) SetPermissions(ctx context.Context, appID string, perms map[string]string) error {
	o := origin(appID)
	if o == "" {
		return nil
	}
	settings := webSettings(perms)
	names := make([]string, 0, len(settings))
	for name := range settings {
		names = append(names, name)
	}
	sort.Strings(names)
	var firstErr error
	failed := 0
	for _, name := range names {
		err := d.browser.call(ctx, "Browser.setPermission", map[string]any{
			"origin": o, "permission": map[string]any{"name": name}, "setting": settings[name],
		}, nil)
		if err != nil {
			failed++
			if firstErr == nil {
				firstErr = fmt.Errorf("set permission %s to %s: %w", name, settings[name], err)
			}
		}
	}
	if failed > 0 && failed == len(names) {
		return firstErr
	}
	return nil
}

func (d *Driver) Foreground(ctx context.Context) (string, error) {
	var href string
	ctx = reading(ctx)
	err := d.eval(ctx, "location.href", &href)
	if errors.Is(err, errSessionGone) {
		err = d.eval(ctx, "location.href", &href)
	}
	return href, err
}

func (d *Driver) WaitForApp(ctx context.Context, appID string, timeout time.Duration) error {
	return d.WaitSettled(ctx, timeout)
}
