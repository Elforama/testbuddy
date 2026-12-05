package session

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/elforama/testbuddy/internal/daemon"
	"github.com/elforama/testbuddy/internal/device"
	"github.com/elforama/testbuddy/internal/driver"
)

func TestIssue505ConcurrentConnectsOnUnopenedDeviceShareOneSession(t *testing.T) {
	for _, platform := range []device.Platform{device.Android, device.IOS} {
		t.Run(string(platform), func(t *testing.T) {
			t.Setenv("TB_HOME", t.TempDir())
			t.Setenv("TB_NO_DEVICE_LOCK", "")
			t.Setenv("TB_LOCK_DIR", t.TempDir())
			f := newFake("emulator-5554", "Pixel 7", platform)
			f.show(loginScreen()...)
			s := New()
			entered := make(chan struct{}, 2)
			release := make(chan struct{})
			s.openDrv = func(context.Context, device.Info) (driver.Driver, error) {
				entered <- struct{}{}
				<-release
				return f, nil
			}
			var wg sync.WaitGroup
			errs := make([]error, 2)
			devs := make([]*Dev, 2)
			for i := range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					devs[i], errs[i] = s.connect(context.Background(), f.info, "", "")
				}()
			}
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("no connect reached the driver")
			}
			time.Sleep(200 * time.Millisecond)
			close(release)
			wg.Wait()
			for i, err := range errs {
				if err != nil {
					t.Errorf("connect %d of two concurrent ones on the same unopened device failed: %v", i, err)
				}
			}
			if devs[0] != devs[1] {
				t.Errorf("two concurrent connects on one device made two sessions")
			}
			s.CloseAll(context.Background())
		})
	}
}

func TestIssue505ConcurrentDoCommandsOnUnopenedDeviceBothSucceed(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	t.Setenv("TB_NO_DEVICE_LOCK", "")
	t.Setenv("TB_LOCK_DIR", t.TempDir())
	adbLists(t, "emulator-5554 Pixel_7")
	f := newFake("emulator-5554", "Pixel 7", device.Android)
	f.show(loginScreen()...)
	s := New()
	release := make(chan struct{})
	s.openDrv = func(context.Context, device.Info) (driver.Driver, error) {
		<-release
		return f, nil
	}
	var wg sync.WaitGroup
	resps := make([]daemon.Response, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resps[i], _ = call(t, s.do, map[string]any{"device": "emulator-5554", "commands": "inputText: hi"}, "")
		}()
	}
	time.Sleep(300 * time.Millisecond)
	close(release)
	wg.Wait()
	for i, r := range resps {
		if r.Exit != 0 {
			t.Errorf("tb do %d of two run at once on a device with no session: exit %d: %s", i, r.Exit, r.Text)
		}
	}
	s.CloseAll(context.Background())
}

func TestIssue505ConcurrentConnectsWithoutDeviceLockOpenOneDriver(t *testing.T) {
	t.Setenv("TB_HOME", t.TempDir())
	t.Setenv("TB_NO_DEVICE_LOCK", "1")
	s := New()
	var mu sync.Mutex
	var fakes []*fakeDriver
	release := make(chan struct{})
	s.openDrv = func(context.Context, device.Info) (driver.Driver, error) {
		f := newFake("emulator-5554", "Pixel 7", device.Android)
		f.show(loginScreen()...)
		mu.Lock()
		fakes = append(fakes, f)
		mu.Unlock()
		<-release
		return f, nil
	}
	info := newFake("emulator-5554", "Pixel 7", device.Android).info
	var wg sync.WaitGroup
	devs := make([]*Dev, 2)
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			devs[i], _ = s.connect(context.Background(), info, "", "")
		}()
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()
	s.CloseAll(context.Background())
	if len(fakes) != 1 {
		t.Errorf("two concurrent connects on one device opened %d drivers", len(fakes))
	}
	for i, f := range fakes {
		f.get(func() {
			if f.closed == 0 {
				t.Errorf("driver %d of %d opened for the same device was never closed, even after CloseAll", i, len(fakes))
			}
		})
	}
	if devs[0] != devs[1] {
		t.Errorf("two concurrent connects on one device made two sessions")
	}
}
