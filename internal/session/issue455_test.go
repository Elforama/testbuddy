package session

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

func TestIssue455ConcurrentWebConnectsOpenOneBrowser(t *testing.T) {
	s := New()
	var mu sync.Mutex
	var opened []*fakeDriver
	s.openDrv = func(_ context.Context, info device.Info) (driver.Driver, error) {
		time.Sleep(50 * time.Millisecond)
		f := newFake(info.Serial, info.Name, info.Platform)
		mu.Lock()
		opened = append(opened, f)
		mu.Unlock()
		return f, nil
	}
	info := device.Info{Platform: device.Web, Serial: "web", Name: "Chrome", State: "device"}
	var wg sync.WaitGroup
	devs := make([]*Dev, 2)
	for i := range devs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := s.connect(context.Background(), info, "", "")
			if err != nil {
				t.Errorf("connect %d: %v", i, err)
			}
			devs[i] = d
		}()
	}
	wg.Wait()
	s.CloseAll(context.Background())
	mu.Lock()
	defer mu.Unlock()
	for i, f := range opened {
		var closed, released int
		f.get(func() { closed, released = f.closed, f.released })
		if closed+released == 0 {
			t.Errorf("browser %d of %d was never closed after CloseAll: it leaks", i, len(opened))
		}
	}
	if len(opened) != 1 || devs[0] != devs[1] {
		t.Errorf("two concurrent connects to the web device opened %d browsers; same Dev returned: %v", len(opened), devs[0] == devs[1])
	}
}
