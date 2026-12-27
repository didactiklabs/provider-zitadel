package tfprovider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestParseCredentials(t *testing.T) {
	cases := map[string]struct {
		data    string
		want    Credentials
		wantErr string
	}{
		"JWTProfile":      {data: `{"domain":"d","insecure":"false","port":"443","token":"","jwt_profile_json":"k"}`, want: Credentials{Domain: "d", Port: "443", JWTProfileJSON: "k"}},
		"NativeTypes":     {data: `{"domain":"d","insecure":true,"port":8080,"access_token":"t","token":null}`, want: Credentials{Domain: "d", Port: "8080", Insecure: true, AccessToken: "t"}},
		"TokenBeforeJSON": {data: `{"domain":"d","token":"/f","jwt_profile_json":"k"}`, want: Credentials{Domain: "d", Token: "/f"}},
		"AccessFirst":     {data: `{"domain":"d","token":"/f","access_token":"a","jwt_profile_json":"k"}`, want: Credentials{Domain: "d", AccessToken: "a"}},
		"NotJSON":         {data: `hunter2`, wantErr: "not a JSON object"},
		"NestedValue":     {data: `{"domain":"d","jwt_profile_json":{"key":"hunter2"}}`, wantErr: `"jwt_profile_json"`},
		"BadInsecure":     {data: `{"domain":"d","access_token":"hunter2","insecure":"hunter2"}`, wantErr: `"insecure"`},
		"NoDomain":        {data: `{"access_token":"hunter2"}`, wantErr: `"domain" is missing`},
		"NoMethod":        {data: `{"domain":"d","token":""}`, wantErr: "has to be set"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := ParseCredentials([]byte(tc.data))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("got error %v, want %q", err, tc.wantErr)
				}
				if strings.Contains(err.Error(), "hunter2") {
					t.Errorf("the error contains a secret: %v", err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("got %+v, %v", got, err)
			}
		})
	}
}

type fakeConn struct {
	err    error
	calls  atomic.Int32
	closed atomic.Bool
}

func (c *fakeConn) Invoke(context.Context, string, any, any, ...grpc.CallOption) error {
	c.calls.Add(1)
	return c.err
}

func (c *fakeConn) NewStream(context.Context, *grpc.StreamDesc, string, ...grpc.CallOption) (grpc.ClientStream, error) {
	c.calls.Add(1)
	return nil, c.err
}

func (c *fakeConn) Close() error {
	c.closed.Store(true)
	return nil
}

type fixture struct {
	*Sessions
	mu      sync.Mutex
	opened  []*fakeConn
	clock   time.Time
	pending []func()
}

func newFixture() *fixture {
	f := &fixture{Sessions: NewSessions(), clock: time.Unix(0, 0)}
	f.open = func(context.Context, Credentials) (sessionConn, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		c := &fakeConn{}
		f.opened = append(f.opened, c)
		return c, nil
	}
	f.now = func() time.Time { return f.clock }
	f.after = func(_ time.Duration, fn func()) { f.pending = append(f.pending, fn) }
	return f
}

func get(t *testing.T, s *Sessions, c Credentials) *Session {
	t.Helper()
	session, err := s.Get(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func TestSessionsReuseAndRotation(t *testing.T) {
	f := newFixture()
	a, b := Credentials{Domain: "d", JWTProfileJSON: "a"}, Credentials{Domain: "d", JWTProfileJSON: "b"}
	first := get(t, f.Sessions, a)
	if get(t, f.Sessions, a) != first || len(f.opened) != 1 {
		t.Error("the session was not reused")
	}
	if get(t, f.Sessions, b) == first || len(f.opened) != 2 {
		t.Error("other credentials got the same session")
	}
	// The same value in another field is another login.
	if get(t, f.Sessions, Credentials{Domain: "d", AccessToken: "a"}) == first {
		t.Error("another method got the same session")
	}

	// The session of the old secret goes away once nobody uses it any more.
	f.clock = f.clock.Add(idleTimeout / 2)
	get(t, f.Sessions, b)
	f.clock = f.clock.Add(idleTimeout/2 + time.Second)
	get(t, f.Sessions, b)
	if len(f.entries) != 1 || f.opened[0].closed.Load() {
		t.Errorf("got %d sessions, old one closed at once: %t", len(f.entries), f.opened[0].closed.Load())
	}
	for _, fn := range f.pending {
		fn()
	}
	if !f.opened[0].closed.Load() || f.opened[1].closed.Load() {
		t.Error("only the unused session has to be closed")
	}
}

func TestSessionsFileRotation(t *testing.T) {
	f := newFixture()
	path := filepath.Join(t.TempDir(), "key.json")
	c := Credentials{Domain: "d", JWTProfileFile: path}
	if _, err := f.Get(context.Background(), c); err == nil {
		t.Error("a missing file is not reported")
	}
	for i, content := range []string{"one", "one", "two"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		get(t, f.Sessions, c)
		if want := []int{1, 1, 2}[i]; len(f.opened) != want {
			t.Errorf("step %d: got %d logins, want %d", i, len(f.opened), want)
		}
	}
}

func TestSessionsConcurrentLogin(t *testing.T) {
	f := newFixture()
	release := make(chan struct{})
	var logins atomic.Int32
	f.open = func(ctx context.Context, _ Credentials) (sessionConn, error) {
		logins.Add(1)
		<-release
		return &fakeConn{}, ctx.Err()
	}
	c := Credentials{Domain: "d", AccessToken: "t"}

	// A caller that gives up neither waits for the login nor cancels it.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := f.Get(ctx, c); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := f.Get(context.Background(), c); err != nil {
				t.Error(err)
			}
		})
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()
	if logins.Load() != 1 {
		t.Errorf("got %d logins", logins.Load())
	}
}

func TestSessionsLoginErrorIsNotCached(t *testing.T) {
	f := newFixture()
	ok := f.open
	f.open = func(context.Context, Credentials) (sessionConn, error) { return nil, errors.New("down") }
	c := Credentials{Domain: "d", AccessToken: "t"}
	if _, err := f.Get(context.Background(), c); err == nil {
		t.Error("the error is lost")
	}
	f.open = ok
	get(t, f.Sessions, c)
}

func TestSessionDroppedIfUnauthenticated(t *testing.T) {
	f := newFixture()
	c := Credentials{Domain: "d", AccessToken: "t"}
	s := get(t, f.Sessions, c)
	f.opened[0].err = status.Error(codes.PermissionDenied, "")
	_ = s.invoke(context.Background(), "/m", nil, nil)
	if get(t, f.Sessions, c) != s {
		t.Error("the session was dropped without need")
	}
	f.opened[0].err = status.Error(codes.Unauthenticated, "")
	_ = s.invoke(context.Background(), "/m", nil, nil)
	fresh := get(t, f.Sessions, c)
	if fresh == s {
		t.Error("the rejected session is still used")
	}
	// A late answer to the old session must not drop the new one.
	_ = s.invoke(context.Background(), "/m", nil, nil)
	if get(t, f.Sessions, c) != fresh {
		t.Error("the new session was dropped")
	}
}
