package web

import (
	"strings"
	"testing"

	"github.com/elforama/testbuddy/internal/driver"
)

func TestIssue503PasswordFieldReportsMaskedText(t *testing.T) {
	d, ctx := openPage(t, `<!doctype html><html><body>
<input id="prefilled" type="password" value="hunter2secret">
<input id="pw" type="password" placeholder="Password">
<input id="user" value="ada">
</body></html>`)
	s := screenWith(t, d, ctx, "pw")
	pw := find(s, "pw")
	if _, err := d.Tap(ctx, pw.Bounds.CX(), pw.Bounds.CY(), driver.ActionOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.TypeText(ctx, "Sup3rS3cretPw", driver.ActionOpts{}); err != nil {
		t.Fatal(err)
	}
	s = screenWith(t, d, ctx, "pw")
	for _, c := range []struct{ id, secret string }{{"prefilled", "hunter2secret"}, {"pw", "Sup3rS3cretPw"}} {
		n := find(s, c.id)
		want := strings.Repeat("•", len(c.secret))
		if n == nil || n.Text != want || n.Value != want || !n.Password {
			t.Errorf("#%s holding %q: got %+v, want text and value %q", c.id, c.secret, n, want)
		}
	}
	if n := find(s, "user"); n == nil || n.Text != "ada" || n.Value != "ada" {
		t.Errorf("plain field: %+v", n)
	}
}
